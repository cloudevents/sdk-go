/*
 Copyright 2027 The CloudEvents Authors
 SPDX-License-Identifier: Apache-2.0
*/

package runtime

import (
	"testing"

	"github.com/stretchr/testify/require"

	cesql "github.com/cloudevents/sdk-go/sql/v2"
	"github.com/cloudevents/sdk-go/sql/v2/function"
	cloudevents "github.com/cloudevents/sdk-go/v2"
)

func newTestFunction(name string, arity int, variadic bool) cesql.Function {
	fixedArgs := make([]cesql.Type, arity)
	for i := range fixedArgs {
		fixedArgs[i] = cesql.StringType
	}
	var variadicArgs *cesql.Type
	if variadic {
		variadicArgs = cesql.TypePtr(cesql.StringType)
	}
	return function.NewFunction(name, fixedArgs, variadicArgs, cesql.BooleanType,
		func(cloudevents.Event, []interface{}) (interface{}, error) { return true, nil })
}

func TestFunctionNamesAreCaseInsensitive(t *testing.T) {
	for _, name := range []string{"has_prefix", "Has_Prefix", "HAS_PREFIX"} {
		t.Run(name, func(t *testing.T) {
			table := functionTable{}
			require.NoError(t, table.AddFunction(newTestFunction(name, 2, false)))

			for _, call := range []string{"has_prefix", "Has_Prefix", "HAS_PREFIX"} {
				fn := table.ResolveFunction(call, 2)
				require.NotNil(t, fn, "%s is not found", call)
				require.Equal(t, name, fn.Name())
			}

			require.Error(t, table.AddFunction(newTestFunction("hAS_pREFIX", 2, false)))
		})
	}
}

// The overloads from https://github.com/cloudevents/spec/blob/main/cesql/spec.md#35-functions
func TestAddFunctionOverloads(t *testing.T) {
	unary := newTestFunction("ABC", 1, false)
	binary := newTestFunction("ABC", 2, false)
	ternary := newTestFunction("ABC", 3, false)
	variadic := newTestFunction("ABC", 0, true)
	variadicFrom3 := newTestFunction("ABC", 3, true)

	tests := map[string]struct {
		defined []cesql.Function
		add     cesql.Function
		wantErr bool
	}{
		"variadic after functions with fewer arguments":         {[]cesql.Function{unary, binary}, variadicFrom3, false},
		"function with fewer arguments after variadic":          {[]cesql.Function{variadicFrom3, unary}, binary, false},
		"variadic after function with as many arguments":        {[]cesql.Function{ternary}, variadicFrom3, true},
		"function with as many arguments after variadic":        {[]cesql.Function{variadicFrom3}, ternary, true},
		"variadic without fixed arguments after other function": {[]cesql.Function{ternary}, variadic, true},
		"function after variadic without fixed arguments":       {[]cesql.Function{variadic}, ternary, true},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			table := functionTable{}
			for _, fn := range tc.defined {
				require.NoError(t, table.AddFunction(fn))
			}

			err := table.AddFunction(tc.add)
			if tc.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestAddFunctionKeepsBuiltInFunctions(t *testing.T) {
	require.Error(t, AddFunction(newTestFunction("concat", 2, false)))
	require.Equal(t, function.ConcatFunction.Name(), ResolveFunction("CONCAT", 2).Name())
	require.True(t, ResolveFunction("CONCAT", 2).IsVariadic())
}
