package pubsub

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"cloud.google.com/go/pubsub/v2"
	"cloud.google.com/go/pubsub/v2/apiv1/pubsubpb"
	"cloud.google.com/go/pubsub/v2/pstest"
	"github.com/stretchr/testify/require"
	"golang.org/x/sync/errgroup"
	"google.golang.org/api/option"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/cloudevents/sdk-go/v2/binding"
	"github.com/cloudevents/sdk-go/v2/event"
	"github.com/cloudevents/sdk-go/v2/test"
)

type testPubsubClient struct {
	srv  *pstest.Server
	conn *grpc.ClientConn
}

func (pc *testPubsubClient) NewWithAttributesInterceptor(ctx context.Context, projectID, orderingKey string) (*pubsub.Client, error) {
	pc.srv = pstest.NewServer()
	conn, err := grpc.NewClient(pc.srv.Addr, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithUnaryInterceptor(customAttributesInterceptor(map[string]string{
		"Content-Type":        "text/json",
		"ce-datacontenttype":  "text/json",
		"ce-dataschema":       "http://example.com/schema",
		"ce-exbinary":         "AAECAw==",
		"ce-exbool":           "true",
		"ce-exint":            "42",
		"ce-exstring":         "exstring",
		"ce-extime":           "2020-03-21T12:34:56.78Z",
		"ce-exurl":            "http://example.com/source",
		"ce-id":               "full-event",
		"ce-source":           "http://example.com/source",
		"ce-specversion":      "1.0",
		"ce-subject":          "topic",
		"ce-time":             "2020-03-21T12:34:56.78Z",
		"ce-type":             "com.example.FullEvent",
		"Proxy-Authorization": "YWxhZGRpbjpvcGVuc2VzYW1l",
	})))
	if err != nil {
		return nil, err
	}
	pc.conn = conn
	return pubsub.NewClient(ctx, projectID, option.WithGRPCConn(conn))
}

func (pc *testPubsubClient) New(ctx context.Context, projectID string) (*pubsub.Client, error) {
	pc.srv = pstest.NewServer()
	conn, err := grpc.NewClient(pc.srv.Addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}
	pc.conn = conn
	return pubsub.NewClient(ctx, projectID, option.WithGRPCConn(conn))
}

func (pc *testPubsubClient) NewWithOrderInterceptor(ctx context.Context, projectID, orderingKey string) (*pubsub.Client, error) {
	pc.srv = pstest.NewServer()
	conn, err := grpc.NewClient(pc.srv.Addr, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithUnaryInterceptor(orderingKeyInterceptor(orderingKey)))
	if err != nil {
		return nil, err
	}
	pc.conn = conn
	return pubsub.NewClient(ctx, projectID, option.WithGRPCConn(conn))
}

func (pc *testPubsubClient) Close() {
	pc.srv.Close()
	pc.conn.Close()
}

func customAttributesInterceptor(attrs map[string]string) grpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, req, reply interface{}, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		if method == "/google.pubsub.v1.Publisher/Publish" {
			pr, _ := req.(*pubsubpb.PublishRequest)
			for _, m := range pr.Messages {
				if !reflect.DeepEqual(m.Attributes, attrs) {
					return fmt.Errorf("expecting Attributes %q, got %q", attrs, m.Attributes)
				}
			}
		}
		return invoker(ctx, method, req, reply, cc, opts...)
	}
}

func orderingKeyInterceptor(orderingKey string) grpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, req, reply interface{}, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		if method == "/google.pubsub.v1.Publisher/Publish" {
			pr, _ := req.(*pubsubpb.PublishRequest)
			for _, m := range pr.Messages {
				if m.OrderingKey != orderingKey {
					return fmt.Errorf("expecting ordering key %q, got %q", orderingKey, m.OrderingKey)
				}
			}
		}
		return invoker(ctx, method, req, reply, cc, opts...)
	}
}

func TestPublishMessageHasCustomAttributes(t *testing.T) {
	require := require.New(t)
	ctx := context.Background()
	pc := &testPubsubClient{}
	defer pc.Close()

	projectID, topicID, orderingKey := "test-project", "test-topic", "foobar"

	client, err := pc.NewWithAttributesInterceptor(ctx, projectID, orderingKey)
	require.NoError(err, "create pubsub client")
	defer client.Close()

	prot, err := New(ctx,
		WithClient(client),
		WithProjectID(projectID),
		WithTopicID(topicID),
		AllowCreateTopic(true),
	)
	require.NoError(err, "create protocol")

	err = prot.Send(WithCustomAttributes(ctx, map[string]string{
		"Proxy-Authorization": "YWxhZGRpbjpvcGVuc2VzYW1l",
	}), test.FullMessage())
	require.NoError(err)
}

func TestConcurrentSendWithCustomAttributes(t *testing.T) {
	ctx := context.Background()
	pc := &testPubsubClient{}
	client, err := pc.New(ctx, "test-project")
	require.NoError(t, err)
	defer pc.Close()
	defer client.Close()

	prot, err := New(ctx, WithClient(client), WithProjectID("test-project"),
		WithTopicID("test-topic"), AllowCreateTopic(true))
	require.NoError(t, err)

	for _, encoding := range []binding.Encoding{binding.EncodingStructured, binding.EncodingBinary} {
		t.Run(encoding.String(), func(t *testing.T) {
			pc.srv.ClearMessages()
			attrs := map[string]string{"custom": "preserved"}
			shared := WithCustomAttributes(binding.WithPreferredEventEncoding(ctx, encoding), attrs)

			const count = 16
			var group errgroup.Group
			var wantIDs []string
			for i := range count {
				e := test.MinEvent()
				e.SetID(fmt.Sprintf("event-%d", i))
				wantIDs = append(wantIDs, e.ID())
				group.Go(func() error {
					return prot.Send(shared, binding.ToMessage(&e))
				})
			}
			require.NoError(t, group.Wait())
			require.Equal(t, map[string]string{"custom": "preserved"}, attrs)

			var gotIDs []string
			for _, published := range pc.srv.Messages() {
				require.Equal(t, "preserved", published.Attributes["custom"])
				msg := NewMessage(&pubsub.Message{Attributes: published.Attributes, Data: published.Data})
				require.Equal(t, encoding, msg.ReadEncoding())
				e, err := binding.ToEvent(ctx, msg)
				require.NoError(t, msg.Finish(err))
				require.NoError(t, err)
				gotIDs = append(gotIDs, e.ID())
			}
			require.ElementsMatch(t, wantIDs, gotIDs)
		})
	}
}

func TestPublishStructuredMessageLegacyContentType(t *testing.T) {
	ctx := binding.WithForceStructured(context.Background())
	pc := &testPubsubClient{}
	client, err := pc.New(ctx, "test-project")
	require.NoError(t, err)
	defer pc.Close()
	defer client.Close()

	prot, err := New(ctx, WithClient(client), WithProjectID("test-project"),
		WithTopicID("test-topic"), AllowCreateTopic(true))
	require.NoError(t, err)

	for _, tt := range []struct {
		name       string
		attributes map[string]string
		keepLegacy bool
	}{
		{name: "absent"},
		{name: "matching", attributes: map[string]string{"Content-Type": event.ApplicationCloudEventsJSON}, keepLegacy: true},
		{name: "different", attributes: map[string]string{"Content-Type": "application/json"}},
		{name: "extra parameters", attributes: map[string]string{"Content-Type": "application/cloudevents+json; charset=utf-8"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			pc.srv.ClearMessages()
			require.NoError(t, prot.Send(WithCustomAttributes(ctx, tt.attributes), test.FullMessage()))

			messages := pc.srv.Messages()
			require.Len(t, messages, 1)
			attrs := messages[0].Attributes
			require.Equal(t, event.ApplicationCloudEventsJSON, attrs["content-type"])
			if tt.keepLegacy {
				require.Equal(t, event.ApplicationCloudEventsJSON, attrs["Content-Type"])
			} else {
				require.NotContains(t, attrs, "Content-Type")
			}
		})
	}
}

func TestNackMessageWhenContextCancelledBeforeDelivery(t *testing.T) {
	require := require.New(t)
	ctx := context.Background()
	pc := &testPubsubClient{}
	defer pc.Close()

	projectID, topicID, subscriptionID := "test-project", "test-topic", "test-sub"
	client, err := pc.New(ctx, projectID)
	require.NoError(err, "create pubsub client")
	defer client.Close()

	prot, err := New(ctx,
		WithClient(client),
		WithProjectID(projectID),
		WithTopicID(topicID),
		WithSubscriptionAndTopicID(subscriptionID, topicID),
		AllowCreateTopic(true),
		AllowCreateSubscription(true),
	)
	require.NoError(err, "create protocol")

	subCtx, cancel := context.WithCancel(ctx)
	subscriberDone := make(chan error, 1)
	go func() {
		subscriberDone <- prot.startSubscriber(subCtx, subscriptionWithTopic{
			topicID: topicID, subscriptionID: subscriptionID,
		})
	}()

	time.Sleep(time.Second)
	require.NoError(prot.Send(ctx, test.FullMessage()))
	time.Sleep(100 * time.Millisecond)
	cancel()

	select {
	case err := <-subscriberDone:
		require.NoError(err)
	case <-time.After(time.Second):
		t.Fatal("subscriber did not stop after context cancellation")
	}

	// Check the nack on the server instead of waiting for the redelivery. The
	// fake server may redeliver to the cancelled stream before it removes that
	// stream. The message then stays outstanding for a full ack deadline.
	require.Eventually(func() bool {
		for _, m := range pc.srv.Messages() {
			for _, modack := range m.Modacks {
				if modack.AckDeadline == 0 {
					return true
				}
			}
		}
		return false
	}, time.Second, 10*time.Millisecond, "message should be nacked after cancellation")
}

func TestPublishMessageHasOrderingKey(t *testing.T) {
	require := require.New(t)
	ctx := context.Background()
	pc := &testPubsubClient{}
	defer pc.Close()

	projectID, topicID, orderingKey := "test-project", "test-topic", "foobar"

	client, err := pc.NewWithOrderInterceptor(ctx, projectID, orderingKey)
	require.NoError(err, "create pubsub client")
	defer client.Close()

	prot, err := New(ctx,
		WithClient(client),
		WithProjectID(projectID),
		WithTopicID(topicID),
		WithMessageOrdering(),
		AllowCreateTopic(true),
	)
	require.NoError(err, "create protocol")

	err = prot.Send(WithOrderingKey(ctx, orderingKey), test.FullMessage())
	require.NoError(err)
}
