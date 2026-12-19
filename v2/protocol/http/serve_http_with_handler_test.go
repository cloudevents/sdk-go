/*
 Copyright 2026 The CloudEvents Authors
 SPDX-License-Identifier: Apache-2.0
*/

package http

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/cloudevents/sdk-go/v2/binding"
	"github.com/cloudevents/sdk-go/v2/protocol"
)

// ceRequest builds a minimal valid binary-mode CloudEvent POST request.
func ceRequest(t *testing.T, url string) *http.Request {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader([]byte("x")))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Ce-Specversion", "1.0")
	req.Header.Set("Ce-Id", "id")
	req.Header.Set("Ce-Source", "example/uri")
	req.Header.Set("Ce-Type", "example.type")
	req.Header.Set("Content-Type", "application/octet-stream")
	return req
}

func serveWith(p *Protocol, handle func(context.Context, binding.Message, protocol.ResponseFn) error) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		p.ServeHTTPWithHandler(rw, req, handle)
	}))
}

// requireStatusWithoutHang serves one request through handle and requires the
// want status within 5s. On a hang it fails without closing the server:
// httptest.Server.Close waits for the stuck handler, so the test would block
// until the binary times out instead of reporting the cause.
func requireStatusWithoutHang(t *testing.T, handle func(context.Context, binding.Message, protocol.ResponseFn) error, want int) {
	t.Helper()
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	srv := serveWith(p, handle)
	req := ceRequest(t, srv.URL)

	done := make(chan int, 1)
	go func() {
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			done <- -1
			return
		}
		_ = resp.Body.Close()
		done <- resp.StatusCode
	}()

	select {
	case status := <-done:
		srv.Close()
		if status != want {
			t.Fatalf("want %d, got %d", want, status)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("request hung: ServeHTTPWithHandler blocked after handle returned without responding")
	}
}

// A handler that reports an error without ever invoking the response callback
// must not wedge the request goroutine on wg.Wait; the error becomes a 500.
func TestServeHTTPWithHandler_ErrorWithoutRespondCompletes(t *testing.T) {
	requireStatusWithoutHang(t, func(ctx context.Context, m binding.Message, respFn protocol.ResponseFn) error {
		_ = m.Finish(nil)
		return errors.New("boom") // never invokes respFn
	}, http.StatusInternalServerError)
}

// A handler that responds and then also returns an error must yield exactly one
// response (no panic from a double wg.Done / double write).
func TestServeHTTPWithHandler_RespondThenErrorSingleResponse(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	srv := serveWith(p, func(ctx context.Context, m binding.Message, respFn protocol.ResponseFn) error {
		_ = m.Finish(nil)
		_ = respFn(ctx, nil, nil) // 200
		return errors.New("late error")
	})
	defer srv.Close()

	resp, err := http.DefaultClient.Do(ceRequest(t, srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}
}

// A handler that returns nil without ever invoking the response callback must
// not wedge the request goroutine on wg.Wait; the request completes with a 200.
func TestServeHTTPWithHandler_NilWithoutRespondCompletes(t *testing.T) {
	requireStatusWithoutHang(t, func(ctx context.Context, m binding.Message, respFn protocol.ResponseFn) error {
		_ = m.Finish(nil)
		return nil // never invokes respFn
	}, http.StatusOK)
}
