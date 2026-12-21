/*
 Copyright 2021 The CloudEvents Authors
 SPDX-License-Identifier: Apache-2.0
*/

package http

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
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
			respDelay:   []time.Duration{time.Second, 0},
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

func TestParseRetryAfter(t *testing.T) {
	now := time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)

	testCases := map[string]struct {
		value     string
		want      time.Duration
		wantValid bool
	}{
		"empty":             {value: ""},
		"delay-seconds":     {value: "120", want: 2 * time.Minute, wantValid: true},
		"zero":              {value: "0", want: 0, wantValid: true},
		"surrounding space": {value: " 5 ", want: 5 * time.Second, wantValid: true},
		"negative":          {value: "-5"},
		"fractional":        {value: "1.5"},
		"explicit plus":     {value: "+5"},
		"garbage":           {value: "soon"},
		"huge, clamped":     {value: "99999999999999999999999999", want: time.Duration(maxRetryAfterSeconds) * time.Second, wantValid: true},
		"http-date":         {value: now.Add(30 * time.Second).Format(http.TimeFormat), want: 30 * time.Second, wantValid: true},
		"http-date in past": {value: now.Add(-time.Hour).Format(http.TimeFormat), want: -time.Hour, wantValid: true},
		// time.Time.Sub saturates, so a date this old yields the minimum
		// time.Duration: callers must not subtract from it before checking
		// its sign.
		"expired http-date":  {value: "Sat, 01 Jan 1600 00:00:00 GMT", want: time.Duration(math.MinInt64), wantValid: true},
		"malformed date":     {value: "Wed, 21 Oct 2015 07:28 GMT"},
		"date with timezone": {value: "Wed, 21 Oct 2015 07:28:00 +0100"},
	}

	for n, tc := range testCases {
		t.Run(n, func(t *testing.T) {
			got, valid := parseRetryAfter(tc.value, now)
			assert.Equal(t, tc.wantValid, valid)
			if tc.wantValid {
				assert.Equal(t, tc.want, got)
			} else {
				assert.Zero(t, got)
			}
		})
	}
}

func TestRequestWithRetries_retryAfter(t *testing.T) {
	const (
		// Upper bounds are deliberately loose to keep the tests stable on
		// slow machines; what matters is that a 60s header never waits 60s.
		noWaitMax   = 3 * time.Second
		waitedMax   = 10 * time.Second
		neverWaited = 60 * time.Second
	)

	testCases := map[string]struct {
		statusCodes []int
		retryAfter  func() string
		retries     int

		wantMinElapsed   time.Duration
		wantMaxElapsed   time.Duration
		wantRequestCount int
		wantStatusCode   int
	}{
		"429 delay-seconds": {
			statusCodes:      []int{429, 200},
			retryAfter:       func() string { return "1" },
			retries:          3,
			wantMinElapsed:   time.Second,
			wantMaxElapsed:   waitedMax,
			wantRequestCount: 2,
			wantStatusCode:   200,
		},
		"503 delay-seconds": {
			statusCodes:      []int{503, 200},
			retryAfter:       func() string { return "1" },
			retries:          3,
			wantMinElapsed:   time.Second,
			wantMaxElapsed:   waitedMax,
			wantRequestCount: 2,
			wantStatusCode:   200,
		},
		"429 http-date": {
			statusCodes: []int{429, 200},
			// HTTP-date has no sub-second precision, so a date two seconds
			// out is between one and two seconds away.
			retryAfter:       func() string { return time.Now().Add(2 * time.Second).UTC().Format(http.TimeFormat) },
			retries:          3,
			wantMinElapsed:   time.Second,
			wantMaxElapsed:   waitedMax,
			wantRequestCount: 2,
			wantStatusCode:   200,
		},
		"longer backoff wins": {
			statusCodes:      []int{503, 200},
			retryAfter:       func() string { return "0" },
			retries:          3,
			wantMaxElapsed:   noWaitMax,
			wantRequestCount: 2,
			wantStatusCode:   200,
		},
		"invalid value falls back to backoff": {
			statusCodes:      []int{429, 200},
			retryAfter:       func() string { return "soon" },
			retries:          3,
			wantMaxElapsed:   noWaitMax,
			wantRequestCount: 2,
			wantStatusCode:   200,
		},
		"http-date in the past": {
			statusCodes:      []int{503, 200},
			retryAfter:       func() string { return time.Now().Add(-time.Hour).UTC().Format(http.TimeFormat) },
			retries:          3,
			wantMaxElapsed:   noWaitMax,
			wantRequestCount: 2,
			wantStatusCode:   200,
		},
		"expired http-date": {
			statusCodes: []int{429, 200},
			// The parsed delay saturates to the minimum time.Duration and
			// must not be subtracted from, or the retry would wait ~292 years.
			retryAfter:       func() string { return "Sat, 01 Jan 1600 00:00:00 GMT" },
			retries:          3,
			wantMaxElapsed:   noWaitMax,
			wantRequestCount: 2,
			wantStatusCode:   200,
		},
		"no header": {
			statusCodes:      []int{429, 200},
			retryAfter:       func() string { return "" },
			retries:          3,
			wantMaxElapsed:   noWaitMax,
			wantRequestCount: 2,
			wantStatusCode:   200,
		},
		"non-retriable status is not held back": {
			statusCodes:      []int{500, 200},
			retryAfter:       func() string { return "60" },
			retries:          3,
			wantMaxElapsed:   noWaitMax,
			wantRequestCount: 1,
			wantStatusCode:   500,
		},
		"no retries left is not held back": {
			statusCodes:      []int{429},
			retryAfter:       func() string { return "60" },
			retries:          0,
			wantMaxElapsed:   noWaitMax,
			wantRequestCount: 1,
			wantStatusCode:   429,
		},
	}

	for n, tc := range testCases {
		t.Run(n, func(t *testing.T) {
			var (
				mu           sync.Mutex
				requestCount int
			)
			handler := func(w http.ResponseWriter, _ *http.Request) {
				mu.Lock()
				code := tc.statusCodes[requestCount]
				requestCount++
				mu.Unlock()

				if v := tc.retryAfter(); v != "" {
					w.Header().Set("Retry-After", v)
				}
				http.Error(w, http.StatusText(code), code)
			}
			srv := httptest.NewServer(http.HandlerFunc(handler))
			defer srv.Close()

			// The backoff below is negligible, so the default limit derived
			// from it would not honor the header: this table is about
			// honoring the header, not about the limit.
			p, err := New(WithClient(http.Client{Timeout: time.Second}), WithMaxRetryAfter(time.Minute))
			require.NoError(t, err)

			ctx := cecontext.WithTarget(context.Background(), srv.URL)
			ctx = cecontext.WithLogger(ctx, zaptest.NewLogger(t).Sugar())
			ctxWithRetries := cecontext.WithRetriesLinearBackoff(ctx, time.Nanosecond, tc.retries)
			// Bound the wait so that a regression fails fast instead of
			// hanging until the test binary times out.
			ctxWithRetries, cancel := context.WithTimeout(ctxWithRetries, waitedMax)
			defer cancel()

			dummyEvent := newEvent(t, "", nil)
			dummyMsg := binding.ToMessage(&dummyEvent)

			start := time.Now()
			_, got := p.Request(ctxWithRetries, dummyMsg)
			elapsed := time.Since(start)

			mu.Lock()
			count := requestCount
			mu.Unlock()
			assert.Equal(t, tc.wantRequestCount, count)

			var retries *RetriesResult
			require.True(t, protocol.ResultAs(got, &retries), "expected a RetriesResult, got %v", got)
			res, ok := retries.Result.(*Result)
			require.True(t, ok, "expected a http Result, got %v", retries.Result)
			assert.Equal(t, tc.wantStatusCode, res.StatusCode)

			assert.GreaterOrEqual(t, elapsed, tc.wantMinElapsed, "retried before the Retry-After delay elapsed")
			assert.Less(t, elapsed, tc.wantMaxElapsed, "waited longer than expected")
			assert.Less(t, elapsed, neverWaited)
		})
	}
}

// A Retry-After delay longer than the limit is not honored: the request is
// retried after the normal backoff, as many times as if the header was absent.
func TestRequestWithRetries_retryAfterOverLimit(t *testing.T) {
	const (
		noWaitMax = 3 * time.Second
		// Upper bound on falling back, so that a regression fails fast
		// instead of hanging until the test binary times out.
		giveUpMax = 30 * time.Second
	)

	testCases := map[string]struct {
		statusCode int
		retryAfter func() string
		backoff    time.Duration
		retries    int
		opts       []Option
	}{
		"503 with a huge delay-seconds": {
			statusCode: http.StatusServiceUnavailable,
			retryAfter: func() string { return "999999999" },
			backoff:    10 * time.Millisecond,
			retries:    3,
		},
		"429 with a huge delay-seconds": {
			statusCode: http.StatusTooManyRequests,
			retryAfter: func() string { return "999999999" },
			backoff:    10 * time.Millisecond,
			retries:    3,
		},
		"delay-seconds overflowing time.Duration": {
			statusCode: http.StatusServiceUnavailable,
			retryAfter: func() string { return "99999999999999999999999999" },
			backoff:    10 * time.Millisecond,
			retries:    3,
		},
		"http-date far in the future": {
			statusCode: http.StatusServiceUnavailable,
			retryAfter: func() string { return time.Now().AddDate(100, 0, 0).UTC().Format(http.TimeFormat) },
			backoff:    10 * time.Millisecond,
			retries:    3,
		},
		"sub-second backoff with Retry-After: 1": {
			// The limit is 5 * 100ms, less than the header: the request is
			// retried five times, as it is without the header.
			statusCode: http.StatusTooManyRequests,
			retryAfter: func() string { return "1" },
			backoff:    100 * time.Millisecond,
			retries:    5,
		},
		"longer than the configured limit": {
			statusCode: http.StatusServiceUnavailable,
			retryAfter: func() string { return "60" },
			backoff:    10 * time.Millisecond,
			retries:    3,
			opts:       []Option{WithMaxRetryAfter(30 * time.Second)},
		},
	}

	for n, tc := range testCases {
		t.Run(n, func(t *testing.T) {
			var requestCount int32
			handler := func(w http.ResponseWriter, _ *http.Request) {
				atomic.AddInt32(&requestCount, 1)
				w.Header().Set("Retry-After", tc.retryAfter())
				http.Error(w, http.StatusText(tc.statusCode), tc.statusCode)
			}
			srv := httptest.NewServer(http.HandlerFunc(handler))
			defer srv.Close()

			opts := append([]Option{WithClient(http.Client{Timeout: time.Second})}, tc.opts...)
			p, err := New(opts...)
			require.NoError(t, err)

			// No deadline on purpose: without the limit, Request would block
			// for the whole Retry-After delay, about 31 years for "999999999".
			ctx := cecontext.WithTarget(context.Background(), srv.URL)
			ctx = cecontext.WithLogger(ctx, zaptest.NewLogger(t).Sugar())
			ctx = cecontext.WithRetriesLinearBackoff(ctx, tc.backoff, tc.retries)

			dummyEvent := newEvent(t, "", nil)
			dummyMsg := binding.ToMessage(&dummyEvent)

			done := make(chan error, 1)
			start := time.Now()
			go func() {
				_, got := p.Request(ctx, dummyMsg)
				done <- got
			}()

			var got error
			select {
			case got = <-done:
			case <-time.After(giveUpMax):
				t.Fatal("Request did not return: it waited for a Retry-After delay longer than the limit")
			}
			elapsed := time.Since(start)

			// Linear backoff waits tc.backoff * try on each try, so falling
			// back to it takes at least the sum of the backoffs, and nothing
			// of the Retry-After delay on top.
			wantMinElapsed := tc.backoff * time.Duration(tc.retries*(tc.retries+1)/2)
			assert.GreaterOrEqual(t, elapsed, wantMinElapsed, "did not fall back to the normal backoff")
			assert.Less(t, elapsed, noWaitMax, "waited for a Retry-After delay longer than the limit")
			assert.Equal(t, int32(tc.retries+1), atomic.LoadInt32(&requestCount))

			require.Error(t, got)
			assert.True(t, protocol.IsNACK(got), "expected a NACK, got %v", got)
			var retries *RetriesResult
			require.True(t, protocol.ResultAs(got, &retries), "expected a RetriesResult, got %v", got)
			assert.Equal(t, tc.retries, retries.Retries)
			res, ok := retries.Result.(*Result)
			require.True(t, ok, "expected a http Result, got %v", retries.Result)
			assert.Equal(t, tc.statusCode, res.StatusCode)
		})
	}
}

func TestRequestWithRetries_retryAfterLimit(t *testing.T) {
	const (
		noWaitMax = 3 * time.Second
		waitedMax = 10 * time.Second
	)

	testCases := map[string]struct {
		backoff time.Duration
		opts    []Option

		wantMinElapsed   time.Duration
		wantRequestCount int
		wantStatusCode   int
	}{
		"default limit, longer than the longest backoff": {
			// The limit is 3 * 10ms: the header is over it, so the request is
			// retried after the normal backoff.
			backoff:          10 * time.Millisecond,
			wantRequestCount: 2,
			wantStatusCode:   http.StatusOK,
		},
		"default limit, within the longest backoff": {
			// The limit is 3 * 600ms.
			backoff:          600 * time.Millisecond,
			wantMinElapsed:   time.Second,
			wantRequestCount: 2,
			wantStatusCode:   http.StatusOK,
		},
		"option, exactly at the limit": {
			backoff:          time.Nanosecond,
			opts:             []Option{WithMaxRetryAfter(time.Second)},
			wantMinElapsed:   time.Second,
			wantRequestCount: 2,
			wantStatusCode:   http.StatusOK,
		},
		"option, limit disabled": {
			backoff:          time.Nanosecond,
			opts:             []Option{WithMaxRetryAfter(-1)},
			wantMinElapsed:   time.Second,
			wantRequestCount: 2,
			wantStatusCode:   http.StatusOK,
		},
	}

	for n, tc := range testCases {
		t.Run(n, func(t *testing.T) {
			var requestCount int32
			handler := func(w http.ResponseWriter, _ *http.Request) {
				if atomic.AddInt32(&requestCount, 1) == 1 {
					w.Header().Set("Retry-After", "1")
					http.Error(w, http.StatusText(http.StatusServiceUnavailable), http.StatusServiceUnavailable)
					return
				}
				w.WriteHeader(http.StatusOK)
			}
			srv := httptest.NewServer(http.HandlerFunc(handler))
			defer srv.Close()

			opts := append([]Option{WithClient(http.Client{Timeout: time.Second})}, tc.opts...)
			p, err := New(opts...)
			require.NoError(t, err)

			ctx := cecontext.WithTarget(context.Background(), srv.URL)
			ctx = cecontext.WithLogger(ctx, zaptest.NewLogger(t).Sugar())
			ctx = cecontext.WithRetriesLinearBackoff(ctx, tc.backoff, 3)
			// Bound the wait so that a regression fails fast instead of
			// hanging until the test binary times out.
			ctx, cancel := context.WithTimeout(ctx, waitedMax)
			defer cancel()

			dummyEvent := newEvent(t, "", nil)
			dummyMsg := binding.ToMessage(&dummyEvent)

			start := time.Now()
			_, got := p.Request(ctx, dummyMsg)
			elapsed := time.Since(start)

			assert.Equal(t, int32(tc.wantRequestCount), atomic.LoadInt32(&requestCount))

			var retries *RetriesResult
			require.True(t, protocol.ResultAs(got, &retries), "expected a RetriesResult, got %v", got)
			res, ok := retries.Result.(*Result)
			require.True(t, ok, "expected a http Result, got %v", retries.Result)
			assert.Equal(t, tc.wantStatusCode, res.StatusCode)

			assert.GreaterOrEqual(t, elapsed, tc.wantMinElapsed, "retried before the Retry-After delay elapsed")
			if tc.wantMinElapsed == 0 {
				assert.Less(t, elapsed, noWaitMax, "waited longer than expected")
			} else {
				assert.Less(t, elapsed, waitedMax, "waited longer than expected")
			}
		})
	}
}

func TestMaxBackoff(t *testing.T) {
	const maxDuration = time.Duration(math.MaxInt64)

	testCases := map[string]struct {
		params cecontext.RetryParams
		want   time.Duration
	}{
		"constant": {
			params: cecontext.RetryParams{Strategy: cecontext.BackoffStrategyConstant, Period: 10 * time.Millisecond, MaxTries: 3},
			want:   10 * time.Millisecond,
		},
		"linear": {
			params: cecontext.RetryParams{Strategy: cecontext.BackoffStrategyLinear, Period: 10 * time.Millisecond, MaxTries: 3},
			want:   30 * time.Millisecond,
		},
		"exponential": {
			params: cecontext.RetryParams{Strategy: cecontext.BackoffStrategyExponential, Period: 10 * time.Millisecond, MaxTries: 3},
			want:   80 * time.Millisecond,
		},
		"exponential with jitter": {
			params: cecontext.RetryParams{Strategy: cecontext.BackoffStrategyExponentialWithJitter, Period: 10 * time.Millisecond, MaxTries: 3},
			want:   80 * time.Millisecond,
		},
		"none": {
			params: cecontext.RetryParams{Strategy: cecontext.BackoffStrategyNone, Period: 10 * time.Millisecond, MaxTries: 3},
			want:   10 * time.Millisecond,
		},
		"no tries": {
			params: cecontext.RetryParams{Strategy: cecontext.BackoffStrategyLinear, Period: 10 * time.Millisecond},
		},
		"no period": {
			params: cecontext.RetryParams{Strategy: cecontext.BackoffStrategyLinear, MaxTries: 3},
		},
		"negative period": {
			params: cecontext.RetryParams{Strategy: cecontext.BackoffStrategyLinear, Period: -time.Second, MaxTries: 3},
		},
		"linear overflow": {
			params: cecontext.RetryParams{Strategy: cecontext.BackoffStrategyLinear, Period: time.Hour, MaxTries: math.MaxInt},
			want:   maxDuration,
		},
		"exponential overflow": {
			params: cecontext.RetryParams{Strategy: cecontext.BackoffStrategyExponential, Period: time.Second, MaxTries: 63},
			want:   maxDuration,
		},
		"exponential with jitter overflow": {
			params: cecontext.RetryParams{Strategy: cecontext.BackoffStrategyExponentialWithJitter, Period: time.Second, MaxTries: 1000},
			want:   maxDuration,
		},
		"exponential at the edge": {
			params: cecontext.RetryParams{Strategy: cecontext.BackoffStrategyExponential, Period: time.Nanosecond, MaxTries: 62},
			want:   1 << 62,
		},
	}

	for n, tc := range testCases {
		t.Run(n, func(t *testing.T) {
			assert.Equal(t, tc.want, maxBackoff(&tc.params))
		})
	}
}

func TestRequestWithRetries_retryAfterContextCancelled(t *testing.T) {
	testCases := map[string]struct {
		retryAfter func() string
	}{
		// Both delays are within the limit set below, or the header would
		// not be honored and the wait would never start.
		"delay-seconds": {retryAfter: func() string { return "60" }},
		"http-date":     {retryAfter: func() string { return time.Now().Add(time.Minute).UTC().Format(http.TimeFormat) }},
	}

	for n, tc := range testCases {
		t.Run(n, func(t *testing.T) {
			var requestCount int32
			handler := func(w http.ResponseWriter, _ *http.Request) {
				atomic.AddInt32(&requestCount, 1)
				w.Header().Set("Retry-After", tc.retryAfter())
				http.Error(w, http.StatusText(http.StatusTooManyRequests), http.StatusTooManyRequests)
			}
			srv := httptest.NewServer(http.HandlerFunc(handler))
			defer srv.Close()

			// The backoff below is negligible, so the default limit derived
			// from it would not honor the header, and the wait would never
			// start.
			p, err := New(WithClient(http.Client{Timeout: 5 * time.Second}), WithMaxRetryAfter(time.Minute))
			require.NoError(t, err)

			ctx := cecontext.WithTarget(context.Background(), srv.URL)
			ctx = cecontext.WithLogger(ctx, zaptest.NewLogger(t).Sugar())
			ctx = cecontext.WithRetriesLinearBackoff(ctx, time.Nanosecond, 3)
			ctx, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
			defer cancel()

			dummyEvent := newEvent(t, "", nil)
			dummyMsg := binding.ToMessage(&dummyEvent)

			start := time.Now()
			_, got := p.Request(ctx, dummyMsg)
			elapsed := time.Since(start)

			assert.Less(t, elapsed, 5*time.Second, "the Retry-After wait ignored context cancellation")
			assert.Equal(t, int32(1), atomic.LoadInt32(&requestCount))

			require.Error(t, got)
			assert.True(t, protocol.IsNACK(got), "expected a NACK, got %v", got)
			var retries *RetriesResult
			require.True(t, protocol.ResultAs(got, &retries))
			assert.Equal(t, 0, retries.Retries)
			res, ok := retries.Result.(*Result)
			require.True(t, ok, "expected a http Result, got %v", retries.Result)
			assert.Equal(t, http.StatusTooManyRequests, res.StatusCode)
		})
	}
}
