/*
 Copyright 2026 The CloudEvents Authors
 SPDX-License-Identifier: Apache-2.0
*/

package amqp

import (
	"context"
	"testing"

	"github.com/Azure/go-amqp"
	"github.com/stretchr/testify/require"

	"github.com/cloudevents/sdk-go/v2/binding"
	"github.com/cloudevents/sdk-go/v2/binding/spec"
	"github.com/cloudevents/sdk-go/v2/binding/transformer"
)

// A binary mode AMQP message. The AMQP binding maps datacontenttype onto the
// AMQP content-type message property, not onto an application property.
func binaryAMQPMessage() *amqp.Message {
	contentType := "application/json"
	return &amqp.Message{
		Properties: &amqp.MessageProperties{ContentType: &contentType},
		ApplicationProperties: map[string]interface{}{
			prefix + "specversion": "1.0",
			prefix + "type":        "binary.test",
			prefix + "source":      "test-source",
			prefix + "id":          "ABC-123",
		},
		Data: [][]byte{[]byte(`{"hello":"world"}`)},
	}
}

// ReadBinary reads datacontenttype from the content-type message property and
// SetAttribute writes it back there, so GetAttribute has to read it there too.
func TestGetAttributeReadsTheDataContentType(t *testing.T) {
	m := NewMessage(binaryAMQPMessage(), nil)
	require.Equal(t, binding.EncodingBinary, m.ReadEncoding())

	attr, value := m.GetAttribute(spec.DataContentType)
	require.NotNil(t, attr)
	require.Equal(t, "application/json", value)
}

func TestGetAttributeReturnsNilWhenDataContentTypeAbsent(t *testing.T) {
	msg := binaryAMQPMessage()
	msg.Properties = nil
	m := NewMessage(msg, nil)
	require.Equal(t, binding.EncodingBinary, m.ReadEncoding())

	attr, value := m.GetAttribute(spec.DataContentType)
	require.NotNil(t, attr)
	require.Nil(t, value)
}

// transformer.SetAttribute hands the updater the value GetAttribute reports and
// writes back what the updater returns. An updater that keeps the current value
// must therefore leave the content-type property as it was.
func TestWriteMessageSetAttributeKeepsDataContentType(t *testing.T) {
	var seen interface{}
	keep := transformer.SetAttribute(spec.DataContentType, func(v interface{}) (interface{}, error) {
		seen = v
		return v, nil
	})

	out := &amqp.Message{}
	err := WriteMessage(context.Background(), NewMessage(binaryAMQPMessage(), nil), out, keep)
	require.NoError(t, err)

	require.Equal(t, "application/json", seen)
	require.NotNil(t, out.Properties.ContentType, "content-type was removed")
	require.Equal(t, "application/json", *out.Properties.ContentType)
}

// DeleteExtension removes an extension by writing a nil value, and the binary
// writer contract says a nil value removes the extension (see
// binding.BinaryWriter.SetExtension). The extension therefore has to be gone
// from the AMQP application properties instead of failing the write.
func TestWriteMessageDeletesExtension(t *testing.T) {
	in := binaryAMQPMessage()
	in.ApplicationProperties[prefix+"to-delete"] = "value"

	out := &amqp.Message{}
	err := WriteMessage(context.Background(), NewMessage(in, nil), out, transformer.DeleteExtension("to-delete"))
	require.NoError(t, err)

	require.NotContains(t, out.ApplicationProperties, prefix+"to-delete")
}

// DeleteAttribute already works, the nil value deletes the application property.
func TestWriteMessageDeletesAttribute(t *testing.T) {
	in := binaryAMQPMessage()

	out := &amqp.Message{}
	err := WriteMessage(context.Background(), NewMessage(in, nil), out, transformer.DeleteAttribute(spec.Type))
	require.NoError(t, err)

	require.NotContains(t, out.ApplicationProperties, prefix+"type")
}
