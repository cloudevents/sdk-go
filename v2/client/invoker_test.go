/*
 Copyright 2026 The CloudEvents Authors
 SPDX-License-Identifier: Apache-2.0
*/

package client

import (
	"context"
	"errors"
	"testing"

	"github.com/cloudevents/sdk-go/v2/binding"
	"github.com/cloudevents/sdk-go/v2/event"
	"github.com/cloudevents/sdk-go/v2/protocol"
	cehttp "github.com/cloudevents/sdk-go/v2/protocol/http"
)

// finishMessage wraps an EventMessage and records the error passed to Finish.
type finishMessage struct {
	*binding.EventMessage
	finishErr error
	finishIn  error
}

func (m *finishMessage) Finish(err error) error {
	m.finishIn = err
	return m.finishErr
}

func (m *finishMessage) GetWrappedMessage() binding.Message {
	return m.EventMessage
}

func TestReceiveInvokerReturnsHandlerError(t *testing.T) {
	handlerErr := errors.New("handler failed")
	finishErr := errors.New("finish failed")

	testCases := map[string]struct {
		handlerResult error
		finishErr     error
		want          error
	}{
		"handler error, finish nil": {
			handlerResult: handlerErr,
			want:          handlerErr,
		},
		"handler nil, finish error": {
			finishErr: finishErr,
			want:      finishErr,
		},
		"handler error, finish error": {
			handlerResult: handlerErr,
			finishErr:     finishErr,
			want:          handlerErr,
		},
		"handler nil, finish nil": {},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			invoker, err := newReceiveInvoker(func(event.Event) protocol.Result {
				return tc.handlerResult
			}, noopObservabilityService{}, nil, nil, false)
			if err != nil {
				t.Fatal(err)
			}

			e := event.New()
			e.SetID("1")
			e.SetSource("example/uri")
			e.SetType("example.type")
			m := &finishMessage{EventMessage: (*binding.EventMessage)(&e), finishErr: tc.finishErr}

			got := invoker.Invoke(context.Background(), m, noRespFn)
			if !errors.Is(got, tc.want) || (tc.want == nil && got != nil) {
				t.Errorf("Invoke() returned %v, want %v", got, tc.want)
			}
			if !errors.Is(m.finishIn, tc.handlerResult) || (tc.handlerResult == nil && m.finishIn != nil) {
				t.Errorf("Finish() called with %v, want %v", m.finishIn, tc.handlerResult)
			}
		})
	}
}

func TestReceiveInvokerDropsResponseWithoutContext(t *testing.T) {
	for name, defaulters := range map[string][]EventDefaulter{
		"no defaulters":   nil,
		"with defaulters": {DefaultIDToUUIDIfNotSet, DefaultTimeToNowIfNotSet},
	} {
		for resultName, result := range map[string]protocol.Result{
			"ACK":      protocol.ResultACK,
			"HTTP 202": cehttp.NewResult(202, "ok"),
			"HTTP 404": cehttp.NewResult(404, "not found"),
		} {
			t.Run(name+"/"+resultName, func(t *testing.T) {
				testReceiveInvokerDropsResponseWithoutContext(t, defaulters, result)
			})
		}
	}
}

func testReceiveInvokerDropsResponseWithoutContext(t *testing.T, defaulters []EventDefaulter, cbResult protocol.Result) {
	invoker, err := newReceiveInvoker(func(event.Event) (*event.Event, protocol.Result) {
		r := event.New("2.0")
		r.SetID("1")
		r.SetType("t")
		r.SetSource("s")
		return &r, cbResult
	}, noopObservabilityService{}, nil, defaulters, false)
	if err != nil {
		t.Fatal(err)
	}

	e := event.New()
	e.SetID("1")
	e.SetSource("example/uri")
	e.SetType("example.type")
	m := (*binding.EventMessage)(&e)

	respFnCalled := false
	var gotResp binding.Message
	var gotResult protocol.Result
	respFn := func(_ context.Context, resp binding.Message, res protocol.Result, _ ...binding.Transformer) error {
		respFnCalled = true
		gotResp = resp
		gotResult = res
		return nil
	}

	if err := invoker.Invoke(context.Background(), m, respFn); err != nil {
		t.Errorf("Invoke() returned %v, want nil", err)
	}
	if !respFnCalled {
		t.Fatal("respFn was not called")
	}
	if gotResp != nil {
		t.Errorf("respFn got response %v, want nil", gotResp)
	}
	if protocol.IsACK(gotResult) {
		t.Errorf("respFn got result %v, want an error", gotResult)
	}
	var httpResult *cehttp.Result
	if errors.As(gotResult, &httpResult) {
		t.Errorf("respFn got HTTP result %v, want a plain error", gotResult)
	}
}
