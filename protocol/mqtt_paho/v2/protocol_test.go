/*
 Copyright 2026 The CloudEvents Authors
 SPDX-License-Identifier: Apache-2.0
*/

package mqtt_paho

import (
	"context"
	"errors"
	"testing"

	"github.com/eclipse/paho.golang/paho"
	"github.com/stretchr/testify/require"

	"github.com/cloudevents/sdk-go/v2/binding"
	"github.com/cloudevents/sdk-go/v2/test"
)

func TestSendFinishesMessageWithError(t *testing.T) {
	p := &Protocol{publishOption: &paho.Publish{Topic: "topic"}}

	sendErr := errors.New("cannot write")
	finished := 0
	var finishErr error
	err := p.Send(context.Background(), binding.WithFinish(test.FullMessage(), func(err error) {
		finished++
		finishErr = err
	}), binding.TransformerFunc(func(binding.MessageMetadataReader, binding.MessageMetadataWriter) error {
		return sendErr
	}))
	require.ErrorIs(t, err, sendErr)
	require.Equal(t, 1, finished)
	require.ErrorIs(t, finishErr, sendErr)
}

func TestSendFinishesMessageWithoutPublishOption(t *testing.T) {
	p := &Protocol{}
	finished := 0
	var finishErr error
	err := p.Send(context.Background(), binding.WithFinish(test.FullMessage(), func(err error) {
		finished++
		finishErr = err
	}))
	require.Error(t, err)
	require.Equal(t, 1, finished)
	require.Equal(t, err, finishErr)
	require.Equal(t, err, p.Send(context.Background(), nil))
}
