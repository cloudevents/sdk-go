/*
 Copyright 2026 The CloudEvents Authors
 SPDX-License-Identifier: Apache-2.0
*/

package parser

import (
	"testing"

	"github.com/stretchr/testify/require"

	sqlerrors "github.com/cloudevents/sdk-go/sql/v2/errors"
)

func TestParseErrorReturnsNoExpression(t *testing.T) {
	for _, input := range []string{
		"ABC(",
		"true AND",
		"id = 'abc' # OR true",
		"99999999999",
	} {
		t.Run(input, func(t *testing.T) {
			expr, err := Parse(input)
			require.True(t, sqlerrors.IsParseError(err), "got %v", err)
			require.Nil(t, expr)
		})
	}
}
