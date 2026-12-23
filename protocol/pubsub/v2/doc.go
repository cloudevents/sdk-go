/*
 Copyright 2021 The CloudEvents Authors
 SPDX-License-Identifier: Apache-2.0
*/

/*
Package pubsub implements a Pub/Sub binding using google.cloud.com/go/pubsub module

PubSub Messages can be modified beyond what CloudEvents cover by using `WithOrderingKey`
or `WithCustomAttributes`. See function docs for more details.

In binary mode, content-type and ce-datacontenttype both describe the event data's
media type. If both are present, their values must match exactly; ReadBinary
rejects conflicting values. When reading, legacy Content-Type is used only when
neither is present. Binary messages are written with ce-datacontenttype and, for
backward compatibility with existing consumers, Content-Type. Use
ce-datacontenttype when filtering binary-mode events by data content type.

In structured mode, the writer sets content-type to the event format's media
type (application/cloudevents+json for JSON). For compatibility with older
readers, it preserves an existing Content-Type attribute only if its value
matches that media type exactly. The datacontenttype property in the JSON
envelope describes the event data's media type. The Google Cloud Pub/Sub
binding allows this value to be duplicated in a ce-datacontenttype attribute,
but filters cannot rely on that attribute being present in structured mode.

When reading messages, content-type determines the encoding. If it is absent,
legacy Content-Type is used instead. A known CloudEvents event format selects
structured mode even when ce-specversion is also present.
*/
package pubsub
