/*
 Copyright 2023 The CloudEvents Authors
 SPDX-License-Identifier: Apache-2.0
*/

package kafka_confluent

import (
	"context"
	"testing"

	"github.com/confluentinc/confluent-kafka-go/v2/kafka"
	"github.com/stretchr/testify/require"

	cloudevents "github.com/cloudevents/sdk-go/v2"
	"github.com/cloudevents/sdk-go/v2/binding"
	"github.com/cloudevents/sdk-go/v2/binding/format"
	"github.com/cloudevents/sdk-go/v2/binding/spec"
	"github.com/cloudevents/sdk-go/v2/binding/transformer"
	"github.com/cloudevents/sdk-go/v2/test"
)

var (
	ctx            = context.Background()
	testEvent      = test.FullEvent()
	testTopic      = "test-topic"
	topicPartition = kafka.TopicPartition{
		Topic:     &testTopic,
		Partition: int32(0),
		Offset:    kafka.Offset(10),
	}
	structuredConsumerMessage = &kafka.Message{
		TopicPartition: topicPartition,
		Value: func() []byte {
			b, _ := format.JSON.Marshal(&testEvent)
			return b
		}(),
		Headers: []kafka.Header{{
			Key:   "content-type",
			Value: []byte(cloudevents.ApplicationCloudEventsJSON),
		}},
	}
	binaryConsumerMessage = &kafka.Message{
		TopicPartition: topicPartition,
		Value:          []byte("hello world!"),
		Headers: mapToKafkaHeaders(map[string]string{
			"ce_type":            testEvent.Type(),
			"ce_source":          testEvent.Source(),
			"ce_id":              testEvent.ID(),
			"ce_time":            test.Timestamp.String(),
			"ce_specversion":     "1.0",
			"ce_dataschema":      test.Schema.String(),
			"ce_datacontenttype": "text/json",
			"ce_subject":         "receiverTopic",
			"exta":               "someext",
		}),
	}
)

func TestNewMessage(t *testing.T) {
	tests := []struct {
		name             string
		consumerMessage  *kafka.Message
		expectedEncoding binding.Encoding
	}{
		{
			name:             "Structured encoding",
			consumerMessage:  structuredConsumerMessage,
			expectedEncoding: binding.EncodingStructured,
		},
		{
			name:             "Binary encoding",
			consumerMessage:  binaryConsumerMessage,
			expectedEncoding: binding.EncodingBinary,
		},
		{
			name: "Unknown encoding",
			consumerMessage: &kafka.Message{
				TopicPartition: topicPartition,
				Value:          []byte("{}"),
				Headers: []kafka.Header{{
					Key:   "content-type",
					Value: []byte("application/json"),
				}},
			},
			expectedEncoding: binding.EncodingUnknown,
		},
		{
			name: "Binary encoding with empty value",
			consumerMessage: &kafka.Message{
				TopicPartition: topicPartition,
				Value:          nil,
				Headers: mapToKafkaHeaders(map[string]string{
					"ce_type":            testEvent.Type(),
					"ce_source":          testEvent.Source(),
					"ce_id":              testEvent.ID(),
					"ce_time":            test.Timestamp.String(),
					"ce_specversion":     "1.0",
					"ce_dataschema":      test.Schema.String(),
					"ce_datacontenttype": "text/json",
					"ce_subject":         "receiverTopic",
				}),
			},
			expectedEncoding: binding.EncodingBinary,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg := NewMessage(tt.consumerMessage)
			require.Equal(t, tt.expectedEncoding, msg.ReadEncoding())

			var err error
			if tt.expectedEncoding == binding.EncodingStructured {
				err = msg.ReadStructured(ctx, (*kafkaMessageWriter)(tt.consumerMessage))
			}

			if tt.expectedEncoding == binding.EncodingBinary {
				err = msg.ReadBinary(ctx, (*kafkaMessageWriter)(tt.consumerMessage))
			}
			require.Nil(t, err)
		})
	}
}

func mapToKafkaHeaders(m map[string]string) []kafka.Header {
	res := make([]kafka.Header, len(m))
	i := 0
	for k, v := range m {
		res[i] = kafka.Header{Key: k, Value: []byte(v)}
		i++
	}
	return res
}

// binaryMessageWithoutTime is a binary message which carries the required
// attributes but no time, so that a transformer has to add one.
func binaryMessageWithoutTime() *kafka.Message {
	return &kafka.Message{
		TopicPartition: topicPartition,
		Value:          []byte("hello world!"),
		Headers: mapToKafkaHeaders(map[string]string{
			"ce_type":        testEvent.Type(),
			"ce_source":      testEvent.Source(),
			"ce_id":          testEvent.ID(),
			"ce_specversion": "1.0",
		}),
	}
}

func headerValue(msg *kafka.Message, key string) (string, bool) {
	for _, h := range msg.Headers {
		if h.Key == key {
			return string(h.Value), true
		}
	}
	return "", false
}

// TestGetAttributeAbsent checks that reading an attribute the message does not
// carry reports no value. The transformers test the value against nil, so a
// typed nil held in the interface reads as a value which is present.
func TestGetAttributeAbsent(t *testing.T) {
	m := NewMessage(binaryMessageWithoutTime())

	attr, value := m.GetAttribute(spec.Time)
	require.NotNil(t, attr)
	require.True(t, value == nil, "expected no value for the absent time attribute, got %#v", value)
	require.True(t, m.GetExtension("nosuchextension") == nil, "expected no value for an absent extension")
}

// TestGetAttributePresent checks that a present attribute reads back as the
// string its header holds, which is what ReadBinary already passes on.
func TestGetAttributePresent(t *testing.T) {
	m := NewMessage(binaryConsumerMessage)

	_, value := m.GetAttribute(spec.Type)
	require.Equal(t, testEvent.Type(), value)
	require.Equal(t, testTopic, m.GetExtension(KafkaTopicKey))
}

// TestWriteProducerMessageAddTimeNow checks that AddTimeNow fills in the time
// of a message which does not carry one, through WriteProducerMessage.
func TestWriteProducerMessageAddTimeNow(t *testing.T) {
	out := &kafka.Message{TopicPartition: topicPartition}
	err := WriteProducerMessage(ctx, NewMessage(binaryMessageWithoutTime()), out, transformer.AddTimeNow)
	require.NoError(t, err)

	value, ok := headerValue(out, "ce_time")
	require.True(t, ok, "expected AddTimeNow to add a time, headers: %v", out.Headers)
	require.NotEmpty(t, value)
}

// TestWriteProducerMessageSameVersion checks that converting a message to the
// spec version it already declares leaves its attributes as they were.
func TestWriteProducerMessageSameVersion(t *testing.T) {
	out := &kafka.Message{TopicPartition: topicPartition}
	err := WriteProducerMessage(ctx, NewMessage(binaryConsumerMessage), out, transformer.Version(spec.V1))
	require.NoError(t, err)

	value, ok := headerValue(out, "ce_type")
	require.True(t, ok, "expected the type attribute to survive, headers: %v", out.Headers)
	require.Equal(t, testEvent.Type(), value)
}
