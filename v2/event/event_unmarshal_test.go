/*
 Copyright 2021 The CloudEvents Authors
 SPDX-License-Identifier: Apache-2.0
*/

package event_test

import (
	"encoding/base64"
	"encoding/json"
	"github.com/stretchr/testify/assert"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/stretchr/testify/require"

	"github.com/cloudevents/sdk-go/v2/event"
	"github.com/cloudevents/sdk-go/v2/types"
)

func TestUnmarshal(t *testing.T) {
	now := types.Timestamp{Time: time.Now().UTC()}
	sourceUrl, _ := url.Parse("http://example.com/source")
	source := &types.URIRef{URL: *sourceUrl}
	sourceV1 := &types.URIRef{URL: *sourceUrl}

	schemaUrl, _ := url.Parse("http://example.com/schema")
	schema := &types.URIRef{URL: *schemaUrl}
	schemaV1 := &types.URI{URL: *schemaUrl}

	testCases := map[string]struct {
		body    []byte
		want    *event.Event
		wantErr error
	}{
		"struct data v0.3": {
			body: mustJsonMarshal(t, map[string]interface{}{
				"specversion":     "0.3",
				"datacontenttype": "application/json",
				"data": map[string]interface{}{
					"a": 42,
					"b": "testing",
				},
				"id":        "ABC-123",
				"time":      now.Format(time.RFC3339Nano),
				"type":      "com.example.test",
				"exbool":    true,
				"exint":     42,
				"exstring":  "exstring",
				"exbinary":  "AAECAw==",
				"exurl":     "http://example.com/source",
				"extime":    now.Format(time.RFC3339Nano),
				"schemaurl": "http://example.com/schema",
				"source":    "http://example.com/source",
			}),
			want: &event.Event{
				Context: event.EventContextV03{
					Type:            "com.example.test",
					Source:          *source,
					SchemaURL:       schema,
					ID:              "ABC-123",
					Time:            &now,
					DataContentType: event.StringOfApplicationJSON(),
					Extensions: map[string]interface{}{
						"exbool":   true, // Boolean should be preserved
						"exint":    int32(42),
						"exstring": "exstring",
						// Since byte, url and time are encoded as string, the unmarshal should just convert them to string
						"exbinary": "AAECAw==",
						"exurl":    "http://example.com/source",
						"extime":   now.Format(time.RFC3339Nano),
					},
				}.AsV03(),
				DataEncoded: mustJsonMarshal(t, DataExample{
					AnInt:   42,
					AString: "testing",
				}),
			},
		},
		"string data v0.3": {
			body: mustJsonMarshal(t, map[string]interface{}{
				"specversion":     "0.3",
				"datacontenttype": "application/json",
				"data":            "This is a string.",
				"id":              "ABC-123",
				"time":            now.Format(time.RFC3339Nano),
				"type":            "com.example.test",
				"exbool":          true,
				"exint":           42,
				"exstring":        "exstring",
				"exbinary":        "AAECAw==",
				"exurl":           "http://example.com/source",
				"extime":          now.Format(time.RFC3339Nano),
				"schemaurl":       "http://example.com/schema",
				"source":          "http://example.com/source",
			}),
			want: &event.Event{
				Context: event.EventContextV03{
					Type:            "com.example.test",
					Source:          *source,
					SchemaURL:       schema,
					ID:              "ABC-123",
					Time:            &now,
					DataContentType: event.StringOfApplicationJSON(),
					Extensions: map[string]interface{}{
						"exbool":   true, // Boolean should be preserved
						"exint":    int32(42),
						"exstring": "exstring",
						// Since byte, url and time are encoded as string, the unmarshal should just convert them to string
						"exbinary": "AAECAw==",
						"exurl":    "http://example.com/source",
						"extime":   now.Format(time.RFC3339Nano),
					},
				}.AsV03(),
				DataEncoded: mustJsonMarshal(t, "This is a string."),
			},
		},
		"nil data v0.3": {
			body: mustJsonMarshal(t, map[string]interface{}{
				"specversion":     "0.3",
				"datacontenttype": "application/json",
				"id":              "ABC-123",
				"time":            now.Format(time.RFC3339Nano),
				"type":            "com.example.test",
				"exbool":          true,
				"exint":           42,
				"exstring":        "exstring",
				"exbinary":        "AAECAw==",
				"exurl":           "http://example.com/source",
				"extime":          now.Format(time.RFC3339Nano),
				"schemaurl":       "http://example.com/schema",
				"source":          "http://example.com/source",
			}),
			want: &event.Event{
				Context: event.EventContextV03{
					Type:            "com.example.test",
					Source:          *source,
					SchemaURL:       schema,
					ID:              "ABC-123",
					Time:            &now,
					DataContentType: event.StringOfApplicationJSON(),
					Extensions: map[string]interface{}{
						"exbool":   true, // Boolean should be preserved
						"exint":    int32(42),
						"exstring": "exstring",
						// Since byte, url and time are encoded as string, the unmarshal should just convert them to string
						"exbinary": "AAECAw==",
						"exurl":    "http://example.com/source",
						"extime":   now.Format(time.RFC3339Nano),
					},
				}.AsV03(),
			},
		},
		"struct data v1.0": {
			body: mustJsonMarshal(t, map[string]interface{}{
				"specversion":     "1.0",
				"datacontenttype": "application/json",
				"data": map[string]interface{}{
					"a": 42,
					"b": "testing",
				},
				"id":         "ABC-123",
				"time":       now.Format(time.RFC3339Nano),
				"type":       "com.example.test",
				"exbool":     true,
				"exint":      42,
				"exstring":   "exstring",
				"exbinary":   "AAECAw==",
				"exurl":      "http://example.com/source",
				"extime":     now.Format(time.RFC3339Nano),
				"dataschema": "http://example.com/schema",
				"source":     "http://example.com/source",
			}),
			want: &event.Event{
				Context: event.EventContextV1{
					Type:            "com.example.test",
					Source:          *sourceV1,
					DataSchema:      schemaV1,
					ID:              "ABC-123",
					Time:            &now,
					DataContentType: event.StringOfApplicationJSON(),
					Extensions: map[string]interface{}{
						"exbool":   true, // Boolean should be preserved
						"exint":    int32(42),
						"exstring": "exstring",
						// Since byte, url and time are encoded as string, the unmarshal should just convert them to string
						"exbinary": "AAECAw==",
						"exurl":    "http://example.com/source",
						"extime":   now.Format(time.RFC3339Nano),
					},
				}.AsV1(),
				DataEncoded: mustJsonMarshal(t, DataExample{
					AnInt:   42,
					AString: "testing",
				}),
			},
		},
		"structured mode data v1.0": {
			body: mustJsonMarshal(t, map[string]interface{}{
				"specversion":     "1.0",
				"datacontenttype": "application/cloudevents+json",
				"data": map[string]interface{}{
					"a": 42,
					"b": "testing",
				},
				"id":         "ABC-123",
				"time":       now.Format(time.RFC3339Nano),
				"type":       "com.example.test",
				"exbool":     true,
				"exint":      42,
				"exstring":   "exstring",
				"exbinary":   "AAECAw==",
				"exurl":      "http://example.com/source",
				"extime":     now.Format(time.RFC3339Nano),
				"dataschema": "http://example.com/schema",
				"source":     "http://example.com/source",
			}),
			want: &event.Event{
				Context: event.EventContextV1{
					Type:            "com.example.test",
					Source:          *sourceV1,
					DataSchema:      schemaV1,
					ID:              "ABC-123",
					Time:            &now,
					DataContentType: event.StringOfApplicationCloudEventsJSON(),
					Extensions: map[string]interface{}{
						"exbool":   true, // Boolean should be preserved
						"exint":    int32(42),
						"exstring": "exstring",
						// Since byte, url and time are encoded as string, the unmarshal should just convert them to string
						"exbinary": "AAECAw==",
						"exurl":    "http://example.com/source",
						"extime":   now.Format(time.RFC3339Nano),
					},
				}.AsV1(),
				DataEncoded: mustJsonMarshal(t, DataExample{
					AnInt:   42,
					AString: "testing",
				}),
			},
		},
		"structured mode batch data v1.0": {
			body: mustJsonMarshal(t, map[string]interface{}{
				"specversion":     "1.0",
				"datacontenttype": "application/cloudevents-batch+json",
				"data": map[string]interface{}{
					"a": 42,
					"b": "testing",
				},
				"id":         "ABC-123",
				"time":       now.Format(time.RFC3339Nano),
				"type":       "com.example.test",
				"exbool":     true,
				"exint":      42,
				"exstring":   "exstring",
				"exbinary":   "AAECAw==",
				"exurl":      "http://example.com/source",
				"extime":     now.Format(time.RFC3339Nano),
				"dataschema": "http://example.com/schema",
				"source":     "http://example.com/source",
			}),
			want: &event.Event{
				Context: event.EventContextV1{
					Type:            "com.example.test",
					Source:          *sourceV1,
					DataSchema:      schemaV1,
					ID:              "ABC-123",
					Time:            &now,
					DataContentType: event.StringOfApplicationCloudEventsBatchJSON(),
					Extensions: map[string]interface{}{
						"exbool":   true, // Boolean should be preserved
						"exint":    int32(42),
						"exstring": "exstring",
						// Since byte, url and time are encoded as string, the unmarshal should just convert them to string
						"exbinary": "AAECAw==",
						"exurl":    "http://example.com/source",
						"extime":   now.Format(time.RFC3339Nano),
					},
				}.AsV1(),
				DataEncoded: mustJsonMarshal(t, DataExample{
					AnInt:   42,
					AString: "testing",
				}),
			},
		},
		"string data v1.0": {
			body: mustJsonMarshal(t, map[string]interface{}{
				"specversion":     "1.0",
				"datacontenttype": "application/json",
				"data":            "This is a string.",
				"id":              "ABC-123",
				"time":            now.Format(time.RFC3339Nano),
				"type":            "com.example.test",
				"exbool":          true,
				"exint":           42,
				"exstring":        "exstring",
				"exbinary":        "AAECAw==",
				"exurl":           "http://example.com/source",
				"extime":          now.Format(time.RFC3339Nano),
				"dataschema":      "http://example.com/schema",
				"source":          "http://example.com/source",
			}),
			want: &event.Event{
				Context: event.EventContextV1{
					Type:            "com.example.test",
					Source:          *sourceV1,
					DataSchema:      schemaV1,
					ID:              "ABC-123",
					Time:            &now,
					DataContentType: event.StringOfApplicationJSON(),
					Extensions: map[string]interface{}{
						"exbool":   true, // Boolean should be preserved
						"exint":    int32(42),
						"exstring": "exstring",
						// Since byte, url and time are encoded as string, the unmarshal should just convert them to string
						"exbinary": "AAECAw==",
						"exurl":    "http://example.com/source",
						"extime":   now.Format(time.RFC3339Nano),
					},
				}.AsV1(),
				DataEncoded: mustJsonMarshal(t, "This is a string."),
			},
		},
		"array data v1.0": {
			body: mustJsonMarshal(t, map[string]interface{}{
				"specversion":     "1.0",
				"datacontenttype": "application/json",
				"data":            []string{"This is a string array"},
				"id":              "ABC-123",
				"time":            now.Format(time.RFC3339Nano),
				"type":            "com.example.test",
				"exbool":          true,
				"exint":           42,
				"exstring":        "exstring",
				"exbinary":        "AAECAw==",
				"exurl":           "http://example.com/source",
				"extime":          now.Format(time.RFC3339Nano),
				"dataschema":      "http://example.com/schema",
				"source":          "http://example.com/source",
			}),
			want: &event.Event{
				Context: event.EventContextV1{
					Type:            "com.example.test",
					Source:          *sourceV1,
					DataSchema:      schemaV1,
					ID:              "ABC-123",
					Time:            &now,
					DataContentType: event.StringOfApplicationJSON(),
					Extensions: map[string]interface{}{
						"exbool":   true, // Boolean should be preserved
						"exint":    int32(42),
						"exstring": "exstring",
						// Since byte, url and time are encoded as string, the unmarshal should just convert them to string
						"exbinary": "AAECAw==",
						"exurl":    "http://example.com/source",
						"extime":   now.Format(time.RFC3339Nano),
					},
				}.AsV1(),
				DataEncoded: mustJsonMarshal(t, []string{"This is a string array"}),
			},
		},
		"base64 json encoded data v1.0": {
			body: mustJsonMarshal(t, map[string]interface{}{
				"specversion":     "1.0",
				"datacontenttype": "application/json",
				"data_base64":     base64.StdEncoding.EncodeToString([]byte(`{"hello":"world"}`)),
				"id":              "ABC-123",
				"time":            now.Format(time.RFC3339Nano),
				"type":            "com.example.test",
				"dataschema":      "http://example.com/schema",
				"source":          "http://example.com/source",
			}),
			want: &event.Event{
				Context: event.EventContextV1{
					Type:            "com.example.test",
					Source:          *sourceV1,
					DataSchema:      schemaV1,
					ID:              "ABC-123",
					Time:            &now,
					DataContentType: event.StringOfApplicationJSON(),
				}.AsV1(),
				DataEncoded: mustJsonMarshal(t, map[string]interface{}{"hello": "world"}),
				DataBase64:  true,
			},
		},
		"base64 json encoded data v1.0 - escaped json string": {
			body: []byte(`{
				"specversion":     "1.0",
				"datacontenttype": "text/plain",
				"data_base64": "\u002B\u002B\u002B\u002B",
				"id":          "ABC-123",
				"time":        "` + now.Format(time.RFC3339Nano) + `",
				"type":        "com.example.test",
				"dataschema":  "http://example.com/schema",
				"source":      "http://example.com/source"
			}`),
			want: &event.Event{
				Context: event.EventContextV1{
					Type:            "com.example.test",
					Source:          *sourceV1,
					DataSchema:      schemaV1,
					ID:              "ABC-123",
					Time:            &now,
					DataContentType: event.StringOfTextPlain(),
				}.AsV1(),
				// base64 decode of "++++"
				DataEncoded: []byte{0xfb, 0xef, 0xbe},
				DataBase64:  true,
			},
		},
		"base64 data v1.0 - whitespace and no datacontenttype": {
			body: []byte(`{
				"specversion" : "1.0",
				"type" : "com.example.test",
				"source" : "http://example.com/source",
				"id" : "ABC-123",
				"data_base64" : "eyAieHl6IjogMTIzIH0="
			}`),
			want: &event.Event{
				Context: event.EventContextV1{
					Type:   "com.example.test",
					Source: *sourceV1,
					ID:     "ABC-123",
				}.AsV1(),
				DataEncoded: []byte(`{ "xyz": 123 }`),
				DataBase64:  true,
			},
		},
		"base64 data v1.0 - escaped json string before datacontenttype": {
			body: []byte(`{
				"specversion":     "1.0",
				"id":              "ABC-123",
				"type":            "com.example.test",
				"source":          "http://example.com/source",
				"data_base64":"\u002B\u002B\u002B\u002B",
				"datacontenttype": "text/plain"
			}`),
			want: &event.Event{
				Context: event.EventContextV1{
					Type:            "com.example.test",
					Source:          *sourceV1,
					ID:              "ABC-123",
					DataContentType: event.StringOfTextPlain(),
				}.AsV1(),
				// base64 decode of "++++"
				DataEncoded: []byte{0xfb, 0xef, 0xbe},
				DataBase64:  true,
			},
		},
		"base64 data v0.3 - whitespace and data before datacontentencoding": {
			body: []byte(`{
				"specversion" : "0.3",
				"datacontenttype" : "application/json",
				"type" : "com.example.test",
				"source" : "http://example.com/source",
				"id" : "ABC-123",
				"data" : "eyAieHl6IjogMTIzIH0=",
				"datacontentencoding" : "base64"
			}`),
			want: &event.Event{
				Context: event.EventContextV03{
					Type:                "com.example.test",
					Source:              *source,
					ID:                  "ABC-123",
					DataContentType:     event.StringOfApplicationJSON(),
					DataContentEncoding: event.StringOfBase64(),
				}.AsV03(),
				DataEncoded: []byte(`{ "xyz": 123 }`),
				DataBase64:  true,
			},
		},
		"json data v1.0 - whitespace and no datacontenttype": {
			body: []byte(`{
				"specversion" : "1.0",
				"type" : "com.example.test",
				"source" : "http://example.com/source",
				"id" : "ABC-123",
				"data" : { "xyz": 123 }
			}`),
			want: &event.Event{
				Context: event.EventContextV1{
					Type:   "com.example.test",
					Source: *sourceV1,
					ID:     "ABC-123",
				}.AsV1(),
				DataEncoded: []byte(`{ "xyz": 123 }`),
			},
		},
		"json data v1.0 - whitespace and datacontenttype before data": {
			body: []byte(`{
				"specversion" : "1.0",
				"datacontenttype" : "application/json",
				"type" : "com.example.test",
				"source" : "http://example.com/source",
				"id" : "ABC-123",
				"data" : { "xyz": 123 }
			}`),
			want: &event.Event{
				Context: event.EventContextV1{
					Type:            "com.example.test",
					Source:          *sourceV1,
					ID:              "ABC-123",
					DataContentType: event.StringOfApplicationJSON(),
				}.AsV1(),
				DataEncoded: []byte(`{ "xyz": 123 }`),
			},
		},
		"json data v1.0 - whitespace and data before specversion": {
			body: []byte(`{
				"data" : { "xyz": 123 },
				"specversion" : "1.0",
				"type" : "com.example.test",
				"source" : "http://example.com/source",
				"id" : "ABC-123"
			}`),
			want: &event.Event{
				Context: event.EventContextV1{
					Type:   "com.example.test",
					Source: *sourceV1,
					ID:     "ABC-123",
				}.AsV1(),
				DataEncoded: []byte(`{ "xyz": 123 }`),
			},
		},
		"base64 xml encoded data v1.0": {
			body: mustJsonMarshal(t, map[string]interface{}{
				"specversion":     "1.0",
				"datacontenttype": "application/json",
				"data_base64":     base64.StdEncoding.EncodeToString(mustEncodeWithDataCodec(t, event.ApplicationXML, &XMLDataExample{AnInt: 10})),
				"id":              "ABC-123",
				"time":            now.Format(time.RFC3339Nano),
				"type":            "com.example.test",
				"dataschema":      "http://example.com/schema",
				"source":          "http://example.com/source",
			}),
			want: &event.Event{
				Context: event.EventContextV1{
					Type:            "com.example.test",
					Source:          *sourceV1,
					DataSchema:      schemaV1,
					ID:              "ABC-123",
					Time:            &now,
					DataContentType: event.StringOfApplicationJSON(),
				}.AsV1(),
				DataEncoded: mustEncodeWithDataCodec(t, event.ApplicationXML, &XMLDataExample{AnInt: 10}),
				DataBase64:  true,
			},
		},
		"xml data v1.0": {
			body: mustJsonMarshal(t, map[string]interface{}{
				"specversion":     "1.0",
				"datacontenttype": event.ApplicationXML,
				"data":            string(mustEncodeWithDataCodec(t, event.ApplicationXML, XMLDataExample{AnInt: 5, AString: "aaa"})),
				"id":              "ABC-123",
				"time":            now.Format(time.RFC3339Nano),
				"type":            "com.example.test",
				"dataschema":      "http://example.com/schema",
				"source":          "http://example.com/source",
			}),
			want: &event.Event{
				Context: event.EventContextV1{
					Type:            "com.example.test",
					Source:          *sourceV1,
					DataSchema:      schemaV1,
					ID:              "ABC-123",
					Time:            &now,
					DataContentType: event.StringOfApplicationXML(),
				}.AsV1(),
				DataBase64:  false,
				DataEncoded: mustEncodeWithDataCodec(t, event.ApplicationXML, &XMLDataExample{AnInt: 5, AString: "aaa"}),
			},
		},
		"nil data v1.0": {
			body: mustJsonMarshal(t, map[string]interface{}{
				"specversion":     "1.0",
				"datacontenttype": "application/json",
				"id":              "ABC-123",
				"time":            now.Format(time.RFC3339Nano),
				"type":            "com.example.test",
				"exbool":          true,
				"exint":           42,
				"exstring":        "exstring",
				"exbinary":        "AAECAw==",
				"exurl":           "http://example.com/source",
				"extime":          now.Format(time.RFC3339Nano),
				"dataschema":      "http://example.com/schema",
				"source":          "http://example.com/source",
			}),
			want: &event.Event{
				Context: event.EventContextV1{
					Type:            "com.example.test",
					Source:          *sourceV1,
					DataSchema:      schemaV1,
					ID:              "ABC-123",
					Time:            &now,
					DataContentType: event.StringOfApplicationJSON(),
					Extensions: map[string]interface{}{
						"exbool":   true, // Boolean should be preserved
						"exint":    int32(42),
						"exstring": "exstring",
						// Since byte, url and time are encoded as string, the unmarshal should just convert them to string
						"exbinary": "AAECAw==",
						"exurl":    "http://example.com/source",
						"extime":   now.Format(time.RFC3339Nano),
					},
				}.AsV1(),
			},
		},
		"null attributes v1.0": {
			body: mustJsonMarshal(t, map[string]interface{}{
				"specversion":     "1.0",
				"datacontenttype": "application/json",
				"id":              "ABC-123",
				"time":            nil,
				"type":            "com.example.test",
				"exbool":          nil,
				"exint":           42,
				"exstring":        "exstring",
				"exbinary":        "AAECAw==",
				"exurl":           nil,
				"extime":          now.Format(time.RFC3339Nano),
				"dataschema":      nil,
				"source":          "http://example.com/source",
			}),
			want: &event.Event{
				Context: event.EventContextV1{
					Type:            "com.example.test",
					Source:          *sourceV1,
					ID:              "ABC-123",
					DataContentType: event.StringOfApplicationJSON(),
					Extensions: map[string]interface{}{
						"exint":    int32(42),
						"exstring": "exstring",
						// Since byte, url and time are encoded as string, the unmarshal should just convert them to string
						"exbinary": "AAECAw==",
						"extime":   now.Format(time.RFC3339Nano),
					},
				}.AsV1(),
			},
		},
		"null datacontenttype after specversion v1.0": {
			// mustJsonMarshal sorts the keys, which would put datacontenttype
			// before specversion, so the body is written out by hand.
			body: []byte(`{"specversion":"1.0","id":"ABC-123","type":"com.example.test","source":"http://example.com/source","datacontenttype":null,"data":{"a":42}}`),
			want: &event.Event{
				Context: event.EventContextV1{
					Type:   "com.example.test",
					Source: *sourceV1,
					ID:     "ABC-123",
				}.AsV1(),
				DataEncoded: []byte(`{"a":42}`),
			},
		},
		"null datacontenttype after specversion v0.3": {
			body: []byte(`{"specversion":"0.3","id":"ABC-123","type":"com.example.test","source":"http://example.com/source","datacontenttype":null,"data":{"a":42}}`),
			want: &event.Event{
				Context: event.EventContextV03{
					Type:   "com.example.test",
					Source: *source,
					ID:     "ABC-123",
				}.AsV03(),
				DataEncoded: []byte(`{"a":42}`),
			},
		},
		"empty datacontenttype before specversion v1.0": {
			// An empty datacontenttype is read as unset, wherever it appears.
			body: []byte(`{"datacontenttype":"","specversion":"1.0","id":"ABC-123","type":"com.example.test","source":"http://example.com/source","data":{"a":42}}`),
			want: &event.Event{
				Context: event.EventContextV1{
					Type:   "com.example.test",
					Source: *sourceV1,
					ID:     "ABC-123",
				}.AsV1(),
				DataEncoded: []byte(`{"a":42}`),
			},
		},
		"empty datacontenttype after specversion v1.0": {
			body: []byte(`{"specversion":"1.0","id":"ABC-123","type":"com.example.test","source":"http://example.com/source","datacontenttype":"","data":{"a":42}}`),
			want: &event.Event{
				Context: event.EventContextV1{
					Type:   "com.example.test",
					Source: *sourceV1,
					ID:     "ABC-123",
				}.AsV1(),
				DataEncoded: []byte(`{"a":42}`),
			},
		},
		"empty datacontenttype before specversion v0.3": {
			body: []byte(`{"datacontenttype":"","specversion":"0.3","id":"ABC-123","type":"com.example.test","source":"http://example.com/source","data":{"a":42}}`),
			want: &event.Event{
				Context: event.EventContextV03{
					Type:   "com.example.test",
					Source: *source,
					ID:     "ABC-123",
				}.AsV03(),
				DataEncoded: []byte(`{"a":42}`),
			},
		},
		"empty datacontenttype after specversion v0.3": {
			body: []byte(`{"specversion":"0.3","id":"ABC-123","type":"com.example.test","source":"http://example.com/source","datacontenttype":"","data":{"a":42}}`),
			want: &event.Event{
				Context: event.EventContextV03{
					Type:   "com.example.test",
					Source: *source,
					ID:     "ABC-123",
				}.AsV03(),
				DataEncoded: []byte(`{"a":42}`),
			},
		},
	}
	for n, tc := range testCases {
		t.Run(n, func(t *testing.T) {

			got := &event.Event{}
			err := json.Unmarshal(tc.body, got)

			if tc.wantErr != nil || err != nil {
				if diff := cmp.Diff(tc.wantErr, err); diff != "" {
					t.Errorf("unexpected error (-want, +got) = %v", diff)
				}
				return
			}

			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("unexpected event (-want, +got) = %v", diff)
			}
		})
	}
}

func TestUnmarshalWithOrdering(t *testing.T) {
	now := types.Timestamp{Time: time.Now().UTC()}
	sourceUrl, _ := url.Parse("http://example.com/source")
	sourceV1 := &types.URIRef{URL: *sourceUrl}

	schemaUrl, _ := url.Parse("http://example.com/schema")
	schemaV1 := &types.URI{URL: *schemaUrl}
	schemaV03 := &types.URIRef{URL: *schemaUrl}

	structData := DataExample{
		AnInt:   42,
		AString: "testing",
	}

	testCases := map[string]struct {
		body string
		want *event.Event
	}{
		"base64 json encoded data v1.0 with specversion -> datacontenttype -> data_base64": {
			body: new(orderedJsonObjectBuilder).Start().
				Add("specversion", "1.0").
				Add("datacontenttype", "application/json").
				Add("data_base64", base64.StdEncoding.EncodeToString([]byte(`{"hello":"world"}`))).
				Add("id", "ABC-123").
				Add("time", now.Format(time.RFC3339Nano)).
				Add("type", "com.example.test").
				Add("dataschema", "http://example.com/schema").
				Add("source", "http://example.com/source").
				End(),
			want: &event.Event{
				Context: event.EventContextV1{
					Type:            "com.example.test",
					Source:          *sourceV1,
					DataSchema:      schemaV1,
					ID:              "ABC-123",
					Time:            &now,
					DataContentType: event.StringOfApplicationJSON(),
				}.AsV1(),
				DataEncoded: mustJsonMarshal(t, map[string]interface{}{"hello": "world"}),
				DataBase64:  true,
			},
		},
		"base64 json encoded data v1.0 with specversion -> data_base64 -> datacontenttype": {
			body: new(orderedJsonObjectBuilder).Start().
				Add("specversion", "1.0").
				Add("data_base64", base64.StdEncoding.EncodeToString([]byte(`{"hello":"world"}`))).
				Add("datacontenttype", "application/json").
				Add("id", "ABC-123").
				Add("time", now.Format(time.RFC3339Nano)).
				Add("type", "com.example.test").
				Add("dataschema", "http://example.com/schema").
				Add("source", "http://example.com/source").
				End(),
			want: &event.Event{
				Context: event.EventContextV1{
					Type:            "com.example.test",
					Source:          *sourceV1,
					DataSchema:      schemaV1,
					ID:              "ABC-123",
					Time:            &now,
					DataContentType: event.StringOfApplicationJSON(),
				}.AsV1(),
				DataEncoded: mustJsonMarshal(t, map[string]interface{}{"hello": "world"}),
				DataBase64:  true,
			},
		},
		"base64 json encoded data v1.0 with data_base64 -> specversion -> datacontenttype": {
			body: new(orderedJsonObjectBuilder).Start().
				Add("id", "ABC-123").
				Add("time", now.Format(time.RFC3339Nano)).
				Add("type", "com.example.test").
				Add("dataschema", "http://example.com/schema").
				Add("source", "http://example.com/source").
				Add("data_base64", base64.StdEncoding.EncodeToString([]byte(`{"hello":"world"}`))).
				Add("specversion", "1.0").
				Add("datacontenttype", "application/json").
				End(),
			want: &event.Event{
				Context: event.EventContextV1{
					Type:            "com.example.test",
					Source:          *sourceV1,
					DataSchema:      schemaV1,
					ID:              "ABC-123",
					Time:            &now,
					DataContentType: event.StringOfApplicationJSON(),
				}.AsV1(),
				DataEncoded: mustJsonMarshal(t, map[string]interface{}{"hello": "world"}),
				DataBase64:  true,
			},
		},
		"base64 json encoded data v1.0 with data_base64 -> datacontenttype -> specversion": {
			body: new(orderedJsonObjectBuilder).Start().
				Add("id", "ABC-123").
				Add("time", now.Format(time.RFC3339Nano)).
				Add("type", "com.example.test").
				Add("dataschema", "http://example.com/schema").
				Add("source", "http://example.com/source").
				Add("data_base64", base64.StdEncoding.EncodeToString([]byte(`{"hello":"world"}`))).
				Add("datacontenttype", "application/json").
				Add("specversion", "1.0").
				End(),
			want: &event.Event{
				Context: event.EventContextV1{
					Type:            "com.example.test",
					Source:          *sourceV1,
					DataSchema:      schemaV1,
					ID:              "ABC-123",
					Time:            &now,
					DataContentType: event.StringOfApplicationJSON(),
				}.AsV1(),
				DataEncoded: mustJsonMarshal(t, map[string]interface{}{"hello": "world"}),
				DataBase64:  true,
			},
		},
		"struct json data v1.0 and datacontentencoding ext with data -> datacontenttype -> specversion": {
			body: new(orderedJsonObjectBuilder).Start().
				Add("id", "ABC-123").
				Add("time", now.Format(time.RFC3339Nano)).
				Add("type", "com.example.test").
				Add("dataschema", "http://example.com/schema").
				Add("source", "http://example.com/source").
				Add("data", structData).
				Add("datacontenttype", "application/json").
				Add("datacontentencoding", "base64").
				Add("specversion", "1.0").
				End(),
			want: &event.Event{
				Context: event.EventContextV1{
					Type:            "com.example.test",
					Source:          *sourceV1,
					DataSchema:      schemaV1,
					ID:              "ABC-123",
					Time:            &now,
					DataContentType: event.StringOfApplicationJSON(),
					Extensions: map[string]interface{}{
						"datacontentencoding": "base64",
					},
				}.AsV1(),
				DataEncoded: mustJsonMarshal(t, structData),
				DataBase64:  false,
			},
		},
		"struct json data v1.0 with specversion -> datacontenttype -> data": {
			body: new(orderedJsonObjectBuilder).Start().
				Add("specversion", "1.0").
				Add("id", "ABC-123").
				Add("time", now.Format(time.RFC3339Nano)).
				Add("type", "com.example.test").
				Add("dataschema", "http://example.com/schema").
				Add("source", "http://example.com/source").
				Add("datacontenttype", "application/json").
				Add("data", structData).
				End(),
			want: &event.Event{
				Context: event.EventContextV1{
					Type:            "com.example.test",
					Source:          *sourceV1,
					DataSchema:      schemaV1,
					ID:              "ABC-123",
					Time:            &now,
					DataContentType: event.StringOfApplicationJSON(),
				}.AsV1(),
				DataEncoded: mustJsonMarshal(t, structData),
				DataBase64:  false,
			},
		},
		"more than 16 attributes with struct data and specversion as last attribute": {
			body: new(orderedJsonObjectBuilder).Start().
				Add("id", "ABC-123").
				Add("time", now.Format(time.RFC3339Nano)).
				Add("type", "com.example.test").
				Add("dataschema", "http://example.com/schema").
				Add("source", "http://example.com/source").
				Add("data", structData).
				Add("subject", "sub").
				Add("datacontenttype", "application/json").
				Add("ext1", "ext1").
				Add("ext2", "ext2").
				Add("ext3", "ext3").
				Add("ext4", "ext4").
				Add("ext5", "ext5").
				Add("ext6", "ext6").
				Add("ext7", "ext7").
				Add("ext8", "ext8").
				Add("ext9", "ext9").
				Add("ext10", "ext10").
				Add("specversion", "1.0").
				End(),
			want: &event.Event{
				Context: event.EventContextV1{
					Type:            "com.example.test",
					Source:          *sourceV1,
					DataSchema:      schemaV1,
					ID:              "ABC-123",
					Subject:         strptr("sub"),
					Time:            &now,
					DataContentType: event.StringOfApplicationJSON(),
					Extensions: map[string]interface{}{
						"ext1":  "ext1",
						"ext2":  "ext2",
						"ext3":  "ext3",
						"ext4":  "ext4",
						"ext5":  "ext5",
						"ext6":  "ext6",
						"ext7":  "ext7",
						"ext8":  "ext8",
						"ext9":  "ext9",
						"ext10": "ext10",
					},
				}.AsV1(),
				DataEncoded: mustJsonMarshal(t, structData),
				DataBase64:  false,
			},
		},
		"more than 16 attributes with struct data and specversion as first attribute v1.0": {
			body: new(orderedJsonObjectBuilder).Start().
				Add("specversion", "1.0").
				Add("id", "ABC-123").
				Add("time", now.Format(time.RFC3339Nano)).
				Add("type", "com.example.test").
				Add("dataschema", "http://example.com/schema").
				Add("source", "http://example.com/source").
				Add("datacontenttype", "application/json").
				Add("data", structData).
				Add("subject", "sub").
				Add("ext1", "ext1").
				Add("ext2", "ext2").
				Add("ext3", "ext3").
				Add("ext4", "ext4").
				Add("ext5", "ext5").
				Add("ext6", "ext6").
				Add("ext7", "ext7").
				Add("ext8", "ext8").
				Add("ext9", "ext9").
				Add("ext10", "ext10").
				End(),
			want: &event.Event{
				Context: event.EventContextV1{
					Type:            "com.example.test",
					Source:          *sourceV1,
					DataSchema:      schemaV1,
					ID:              "ABC-123",
					Subject:         strptr("sub"),
					Time:            &now,
					DataContentType: event.StringOfApplicationJSON(),
					Extensions: map[string]interface{}{
						"ext1":  "ext1",
						"ext2":  "ext2",
						"ext3":  "ext3",
						"ext4":  "ext4",
						"ext5":  "ext5",
						"ext6":  "ext6",
						"ext7":  "ext7",
						"ext8":  "ext8",
						"ext9":  "ext9",
						"ext10": "ext10",
					},
				}.AsV1(),
				DataEncoded: mustJsonMarshal(t, structData),
				DataBase64:  false,
			},
		},
		"more than 16 attributes with struct data and specversion as first attribute v0.3": {
			body: new(orderedJsonObjectBuilder).Start().
				Add("specversion", "0.3").
				Add("id", "ABC-123").
				Add("time", now.Format(time.RFC3339Nano)).
				Add("type", "com.example.test").
				Add("schemaurl", "http://example.com/schema").
				Add("source", "http://example.com/source").
				Add("datacontenttype", "application/json").
				Add("data", structData).
				Add("subject", "sub").
				Add("ext1", "ext1").
				Add("ext2", "ext2").
				Add("ext3", "ext3").
				Add("ext4", "ext4").
				Add("ext5", "ext5").
				Add("ext6", "ext6").
				Add("ext7", "ext7").
				Add("ext8", "ext8").
				Add("ext9", "ext9").
				Add("ext10", "ext10").
				End(),
			want: &event.Event{
				Context: event.EventContextV03{
					Type:            "com.example.test",
					Source:          *sourceV1,
					SchemaURL:       schemaV03,
					ID:              "ABC-123",
					Subject:         strptr("sub"),
					Time:            &now,
					DataContentType: event.StringOfApplicationJSON(),
					Extensions: map[string]interface{}{
						"ext1":  "ext1",
						"ext2":  "ext2",
						"ext3":  "ext3",
						"ext4":  "ext4",
						"ext5":  "ext5",
						"ext6":  "ext6",
						"ext7":  "ext7",
						"ext8":  "ext8",
						"ext9":  "ext9",
						"ext10": "ext10",
					},
				}.AsV03(),
				DataEncoded: mustJsonMarshal(t, structData),
				DataBase64:  false,
			},
		},
		"base64 json encoded data v0.3 with specversion -> datacontenttype -> datacontentencoding -> data": {
			body: new(orderedJsonObjectBuilder).Start().
				Add("specversion", "0.3").
				Add("datacontenttype", "application/json").
				Add("datacontentencoding", "base64").
				Add("data", base64.StdEncoding.EncodeToString([]byte(`{"hello":"world"}`))).
				Add("id", "ABC-123").
				Add("time", now.Format(time.RFC3339Nano)).
				Add("type", "com.example.test").
				Add("source", "http://example.com/source").
				End(),
			want: &event.Event{
				Context: event.EventContextV03{
					Type:                "com.example.test",
					Source:              *sourceV1,
					ID:                  "ABC-123",
					Time:                &now,
					DataContentEncoding: strptr(event.Base64),
					DataContentType:     event.StringOfApplicationJSON(),
				}.AsV03(),
				DataEncoded: mustJsonMarshal(t, map[string]interface{}{"hello": "world"}),
				DataBase64:  true,
			},
		},
		"null datacontentencoding v0.3 with specversion -> datacontentencoding": {
			body: new(orderedJsonObjectBuilder).Start().
				Add("specversion", "0.3").
				Add("datacontentencoding", nil).
				Add("id", "ABC-123").
				Add("type", "com.example.test").
				Add("source", "http://example.com/source").
				End(),
			want: &event.Event{
				Context: event.EventContextV03{
					Type:   "com.example.test",
					Source: *sourceV1,
					ID:     "ABC-123",
				}.AsV03(),
			},
		},
		"null datacontentencoding v0.3 with datacontentencoding -> specversion": {
			body: new(orderedJsonObjectBuilder).Start().
				Add("datacontentencoding", nil).
				Add("specversion", "0.3").
				Add("id", "ABC-123").
				Add("type", "com.example.test").
				Add("source", "http://example.com/source").
				End(),
			want: &event.Event{
				Context: event.EventContextV03{
					Type:   "com.example.test",
					Source: *sourceV1,
					ID:     "ABC-123",
				}.AsV03(),
			},
		},
		"base64 json encoded data v0.3 with specversion -> datacontenttype -> data -> datacontentencoding": {
			body: new(orderedJsonObjectBuilder).Start().
				Add("specversion", "0.3").
				Add("datacontenttype", "application/json").
				Add("data", base64.StdEncoding.EncodeToString([]byte(`{"hello":"world"}`))).
				Add("datacontentencoding", "base64").
				Add("id", "ABC-123").
				Add("time", now.Format(time.RFC3339Nano)).
				Add("type", "com.example.test").
				Add("source", "http://example.com/source").
				End(),
			want: &event.Event{
				Context: event.EventContextV03{
					Type:                "com.example.test",
					Source:              *sourceV1,
					ID:                  "ABC-123",
					Time:                &now,
					DataContentEncoding: strptr(event.Base64),
					DataContentType:     event.StringOfApplicationJSON(),
				}.AsV03(),
				DataEncoded: mustJsonMarshal(t, map[string]interface{}{"hello": "world"}),
				DataBase64:  true,
			},
		},
		"base64 json encoded data v0.3 with datacontenttype -> data -> specversion -> datacontentencoding": {
			body: new(orderedJsonObjectBuilder).Start().
				Add("id", "ABC-123").
				Add("time", now.Format(time.RFC3339Nano)).
				Add("type", "com.example.test").
				Add("source", "http://example.com/source").
				Add("datacontenttype", "application/json").
				Add("data", base64.StdEncoding.EncodeToString([]byte(`{"hello":"world"}`))).
				Add("specversion", "0.3").
				Add("datacontentencoding", "base64").
				End(),
			want: &event.Event{
				Context: event.EventContextV03{
					Type:                "com.example.test",
					Source:              *sourceV1,
					ID:                  "ABC-123",
					Time:                &now,
					DataContentEncoding: strptr(event.Base64),
					DataContentType:     event.StringOfApplicationJSON(),
				}.AsV03(),
				DataEncoded: mustJsonMarshal(t, map[string]interface{}{"hello": "world"}),
				DataBase64:  true,
			},
		},
		"base64 json encoded data v0.3 with datacontenttype -> data -> datacontentencoding -> specversion": {
			body: new(orderedJsonObjectBuilder).Start().
				Add("id", "ABC-123").
				Add("time", now.Format(time.RFC3339Nano)).
				Add("type", "com.example.test").
				Add("source", "http://example.com/source").
				Add("datacontenttype", "application/json").
				Add("data", base64.StdEncoding.EncodeToString([]byte(`{"hello":"world"}`))).
				Add("datacontentencoding", "base64").
				Add("subject", "sub").
				Add("specversion", "0.3").
				End(),
			want: &event.Event{
				Context: event.EventContextV03{
					Type:                "com.example.test",
					Source:              *sourceV1,
					ID:                  "ABC-123",
					Time:                &now,
					DataContentEncoding: strptr(event.Base64),
					Subject:             strptr("sub"),
					DataContentType:     event.StringOfApplicationJSON(),
				}.AsV03(),
				DataEncoded: mustJsonMarshal(t, map[string]interface{}{"hello": "world"}),
				DataBase64:  true,
			},
		},
		"base64 json encoded data v0.3 with data -> datacontenttype -> specversion -> datacontentencoding": {
			body: new(orderedJsonObjectBuilder).Start().
				Add("data", base64.StdEncoding.EncodeToString([]byte(`{"hello":"world"}`))).
				Add("id", "ABC-123").
				Add("time", now.Format(time.RFC3339Nano)).
				Add("type", "com.example.test").
				Add("source", "http://example.com/source").
				Add("datacontenttype", "application/json").
				Add("specversion", "0.3").
				Add("datacontentencoding", "base64").
				End(),
			want: &event.Event{
				Context: event.EventContextV03{
					Type:                "com.example.test",
					Source:              *sourceV1,
					ID:                  "ABC-123",
					Time:                &now,
					DataContentEncoding: strptr(event.Base64),
					DataContentType:     event.StringOfApplicationJSON(),
				}.AsV03(),
				DataEncoded: mustJsonMarshal(t, map[string]interface{}{"hello": "world"}),
				DataBase64:  true,
			},
		},
		"base64 json encoded data v0.3 with data/data_base64": {
			body: new(orderedJsonObjectBuilder).Start().
				Add("data_base64", "foo").
				Add("data", base64.StdEncoding.EncodeToString([]byte(`{"hello":"world"}`))).
				Add("id", "ABC-123").
				Add("time", now.Format(time.RFC3339Nano)).
				Add("type", "com.example.test").
				Add("source", "http://example.com/source").
				Add("datacontenttype", "application/json").
				Add("specversion", "0.3").
				Add("datacontentencoding", "base64").
				End(),
			want: &event.Event{
				Context: event.EventContextV03{
					Type:                "com.example.test",
					Source:              *sourceV1,
					ID:                  "ABC-123",
					Time:                &now,
					DataContentEncoding: strptr(event.Base64),
					DataContentType:     event.StringOfApplicationJSON(),
					Extensions: map[string]interface{}{
						"data_base64": "foo",
					},
				}.AsV03(),
				DataEncoded: mustJsonMarshal(t, map[string]interface{}{"hello": "world"}),
				DataBase64:  true,
			},
		},
		"struct json data v0.3 with with data/data_base64": {
			body: new(orderedJsonObjectBuilder).Start().
				Add("data_base64", "foo").
				Add("data", structData).
				Add("id", "ABC-123").
				Add("time", now.Format(time.RFC3339Nano)).
				Add("type", "com.example.test").
				Add("source", "http://example.com/source").
				Add("datacontenttype", "application/json").
				Add("specversion", "0.3").
				End(),
			want: &event.Event{
				Context: event.EventContextV03{
					Type:            "com.example.test",
					Source:          *sourceV1,
					ID:              "ABC-123",
					Time:            &now,
					DataContentType: event.StringOfApplicationJSON(),
					Extensions: map[string]interface{}{
						"data_base64": "foo",
					},
				}.AsV03(),
				DataEncoded: mustJsonMarshal(t, structData),
				DataBase64:  false,
			},
		},
		"xml data v1.0": {
			body: new(orderedJsonObjectBuilder).Start().
				Add("specversion", "1.0").
				Add("datacontenttype", event.ApplicationXML).
				Add("data", string(mustEncodeWithDataCodec(t, event.ApplicationXML, XMLDataExample{AnInt: 5, AString: "aaa"}))).
				Add("id", "ABC-123").
				Add("time", now.Format(time.RFC3339Nano)).
				Add("type", "com.example.test").
				Add("dataschema", "http://example.com/schema").
				Add("source", "http://example.com/source").
				End(),
			want: &event.Event{
				Context: event.EventContextV1{
					Type:            "com.example.test",
					Source:          *sourceV1,
					DataSchema:      schemaV1,
					ID:              "ABC-123",
					Time:            &now,
					DataContentType: event.StringOfApplicationXML(),
				}.AsV1(),
				DataBase64:  false,
				DataEncoded: mustEncodeWithDataCodec(t, event.ApplicationXML, &XMLDataExample{AnInt: 5, AString: "aaa"}),
			},
		},
	}
	for n, tc := range testCases {
		t.Run(n, func(t *testing.T) {

			got := &event.Event{}
			err := json.Unmarshal([]byte(tc.body), got)

			require.NoError(t, err)

			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("unexpected event (-want, +got) = %v", diff)
			}
		})
	}
}

func TestUnmarshalWithOrderingError(t *testing.T) {
	testCases := map[string]string{
		"double specversion": new(orderedJsonObjectBuilder).Start().
			Add("specversion", "1.0").
			Add("specversion", "1.0.1").
			Add("id", "ABC-123").
			Add("type", "com.example.test").
			Add("dataschema", "http://example.com/schema").
			Add("source", "http://example.com/source").
			End(),
		"wrong specversion": new(orderedJsonObjectBuilder).Start().
			Add("specversion", "9000.1").
			Add("id", "ABC-123").
			Add("type", "com.example.test").
			Add("dataschema", "http://example.com/schema").
			Add("source", "http://example.com/source").
			End(),
		"no specversion": new(orderedJsonObjectBuilder).Start().
			Add("id", "ABC-123").
			Add("type", "com.example.test").
			Add("dataschema", "http://example.com/schema").
			Add("source", "http://example.com/source").
			End(),
		"wrong time": new(orderedJsonObjectBuilder).Start().
			Add("specversion", "1.0").
			Add("id", "ABC-123").
			Add("time", "afsa").
			Add("type", "com.example.test").
			Add("dataschema", "http://example.com/schema").
			Add("source", "http://example.com/source").
			End(),
		"unparseable dataschema, specversion first": new(orderedJsonObjectBuilder).Start().
			Add("specversion", "1.0").
			Add("id", "ABC-123").
			Add("type", "com.example.test").
			Add("source", "http://example.com/source").
			Add("dataschema", "http://[bad").
			End(),
		"unparseable dataschema, specversion last": new(orderedJsonObjectBuilder).Start().
			Add("id", "ABC-123").
			Add("type", "com.example.test").
			Add("source", "http://example.com/source").
			Add("dataschema", "http://[bad").
			Add("specversion", "1.0").
			End(),
		"unparseable schemaurl, specversion first": new(orderedJsonObjectBuilder).Start().
			Add("specversion", "0.3").
			Add("id", "ABC-123").
			Add("type", "com.example.test").
			Add("source", "http://example.com/source").
			Add("schemaurl", "http://[bad").
			End(),
		"unparseable schemaurl, specversion last": new(orderedJsonObjectBuilder).Start().
			Add("id", "ABC-123").
			Add("type", "com.example.test").
			Add("source", "http://example.com/source").
			Add("schemaurl", "http://[bad").
			Add("specversion", "0.3").
			End(),
		"invalid datacontentencoding with specversion -> datacontentencoding": new(orderedJsonObjectBuilder).Start().
			Add("id", "ABC-123").
			Add("type", "com.example.test").
			Add("source", "http://example.com/source").
			Add("datacontenttype", "application/json").
			Add("data", base64.StdEncoding.EncodeToString([]byte(`{"hello":"world"}`))).
			Add("datacontentencoding", "base54").
			Add("specversion", "0.3").
			End(),
		"invalid datacontentencoding": new(orderedJsonObjectBuilder).Start().
			Add("specversion", "0.3").
			Add("id", "ABC-123").
			Add("type", "com.example.test").
			Add("source", "http://example.com/source").
			Add("datacontenttype", "application/json").
			Add("data", base64.StdEncoding.EncodeToString([]byte(`{"hello":"world"}`))).
			Add("datacontentencoding", "base54").
			End(),
		// Regression test for a panic (slice bounds out of range [1:0]) when
		// data_base64 is a non-string JSON token, e.g. the number 0, instead
		// of a quoted base64 string. Ordered before specversion so the raw
		// token is cached and processed by consumeDataAsBytes.
		"non-string data_base64 with data_base64 -> specversion": new(orderedJsonObjectBuilder).Start().
			Add("data_base64", 0).
			Add("specversion", "1.0").
			Add("id", "ABC-123").
			Add("type", "com.example.test").
			Add("source", "http://example.com/source").
			End(),
		// Regression test for a nil-pointer dereference panic when
		// datacontentencoding is the empty string and is cached before
		// specversion is seen. toStrPtr("") returns (nil, nil), and the
		// cached-field branch in ReadJson used to dereference that nil
		// pointer directly.
		"empty datacontentencoding with datacontentencoding -> specversion": new(orderedJsonObjectBuilder).Start().
			Add("datacontentencoding", "").
			Add("specversion", "0.3").
			Add("id", "ABC-123").
			Add("type", "com.example.test").
			Add("source", "http://example.com/source").
			End(),
		// Same regression, but with specversion first and no datacontenttype,
		// so the raw token is captured via iterator.SkipAndReturnBytes()
		// and still routed through consumeDataAsBytes.
		"non-string data_base64 with specversion -> data_base64": new(orderedJsonObjectBuilder).Start().
			Add("specversion", "1.0").
			Add("id", "ABC-123").
			Add("type", "com.example.test").
			Add("source", "http://example.com/source").
			Add("data_base64", 0).
			End(),
	}
	for n, tc := range testCases {
		t.Run(n, func(t *testing.T) {

			got := &event.Event{}
			var err error
			require.NotPanics(t, func() {
				err = json.Unmarshal([]byte(tc), got)
			})

			require.Error(t, err)
		})
	}
}

// The error names the reason, whichever of the two read paths handles the field.
func TestUnmarshalInvalidURIError(t *testing.T) {
	const reason = ` (http://[bad): parse "http://[bad": missing ']' in host`
	testCases := map[string]struct {
		json    string
		wantErr string
	}{
		"source":               {`{"specversion":"1.0","id":"1","type":"t","source":"http://[bad"}`, "cannot parse uri ref" + reason},
		"dataschema":           {`{"specversion":"1.0","id":"1","type":"t","source":"/s","dataschema":"http://[bad"}`, "cannot parse uri" + reason},
		"dataschema, buffered": {`{"dataschema":"http://[bad","id":"1","type":"t","source":"/s","specversion":"1.0"}`, "cannot parse uri" + reason},
		"schemaurl":            {`{"specversion":"0.3","id":"1","type":"t","source":"/s","schemaurl":"http://[bad"}`, "cannot parse uri ref" + reason},
		"schemaurl, buffered":  {`{"schemaurl":"http://[bad","id":"1","type":"t","source":"/s","specversion":"0.3"}`, "cannot parse uri ref" + reason},
		"empty dataschema":     {`{"specversion":"1.0","id":"1","type":"t","source":"/s","dataschema":""}`, ""},
		"null dataschema":      {`{"specversion":"1.0","id":"1","type":"t","source":"/s","dataschema":null}`, ""},
	}
	for n, tc := range testCases {
		t.Run(n, func(t *testing.T) {
			err := (&event.Event{}).UnmarshalJSON([]byte(tc.json))
			if tc.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorContains(t, err, tc.wantErr)
		})
	}
}

func TestCloudEventUnmarshalling_invalidOrdering(t *testing.T) {
	// Order should not matter.
	{
		structuredEventWithDataAfterDataContentType := `{
			"specversion": "1.0",
			"datacontenttype": "application",
			"id": "test123",
			"source": "/test/source",
			"type": "test.event.type",
			"time": "2021-07-21T01:00:59.365Z",
			"data": {
				"test": "test"
			}
		}`

		e := &event.Event{}
		err := e.UnmarshalJSON([]byte(structuredEventWithDataAfterDataContentType))
		t.Logf("err1, %v", err)
		assert.NotNil(t, err)
		assert.Empty(t, e.Data())
	}
	{
		structuredEventWithDataBeforeDataContentType := `{
			"specversion": "1.0",
			"data": {
				"test": "test"
			},
			"datacontenttype": "application",
			"id": "test123",
			"source": "/test/source",
			"type": "test.event.type",
			"time": "2021-07-21T01:00:59.365Z"
		}`

		e := &event.Event{}
		err := e.UnmarshalJSON([]byte(structuredEventWithDataBeforeDataContentType))
		t.Logf("err2, %v", err)
		assert.NotNil(t, err)
		assert.Empty(t, e.Data())
	}
}

// This is a little hack we need to create a json ordered.
// This makes the bench reproducible for unmarshal
type orderedJsonObjectBuilder strings.Builder

func (b *orderedJsonObjectBuilder) Start() *orderedJsonObjectBuilder {
	(*strings.Builder)(b).WriteRune('{')

	return b
}

func (b *orderedJsonObjectBuilder) Add(key string, value interface{}) *orderedJsonObjectBuilder {
	(*strings.Builder)(b).WriteRune('"')
	(*strings.Builder)(b).WriteString(key)
	(*strings.Builder)(b).WriteString("\":")

	v, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	(*strings.Builder)(b).Write(v)
	(*strings.Builder)(b).WriteRune(',')

	return b
}

func (b *orderedJsonObjectBuilder) End() string {
	str := (*strings.Builder)(b).String()
	return str[0:len(str)-1] + "}"
}
