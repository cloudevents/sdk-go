/*
 Copyright 2026 The CloudEvents Authors
 SPDX-License-Identifier: Apache-2.0
*/

package utils

import (
	"net/url"
	"testing"

	cloudevents "github.com/cloudevents/sdk-go/v2"
	"github.com/cloudevents/sdk-go/v2/types"
)

func TestGetAttributeURIExtensions(t *testing.T) {
	u, err := url.Parse("https://example.com/path?q=1")
	if err != nil {
		t.Fatal(err)
	}

	e := cloudevents.NewEvent()
	e.SetID("1")
	e.SetSource("source")
	e.SetType("type")
	e.SetExtension("uriext", u)
	e.SetExtension("urirefext", types.ParseURIRef("/a/b#frag"))

	tests := map[string]string{
		"uriext":    "https://example.com/path?q=1",
		"urirefext": "/a/b#frag",
	}
	for name, want := range tests {
		t.Run(name, func(t *testing.T) {
			got := GetAttribute(e, name)
			if got != want {
				t.Errorf("GetAttribute(%q) = %#v, want %q", name, got, want)
			}
		})
	}
}
