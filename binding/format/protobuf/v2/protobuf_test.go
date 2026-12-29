/*
 Copyright 2021 The CloudEvents Authors
 SPDX-License-Identifier: Apache-2.0
*/

package format_test

import (
	"encoding/json"
	"net/url"
	"reflect"
	"testing"
	stdtime "time"

	"github.com/stretchr/testify/require"

	cloudevents "github.com/cloudevents/sdk-go/v2"
	"github.com/cloudevents/sdk-go/v2/event"
	"github.com/cloudevents/sdk-go/v2/types"

	format "github.com/cloudevents/sdk-go/binding/format/protobuf/v2"
	"github.com/cloudevents/sdk-go/binding/format/protobuf/v2/pb"
)

func TestProtobufFormatWithoutProtobufCodec(t *testing.T) {
	require := require.New(t)
	const test = "test"
	e := event.New()
	e.SetID(test)
	e.SetTime(stdtime.Date(2021, 1, 1, 1, 1, 1, 1, stdtime.UTC))
	e.SetExtension(test, test)
	e.SetExtension("int", 1)
	e.SetExtension("bool", true)
	e.SetExtension("URI", &url.URL{
		Host: "test-uri",
	})
	e.SetExtension("URIRef", types.URIRef{URL: url.URL{
		Host: "test-uriref",
	}})
	e.SetExtension("bytes", []byte(test))
	e.SetExtension("timestamp", stdtime.Date(2021, 2, 1, 1, 1, 1, 1, stdtime.UTC))
	e.SetSubject(test)
	e.SetSource(test)
	e.SetType(test)
	e.SetDataSchema(test)
	require.NoError(e.SetData(event.ApplicationJSON, "foo"))

	b, err := format.Protobuf.Marshal(&e)
	require.NoError(err)
	var e2 event.Event
	require.NoError(format.Protobuf.Unmarshal(b, &e2))
	require.Equal(e, e2)
}

func TestProtobufFormatWithProtobufCodec(t *testing.T) {
	require := require.New(t)
	const test = "test"
	e := event.New()
	e.SetID(test)
	e.SetTime(stdtime.Date(2021, 1, 1, 1, 1, 1, 1, stdtime.UTC))
	e.SetExtension(test, test)
	e.SetExtension("int", 1)
	e.SetExtension("bool", true)
	e.SetExtension("URI", &url.URL{
		Host: "test-uri",
	})
	e.SetExtension("URIRef", types.URIRef{URL: url.URL{
		Host: "test-uriref",
	}})
	e.SetExtension("bytes", []byte(test))
	e.SetExtension("timestamp", stdtime.Date(2021, 2, 1, 1, 1, 1, 1, stdtime.UTC))
	e.SetSubject(test)
	e.SetSource(test)
	e.SetType(test)
	e.SetDataSchema(test)

	// Using the CloudEventAttributeValue because it is convenient and is an
	// independent protobuf message. Any protobuf message would work but this
	// one is already generated and included in the source.
	payload := &pb.CloudEventAttributeValue{
		Attr: &pb.CloudEventAttributeValue_CeBoolean{
			CeBoolean: true,
		},
	}
	require.NoError(e.SetData(format.ContentTypeProtobuf, payload))

	b, err := format.Protobuf.Marshal(&e)
	require.NoError(err)
	var e2 event.Event
	require.NoError(format.Protobuf.Unmarshal(b, &e2))
	require.Equal(e, e2)

	payload2 := &pb.CloudEventAttributeValue{}
	require.NoError(e2.DataAs(payload2))
	require.True(payload2.GetCeBoolean())
}

func TestProtobufFormatWithoutDataDoesNotCreateInvalidJSON(t *testing.T) {
	require := require.New(t)

	e := event.New()
	e.SetID("id")
	e.SetSource("source")
	e.SetType("type")
	e.SetDataContentType(event.ApplicationJSON)

	b, err := format.Protobuf.Marshal(&e)
	require.NoError(err)

	var e2 event.Event
	require.NoError(format.Protobuf.Unmarshal(b, &e2))
	require.Nil(e2.DataEncoded)

	jsonData, err := e2.MarshalJSON()
	require.NoError(err)
	require.JSONEq(`{
		"specversion":"1.0",
		"id":"id",
		"source":"source",
		"type":"type",
		"datacontenttype":"application/json"
	}`, string(jsonData))

	var out event.Event
	require.NoError(json.Unmarshal(jsonData, &out))
}

func TestFromProto(t *testing.T) {
	tests := []struct {
		name    string
		proto   *pb.CloudEvent
		want    *event.Event
		wantErr bool
	}{{
		name: "happy binary json",
		proto: &pb.CloudEvent{
			SpecVersion: "1.0",
			Id:          "abc-123",
			Source:      "/source",
			Type:        "some.type",
			Attributes: map[string]*pb.CloudEventAttributeValue{
				"datacontenttype": {Attr: &pb.CloudEventAttributeValue_CeString{CeString: "application/json"}},
				"dataschema":      {Attr: &pb.CloudEventAttributeValue_CeUri{CeUri: "https://example-data-schema.com"}},
				"extra1":          {Attr: &pb.CloudEventAttributeValue_CeString{CeString: "extra1 value"}},
				"extra2":          {Attr: &pb.CloudEventAttributeValue_CeInteger{CeInteger: 2}},
				"extra3":          {Attr: &pb.CloudEventAttributeValue_CeBoolean{CeBoolean: true}},
				"extra4":          {Attr: &pb.CloudEventAttributeValue_CeUri{CeUri: "https://example.com"}},
			},
			Data: &pb.CloudEvent_BinaryData{
				BinaryData: []byte(`{"unit":"test"}`),
			},
		},
		want: func() *event.Event {
			out := event.New(cloudevents.VersionV1)
			out.SetID("abc-123")
			out.SetSource("/source")
			out.SetType("some.type")
			_ = out.SetData("application/json", map[string]interface{}{"unit": "test"})
			out.SetDataSchema("https://example-data-schema.com")
			out.SetExtension("extra1", "extra1 value")
			out.SetExtension("extra2", 2)
			out.SetExtension("extra3", true)
			out.SetExtension("extra4", url.URL{Scheme: "https", Host: "example.com"})
			return &out
		}(),
		wantErr: false,
	}, {
		name: "happy text",
		proto: &pb.CloudEvent{
			SpecVersion: "1.0",
			Id:          "abc-123",
			Source:      "/source",
			Type:        "some.type",
			Attributes: map[string]*pb.CloudEventAttributeValue{
				"datacontenttype": {Attr: &pb.CloudEventAttributeValue_CeString{CeString: "text/plain"}},
				"dataschema":      {Attr: &pb.CloudEventAttributeValue_CeUri{CeUri: "https://example-data-schema.com"}},
				"extra1":          {Attr: &pb.CloudEventAttributeValue_CeString{CeString: "extra1 value"}},
				"extra2":          {Attr: &pb.CloudEventAttributeValue_CeInteger{CeInteger: 2}},
				"extra3":          {Attr: &pb.CloudEventAttributeValue_CeBoolean{CeBoolean: true}},
				"extra4":          {Attr: &pb.CloudEventAttributeValue_CeUri{CeUri: "https://example.com"}},
			},
			Data: &pb.CloudEvent_TextData{
				TextData: `this is some text with a "quote"`,
			},
		},
		want: func() *event.Event {
			out := event.New(cloudevents.VersionV1)
			out.SetID("abc-123")
			out.SetSource("/source")
			out.SetType("some.type")
			_ = out.SetData("text/plain", `this is some text with a "quote"`)
			out.SetDataSchema("https://example-data-schema.com")
			out.SetExtension("extra1", "extra1 value")
			out.SetExtension("extra2", 2)
			out.SetExtension("extra3", true)
			out.SetExtension("extra4", url.URL{Scheme: "https", Host: "example.com"})
			return &out
		}(),
		wantErr: false,
	}, {
		name: "happy json as text",
		proto: &pb.CloudEvent{
			SpecVersion: "1.0",
			Id:          "abc-123",
			Source:      "/source",
			Type:        "some.type",
			Attributes: map[string]*pb.CloudEventAttributeValue{
				"datacontenttype": {Attr: &pb.CloudEventAttributeValue_CeString{CeString: "application/json"}},
				"dataschema":      {Attr: &pb.CloudEventAttributeValue_CeUri{CeUri: "https://example-data-schema.com"}},
				"extra1":          {Attr: &pb.CloudEventAttributeValue_CeString{CeString: "extra1 value"}},
				"extra2":          {Attr: &pb.CloudEventAttributeValue_CeInteger{CeInteger: 2}},
				"extra3":          {Attr: &pb.CloudEventAttributeValue_CeBoolean{CeBoolean: true}},
				"extra4":          {Attr: &pb.CloudEventAttributeValue_CeUri{CeUri: "https://example.com"}},
			},
			Data: &pb.CloudEvent_TextData{
				TextData: `{"unit":"test"}`,
			},
		},
		want: func() *event.Event {
			out := event.New(cloudevents.VersionV1)
			out.SetID("abc-123")
			out.SetSource("/source")
			out.SetType("some.type")
			_ = out.SetData("application/json", `{"unit":"test"}`)
			out.SetDataSchema("https://example-data-schema.com")
			out.SetExtension("extra1", "extra1 value")
			out.SetExtension("extra2", 2)
			out.SetExtension("extra3", true)
			out.SetExtension("extra4", url.URL{Scheme: "https", Host: "example.com"})
			return &out
		}(),
		wantErr: false,
	},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := format.FromProto(tt.proto)
			if (err != nil) != tt.wantErr {
				t.Errorf("FromProto() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("FromProto() got = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFromProtoTextData(t *testing.T) {
	tests := []struct {
		contentType string
		text        string
		want        string
	}{
		{contentType: "text/plain", text: "hello", want: "hello"},
		{contentType: "text/plain; charset=utf-8", text: "hello", want: "hello"},
		{contentType: "text/csv", text: "id,name\n1,a\n", want: "id,name\n1,a\n"},
		{contentType: "text/html", text: "<p>hello</p>", want: "<p>hello</p>"},
		{contentType: "application/yaml", text: "id: 1\n", want: "id: 1\n"},
		{contentType: "text/xml", text: "<note>hello</note>", want: "<note>hello</note>"},
		{contentType: "application/xml", text: "<note>hello</note>", want: "<note>hello</note>"},
		{contentType: "application/atom+xml; charset=utf-8", text: "<feed/>", want: "<feed/>"},
		{contentType: "text/csv", text: "", want: ""},
		// For JSON the text is the value of a JSON string.
		{contentType: "application/json", text: "hello", want: `"hello"`},
		{contentType: "application/vnd.example+json", text: "hello", want: `"hello"`},
		{contentType: "", text: "hello", want: `"hello"`},
	}
	for _, tt := range tests {
		t.Run(tt.contentType, func(t *testing.T) {
			attributes := map[string]*pb.CloudEventAttributeValue{}
			if tt.contentType != "" {
				attributes["datacontenttype"] = &pb.CloudEventAttributeValue{
					Attr: &pb.CloudEventAttributeValue_CeString{CeString: tt.contentType},
				}
			}
			got, err := format.FromProto(&pb.CloudEvent{
				SpecVersion: "1.0",
				Id:          "abc-123",
				Source:      "/source",
				Type:        "some.type",
				Attributes:  attributes,
				Data:        &pb.CloudEvent_TextData{TextData: tt.text},
			})
			require.NoError(t, err)
			require.NoError(t, got.Validate())
			require.Equal(t, tt.contentType, got.DataContentType())
			require.Equal(t, tt.want, string(got.Data()))
		})
	}
}

func TestFromProtoXMLTextDataAs(t *testing.T) {
	type note struct {
		Text string `xml:",chardata"`
	}
	got, err := format.FromProto(&pb.CloudEvent{
		SpecVersion: "1.0",
		Id:          "abc-123",
		Source:      "/source",
		Type:        "some.type",
		Attributes: map[string]*pb.CloudEventAttributeValue{
			"datacontenttype": {Attr: &pb.CloudEventAttributeValue_CeString{CeString: "application/xml"}},
		},
		Data: &pb.CloudEvent_TextData{TextData: "<note>hello</note>"},
	})
	require.NoError(t, err)

	var data note
	require.NoError(t, got.DataAs(&data))
	require.Equal(t, note{Text: "hello"}, data)
}
