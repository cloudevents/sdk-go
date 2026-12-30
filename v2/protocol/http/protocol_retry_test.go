/*
 Copyright 2021 The CloudEvents Authors
 SPDX-License-Identifier: Apache-2.0
*/

package http

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"testing/iotest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"

	"github.com/cloudevents/sdk-go/v2/binding"
	cecontext "github.com/cloudevents/sdk-go/v2/context"
	"github.com/cloudevents/sdk-go/v2/event"
	"github.com/cloudevents/sdk-go/v2/protocol"
)

func TestRequestWithRetries_linear(t *testing.T) {
	testCases := map[string]struct {
		event event.Event
		// roundTripperTest
		statusCodes []int // -1 = timeout

		// retry configuration
		delay   time.Duration
		retries int

		// http server
		respDelay []time.Duration // slice maps to []statusCodes, 0 for no delay

		// Wants
		wantResult       protocol.Result
		wantRequestCount int

		skipResults bool

		// Custom IsRetriable handler
		isRetriableFunc IsRetriable
	}{
		"no retries, no event body, ACK": {
			event:       newEvent(t, "", nil),
			statusCodes: []int{200},
			retries:     0,
			wantResult: &RetriesResult{
				Result:  NewResult(200, "%w", protocol.ResultACK),
				Retries: 0,
			},
			wantRequestCount: 1,
		},
		"no retries, no event body, NACK": {
			event:       newEvent(t, "", nil),
			statusCodes: []int{404},
			retries:     0,
			wantResult: &RetriesResult{
				Result:  NewResult(404, "%w", protocol.ResultNACK),
				Retries: 0,
			},
			wantRequestCount: 1,
		},
		"no retries, with default handler, with event body, 500, 200, ACK": {
			event:       newEvent(t, event.ApplicationJSON, "hello world"),
			statusCodes: []int{500, 200},
			delay:       time.Nanosecond,
			retries:     3,
			wantResult: &RetriesResult{
				Result:   NewResult(500, "%w", protocol.ResultNACK),
				Duration: time.Nanosecond,
				Attempts: []protocol.Result{NewResult(500, "%w", protocol.ResultNACK)},
			},
			wantRequestCount: 1,
		},
		"3 retries, no event body, 425, 200, ACK": {
			event:       newEvent(t, "", nil),
			statusCodes: []int{425, 200},
			delay:       time.Nanosecond,
			retries:     3,
			wantResult: &RetriesResult{
				Result:   NewResult(200, "%w", protocol.ResultACK),
				Retries:  1,
				Duration: time.Nanosecond,
				Attempts: []protocol.Result{NewResult(425, "%w", protocol.ResultNACK)},
			},
			wantRequestCount: 2,
		},
		"3 retries, with event body, 503, 503, 503, NACK": {
			event:       newEvent(t, event.ApplicationJSON, map[string]string{"hello": "world"}),
			delay:       time.Nanosecond,
			statusCodes: []int{503, 503, 503, 503},
			retries:     3,
			wantResult: &RetriesResult{
				Result:   NewResult(503, "%w", protocol.ResultNACK),
				Retries:  3,
				Duration: time.Nanosecond,
				Attempts: []protocol.Result{
					NewResult(503, "%w", protocol.ResultNACK),
					NewResult(503, "%w", protocol.ResultNACK),
					NewResult(503, "%w", protocol.ResultNACK),
				},
			},
			wantRequestCount: 4,
			skipResults:      true,
		},
		"3 retries, with custom handler, with event body, 500, 500, 200, ACK": {
			event:       newEvent(t, event.ApplicationJSON, map[string]string{"hello": "world"}),
			statusCodes: []int{500, 500, 200},
			delay:       time.Nanosecond,
			retries:     3,
			wantResult: &RetriesResult{
				Result:   NewResult(200, "%w", protocol.ResultACK),
				Duration: time.Nanosecond,
				Retries:  2,
				Attempts: []protocol.Result{
					NewResult(500, "%w", protocol.ResultNACK),
					NewResult(500, "%w", protocol.ResultNACK),
				},
			},
			wantRequestCount: 3,
			isRetriableFunc:  func(sc int) bool { return sc == 500 },
		},
		"1 retry, no event body, 425, 429, 200, NACK": {
			event:       newEvent(t, "", nil),
			statusCodes: []int{425, 429, 200},
			delay:       time.Nanosecond,
			retries:     1,
			wantResult: &RetriesResult{
				Result:   NewResult(429, "%w", protocol.ResultNACK),
				Retries:  1,
				Duration: time.Nanosecond,
				Attempts: []protocol.Result{NewResult(425, "%w", protocol.ResultNACK)},
			},
			wantRequestCount: 2,
		},
		"10 retries, with event body, 425, 429, 502, 503, 504, 200, ACK": {
			event:       newEvent(t, event.ApplicationJSON, map[string]string{"hello": "world"}),
			statusCodes: []int{425, 429, 502, 503, 504, 200},
			delay:       time.Nanosecond,
			retries:     10,
			wantResult: &RetriesResult{
				Result:  NewResult(200, "%w", protocol.ResultACK),
				Retries: 5,
				Attempts: []protocol.Result{
					NewResult(425, "%w", protocol.ResultNACK),
					NewResult(429, "%w", protocol.ResultNACK),
					NewResult(502, "%w", protocol.ResultNACK),
					NewResult(503, "%w", protocol.ResultNACK),
					NewResult(504, "%w", protocol.ResultNACK),
				},
			},
			wantRequestCount: 6,
		},
		"5 retries, with event body, timeout, 200, ACK": {
			event:       newEvent(t, event.ApplicationJSON, map[string]string{"hello": "world"}),
			delay:       time.Millisecond * 500,
			statusCodes: []int{200, 200}, // client will time out before first 200
			retries:     5,
			// Twice the 1s client timeout, so the first request always times out.
			respDelay: []time.Duration{2 * time.Second, 0},
			wantResult: &RetriesResult{
				Result:   NewResult(200, "%w", protocol.ResultACK),
				Retries:  1,
				Duration: time.Millisecond * 500,
				Attempts: nil, // skipping test as it contains internal http errors
			},
			wantRequestCount: 2,
			skipResults:      true,
		},
	}
	for n, tc := range testCases {
		t.Run(n, func(t *testing.T) {
			mockSrv := &roundTripperTest{
				statusCodes: tc.statusCodes,
				delays:      tc.respDelay,
			}
			srv := httptest.NewServer(mockSrv)
			defer srv.Close()

			opts := []Option{
				WithClient(http.Client{Timeout: time.Second}),
			}
			if tc.isRetriableFunc != nil {
				opts = append(opts, WithIsRetriableFunc(tc.isRetriableFunc))
			}

			p, err := New(opts...)
			if err != nil {
				t.Fatalf("no protocol")
			}

			ctx := cecontext.WithTarget(context.Background(), srv.URL)
			ctx = cecontext.WithLogger(ctx, zaptest.NewLogger(t).Sugar())
			ctxWithRetries := cecontext.WithRetriesLinearBackoff(ctx, tc.delay, tc.retries)

			dummyMsg := binding.ToMessage(&tc.event)
			_, got := p.Request(ctxWithRetries, dummyMsg)

			srvCount := func() int {
				mockSrv.Lock()
				defer mockSrv.Unlock()
				return mockSrv.requestCount
			}
			assert.Equal(t, tc.wantRequestCount, srvCount())

			if tc.skipResults {
				got.(*RetriesResult).Attempts = nil
			}

			require.Equal(t, tc.wantResult.Error(), got.Error())
		})
	}
}

func TestSendWithRetriesPreservesResponseBody(t *testing.T) {
	var (
		mu           sync.Mutex
		requestCount int
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		defer mu.Unlock()

		requestCount++
		switch requestCount {
		case 1:
			w.WriteHeader(http.StatusTooEarly)
			_, _ = w.Write([]byte("retry this"))
		default:
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte("final failure"))
		}
	}))
	defer srv.Close()

	p, err := New(WithClient(http.Client{Timeout: time.Second}))
	require.NoError(t, err)

	ctx := cecontext.WithTarget(context.Background(), srv.URL)
	ctx = cecontext.WithRetriesLinearBackoff(ctx, time.Nanosecond, 2)

	evt := newEvent(t, event.ApplicationJSON, map[string]string{"hello": "world"})
	err = p.Send(ctx, binding.ToMessage(&evt))
	require.Error(t, err)

	mu.Lock()
	assert.Equal(t, 2, requestCount)
	mu.Unlock()

	var result *Result
	require.True(t, protocol.ResultAs(err, &result))
	assert.Equal(t, http.StatusBadRequest, result.StatusCode)
	assert.Contains(t, err.Error(), "final failure")
	assert.Contains(t, result.Error(), "final failure")

	retries, ok := err.(*RetriesResult)
	require.True(t, ok)
	var unwrappedRetries *RetriesResult
	require.True(t, errors.As(err, &unwrappedRetries))
	assert.Same(t, retries, unwrappedRetries)
	assert.Equal(t, 1, retries.Retries)
	require.Len(t, retries.Attempts, 1)
	var attempt *Result
	require.True(t, protocol.ResultAs(retries.Attempts[0], &attempt))
	assert.Equal(t, http.StatusTooEarly, attempt.StatusCode)
	assert.True(t, protocol.IsNACK(err))
}

func TestSendWithRetriesExhaustedPreservesResponseBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte("still unavailable"))
	}))
	defer srv.Close()

	p, err := New(WithClient(http.Client{Timeout: time.Second}))
	require.NoError(t, err)

	ctx := cecontext.WithTarget(context.Background(), srv.URL)
	ctx = cecontext.WithRetriesLinearBackoff(ctx, time.Nanosecond, 1)
	evt := newEvent(t, event.ApplicationJSON, map[string]string{"hello": "world"})
	err = p.Send(ctx, binding.ToMessage(&evt))
	require.Error(t, err)

	retries, ok := err.(*RetriesResult)
	require.True(t, ok)
	assert.Equal(t, 1, retries.Retries)
	require.Len(t, retries.Attempts, 1)
	assert.Contains(t, err.Error(), "still unavailable")
	var result *Result
	require.True(t, protocol.ResultAs(err, &result))
	assert.Equal(t, http.StatusServiceUnavailable, result.StatusCode)
	assert.True(t, protocol.IsNACK(err))
}

func newEvent(t *testing.T, encoding string, body interface{}) event.Event {
	e := event.New()
	if body != nil {
		err := e.SetData(encoding, body)
		require.NoError(t, err)
	}

	return e
}

func TestRequestWithRetries_exponentialWithJitter(t *testing.T) {
	mockSrv := &roundTripperTest{
		statusCodes: []int{503, 200},
	}
	srv := httptest.NewServer(mockSrv)
	defer srv.Close()

	p, err := New(WithClient(http.Client{Timeout: time.Second}))
	require.NoError(t, err)

	ctx := cecontext.WithTarget(context.Background(), srv.URL)
	ctx = cecontext.WithLogger(ctx, zaptest.NewLogger(t).Sugar())
	ctxWithRetries := cecontext.WithRetriesExponentialBackoffWithJitter(ctx, time.Nanosecond, 3)

	dummyEvent := newEvent(t, "", nil)
	dummyMsg := binding.ToMessage(&dummyEvent)
	_, got := p.Request(ctxWithRetries, dummyMsg)

	srvCount := func() int {
		mockSrv.Lock()
		defer mockSrv.Unlock()
		return mockSrv.requestCount
	}
	assert.Equal(t, 2, srvCount())
	assert.True(t, protocol.IsACK(got))
}

func TestRequest_transportErrorIsUndelivered(t *testing.T) {
	// Reserve a local address that nothing listens on to get "connection refused".
	srv := httptest.NewServer(http.NotFoundHandler())
	target := srv.URL
	srv.Close()

	p, err := New(WithClient(http.Client{Timeout: time.Second}))
	require.NoError(t, err)

	base := cecontext.WithTarget(context.Background(), target)
	base = cecontext.WithLogger(base, zaptest.NewLogger(t).Sugar())

	testCases := map[string]context.Context{
		"no retries":   base,
		"with retries": cecontext.WithRetriesConstantBackoff(base, time.Nanosecond, 2),
	}
	for name, ctx := range testCases {
		t.Run(name, func(t *testing.T) {
			dummyEvent := newEvent(t, "", nil)
			dummyMsg := binding.ToMessage(&dummyEvent)
			_, got := p.Request(ctx, dummyMsg)

			require.Error(t, got)
			assert.True(t, protocol.IsUndelivered(got), "transport error should be undelivered, got %v", got)
			assert.False(t, protocol.IsACK(got))
			assert.False(t, protocol.IsNACK(got))
		})
	}
}

func TestRequestWithRetries_bodyReadError(t *testing.T) {
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests++ }))
	defer srv.Close()
	p, err := New(WithTarget(srv.URL))
	require.NoError(t, err)

	// The client of an incoming request can go away while its body is read.
	readErr := errors.New("client disconnected")
	header := http.Header{"Content-Type": {event.ApplicationCloudEventsJSON}}
	msg := NewMessage(header, io.NopCloser(iotest.ErrReader(readErr)))

	ctx := cecontext.WithRetriesConstantBackoff(context.Background(), time.Millisecond, 1)
	err = p.Send(ctx, msg)
	require.ErrorIs(t, err, readErr)
	require.True(t, protocol.IsUndelivered(err))
	require.Zero(t, requests)
}
