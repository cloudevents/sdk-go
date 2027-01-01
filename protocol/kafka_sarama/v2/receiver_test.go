/*
 Copyright 2026 The CloudEvents Authors
 SPDX-License-Identifier: Apache-2.0
*/

package kafka_sarama

import (
	"context"
	"fmt"
	"io"
	"testing"
	"time"

	"github.com/IBM/sarama"
)

type testSession struct {
	sarama.ConsumerGroupSession
	ctx context.Context
}

func (s testSession) Context() context.Context { return s.ctx }

type testClaim struct {
	sarama.ConsumerGroupClaim
	msgs chan *sarama.ConsumerMessage
}

func (c testClaim) Messages() <-chan *sarama.ConsumerMessage { return c.msgs }

// consumeOne runs ConsumeClaim with one message until ctx is done.
// A panic in ConsumeClaim is returned as an error.
func consumeOne(ctx context.Context, r *Receiver) <-chan error {
	msgs := make(chan *sarama.ConsumerMessage, 1)
	msgs <- &sarama.ConsumerMessage{Value: []byte("{}")}
	errs := make(chan error, 1)
	go func() {
		defer func() {
			if p := recover(); p != nil {
				errs <- fmt.Errorf("panic: %v", p)
			}
		}()
		errs <- r.ConsumeClaim(testSession{ctx: ctx}, testClaim{msgs: msgs})
	}()
	return errs
}

func TestReceiverClose(t *testing.T) {
	r := NewReceiver()
	if err := r.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Receive(context.Background()); err != io.EOF {
		t.Fatalf("Receive after Close: got %v, want io.EOF", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	select {
	case err := <-consumeOne(ctx, r):
		if err != nil {
			t.Fatalf("ConsumeClaim: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("ConsumeClaim did not return after the session ended")
	}
}

// newTestBroker serves my-topic with one message and lets my-group consume it.
func newTestBroker(t *testing.T) (*sarama.MockBroker, *sarama.Config) {
	broker := sarama.NewMockBroker(t, 0)
	t.Cleanup(broker.Close)
	broker.SetHandlerByMap(map[string]sarama.MockResponse{
		"MetadataRequest": sarama.NewMockMetadataResponse(t).
			SetBroker(broker.Addr(), broker.BrokerID()).
			SetLeader("my-topic", 0, broker.BrokerID()),
		"OffsetRequest": sarama.NewMockOffsetResponse(t).
			SetOffset("my-topic", 0, sarama.OffsetOldest, 0).
			SetOffset("my-topic", 0, sarama.OffsetNewest, 1),
		"FindCoordinatorRequest": sarama.NewMockFindCoordinatorResponse(t).
			SetCoordinator(sarama.CoordinatorGroup, "my-group", broker),
		"JoinGroupRequest": sarama.NewMockJoinGroupResponse(t).
			SetGroupProtocol(sarama.RangeBalanceStrategyName),
		"SyncGroupRequest": sarama.NewMockSyncGroupResponse(t).
			SetMemberAssignment(&sarama.ConsumerGroupMemberAssignment{
				Topics: map[string][]int32{"my-topic": {0}},
			}),
		"HeartbeatRequest": sarama.NewMockHeartbeatResponse(t),
		"OffsetFetchRequest": sarama.NewMockOffsetFetchResponse(t).
			SetOffset("my-group", "my-topic", 0, 0, "", sarama.ErrNoError),
		"OffsetCommitRequest": sarama.NewMockOffsetCommitResponse(t),
		"LeaveGroupRequest":   sarama.NewMockLeaveGroupResponse(t),
		"FetchRequest": sarama.NewMockFetchResponse(t, 1).
			SetMessage("my-topic", 0, 0, sarama.StringEncoder("{}")),
	})

	config := sarama.NewConfig()
	config.Version = sarama.V2_0_0_0
	config.ApiVersionsRequest = false
	config.Consumer.Offsets.AutoCommit.Enable = false
	config.Producer.Return.Successes = true
	return broker, config
}

func TestProtocolCloseEndsOpenInbound(t *testing.T) {
	for _, ownsClient := range []bool{true, false} {
		t.Run(fmt.Sprintf("ownsClient=%t", ownsClient), func(t *testing.T) {
			broker, config := newTestBroker(t)
			client, err := sarama.NewClient([]string{broker.Addr()}, config)
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			p, err := NewProtocolFromClient(client, "my-topic", "my-topic", WithReceiverGroupId("my-group"))
			if err != nil {
				t.Fatal(err)
			}
			p.ownsClient = ownsClient

			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			opened := make(chan error, 1)
			go func() { opened <- p.OpenInbound(ctx) }()
			msg, err := p.Receive(ctx)
			if err != nil {
				t.Fatalf("Receive: %v", err)
			}
			_ = msg.Finish(nil)

			if err := p.Close(context.Background()); err != nil {
				t.Fatalf("Close: %v", err)
			}
			if err := <-opened; err != nil {
				t.Fatalf("OpenInbound: %v", err)
			}
			if ctx.Err() != nil {
				t.Fatal("OpenInbound did not return after Close")
			}
			if _, err := p.Receive(ctx); err != io.EOF {
				t.Fatalf("Receive after Close: got %v, want io.EOF", err)
			}
		})
	}
}

func TestProtocolOpenInboundTwice(t *testing.T) {
	broker, config := newTestBroker(t)
	p, err := NewProtocol([]string{broker.Addr()}, config, "my-topic", "my-topic", WithReceiverGroupId("my-group"))
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close(context.Background())

	// The second run is what a new StartReceiver does after the first one ended.
	for run := 1; run <= 2; run++ {
		ctx, cancel := context.WithCancel(context.Background())
		opened := make(chan error, 1)
		go func() { opened <- p.OpenInbound(ctx) }()

		rctx, rcancel := context.WithTimeout(ctx, 10*time.Second)
		msg, err := p.Receive(rctx)
		rcancel()
		if err != nil {
			cancel()
			t.Fatalf("run %d: Receive: %v", run, err)
		}
		_ = msg.Finish(nil)

		cancel()
		select {
		case err := <-opened:
			if err != nil {
				t.Fatalf("run %d: OpenInbound: %v", run, err)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("run %d: OpenInbound did not return after cancel", run)
		}
	}

	if err := p.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	received := make(chan error, 1)
	go func() {
		_, err := p.Receive(context.Background())
		received <- err
	}()
	select {
	case err := <-received:
		if err != io.EOF {
			t.Fatalf("Receive after Close: got %v, want io.EOF", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Receive did not return after Close")
	}
}

func TestConsumerOpenInboundAfterClose(t *testing.T) {
	broker, config := newTestBroker(t)
	client, err := sarama.NewClient([]string{broker.Addr()}, config)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	// The loop joins in its own goroutine, so it takes a few tries to catch it.
	for i := 0; i < 2000; i++ {
		c := NewConsumerFromClient(client, "my-group", "my-topic")
		if err := c.Close(context.Background()); err != nil {
			t.Fatal(err)
		}
		if err := c.OpenInbound(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	for _, r := range broker.History() {
		if _, ok := r.Request.(*sarama.JoinGroupRequest); ok {
			t.Fatal("a closed Consumer joined the group")
		}
	}
}
