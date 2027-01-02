// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.
package gconv_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/test/gtest"
	"github.com/gogf/gf/v2/util/gconv"
)

// Duration is a user-defined named type whose type name collides with the
// built-in "Duration"/"time.Duration" case in doConvert.
type Duration int64

// Time is a user-defined named type whose type name collides with the
// built-in "Time"/"time.Time" case in doConvert.
type Time int64

func TestStructPointerSliceRawMessageStringInput(t *testing.T) {
	input := map[string]any{
		"Values": []string{`{"a":1}`, `2`},
	}
	gtest.C(t, func(t *gtest.T) {
		var target struct{ Values []*json.RawMessage }
		err := gconv.NewConverter().Struct(input, &target)
		t.AssertNil(err)
		t.Assert(len(target.Values), 2)
		t.Assert(string(*target.Values[0]), `{"a":1}`)
		t.Assert(string(*target.Values[1]), `2`)
	})
	gtest.C(t, func(t *gtest.T) {
		// Value elements retain their existing JSON encoding.
		var target struct{ Values []json.RawMessage }
		err := gconv.NewConverter().Struct(input, &target)
		t.AssertNil(err)
		t.Assert(len(target.Values), 2)
		t.Assert(string(target.Values[0]), `"{\"a\":1}"`)
		t.Assert(string(target.Values[1]), `"2"`)
	})
}

// TestStructPointerSliceRawMessageObjectInput documents that map input keeps the
// expected json.Marshal semantics for both pointer and value elements.
func TestStructPointerSliceRawMessageObjectInput(t *testing.T) {
	input := map[string]any{
		"Values": []any{map[string]any{"hello": "world"}},
	}
	gtest.C(t, func(t *gtest.T) {
		var target struct{ Values []*json.RawMessage }
		err := gconv.NewConverter().Struct(input, &target)
		t.AssertNil(err)
		t.Assert(len(target.Values), 1)
		t.Assert(string(*target.Values[0]), `{"hello":"world"}`)
	})
	gtest.C(t, func(t *gtest.T) {
		var target struct{ Values []json.RawMessage }
		err := gconv.NewConverter().Struct(input, &target)
		t.AssertNil(err)
		t.Assert(len(target.Values), 1)
		t.Assert(string(target.Values[0]), `{"hello":"world"}`)
	})
}

func TestStructPointerSliceCustomNamedTypeCollision(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var target struct{ Values []*Duration }
		err := gconv.NewConverter().Struct(map[string]any{"Values": []any{100, 200}}, &target)
		t.AssertNil(err)
		t.Assert(len(target.Values), 2)
		t.Assert(*target.Values[0], Duration(100))
		t.Assert(*target.Values[1], Duration(200))
	})
	gtest.C(t, func(t *gtest.T) {
		var target struct{ Values []*Time }
		err := gconv.NewConverter().Struct(map[string]any{"Values": 100}, &target)
		t.AssertNil(err)
		t.Assert(len(target.Values), 1)
		t.Assert(*target.Values[0], Time(100))
	})
}

// TestStructPointerSliceRawMessageMixedInput checks each element selects its own JSON representation.
func TestStructPointerSliceRawMessageMixedInput(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var target struct{ Values []*json.RawMessage }
		err := gconv.NewConverter().Struct(map[string]any{
			"Values": []any{`{"x": 1}`, map[string]any{"x": 2}, []byte(`{"x": 3}`)},
		}, &target)
		t.AssertNil(err)
		t.Assert(len(target.Values), 3)
		t.Assert(string(*target.Values[0]), `{"x": 1}`)
		t.Assert(string(*target.Values[1]), `{"x":2}`)
		t.Assert(string(*target.Values[2]), `{"x": 3}`)
	})
	gtest.C(t, func(t *gtest.T) {
		type message *json.RawMessage
		var target struct{ Values []message }
		err := gconv.NewConverter().Struct(map[string]any{"Values": []string{`{"x": 1}`}}, &target)
		t.AssertNil(err)
		t.Assert(len(target.Values), 1)
		t.Assert(string(*target.Values[0]), `{"x": 1}`)
	})
}

func TestStructPointerSliceRawMessageBytesInput(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var target struct{ Values []*json.RawMessage }
		err := gconv.NewConverter().Struct(map[string]any{
			"Values": [][]byte{[]byte(`{"a": 1}`)},
		}, &target)
		t.AssertNil(err)
		t.Assert(len(target.Values), 1)
		t.Assert(string(*target.Values[0]), `{"a": 1}`)
	})
}

// TestStructPointerSliceTimeTypes covers the standard library and framework time types
// for both collection and scalar input, which the added tests of the change do not cover.
func TestStructPointerSliceTimeTypes(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var target struct{ Values []*time.Time }
		err := gconv.NewConverter().Struct(map[string]any{
			"Values": []string{"2020-01-01 00:00:00", "2021-02-03 04:05:06"},
		}, &target)
		t.AssertNil(err)
		t.Assert(len(target.Values), 2)
		t.Assert(target.Values[0].Format("2006-01-02 15:04:05"), "2020-01-01 00:00:00")
		t.Assert(target.Values[1].Format("2006-01-02 15:04:05"), "2021-02-03 04:05:06")
	})
	gtest.C(t, func(t *gtest.T) {
		var target struct{ Values []*gtime.Time }
		err := gconv.NewConverter().Struct(map[string]any{
			"Values": []string{"2020-01-01 00:00:00", "2021-02-03 04:05:06"},
		}, &target)
		t.AssertNil(err)
		t.Assert(len(target.Values), 2)
		t.Assert(target.Values[0].String(), "2020-01-01 00:00:00")
		t.Assert(target.Values[1].String(), "2021-02-03 04:05:06")
	})
	gtest.C(t, func(t *gtest.T) {
		var target struct{ Values []*time.Duration }
		err := gconv.NewConverter().Struct(map[string]any{
			"Values": []string{"1s", "2m"},
		}, &target)
		t.AssertNil(err)
		t.Assert(len(target.Values), 2)
		t.Assert(*target.Values[0], time.Second)
		t.Assert(*target.Values[1], 2*time.Minute)
	})
	gtest.C(t, func(t *gtest.T) {
		// Scalar input converts to a single-element slice.
		var target struct{ Values []*time.Time }
		err := gconv.NewConverter().Struct(map[string]any{
			"Values": "2020-01-01 00:00:00",
		}, &target)
		t.AssertNil(err)
		t.Assert(len(target.Values), 1)
		t.Assert(target.Values[0].Format("2006-01-02 15:04:05"), "2020-01-01 00:00:00")
	})
}

// TestStructPointerSliceNestedPointer documents that double pointer elements cannot be
// converted: the error is reported by the strict converter but silently swallowed by
// gconv.Struct, which is left as-is by the change.
func TestStructPointerSliceNestedPointer(t *testing.T) {
	input := map[string]any{"Values": [][]int{{1, 2}}}
	gtest.C(t, func(t *gtest.T) {
		var target struct{ Values []**int }
		err := gconv.NewConverter().Struct(input, &target)
		t.AssertNE(err, nil)
		t.Assert(len(target.Values), 0)
	})
	gtest.C(t, func(t *gtest.T) {
		// gconv.Struct continues on error and keeps the field untouched.
		var target struct{ Values []**int }
		err := gconv.Struct(input, &target)
		t.AssertNil(err)
		t.Assert(len(target.Values), 0)
	})
}

// TestStructPointerSlicePointerElementsOfPointerSlices documents converting into a slice
// whose elements are pointers to slices and maps.
func TestStructPointerSlicePointerElementsOfPointerSlices(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var target struct{ Values []*[]int }
		err := gconv.NewConverter().Struct(map[string]any{
			"Values": []any{[]int{3, 4}},
		}, &target)
		t.AssertNil(err)
		t.Assert(len(target.Values), 1)
		t.Assert(*target.Values[0], []int{3, 4})
	})
	gtest.C(t, func(t *gtest.T) {
		var target struct{ Values []*map[string]int }
		err := gconv.NewConverter().Struct(map[string]any{
			"Values": []any{map[string]any{"a": 1}},
		}, &target)
		t.AssertNil(err)
		t.Assert(len(target.Values), 1)
		t.Assert((*target.Values[0])["a"], 1)
	})
}
