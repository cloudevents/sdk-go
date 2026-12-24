/*
 Copyright 2021 The CloudEvents Authors
 SPDX-License-Identifier: Apache-2.0
*/

package types_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/cloudevents/sdk-go/v2/types"
	"github.com/stretchr/testify/require"
)

func TestRejectFractionalNumericValues(t *testing.T) {
	for _, value := range []interface{}{
		float32(1.5), float32(-1.5), float64(0.5), float64(-0.5),
		math.Nextafter(1, 2), math.SmallestNonzeroFloat64, float32(math.SmallestNonzeroFloat32),
	} {
		t.Run(fmt.Sprintf("%T/%v", value, value), func(t *testing.T) {
			for _, input := range []interface{}{value, &value} {
				got, err := types.Validate(input)
				require.Error(t, err)
				require.Nil(t, got)
				var conversionErr *types.ConvertErr
				require.ErrorAs(t, err, &conversionErr)

				integer, err := types.ToInteger(input)
				require.Error(t, err)
				require.Zero(t, integer)
				_, err = types.Format(input)
				require.Error(t, err)
			}
		})
	}
}

func TestRejectFractionalIntegerStrings(t *testing.T) {
	for _, value := range []string{
		"1.5", "-1.5", ".9", "-.9", "1.0", "1e0", "1e-400", "0x1p0",
		"42.00000000000000000001", "2147483646.99999999", "-2147483647.99999999",
	} {
		t.Run(value, func(t *testing.T) {
			got, err := types.ParseInteger(value)
			require.Error(t, err)
			require.Zero(t, got)
			got, err = types.ToInteger(value)
			require.Error(t, err)
			require.Zero(t, got)
		})
	}
}

func TestParseIntegerExactDecimal(t *testing.T) {
	for _, value := range []int32{0, 42, -42, math.MinInt32, math.MaxInt32} {
		t.Run(fmt.Sprint(value), func(t *testing.T) {
			got, err := types.ParseInteger(types.FormatInteger(value))
			require.NoError(t, err)
			require.Equal(t, value, got)
		})
	}
}
