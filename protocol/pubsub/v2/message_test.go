/*
 Copyright 2021 The CloudEvents Authors
 SPDX-License-Identifier: Apache-2.0
*/

package pubsub

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"cloud.google.com/go/pubsub/v2"
	"github.com/cloudevents/sdk-go/v2/binding"
	"github.com/cloudevents/sdk-go/v2/binding/spec"
	"github.com/cloudevents/sdk-go/v2/event"
	"github.com/cloudevents/sdk-go/v2/protocol"
	"github.com/cloudevents/sdk-go/v2/test"
	"github.com/stretchr/testify/require"
)

func TestReadBinaryDataContentType(t *testing.T) {
	tests := []struct {
		name       string
		attributes map[string]string
		want       string
	}{
		{
			name:       "prefixed attribute",
			attributes: map[string]string{"ce-datacontenttype": "application/json; charset=utf-8"},
			want:       "application/json; charset=utf-8",
		},
		{
			name: "legacy attribute takes precedence over mixed-case fallback",
			attributes: map[string]string{
				"ce-DataContentType": "text/plain",
				"Content-Type":       "application/json",
			},
			want: "application/json",
		},
		{
			name:       "uppercase prefix is ignored",
			attributes: map[string]string{"CE-datacontenttype": "text/plain"},
		},
		{
			name:       "legacy attribute",
			attributes: map[string]string{"Content-Type": "application/json; charset=utf-8"},
			want:       "application/json; charset=utf-8",
		},
		{
			name:       "lowercase content type",
			attributes: map[string]string{"content-type": "application/json; charset=utf-8"},
			want:       "application/json; charset=utf-8",
		},
		{
			name: "lowercase content type takes precedence over legacy attribute",
			attributes: map[string]string{
				"content-type": "application/json; charset=utf-8",
				"Content-Type": "text/plain",
			},
			want: "application/json; charset=utf-8",
		},
		{
			name: "lowercase content type takes precedence over prefixed value with charset",
			attributes: map[string]string{
				"content-type":       "application/json",
				"ce-datacontenttype": "application/json; charset=utf-8",
			},
			want: "application/json",
		},
		{
			name: "lowercase content type takes precedence over prefixed and legacy attributes",
			attributes: map[string]string{
				"content-type":       "application/json",
				"ce-datacontenttype": "text/plain",
				"Content-Type":       "application/xml",
			},
			want: "application/json",
		},
		{
			name: "empty lowercase content type falls back to prefixed attribute",
			attributes: map[string]string{
				"content-type":       "",
				"ce-datacontenttype": "text/plain",
				"Content-Type":       "application/xml",
			},
			want: "text/plain",
		},
		{
			name: "lowercase content type takes precedence over empty prefixed attribute",
			attributes: map[string]string{
				"content-type":       "application/json",
				"ce-datacontenttype": "",
			},
			want: "application/json",
		},
		{
			name: "matching lowercase and prefixed attributes",
			attributes: map[string]string{
				"ce-datacontenttype": "application/json; charset=utf-8",
				"content-type":       "application/json; charset=utf-8",
			},
			want: "application/json; charset=utf-8",
		},
		{
			name: "matching lowercase and prefixed attributes override legacy attribute",
			attributes: map[string]string{
				"ce-datacontenttype": "application/json; charset=utf-8",
				"content-type":       "application/json; charset=utf-8",
				"Content-Type":       "text/plain",
			},
			want: "application/json; charset=utf-8",
		},
		{
			name: "all content type attributes match",
			attributes: map[string]string{
				"ce-datacontenttype": "application/json; charset=utf-8",
				"content-type":       "application/json; charset=utf-8",
				"Content-Type":       "application/json; charset=utf-8",
			},
			want: "application/json; charset=utf-8",
		},
		{
			name: "matching empty lowercase and prefixed attributes",
			attributes: map[string]string{
				"ce-datacontenttype": "",
				"content-type":       "",
			},
		},
		{
			name: "empty lowercase content type falls back to legacy attribute",
			attributes: map[string]string{
				"content-type": "",
				"Content-Type": "text/plain",
			},
			want: "text/plain",
		},
		{
			name: "matching prefixed and legacy attributes",
			attributes: map[string]string{
				"ce-datacontenttype": "application/json; charset=utf-8",
				"Content-Type":       "application/json; charset=utf-8",
			},
			want: "application/json; charset=utf-8",
		},
		{
			name: "prefixed attribute takes precedence over legacy attribute",
			attributes: map[string]string{
				"ce-datacontenttype": "application/json; charset=utf-8",
				"Content-Type":       "text/plain",
			},
			want: "application/json; charset=utf-8",
		},
		{
			name: "empty prefixed attribute falls back to legacy attribute",
			attributes: map[string]string{
				"ce-datacontenttype": "",
				"Content-Type":       "text/plain",
			},
			want: "text/plain",
		},
		{
			name: "empty lowercase and prefixed attributes fall back to legacy attribute",
			attributes: map[string]string{
				"content-type":       "",
				"ce-datacontenttype": "",
				"Content-Type":       "text/plain",
			},
			want: "text/plain",
		},
		{
			name: "all content type attributes empty",
			attributes: map[string]string{
				"content-type":       "",
				"ce-datacontenttype": "",
				"Content-Type":       "",
			},
		},
		{
			name:       "empty legacy attribute",
			attributes: map[string]string{"Content-Type": ""},
		},
		{name: "no content type"},
	}
	for _, version := range []string{event.CloudEventsVersionV03, event.CloudEventsVersionV1} {
		t.Run(version, func(t *testing.T) {
			for _, tt := range tests {
				t.Run(tt.name, func(t *testing.T) {
					attributes := map[string]string{
						"ce-specversion": version,
						"ce-id":          "testid",
						"ce-source":      "/test",
						"ce-type":        "test.type",
					}
					for name, value := range tt.attributes {
						attributes[name] = value
					}
					data := []byte(`{"hello":"world"}`)
					msg := NewMessage(&pubsub.Message{
						Attributes: attributes,
						Data:       data,
					})

					require.Equal(t, binding.EncodingBinary, msg.ReadEncoding())
					attr, value := msg.GetAttribute(spec.DataContentType)
					require.Equal(t, spec.DataContentType, attr.Kind())
					require.Equal(t, tt.want, value)
					forwarded := &pubsub.Message{}
					require.NoError(t, WritePubSubMessage(binding.WithForceBinary(context.Background()), msg, forwarded))
					if tt.want == "" {
						require.NotContains(t, forwarded.Attributes, "ce-datacontenttype")
						require.NotContains(t, forwarded.Attributes, "Content-Type")
					} else {
						require.Equal(t, tt.want, forwarded.Attributes["ce-datacontenttype"])
						require.Equal(t, tt.want, forwarded.Attributes["Content-Type"])
					}
					got, err := binding.ToEvent(context.Background(), msg)
					require.NoError(t, msg.Finish(err))
					require.NoError(t, err)
					require.Equal(t, tt.want, got.DataContentType())
					require.Equal(t, data, got.Data())
				})
			}
		})
	}
}

func TestReadBinaryMixedCaseDataContentType(t *testing.T) {
	for _, version := range []string{event.CloudEventsVersionV03, event.CloudEventsVersionV1} {
		t.Run(version, func(t *testing.T) {
			msg := NewMessage(&pubsub.Message{Attributes: map[string]string{
				"ce-specversion":     version,
				"ce-id":              "testid",
				"ce-source":          "/test",
				"ce-type":            "test.type",
				"ce-DataContentType": "text/plain",
			}})

			// GetAttribute uses exact keys, while ReadBinary uses the spec's attribute lookup.
			_, value := msg.GetAttribute(spec.DataContentType)
			require.Equal(t, "", value)
			got, err := binding.ToEvent(context.Background(), msg)
			require.NoError(t, msg.Finish(err))
			require.NoError(t, err)
			require.Equal(t, "text/plain", got.DataContentType())
		})
	}
}

func TestForwardBinaryMessageWithConflictingContentTypes(t *testing.T) {
	for _, encoding := range []binding.Encoding{binding.EncodingBinary, binding.EncodingStructured} {
		t.Run(encoding.String(), func(t *testing.T) {
			msg := NewMessage(&pubsub.Message{
				Attributes: map[string]string{
					"ce-specversion":     "1.0",
					"ce-id":              "testid",
					"ce-source":          "/test",
					"ce-type":            "test.type",
					"content-type":       "application/json",
					"ce-datacontenttype": "text/plain",
				},
				Data: []byte(`{"hello":"world"}`),
			})
			ctx := binding.WithForceBinary(context.Background())
			if encoding == binding.EncodingStructured {
				ctx = binding.WithForceStructured(context.Background())
			}
			pm := &pubsub.Message{}
			err := WritePubSubMessage(ctx, msg, pm)
			require.NoError(t, msg.Finish(err))
			require.NoError(t, err)
			if encoding == binding.EncodingBinary {
				require.Equal(t, "application/json", pm.Attributes["ce-datacontenttype"])
				require.Equal(t, "application/json", pm.Attributes["Content-Type"])
			} else {
				require.Equal(t, event.ApplicationCloudEventsJSON, pm.Attributes["content-type"])
				var forwarded event.Event
				require.NoError(t, json.Unmarshal(pm.Data, &forwarded))
				require.Equal(t, "application/json", forwarded.DataContentType())
				require.JSONEq(t, `{"hello":"world"}`, string(forwarded.Data()))
			}
		})
	}
}

func TestNewMessageContentType(t *testing.T) {
	tests := []struct {
		name       string
		attributes map[string]string
		encoding   binding.Encoding
	}{
		{
			name:       "lowercase structured content type",
			attributes: map[string]string{"content-type": "application/cloudevents+json; charset=utf-8"},
			encoding:   binding.EncodingStructured,
		},
		{
			name:       "legacy structured content type",
			attributes: map[string]string{"Content-Type": "application/cloudevents+json"},
			encoding:   binding.EncodingStructured,
		},
		{
			name: "matching structured content types",
			attributes: map[string]string{
				"content-type": "application/cloudevents+json",
				"Content-Type": "application/cloudevents+json",
			},
			encoding: binding.EncodingStructured,
		},
		{
			name: "lowercase structured content type takes precedence over legacy content type",
			attributes: map[string]string{
				"content-type": "application/cloudevents+json",
				"Content-Type": "application/json",
			},
			encoding: binding.EncodingStructured,
		},
		{
			name: "lowercase structured content type with ce-specversion",
			attributes: map[string]string{
				"content-type":   "application/cloudevents+json",
				"ce-specversion": "1.0",
			},
			encoding: binding.EncodingStructured,
		},
		{
			name: "lowercase binary content type takes precedence over legacy content type",
			attributes: map[string]string{
				"content-type":   "application/json",
				"Content-Type":   "application/cloudevents+json",
				"ce-specversion": "1.0",
			},
			encoding: binding.EncodingBinary,
		},
		{
			name: "empty lowercase content type takes precedence over legacy content type",
			attributes: map[string]string{
				"content-type":   "",
				"Content-Type":   "application/cloudevents+json",
				"ce-specversion": "1.0",
			},
			encoding: binding.EncodingBinary,
		},
		{
			name: "legacy structured content type with ce-specversion",
			attributes: map[string]string{
				"Content-Type":   "application/cloudevents+json",
				"ce-specversion": "1.0",
			},
			encoding: binding.EncodingStructured,
		},
		{
			name: "unsupported lowercase format does not fall back to legacy format",
			attributes: map[string]string{
				"content-type":   "application/cloudevents+unknown",
				"Content-Type":   "application/cloudevents+json",
				"ce-specversion": "1.0",
			},
			encoding: binding.EncodingBinary,
		},
		{
			name: "lowercase content type without binary metadata",
			attributes: map[string]string{
				"content-type": "application/json",
				"Content-Type": "application/cloudevents+json",
			},
			encoding: binding.EncodingUnknown,
		},
		{name: "no attributes", encoding: binding.EncodingUnknown},
		{
			name:       "unsupported spec version",
			attributes: map[string]string{"ce-specversion": "unknown"},
			encoding:   binding.EncodingUnknown,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg := NewMessage(&pubsub.Message{Attributes: tt.attributes})
			require.Equal(t, tt.encoding, msg.ReadEncoding())
			writer := &pubsubMessagePublisher{Attributes: make(map[string]string)}
			err := msg.ReadStructured(context.Background(), writer)
			if tt.encoding == binding.EncodingStructured {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, binding.ErrNotStructured)
			}
			err = msg.ReadBinary(context.Background(), writer)
			if tt.encoding == binding.EncodingBinary {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, binding.ErrNotBinary)
			}
		})
	}
}

func TestReadStructuredWithCloudEventAttributes(t *testing.T) {
	tests := []struct {
		name         string
		contentTypes map[string]string
	}{
		{
			name: "lowercase content type only",
			contentTypes: map[string]string{
				"content-type": "application/cloudevents+json; charset=utf-8",
			},
		},
		{
			name: "legacy content type only",
			contentTypes: map[string]string{
				"Content-Type": "application/cloudevents+json; charset=utf-8",
			},
		},
		{
			name: "matching lowercase and legacy content types",
			contentTypes: map[string]string{
				"content-type": "application/cloudevents+json; charset=utf-8",
				"Content-Type": "application/cloudevents+json; charset=utf-8",
			},
		},
		{
			name: "lowercase content type overrides legacy content type",
			contentTypes: map[string]string{
				"content-type": "application/cloudevents+json; charset=utf-8",
				"Content-Type": "application/protobuf",
			},
		},
	}
	test.EachEvent(t, test.Events(), func(t *testing.T, eventIn event.Event) {
		eventIn = test.ConvertEventExtensionsToString(t, eventIn)
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				attributes := map[string]string{
					"ce-specversion":     eventIn.SpecVersion(),
					"ce-id":              "ignored-id",
					"ce-datacontenttype": "application/protobuf",
				}
				for name, value := range tt.contentTypes {
					attributes[name] = value
				}
				msg := NewMessage(&pubsub.Message{
					Attributes: attributes,
					Data:       test.MustJSON(t, eventIn),
				})
				require.Equal(t, binding.EncodingStructured, msg.ReadEncoding())
				eventOut, err := binding.ToEvent(context.Background(), msg)
				require.NoError(t, err)
				test.AssertEventEquals(t, eventIn, *eventOut)
			})
		}
	})
}

func TestReadStructuredMissingSpecVersion(t *testing.T) {
	for _, name := range []string{"content-type", "Content-Type"} {
		t.Run(name, func(t *testing.T) {
			msg := NewMessage(&pubsub.Message{
				Attributes: map[string]string{
					name:             event.ApplicationCloudEventsJSON,
					"ce-specversion": event.CloudEventsVersionV1,
				},
				Data: []byte(`{"id":"testid","source":"/test","type":"test.type"}`),
			})
			require.Equal(t, binding.EncodingStructured, msg.ReadEncoding())
			eventOut, err := binding.ToEvent(context.Background(), msg)
			require.ErrorContains(t, err, "no specversion")
			require.Nil(t, eventOut)
		})
	}
}

func TestReadStructured(t *testing.T) {
	tests := []struct {
		name    string
		pm      *pubsub.Message
		wantErr error
	}{
		{
			name: "nil format",
			pm: &pubsub.Message{
				ID: "testid",
			},
			wantErr: binding.ErrNotStructured,
		},
		{
			name: "json format",
			pm: &pubsub.Message{
				ID:         "testid",
				Attributes: map[string]string{"Content-Type": event.ApplicationCloudEventsJSON},
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			msg := NewMessage(tc.pm)
			err := msg.ReadStructured(context.Background(), (*pubsubMessagePublisher)(tc.pm))
			if err != tc.wantErr {
				t.Errorf("Error unexpected. got: %v, want: %v", err, tc.wantErr)
			}
		})
	}
}

func TestFinish(t *testing.T) {
	tests := []struct {
		name    string
		pm      *pubsub.Message
		err     error
		wantErr bool
	}{
		{
			name: "return error",
			pm: &pubsub.Message{
				ID: "testid",
			},
			err:     fmt.Errorf("error"),
			wantErr: true,
		},
		{
			name: "result not acked",
			pm: &pubsub.Message{
				ID: "testid",
			},
			err:     protocol.NewReceipt(false, "error"),
			wantErr: true,
		},
		{
			name: "result acked",
			pm: &pubsub.Message{
				ID: "testid",
			},
			err:     protocol.NewReceipt(true, "error"),
			wantErr: true,
		},
		{
			name: "no errors",
			pm: &pubsub.Message{
				ID: "testid",
			},
			wantErr: false,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			msg := NewMessage(tc.pm)
			err := msg.Finish(tc.err)
			if tc.wantErr {
				if err != tc.err {
					t.Errorf("Error mismatch. got: %v, want: %v", err, tc.err)
				}
			}
			if !tc.wantErr && err != nil {
				t.Errorf("Should not error but got: %v", err)
			}
		})
	}
}

func TestWritePubSubMessageNilAttributes(t *testing.T) {
	e := event.New()
	e.SetID("testid")
	e.SetSource("test/source")
	e.SetType("test.type")
	if err := e.SetData(event.ApplicationJSON, map[string]string{"hello": "world"}); err != nil {
		t.Fatalf("failed to set data: %v", err)
	}

	msg := (*binding.EventMessage)(&e)

	// A pubsub.Message with nil Attributes must not panic when the writer
	// assigns into the attribute map during binary encoding.
	pm := &pubsub.Message{ID: "testid"}
	if err := WritePubSubMessage(context.Background(), msg, pm); err != nil {
		t.Errorf("unexpected error writing pubsub message: %v", err)
	}
	if pm.Attributes == nil {
		t.Errorf("expected Attributes to be initialized, got nil")
	}
}
