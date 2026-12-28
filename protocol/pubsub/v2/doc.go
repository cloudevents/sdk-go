/*
 Copyright 2021 The CloudEvents Authors
 SPDX-License-Identifier: Apache-2.0
*/

/*
Package pubsub implements a Pub/Sub binding using google.cloud.com/go/pubsub module

PubSub Messages can be modified beyond what CloudEvents cover by using `WithOrderingKey`
or `WithCustomAttributes`. See function docs for more details.

In binary mode, the reader uses content-type for the event data's media type.
It skips empty values, falling back to ce-datacontenttype and then to legacy
Content-Type. If none of these keys has a value, ReadBinary also accepts
mixed-case names such as ce-DataContentType for backward compatibility.
GetAttribute checks only the three exact keys.
The writer sets ce-datacontenttype and keeps Content-Type for backward
compatibility. Use ce-datacontenttype when filtering binary-mode events by
data content type.

In structured mode, the writer sets content-type to the event format's media
type (application/cloudevents+json for JSON). For compatibility with older
readers, it preserves an existing Content-Type attribute only if its value
matches that media type exactly. The datacontenttype property in the JSON
envelope describes the event data's media type. The Google Cloud Pub/Sub
binding allows this value to be duplicated in a ce-datacontenttype attribute,
but filters cannot rely on that attribute being present in structured mode.

For encoding detection, content-type takes precedence even when empty.
Legacy Content-Type is used only if content-type is absent. A known CloudEvents
event format selects structured mode even when ce-specversion is also present.
*/
package pubsub
