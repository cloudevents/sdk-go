/*
 Copyright 2021 The CloudEvents Authors
 SPDX-License-Identifier: Apache-2.0
*/

package event_test

import (
	"fmt"
	"testing"

	"github.com/cloudevents/sdk-go/v2/event"
	"github.com/stretchr/testify/require"
)

func TestRejectFractionalExtensionValues(t *testing.T) {
	for _, version := range []string{event.CloudEventsVersionV03, event.CloudEventsVersionV1} {
		for _, value := range []interface{}{float32(1.5), float64(-1.5)} {
			t.Run(fmt.Sprintf("%s/%T", version, value), func(t *testing.T) {
				e := event.New(version)
				err := e.Context.SetExtension("retries", value)
				require.Error(t, err)
				require.NotContains(t, e.Extensions(), "retries")

				require.NoError(t, e.Context.SetExtension("retries", float64(2)))
				require.Equal(t, int32(2), e.Extensions()["retries"])
			})
		}
	}
}
