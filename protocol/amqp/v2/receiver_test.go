/*
 Copyright 2026 The CloudEvents Authors
 SPDX-License-Identifier: Apache-2.0
*/

package amqp

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Azure/go-amqp"
	"github.com/stretchr/testify/require"

	"github.com/cloudevents/sdk-go/v2/client"
	"github.com/cloudevents/sdk-go/v2/event"
)

func TestReceiveReturnsEOFWhenLinkStops(t *testing.T) {
	forced := amqpError("amqp:internal-error", "Connection forced")
	tests := map[string]struct {
		stop    func(*testing.T, *Protocol, *amqp.Client, *fakeBroker)
		wantErr bool
	}{
		"protocol closed": {
			stop: func(t *testing.T, p *Protocol, _ *amqp.Client, _ *fakeBroker) {
				require.NoError(t, p.Close(context.Background()))
			},
		},
		"client closed": {
			stop: func(t *testing.T, _ *Protocol, c *amqp.Client, _ *fakeBroker) {
				require.NoError(t, c.Close())
			},
			wantErr: true,
		},
		"broker detaches the link": {
			stop: func(_ *testing.T, _ *Protocol, _ *amqp.Client, b *fakeBroker) {
				// handle, closed, error
				b.send(performDetach, amqpUint(0), amqpTrue, forced)
			},
			wantErr: true,
		},
		"broker ends the session": {
			stop: func(_ *testing.T, _ *Protocol, _ *amqp.Client, b *fakeBroker) {
				b.send(performEnd, forced)
			},
			wantErr: true,
		},
		"broker closes the connection": {
			stop: func(_ *testing.T, _ *Protocol, _ *amqp.Client, b *fakeBroker) {
				b.send(performClose, forced)
			},
			wantErr: true,
		},
		"broker closes the connection without an error": {
			stop: func(_ *testing.T, _ *Protocol, _ *amqp.Client, b *fakeBroker) {
				b.send(performClose)
			},
			wantErr: true,
		},
		"connection dropped": {
			stop: func(t *testing.T, _ *Protocol, _ *amqp.Client, b *fakeBroker) {
				require.NoError(t, b.conn.CloseWrite())
			},
			wantErr: true,
		},
		"connection reset": {
			stop: func(t *testing.T, _ *Protocol, _ *amqp.Client, b *fakeBroker) {
				require.NoError(t, b.conn.SetLinger(0))
				require.NoError(t, b.conn.Close())
			},
			wantErr: true,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			p, c, b := newTestProtocol(t)
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()

			tc.stop(t, p, c, b)
			for i := 0; i < 2; i++ {
				_, err := p.Receive(ctx)
				require.Equal(t, io.EOF, err)
			}
			require.NoError(t, ctx.Err(), "Receive returned only after the deadline")

			if tc.wantErr {
				err := p.OpenInbound(ctx)
				require.Error(t, err)
				require.False(t, errors.Is(err, io.EOF), "a failure must not look like the end of the stream")
			} else {
				require.NoError(t, p.OpenInbound(ctx))
			}
		})
	}
}

func TestStartReceiverReturnsWhenLinkStops(t *testing.T) {
	tests := map[string]struct {
		receiverOnly bool
		stop         func(*testing.T, *Protocol, *fakeBroker, context.CancelFunc)
		wantErr      string
	}{
		"context canceled": {
			stop: func(_ *testing.T, _ *Protocol, _ *fakeBroker, cancel context.CancelFunc) {
				cancel()
			},
		},
		"protocol closed": {
			stop: func(t *testing.T, p *Protocol, _ *fakeBroker, _ context.CancelFunc) {
				require.NoError(t, p.Close(context.Background()))
			},
		},
		"protocol closed without an answer to the detach": {
			stop: func(_ *testing.T, p *Protocol, b *fakeBroker, _ context.CancelFunc) {
				b.ignoreDetach.Store(true)
				// Close blocks until the test closes the connection.
				go func() { _ = p.Close(context.Background()) }()
			},
		},
		"broker closes the connection": {
			stop: func(_ *testing.T, _ *Protocol, b *fakeBroker, _ context.CancelFunc) {
				b.send(performClose, amqpError("amqp:internal-error", "Connection forced: shutdown"))
			},
			wantErr: "Connection forced: shutdown",
		},
		"broker closes the connection without an error": {
			stop: func(_ *testing.T, _ *Protocol, b *fakeBroker, _ context.CancelFunc) {
				b.send(performClose)
			},
			wantErr: "amqp: connection closed",
		},
		"broker closes the connection of a receiver used alone": {
			receiverOnly: true,
			stop: func(_ *testing.T, _ *Protocol, b *fakeBroker, _ context.CancelFunc) {
				b.send(performClose, amqpError("amqp:internal-error", "Connection forced: shutdown"))
			},
			wantErr: "Connection forced: shutdown",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			p, _, b := newTestProtocol(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var proto interface{} = p
			if tc.receiverOnly {
				proto = p.Receiver
			}
			c, err := client.New(proto, client.WithPollGoroutines(1))
			require.NoError(t, err)
			done := make(chan error, 1)
			go func() { done <- c.StartReceiver(ctx, func(event.Event) {}) }()

			tc.stop(t, p, b, cancel)
			select {
			case err := <-done:
				if tc.wantErr == "" {
					require.NoError(t, err)
				} else {
					require.ErrorContains(t, err, tc.wantErr)
				}
			case <-time.After(5 * time.Second):
				cancel()
				<-done
				t.Fatal("StartReceiver kept running after the link stopped")
			}
		})
	}
}

func TestOpenInboundReturnsAfterClose(t *testing.T) {
	for _, owned := range []bool{false, true} {
		t.Run(map[bool]string{false: "client passed in", true: "client owned by the protocol"}[owned], func(t *testing.T) {
			p, _, _ := newTestProtocol(t)
			p.ownedClient = owned
			done := make(chan error, 1)
			go func() { done <- p.OpenInbound(context.Background()) }()

			require.NoError(t, p.Close(context.Background()))
			select {
			case err := <-done:
				require.NoError(t, err)
			case <-time.After(2 * time.Second):
				t.Fatal("OpenInbound kept waiting after Close")
			}
		})
	}
}

func TestOpenInboundReturnsNilOnceCanceled(t *testing.T) {
	r := NewReceiver(nil).(*receiver)
	r.stop(errors.New("link detached"))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	// Both cases of the select are ready. Repeat so a random pick would show.
	for i := 0; i < 100; i++ {
		require.NoError(t, r.OpenInbound(ctx))
	}
}

func TestCloseDetachesReceiverWhenSenderCloseFails(t *testing.T) {
	c, s, b := newTestSession(t)
	p, err := NewProtocolFromClient(c, s, "test",
		WithSenderLinkOption(amqp.LinkName("out")), WithReceiverLinkOption(amqp.LinkName("in")))
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	// The sender's Close returns ctx.Err() before the broker answers.
	require.ErrorIs(t, p.Close(ctx), context.Canceled)
	require.Eventually(t, func() bool { return b.wasDetached("in") }, 2*time.Second, 10*time.Millisecond,
		"the receiver link was not detached")
}

// newTestProtocol connects a receiver Protocol to a fakeBroker.
func newTestProtocol(t *testing.T) (*Protocol, *amqp.Client, *fakeBroker) {
	c, s, b := newTestSession(t)
	p, err := NewReceiverProtocolFromClient(c, s, "test", WithReceiverLinkOption(amqp.LinkName("test")))
	require.NoError(t, err)
	return p, c, b
}

// newTestSession opens a session on a connection to a fakeBroker.
func newTestSession(t *testing.T) (*amqp.Client, *amqp.Session, *fakeBroker) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })
	accepted := make(chan *fakeBroker, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			close(accepted)
			return
		}
		b := &fakeBroker{conn: conn.(*net.TCPConn), links: map[string]string{}}
		accepted <- b
		b.serve()
	}()

	conn, err := net.Dial("tcp", ln.Addr().String())
	require.NoError(t, err)
	c, err := amqp.New(conn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Close() })
	b := <-accepted
	require.NotNil(t, b)
	t.Cleanup(func() { _ = b.conn.Close() })
	s, err := c.NewSession()
	require.NoError(t, err)
	return c, s, b
}

// AMQP 1.0 descriptor codes used by fakeBroker.
const (
	performOpen   = 0x10
	performBegin  = 0x11
	performAttach = 0x12
	performDetach = 0x16
	performEnd    = 0x17
	performClose  = 0x18
	errorCode     = 0x1d
	sourceCode    = 0x28
	targetCode    = 0x29
)

var (
	amqpNull  = []byte{0x40}
	amqpTrue  = []byte{0x41}
	amqpFalse = []byte{0x42}
)

// fakeBroker is the broker side of an AMQP 1.0 connection. It answers just
// enough of the protocol for go-amqp to attach and detach links.
type fakeBroker struct {
	conn         *net.TCPConn
	mu           sync.Mutex
	ignoreDetach atomic.Bool

	linksMu  sync.Mutex
	links    map[string]string // link name by encoded handle
	detached []string          // names of the links the client detached
}

func (b *fakeBroker) wasDetached(name string) bool {
	b.linksMu.Lock()
	defer b.linksMu.Unlock()
	for _, n := range b.detached {
		if n == name {
			return true
		}
	}
	return false
}

func (b *fakeBroker) serve() {
	header := make([]byte, 8)
	if _, err := io.ReadFull(b.conn, header); err != nil {
		return
	}
	b.write(header)
	for {
		head := make([]byte, 8)
		if _, err := io.ReadFull(b.conn, head); err != nil {
			return
		}
		frame := make([]byte, binary.BigEndian.Uint32(head)-8)
		if _, err := io.ReadFull(b.conn, frame); err != nil {
			return
		}
		// The data offset counts 4-byte words from the start of the frame.
		body := frame[int(head[4])*4-8:]
		if len(body) < 3 {
			continue // keepalive
		}
		switch body[2] {
		case performOpen:
			// container-id
			b.send(performOpen, amqpString("broker"))
		case performBegin:
			// remote-channel, next-outgoing-id, incoming-window, outgoing-window
			b.send(performBegin, []byte{0x60, 0, 0}, amqpUint(0), amqpUint(100), amqpUint(100))
		case performAttach:
			f := fields(body, 3) // name, handle, role
			b.linksMu.Lock()
			b.links[string(f[1])] = string(f[0][2:])
			b.linksMu.Unlock()
			if f[2][0] == amqpTrue[0] {
				// The client receives. Answer with
				// name, handle, role sender, snd-settle-mode, rcv-settle-mode, source
				b.send(performAttach, f[0], f[1], amqpFalse, amqpNull, amqpNull, described(sourceCode, amqpString("test")))
			} else {
				// The client sends. Answer with
				// name, handle, role receiver, snd-settle-mode, rcv-settle-mode, source, target
				b.send(performAttach, f[0], f[1], amqpTrue, amqpNull, amqpNull, amqpNull, described(targetCode, amqpString("test")))
			}
		case performDetach:
			handle := fields(body, 1)[0]
			b.linksMu.Lock()
			b.detached = append(b.detached, b.links[string(handle)])
			b.linksMu.Unlock()
			if !b.ignoreDetach.Load() {
				// handle, closed
				b.send(performDetach, handle, amqpTrue)
			}
		}
	}
}

// send writes one AMQP frame on channel 0.
func (b *fakeBroker) send(code byte, fields ...[]byte) {
	body := described(code, fields...)
	frame := binary.BigEndian.AppendUint32(nil, uint32(8+len(body)))
	frame = append(frame, 2, 0, 0, 0) // data offset, AMQP frame type, channel
	b.write(append(frame, body...))
}

func (b *fakeBroker) write(p []byte) {
	b.mu.Lock()
	defer b.mu.Unlock()
	_, _ = b.conn.Write(p)
}

// fields returns the first n encoded fields of a performative. It reads only
// the types go-amqp uses for the name, handle and role.
func fields(body []byte, n int) [][]byte {
	rest := body[3:] // descriptor
	switch rest[0] {
	case 0xc0: // list8: size, count
		rest = rest[3:]
	case 0xd0: // list32: size, count
		rest = rest[9:]
	}
	var out [][]byte
	for len(out) < n {
		size := 1 // null, true, false, uint0
		switch rest[0] {
		case 0x52: // smalluint
			size = 2
		case 0x70: // uint
			size = 5
		case 0xa1: // str8
			size = 2 + int(rest[1])
		case 0xb1: // str32
			size = 5 + int(binary.BigEndian.Uint32(rest[1:5]))
		}
		out = append(out, rest[:size])
		rest = rest[size:]
	}
	return out
}

// described encodes an AMQP described list.
func described(code byte, fields ...[]byte) []byte {
	var list []byte
	for _, f := range fields {
		list = append(list, f...)
	}
	return append([]byte{0x00, 0x53, code, 0xc0, byte(len(list) + 1), byte(len(fields))}, list...)
}

func amqpString(s string) []byte { return append([]byte{0xa1, byte(len(s))}, s...) }

func amqpSymbol(s string) []byte { return append([]byte{0xa3, byte(len(s))}, s...) }

func amqpUint(v uint32) []byte { return binary.BigEndian.AppendUint32([]byte{0x70}, v) }

func amqpError(condition, description string) []byte {
	return described(errorCode, amqpSymbol(condition), amqpString(description))
}
