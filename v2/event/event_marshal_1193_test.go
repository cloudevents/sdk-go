/*
 Copyright 2026 The CloudEvents Authors
 SPDX-License-Identifier: Apache-2.0
*/

package event_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/cloudevents/sdk-go/v2/event"
)

func TestZeroLengthSliceMarshalJSON(t *testing.T) {
	ev := event.New(event.CloudEventsVersionV1)
	ev.SetDataContentType(event.ApplicationJSON)
	ev.SetType("type")
	ev.SetSource("source")
	ev.SetID("id")
	ev.DataEncoded = []byte{}

	require.NoError(t, ev.Validate())

	dta, err := ev.MarshalJSON()
	require.NoError(t, err)

	var raw map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(dta, &raw))
	data, ok := raw["data"]
	require.True(t, ok, "data field should be present")
	require.Equal(t, "null", string(data))

	var res event.Event
	require.NoError(t, res.UnmarshalJSON(dta))
}
