/*
 Copyright 2021 The CloudEvents Authors
 SPDX-License-Identifier: Apache-2.0
*/

package amqp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"sync/atomic"

	"github.com/Azure/go-amqp"

	"github.com/cloudevents/sdk-go/v2/binding"
	"github.com/cloudevents/sdk-go/v2/protocol"
)

// receiver wraps an amqp.Receiver as a binding.Receiver
type receiver struct {
	amqp *amqp.Receiver

	closing  atomic.Bool // set by Protocol.Close
	stopOnce sync.Once
	stopped  chan struct{} // closed once the link has stopped
	stopErr  error         // why the link stopped, nil after Protocol.Close
}

func (r *receiver) Receive(ctx context.Context) (binding.Message, error) {
	m, err := r.amqp.Receive(ctx)
	if err != nil {
		// Apart from the context error, go-amqp returns an error only when the
		// link can no longer receive. It was closed, detached by the peer, or
		// its session or connection ended. Later calls fail too, so report the
		// end of the stream instead of letting the caller retry.
		// OpenInbound returns the cause.
		if ctx.Err() == nil {
			r.stop(err)
		}
		return nil, io.EOF
	}

	return NewMessage(m, r.amqp), nil
}

// OpenInbound blocks until ctx is done or the link stops. It returns why the
// link stopped unless ctx is done or the link was closed by Protocol.Close.
func (r *receiver) OpenInbound(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return nil
	case <-r.stopped:
		if ctx.Err() != nil {
			// Both were ready. A canceled context is a normal shutdown.
			return nil
		}
		return r.stopErr
	}
}

func (r *receiver) stop(err error) {
	r.stopOnce.Do(func() {
		if !r.closing.Load() {
			if errors.Is(err, io.EOF) {
				// The connection dropped without an AMQP close. Callers must
				// not mistake it for the normal end of the stream.
				err = io.ErrUnexpectedEOF
			}
			r.stopErr = fmt.Errorf("amqp receiver link stopped: %w", err)
		}
		close(r.stopped)
	})
}

// NewReceiver create a new Receiver which wraps an amqp.Receiver in a binding.Receiver
func NewReceiver(amqp *amqp.Receiver) protocol.Receiver {
	return &receiver{amqp: amqp, stopped: make(chan struct{})}
}

var _ protocol.Opener = (*receiver)(nil)
