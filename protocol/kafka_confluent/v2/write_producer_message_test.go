/*
Copyright 2023 The CloudEvents Authors
SPDX-License-Identifier: Apache-2.0
*/

package kafka_confluent

import (
	"context"
	"strconv"
	"testing"

	"github.com/confluentinc/confluent-kafka-go/v2/kafka"
	"github.com/stretchr/testify/require"

	"github.com/cloudevents/sdk-go/v2/binding"
	. "github.com/cloudevents/sdk-go/v2/binding/test"
	"github.com/cloudevents/sdk-go/v2/event"
	. "github.com/cloudevents/sdk-go/v2/test"
	"github.com/cloudevents/sdk-go/v2/types"
)

func TestWriteProducerMessage(t *testing.T) {
	tests := []struct {
		name             string
		context          context.Context
		messageFactory   func(e event.Event) binding.Message
		expectedEncoding binding.Encoding
	}{
		{
			name:    "Structured to Structured",
			context: ctx,
			messageFactory: func(e event.Event) binding.Message {
				return MustCreateMockStructuredMessage(t, e)
			},
			expectedEncoding: binding.EncodingStructured,
		},
		{
			name:             "Binary to Binary",
			context:          ctx,
			messageFactory:   MustCreateMockBinaryMessage,
			expectedEncoding: binding.EncodingBinary,
		},
	}
	EachEvent(t, Events(), func(t *testing.T, e event.Event) {
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				ctx := tt.context
				topic := "test-topic"
				kafkaMessage := &kafka.Message{
					TopicPartition: kafka.TopicPartition{
						Topic:     &topic,
						Partition: int32(0),
						Offset:    kafka.Offset(10),
					},
				}

				eventIn := ConvertEventExtensionsToString(t, e.Clone())
				messageIn := tt.messageFactory(eventIn)

				err := WriteProducerMessage(ctx, messageIn, kafkaMessage)
				require.NoError(t, err)

				messageOut := NewMessage(kafkaMessage)
				require.Equal(t, tt.expectedEncoding, messageOut.ReadEncoding())

				if tt.expectedEncoding == binding.EncodingBinary {
					err = messageOut.ReadBinary(ctx, &kafkaMessageWriter{Message: kafkaMessage})
				}
				require.NoError(t, err)

				eventOut, err := binding.ToEvent(ctx, messageOut)
				require.NoError(t, err)
				if tt.expectedEncoding == binding.EncodingBinary {
					eventIn.SetExtension(KafkaPartitionKey, strconv.FormatInt(int64(kafkaMessage.TopicPartition.Partition), 10))
					eventIn.SetExtension(KafkaOffsetKey, strconv.FormatInt(int64(kafkaMessage.TopicPartition.Offset), 10))
					eventIn.SetExtension(KafkaTopicKey, kafkaMessage.TopicPartition.Topic)
				}
				AssertEventEquals(t, eventIn, *eventOut)
			})
		}
	})
}

func TestWriteProducerMessagePartitionKey(t *testing.T) {
	for _, encoding := range []binding.Encoding{binding.EncodingBinary, binding.EncodingStructured} {
		for _, tc := range []struct {
			name        string
			enable      bool
			eventKey    any
			explicitKey []byte
			wantKey     []byte
		}{
			{name: "binary and structured mapping", enable: true, eventKey: "customer-42", wantKey: []byte("customer-42")},
			{name: "mapping disabled", eventKey: "customer-42"},
			{name: "no extension", enable: true},
			{name: "empty extension", enable: true, eventKey: ""},
			{name: "integer extension", enable: true, eventKey: int32(42), wantKey: []byte("42")},
			{name: "zero integer extension", enable: true, eventKey: int32(0), wantKey: []byte("0")},
			{name: "false extension", enable: true, eventKey: false, wantKey: []byte("false")},
			{name: "explicit key takes precedence", enable: true, eventKey: "customer-42", explicitKey: []byte("override"), wantKey: []byte("override")},
		} {
			t.Run(encoding.String()+"/"+tc.name, func(t *testing.T) {
				ctx := context.Background()
				if tc.enable {
					ctx = WithPartitionKeyMapping(ctx)
				}
				ev := MinEvent()
				if tc.eventKey != nil {
					ev.SetExtension(partitionKey, tc.eventKey)
				}
				msg := MustCreateMockBinaryMessage(ev)
				if encoding == binding.EncodingStructured {
					msg = MustCreateMockStructuredMessage(t, ev)
				}
				topic := "test-topic"
				output := &kafka.Message{
					TopicPartition: kafka.TopicPartition{Topic: &topic},
					Key:            tc.explicitKey,
				}
				require.NoError(t, WriteProducerMessage(ctx, msg, output))
				require.Equal(t, tc.wantKey, output.Key)

				encoded := NewMessage(output)
				require.Equal(t, encoding, encoded.ReadEncoding())
				got, err := binding.ToEvent(ctx, encoded)
				require.NoError(t, err)
				wantExtension := ev.Extensions()[partitionKey]
				gotExtension := got.Extensions()[partitionKey]
				if wantExtension == nil {
					require.Nil(t, gotExtension)
				} else {
					wantWireValue, err := types.Format(wantExtension)
					require.NoError(t, err)
					gotWireValue, err := types.Format(gotExtension)
					require.NoError(t, err)
					require.Equal(t, wantWireValue, gotWireValue)
				}
			})
		}
	}
}
