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
	for _, version := range []string{event.CloudEventsVersionV03, event.CloudEventsVersionV1} {
		for _, tc := range []struct {
			name        string
			contentType string
			data        []byte
			encoded     bool
			field       string
			value       string
		}{
			{name: "nil JSON data", contentType: event.ApplicationJSON},
			{name: "empty JSON data", contentType: event.ApplicationJSON, data: []byte{}, value: `""`},
			{name: "empty implicit JSON data", data: []byte{}, value: `""`},
			{name: "empty base64 data", contentType: event.ApplicationJSON, data: []byte{}, encoded: true, value: `""`},
			{name: "JSON null", contentType: event.ApplicationJSON, data: []byte("null"), field: "data", value: `null`},
			{name: "empty text data", contentType: event.TextPlain, data: []byte{}, field: "data", value: `""`},
		} {
			t.Run(version+"/"+tc.name, func(t *testing.T) {
				ev := event.New(version)
				if tc.contentType != "" {
					ev.SetDataContentType(tc.contentType)
				}
				ev.SetType("type")
				ev.SetSource("source")
				ev.SetID("id")
				ev.SetExtension("example", "value")
				ev.DataEncoded = tc.data
				if tc.encoded {
					if version == event.CloudEventsVersionV1 {
						ev.DataBase64 = true
					} else {
						ev.SetDataContentEncoding(event.Base64)
					}
				}
				require.NoError(t, ev.Validate())

				dta, err := ev.MarshalJSON()
				require.NoError(t, err)
				var raw map[string]json.RawMessage
				require.NoError(t, json.Unmarshal(dta, &raw))
				require.Equal(t, `"value"`, string(raw["example"]))
				if tc.data == nil {
					require.NotContains(t, raw, "data")
					require.NotContains(t, raw, "data_base64")
				} else {
					field := tc.field
					if field == "" {
						if version == event.CloudEventsVersionV1 {
							field = "data_base64"
						} else {
							field = "data"
							require.Equal(t, `"base64"`, string(raw["datacontentencoding"]))
							if !tc.encoded {
								require.Empty(t, ev.DeprecatedDataContentEncoding())
							}
						}
					}
					require.Equal(t, tc.value, string(raw[field]))
					if field == "data" {
						require.NotContains(t, raw, "data_base64")
					} else {
						require.NotContains(t, raw, "data")
					}
				}

				var res event.Event
				require.NoError(t, res.UnmarshalJSON(dta))
				require.Equal(t, tc.data, res.DataEncoded)

				roundTrip, err := res.MarshalJSON()
				require.NoError(t, err)
				require.JSONEq(t, string(dta), string(roundTrip))
			})
		}
	}
}
