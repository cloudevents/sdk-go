/*
 Copyright 2021 The CloudEvents Authors
 SPDX-License-Identifier: Apache-2.0
*/

package http

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"math/bits"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/cloudevents/sdk-go/v2/binding"
	cecontext "github.com/cloudevents/sdk-go/v2/context"
	"github.com/cloudevents/sdk-go/v2/protocol"
)

func (p *Protocol) do(ctx context.Context, req *http.Request) (binding.Message, error) {
	params := cecontext.RetriesFrom(ctx)

	switch params.Strategy {
	case cecontext.BackoffStrategyConstant, cecontext.BackoffStrategyLinear, cecontext.BackoffStrategyExponential, cecontext.BackoffStrategyExponentialWithJitter:
		return p.doWithRetry(ctx, params, req)
	case cecontext.BackoffStrategyNone:
		fallthrough
	default:
		return p.doOnce(req)
	}
}

func (p *Protocol) doOnce(req *http.Request) (binding.Message, protocol.Result) {
	resp, err := p.Client.Do(req)
	if err != nil {
		return nil, err
	}

	var result protocol.Result
	if resp.StatusCode/100 == 2 {
		result = protocol.ResultACK
	} else {
		result = protocol.ResultNACK
	}

	return NewMessage(resp.Header, resp.Body), NewResult(resp.StatusCode, "%w", result)
}

func (p *Protocol) doWithRetry(ctx context.Context, params *cecontext.RetryParams, req *http.Request) (binding.Message, error) {
	start := time.Now()
	retry := 0
	results := make([]protocol.Result, 0)

	var (
		body []byte
		err  error
	)

	if req != nil && req.Body != nil {
		defer func() {
			if err = req.Body.Close(); err != nil {
				cecontext.LoggerFrom(ctx).Warnw("could not close request body", zap.Error(err))
			}
		}()
		body, err = io.ReadAll(req.Body)
		if err != nil {
			panic(err)
		}
		resetBody(req, body)
	}

	for {
		msg, result := p.doOnce(req)

		// Fast track common case.
		if protocol.IsACK(result) {
			return msg, NewRetriesResult(result, retry, start, results)
		}

		var httpResult *Result
		if errors.As(result, &httpResult) {
			sc := httpResult.StatusCode
			if !p.isRetriableFunc(sc) {
				cecontext.LoggerFrom(ctx).Debugw("status code not retryable, will not try again",
					zap.Error(httpResult),
					zap.Int("statusCode", sc))
				return msg, NewRetriesResult(result, retry, start, results)
			}
		}

		// Read Retry-After before backing off, so that an HTTP-date is
		// measured from the time the response was received.
		retryAfter := retryAfterFrom(msg, time.Now())

		// A delay longer than the limit is not honored: waiting for it could
		// block for as long as the server asked for, so retry after the normal
		// backoff alone, as if the response carried no Retry-After header.
		if limit := p.retryAfterLimit(params); retryAfter > limit {
			cecontext.LoggerFrom(ctx).Debugw("retry-after delay exceeds the limit, falling back to the backoff",
				zap.Duration("retryAfter", retryAfter),
				zap.Duration("limit", limit))
			retryAfter = 0
		}

		// total tries = retry + 1
		backoffStart := time.Now()
		if err = params.Backoff(ctx, retry+1); err != nil {
			// do not try again.
			cecontext.LoggerFrom(ctx).Debugw("backoff error, will not try again", zap.Error(err))
			return msg, NewRetriesResult(result, retry, start, results)
		}

		// Never retry sooner than the server asked us to: if the backoff
		// already covered the requested delay, retry right away. Compare
		// before subtracting: the delay of a long-expired HTTP-date saturates
		// to the minimum time.Duration, and subtracting from it would
		// overflow to a positive duration of ~292 years.
		if elapsed := time.Since(backoffStart); retryAfter > elapsed {
			if err = waitFor(ctx, retryAfter-elapsed); err != nil {
				// do not try again.
				cecontext.LoggerFrom(ctx).Debugw("retry-after wait interrupted, will not try again", zap.Error(err))
				return msg, NewRetriesResult(result, retry, start, results)
			}
		}

		retry++
		resetBody(req, body)
		results = append(results, result)
		if msg != nil {
			// avoid leak, forget message, ignore error
			_ = msg.Finish(nil)
		}
	}
}

const retryAfterHeader = "Retry-After"

// maxRetryAfterSeconds is the largest delay-seconds value that fits in a
// time.Duration. Larger values are clamped to it rather than overflowing.
const maxRetryAfterSeconds = uint64(math.MaxInt64 / int64(time.Second))

// retryAfterFrom returns how long the server asked us to wait before retrying,
// as advertised by the Retry-After header of the response carried by msg.
// It returns 0 when the response has no valid Retry-After header.
func retryAfterFrom(msg binding.Message, now time.Time) time.Duration {
	m, ok := msg.(*Message)
	if !ok {
		return 0
	}
	d, ok := parseRetryAfter(m.Header.Get(retryAfterHeader), now)
	if !ok {
		return 0
	}
	return d
}

// parseRetryAfter parses the value of a Retry-After header as defined by
// RFC 9110, section 10.2.3: either delay-seconds (a non-negative integer) or
// an HTTP-date. It returns the delay relative to now and whether the value was
// valid. A date that already passed yields a non-positive delay, saturating at
// the minimum time.Duration when the date is very old.
func parseRetryAfter(value string, now time.Time) (time.Duration, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, false
	}

	if isDigits(value) {
		secs, err := strconv.ParseUint(value, 10, 64)
		if err != nil {
			// Only a range error is possible, clamp instead of overflowing.
			secs = maxRetryAfterSeconds
		}
		if secs > maxRetryAfterSeconds {
			secs = maxRetryAfterSeconds
		}
		return time.Duration(secs) * time.Second, true
	}

	if date, err := http.ParseTime(value); err == nil {
		return date.Sub(now), true
	}

	return 0, false
}

func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// retryAfterLimit returns the longest Retry-After delay the protocol waits for
// with the given retry params: the limit set with WithMaxRetryAfter, or by
// default the longest backoff the params can produce. A longer delay is not
// honored. A negative limit disables the limit, in which case the result is
// the largest time.Duration.
func (p *Protocol) retryAfterLimit(params *cecontext.RetryParams) time.Duration {
	switch {
	case p.maxRetryAfter < 0:
		return time.Duration(math.MaxInt64)
	case p.maxRetryAfter > 0:
		return p.maxRetryAfter
	default:
		return maxBackoff(params)
	}
}

// maxBackoff returns the longest backoff params can produce over the tries it
// allows: the delay of the last try for the constant and linear strategies,
// and the largest delay of the last try for the exponential ones, whose
// jittered backoff is random up to that ceiling. Unlike RetryParams.BackoffFor,
// the result saturates at the largest time.Duration instead of overflowing.
func maxBackoff(params *cecontext.RetryParams) time.Duration {
	if params.Period <= 0 || params.MaxTries <= 0 {
		return 0
	}
	switch params.Strategy {
	case cecontext.BackoffStrategyLinear:
		return saturatingMul(params.Period, uint64(params.MaxTries))
	case cecontext.BackoffStrategyExponential, cecontext.BackoffStrategyExponentialWithJitter:
		if params.MaxTries >= 64 {
			return time.Duration(math.MaxInt64)
		}
		return saturatingMul(params.Period, uint64(1)<<uint(params.MaxTries))
	default:
		return params.Period
	}
}

// saturatingMul returns a*b for a positive a, saturating at the largest
// time.Duration instead of overflowing.
func saturatingMul(a time.Duration, b uint64) time.Duration {
	hi, lo := bits.Mul64(uint64(a), b)
	if hi != 0 || lo > math.MaxInt64 {
		return time.Duration(math.MaxInt64)
	}
	return time.Duration(lo)
}

// waitFor blocks for d, or until ctx is done, whichever happens first.
func waitFor(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// reset body to allow it to be read multiple times, e.g. when retrying http
// requests
func resetBody(req *http.Request, body []byte) {
	if req == nil || req.Body == nil {
		return
	}

	req.Body = io.NopCloser(bytes.NewReader(body))

	// do not modify existing GetBody function
	if req.GetBody == nil {
		req.GetBody = func() (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(body)), nil
		}
	}
}
