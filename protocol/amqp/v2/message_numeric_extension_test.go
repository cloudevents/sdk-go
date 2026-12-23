/*
 Copyright 2021 The CloudEvents Authors
 SPDX-License-Identifier: Apache-2.0
*/

package amqp

import (
	"context"
	"fmt"
	"testing"

	"github.com/cloudevents/sdk-go/v2/binding"
	"github.com/cloudevents/sdk-go/v2/event"
	"github.com/stretchr/testify/require"
)

func TestRejectFractionalAMQPExtensions(t *testing.T) {
	for _, version := range []string{event.CloudEventsVersionV03, event.CloudEventsVersionV1} {
		for _, value := range []interface{}{float32(1.5), float64(-1.5), float64(2)} {
			t.Run(fmt.Sprintf("%s/%T/%v", version, value, value), func(t *testing.T) {
				message := binaryAMQPMessage()
				message.ApplicationProperties[prefix+"specversion"] = version
				message.ApplicationProperties[prefix+"retries"] = value
				// This is an in-memory fixture, with no broker receiver to acknowledge.
				got, err := binding.ToEvent(context.Background(), NewMessage(message, nil))
				if value == float64(2) {
					require.NoError(t, err)
					require.Equal(t, int32(2), got.Extensions()["retries"])
				} else {
					require.Error(t, err)
					require.Nil(t, got)
				}
			})
		}
	}
}
