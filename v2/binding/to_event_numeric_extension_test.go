/*
 Copyright 2021 The CloudEvents Authors
 SPDX-License-Identifier: Apache-2.0
*/

package binding_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/cloudevents/sdk-go/v2/binding"
	bindingtest "github.com/cloudevents/sdk-go/v2/binding/test"
	"github.com/cloudevents/sdk-go/v2/event"
	eventtest "github.com/cloudevents/sdk-go/v2/test"
	"github.com/stretchr/testify/require"
)

func TestRejectFractionalBinaryExtensions(t *testing.T) {
	for _, version := range []string{event.CloudEventsVersionV03, event.CloudEventsVersionV1} {
		for _, value := range []interface{}{float32(1.5), float64(-1.5), float64(2)} {
			t.Run(fmt.Sprintf("%s/%T/%v", version, value, value), func(t *testing.T) {
				e := eventtest.FullEvent()
				e.SetSpecVersion(version)
				message := bindingtest.MustCreateMockBinaryMessage(e).(*bindingtest.MockBinaryMessage)
				message.Extensions["retries"] = value
				got, err := binding.ToEvent(context.Background(), message)
				require.NoError(t, message.Finish(err))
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
