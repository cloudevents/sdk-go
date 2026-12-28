/*
 Copyright 2021 The CloudEvents Authors
 SPDX-License-Identifier: Apache-2.0
*/

package client_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	cehttp "github.com/cloudevents/sdk-go/v2/protocol/http"

	cloudevents "github.com/cloudevents/sdk-go/v2"
	"github.com/cloudevents/sdk-go/v2/client"
	"github.com/stretchr/testify/require"
)

func TestEventReceiverServeHTTP_WithContext(t *testing.T) {
	type ctxKey string
	const ctxKeyTest ctxKey = "testKey"

	middleware := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			ctx = context.WithValue(ctx, ctxKeyTest, "testValue")
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}

	eventReceiver := func(ctx context.Context) error {
		v, ok := ctx.Value(ctxKeyTest).(string)
		if !ok {
			t.Errorf("invalid context value type: %v", v)
			return errors.New("invalid context")
		}
		if v != "testValue" {
			t.Errorf("invalid context value: %s", v)
			return errors.New("invalid context")
		}
		return nil
	}

	p, err := cloudevents.NewHTTP()
	if err != nil {
		t.Fatal(err)
	}
	httpHandler, err := client.NewHTTPReceiveHandler(context.Background(), p, eventReceiver)
	if err != nil {
		t.Fatal(err)
	}
	c, err := cloudevents.NewClientHTTP()
	if err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.Handle("/test", middleware(httpHandler))
	ts := httptest.NewServer(mux)
	defer ts.Close()

	event := cloudevents.NewEvent()
	event.SetSource("testSource")
	event.SetType("testType")
	ctx := context.Background()
	ctx = cloudevents.ContextWithTarget(ctx, ts.URL+"/test")

	result := c.Send(ctx, event)
	require.True(t, cloudevents.IsACK(result))
}

// A handler that returns an event exercises the respMsg != nil ->
// WriteResponseWriter branch of the inline delivery path end-to-end through the
// public NewHTTPReceiveHandler API.
func TestEventReceiverServeHTTP_Responder(t *testing.T) {
	p, err := cloudevents.NewHTTP()
	if err != nil {
		t.Fatal(err)
	}

	responder := func(_ context.Context, in cloudevents.Event) (*cloudevents.Event, cloudevents.Result) {
		resp := cloudevents.NewEvent()
		resp.SetID("response-id")
		resp.SetSource("testResponseSource")
		resp.SetType("testResponseType")
		if err := resp.SetData(cloudevents.ApplicationJSON, map[string]string{"echo": in.Type()}); err != nil {
			return nil, err
		}
		return &resp, nil
	}

	httpHandler, err := client.NewHTTPReceiveHandler(context.Background(), p, responder)
	if err != nil {
		t.Fatal(err)
	}
	c, err := cloudevents.NewClientHTTP()
	if err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.Handle("/test", httpHandler)
	ts := httptest.NewServer(mux)
	defer ts.Close()

	in := cloudevents.NewEvent()
	in.SetSource("testSource")
	in.SetType("testType")

	ctx := cloudevents.ContextWithTarget(context.Background(), ts.URL+"/test")
	resp, result := c.Request(ctx, in)
	require.True(t, cloudevents.IsACK(result))
	require.NotNil(t, resp)
	require.Equal(t, "testResponseType", resp.Type())
	require.Equal(t, "testResponseSource", resp.Source())
}

func TestEventReceiverServeHTTP_Options(t *testing.T) {
	p, err := cloudevents.NewHTTP()
	if err != nil {
		t.Fatal(err)
	}
	httpHandler, err := client.NewHTTPReceiveHandler(context.Background(), p, func() {})
	if err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.Handle("/test", httpHandler)
	ts := httptest.NewServer(mux)
	defer ts.Close()

	req, err := http.NewRequest(http.MethodOptions, ts.URL+"/test", nil)
	require.NoError(t, err)
	res, err := ts.Client().Do(req)
	t.Logf("foo")
	require.NoError(t, err)
	require.NotNil(t, res)
}

func TestEventReceiverServeHTTP_Webhook(t *testing.T) {
	p, err := cloudevents.NewHTTP(cloudevents.WithDefaultOptionsHandlerFunc([]string{http.MethodPost}, cehttp.DefaultAllowedRate, []string{"*"}, false))
	if err != nil {
		t.Fatal(err)
	}
	p.OptionsHandlerFn = p.OptionsHandler
	httpHandler, err := client.NewHTTPReceiveHandler(context.Background(), p, func() {})
	if err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.Handle("/test", httpHandler)
	ts := httptest.NewServer(mux)
	defer ts.Close()

	req, err := http.NewRequest(http.MethodOptions, ts.URL+"/test", nil)
	require.NoError(t, err)
	res, err := ts.Client().Do(req)
	t.Logf("foo")
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, res.StatusCode)
	require.Equal(t, strconv.Itoa(cehttp.DefaultAllowedRate), res.Header.Get("WebHook-Allowed-Rate"))
}

// TestEventReceiverServeHTTP_ConsumerPairing is a regression test for #1224 (and #1332).
//
// EventReceiver used to hand each request to a per-request consumer goroutine over the
// Protocol's shared unbuffered channel. A consumer that exited on request cancellation
// left its message pending, so from then on every request was served by the *next*
// request's consumer and blocked until further traffic arrived. EventReceiver now
// delivers each request inline (Protocol.ServeHTTPWithHandler), so there is no pairing
// to lose.
//
// The first case below is where the offset used to be introduced: without the fix the
// very first ServeHTTP never returns, because its own consumer is gone and no other
// request follows to take the message. The healthy requests after it must each complete
// on their own.
func TestEventReceiverServeHTTP_ConsumerPairing(t *testing.T) {
	p, err := cloudevents.NewHTTP()
	require.NoError(t, err)

	var mu sync.Mutex
	var handled []string

	httpHandler, err := client.NewHTTPReceiveHandler(context.Background(), p,
		func(_ context.Context, e cloudevents.Event) {
			mu.Lock()
			handled = append(handled, e.ID())
			mu.Unlock()
		})
	require.NoError(t, err)

	newRequest := func(ctx context.Context, id string) *http.Request {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"hello":"world"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("ce-specversion", "1.0")
		req.Header.Set("ce-type", "test.type")
		req.Header.Set("ce-source", "test-source")
		req.Header.Set("ce-id", id)
		return req.WithContext(ctx)
	}

	serve := func(ctx context.Context, id string) <-chan struct{} {
		done := make(chan struct{})
		go func() {
			defer close(done)
			httpHandler.ServeHTTP(httptest.NewRecorder(), newRequest(ctx, id))
		}()
		return done
	}

	requireReturns := func(id string, done <-chan struct{}) {
		t.Helper()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatalf("ServeHTTP did not return for request %q", id)
		}
	}

	// A request whose client has already gone away.
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	requireReturns("cancelled", serve(cancelled, "cancelled"))

	// Healthy requests must each complete on their own, without a following request
	// arriving to unblock them.
	requireReturns("first", serve(context.Background(), "first"))
	requireReturns("second", serve(context.Background(), "second"))

	mu.Lock()
	defer mu.Unlock()
	require.ElementsMatch(t, []string{"cancelled", "first", "second"}, handled)
}

func TestEventReceiverServeHTTP_Unreadable(t *testing.T) {
	p, err := cloudevents.NewHTTP()
	require.NoError(t, err)
	h, err := client.NewHTTPReceiveHandler(context.Background(), p, func(cloudevents.Event) {})
	require.NoError(t, err)

	for _, tc := range []struct {
		ct, body, ceTime, wantBody string
		want                       int
	}{
		{cloudevents.ApplicationCloudEventsJSON, `{"specversion":"1.0",`, "", "", http.StatusBadRequest},
		{cloudevents.ApplicationCloudEventsJSON, `[]`, "", "specversion: no specversion\n", http.StatusBadRequest},
		{"text/plain", `hello`, "", "", http.StatusUnsupportedMediaType},
		{cloudevents.ApplicationJSON, `{}`, "yesterday", "", http.StatusBadRequest},
	} {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", tc.ct)
		if tc.ceTime != "" {
			req.Header.Set("ce-specversion", "1.0")
			req.Header.Set("ce-id", "1")
			req.Header.Set("ce-source", "/source")
			req.Header.Set("ce-type", "type")
			req.Header.Set("ce-time", tc.ceTime)
		}
		rw := httptest.NewRecorder()
		h.ServeHTTP(rw, req)
		require.Equal(t, tc.want, rw.Code, tc.body)
		require.Equal(t, tc.wantBody, rw.Body.String(), tc.body)
	}
}

func TestEventReceiverServeHTTP_BodyTooLarge(t *testing.T) {
	p, err := cloudevents.NewHTTP()
	require.NoError(t, err)
	h, err := client.NewHTTPReceiveHandler(context.Background(), p, func(cloudevents.Event) {})
	require.NoError(t, err)

	const body = `{"specversion":"1.0","id":"1","source":"/source","type":"type"}`
	for _, ct := range []string{cloudevents.ApplicationCloudEventsJSON, cloudevents.ApplicationJSON} {
		for limit, want := range map[int64]int{
			int64(len(body)):     http.StatusOK,
			int64(len(body)) - 1: http.StatusRequestEntityTooLarge,
		} {
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
			req.Header.Set("Content-Type", ct)
			if ct == cloudevents.ApplicationJSON {
				req.Header.Set("ce-specversion", "1.0")
				req.Header.Set("ce-id", "1")
				req.Header.Set("ce-source", "/source")
				req.Header.Set("ce-type", "type")
			}
			rw := httptest.NewRecorder()
			req.Body = http.MaxBytesReader(rw, req.Body, limit)
			h.ServeHTTP(rw, req)
			require.Equal(t, want, rw.Code, "%s with a limit of %d", ct, limit)
		}
	}
}
