/*
Copyright 2023 The CloudEvents Authors
SPDX-License-Identifier: Apache-2.0
*/

package kafka_confluent

import (
	"bytes"
	"context"
	"io"

	"github.com/cloudevents/sdk-go/v2/binding"
	"github.com/cloudevents/sdk-go/v2/binding/format"
	"github.com/cloudevents/sdk-go/v2/binding/spec"
	"github.com/cloudevents/sdk-go/v2/event"
	"github.com/cloudevents/sdk-go/v2/types"
	"github.com/confluentinc/confluent-kafka-go/v2/kafka"
)

const partitionKey = "partitionkey"

// extends the kafka.Message to support the interfaces for the converting it to binding.Message
type kafkaMessageWriter struct {
	*kafka.Message
	structuredFormat format.Format
}

var (
	_ binding.StructuredWriter = (*kafkaMessageWriter)(nil)
	_ binding.BinaryWriter     = (*kafkaMessageWriter)(nil)
)

// WriteProducerMessage fills the provided pubMessage with the message m.
// Using context you can tweak the encoding processing (more details on binding.Write documentation).
// WithPartitionKeyMapping enables using the event's partitionkey extension when kafkaMsg.Key is nil.
func WriteProducerMessage(ctx context.Context, in binding.Message, kafkaMsg *kafka.Message,
	transformers ...binding.Transformer,
) error {
	writer := &kafkaMessageWriter{Message: kafkaMsg}

	encoding, err := binding.Write(
		ctx,
		in,
		writer,
		writer,
		transformers...,
	)
	if err != nil {
		return err
	}
	if kafkaMsg.Key != nil || ctx.Value(partitionKeyMappingKey{}) != true {
		return nil
	}
	if messageKey, ok := ctx.Value(keyForMessageKey).(string); ok {
		kafkaMsg.Key = []byte(messageKey)
		return nil
	}

	// Read the encoded extension so the key reflects any applied transformers
	// without changing the selected encoding.
	if encoding == binding.EncodingStructured {
		var evt event.Event
		if err := writer.structuredFormat.Unmarshal(kafkaMsg.Value, &evt); err != nil {
			return err
		}
		value := evt.Extensions()[partitionKey]
		if value == nil {
			return nil
		}
		key, err := types.Format(value)
		if err != nil {
			return err
		}
		if key != "" {
			kafkaMsg.Key = []byte(key)
		}
	} else {
		for i := len(kafkaMsg.Headers) - 1; i >= 0; i-- {
			header := kafkaMsg.Headers[i]
			if header.Key == prefix+partitionKey {
				if len(header.Value) != 0 {
					kafkaMsg.Key = bytes.Clone(header.Value)
				}
				break
			}
		}
	}
	return nil
}

func (b *kafkaMessageWriter) SetStructuredEvent(ctx context.Context, f format.Format, event io.Reader) error {
	b.structuredFormat = f
	b.Headers = []kafka.Header{{
		Key:   contentTypeKey,
		Value: []byte(f.MediaType()),
	}}

	var buf bytes.Buffer
	_, err := io.Copy(&buf, event)
	if err != nil {
		return err
	}

	b.Value = buf.Bytes()
	return nil
}

func (b *kafkaMessageWriter) Start(ctx context.Context) error {
	b.Headers = []kafka.Header{}
	return nil
}

func (b *kafkaMessageWriter) End(ctx context.Context) error {
	return nil
}

func (b *kafkaMessageWriter) SetData(reader io.Reader) error {
	buf, ok := reader.(*bytes.Buffer)
	if !ok {
		buf = new(bytes.Buffer)
		_, err := io.Copy(buf, reader)
		if err != nil {
			return err
		}
	}
	b.Value = buf.Bytes()
	return nil
}

func (b *kafkaMessageWriter) SetAttribute(attribute spec.Attribute, value interface{}) error {
	if attribute.Kind() == spec.DataContentType {
		if value == nil {
			b.removeProperty(contentTypeKey)
			return nil
		}
		b.addProperty(contentTypeKey, value)
	} else {
		key := prefix + attribute.Name()
		if value == nil {
			b.removeProperty(key)
			return nil
		}
		b.addProperty(key, value)
	}
	return nil
}

func (b *kafkaMessageWriter) SetExtension(name string, value interface{}) error {
	if value == nil {
		b.removeProperty(prefix + name)
	}
	return b.addProperty(prefix+name, value)
}

func (b *kafkaMessageWriter) removeProperty(key string) {
	for i, v := range b.Headers {
		if v.Key == key {
			b.Headers = append(b.Headers[:i], b.Headers[i+1:]...)
			break
		}
	}
}

func (b *kafkaMessageWriter) addProperty(key string, value interface{}) error {
	s, err := types.Format(value)
	if err != nil {
		return err
	}
	b.Headers = append(b.Headers, kafka.Header{Key: key, Value: []byte(s)})
	return nil
}
