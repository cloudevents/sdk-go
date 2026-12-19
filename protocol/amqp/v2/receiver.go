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
	stopped  context.Context    // done once the link has stopped
	markStop context.CancelFunc // ends stopped
	stopErr  error              // why the link stopped, nil after Protocol.Close
}

func (r *receiver) Receive(ctx context.Context) (binding.Message, error) {
	if r.stopped.Err() != nil {
		return nil, io.EOF
	}
	// Stop waiting once the receiver stops, even if the link stays open, for
	// example when Protocol.Close gets no answer to its detach.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(r.stopped, cancel)()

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
	case <-r.stopped.Done():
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
		r.markStop()
	})
}

// NewReceiver create a new Receiver which wraps an amqp.Receiver in a binding.Receiver
func NewReceiver(amqp *amqp.Receiver) protocol.Receiver {
	r := &receiver{amqp: amqp}
	r.stopped, r.markStop = context.WithCancel(context.Background())
	return r
}

var _ protocol.Opener = (*receiver)(nil)
