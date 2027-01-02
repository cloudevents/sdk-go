/*
 Copyright 2023 The CloudEvents Authors
 SPDX-License-Identifier: Apache-2.0
*/

package mqtt_paho

import (
	"context"
	"testing"

	"github.com/cloudevents/sdk-go/v2/binding"
	"github.com/cloudevents/sdk-go/v2/binding/spec"
	. "github.com/cloudevents/sdk-go/v2/binding/test"
	"github.com/cloudevents/sdk-go/v2/binding/transformer"
	"github.com/cloudevents/sdk-go/v2/event"
	. "github.com/cloudevents/sdk-go/v2/test"
	"github.com/eclipse/paho.golang/paho"
	"github.com/stretchr/testify/require"
)

func TestEncodeMQTTPubMessage(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name             string
		messageFactory   func(e event.Event) binding.Message
		expectedEncoding binding.Encoding
	}{
		{
			name: "Structured to Structured",
			messageFactory: func(e event.Event) binding.Message {
				return MustCreateMockStructuredMessage(t, e)
			},
			expectedEncoding: binding.EncodingStructured,
		},
		{
			name:             "Binary to Binary",
			messageFactory:   MustCreateMockBinaryMessage,
			expectedEncoding: binding.EncodingBinary,
		},
	}

	EachEvent(t, Events(), func(t *testing.T, e event.Event) {
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				eventIn := ConvertEventExtensionsToString(t, e.Clone())
				// convert the event to binding.Message with specific encoding
				messageIn := tc.messageFactory(eventIn)

				// load the binding.Message into a pubMessage
				pubMessage := &paho.Publish{}
				err := WritePubMessage(ctx, messageIn, pubMessage)
				require.NoError(t, err)

				// convert the pubMessage back to binding.Message
				messageOut := NewMessage(pubMessage)
				require.Equal(t, tc.expectedEncoding, messageOut.ReadEncoding())

				// convert the binding.Message back to event.Event
				eventOut, err := binding.ToEvent(ctx, messageOut)
				require.NoError(t, err)

				// check if the event is the same
				AssertEventEquals(t, eventIn, *eventOut)
			})
		}
	})
}

func TestEncodeMQTTPubMessageDeleteMetadata(t *testing.T) {
	ctx := context.Background()
	eventIn := FullEvent()
	eventIn.SetExtension("deleteme", "value")
	messageIn := MustCreateMockBinaryMessage(eventIn)

	pubMessage := &paho.Publish{}
	err := WritePubMessage(ctx, messageIn, pubMessage,
		transformer.DeleteExtension("deleteme"),
		transformer.DeleteAttribute(spec.Subject),
		transformer.DeleteAttribute(spec.DataContentType),
	)
	require.NoError(t, err)

	require.Empty(t, pubMessage.Properties.ContentType)
	require.Empty(t, pubMessage.Properties.User.Get(prefix+"deleteme"))
	require.Empty(t, pubMessage.Properties.User.Get(prefix+"subject"))
	require.NotEmpty(t, pubMessage.Properties.User.Get(prefix+"id"))
}

func TestEncodeMQTTPubMessageSetMetadata(t *testing.T) {
	ctx := context.Background()
	eventIn := ConvertEventExtensionsToString(t, FullEvent())
	eventIn.SetExtension("region", "old-region")
	set := func(v string) func(interface{}) (interface{}, error) {
		return func(interface{}) (interface{}, error) { return v, nil }
	}

	pubMessage := &paho.Publish{}
	err := WritePubMessage(ctx, MustCreateMockBinaryMessage(eventIn), pubMessage,
		transformer.SetAttribute(spec.Type, set("updated.type")),
		transformer.SetAttribute(spec.DataContentType, set("text/plain")),
		transformer.SetExtension("region", set("updated-region")),
	)
	require.NoError(t, err)

	require.Equal(t, []string{"updated.type"}, pubMessage.Properties.User.GetAll(prefix+"type"))
	require.Equal(t, "text/plain", pubMessage.Properties.ContentType)
	require.Equal(t, []string{"updated-region"}, pubMessage.Properties.User.GetAll(prefix+"region"))
	require.Equal(t, []string{eventIn.ID()}, pubMessage.Properties.User.GetAll(prefix+"id"))

	// The metadata reader has to see the new values too.
	messageOut := NewMessage(pubMessage)
	_, gotType := messageOut.GetAttribute(spec.Type)
	require.Equal(t, "updated.type", gotType)
	require.Equal(t, "updated-region", messageOut.GetExtension("region"))
}
