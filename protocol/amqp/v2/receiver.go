/*
 Copyright 2021 The CloudEvents Authors
 SPDX-License-Identifier: Apache-2.0
*/

package amqp

import (
	"context"
	"io"
	"sync"

	"github.com/Azure/go-amqp"

	"github.com/cloudevents/sdk-go/v2/binding"
	cecontext "github.com/cloudevents/sdk-go/v2/context"
	"github.com/cloudevents/sdk-go/v2/protocol"
)

// receiver wraps an amqp.Receiver as a binding.Receiver
type receiver struct {
	amqp    *amqp.Receiver
	logOnce sync.Once
}

func (r *receiver) Receive(ctx context.Context) (binding.Message, error) {
	m, err := r.amqp.Receive(ctx)
	if err != nil {
		// Apart from the context error, go-amqp returns an error only when the
		// link can no longer receive. It was closed, detached by the peer, or
		// its session or connection ended. Later calls fail too, so report the
		// end of the stream instead of letting the caller retry.
		// A dead link never comes back, so the cause is logged once.
		if ctx.Err() == nil {
			r.logOnce.Do(func() {
				cecontext.LoggerFrom(ctx).Warn("AMQP receiver stopped: ", err)
			})
		}
		return nil, io.EOF
	}

	return NewMessage(m, r.amqp), nil
}

// NewReceiver create a new Receiver which wraps an amqp.Receiver in a binding.Receiver
func NewReceiver(amqp *amqp.Receiver) protocol.Receiver {
	return &receiver{amqp: amqp}
}
