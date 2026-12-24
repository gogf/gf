// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file tests Result.Structs for slices of builtin types, which are refused, and for slices
// of named non-struct types and of struct pointers, which are converted from records.

package gdb

import (
	"reflect"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/test/gtest"
)

// structsUnmarshalValueName is a named non-struct type that converts a record
// with UnmarshalValue.
type structsUnmarshalValueName string

func (n *structsUnmarshalValueName) UnmarshalValue(value any) error {
	record, ok := value.(Record)
	if !ok {
		return gerror.Newf(`unsupported value type "%T"`, value)
	}
	*n = structsUnmarshalValueName(record["name"].String())
	return nil
}

// structsConverterName is a named non-struct type that converts a record with
// a converter registered to GetConverter.
type structsConverterName string

var structsResult = Result{
	{"id": gvar.New(1), "name": gvar.New("john")},
	{"id": gvar.New(2), "name": gvar.New("smith")},
}

// Test_Result_Structs_BuiltinTypeSlice tests that Result.Structs returns an
// error for slices of builtin types, instead of leaving every element zero or
// setting it to the record JSON.
func Test_Result_Structs_BuiltinTypeSlice(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var ids []uint64
		err := structsResult.Structs(&ids)
		t.AssertNE(err, nil)
		t.Assert(gerror.Code(err), gcode.CodeInvalidParameter)
		t.Assert(strings.Contains(err.Error(), `but got "uint64"`), true)
		t.Assert(len(ids), 0)
	})
	gtest.C(t, func(t *gtest.T) {
		var ids []*int
		err := structsResult.Structs(&ids)
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), `but got "*int"`), true)
		t.Assert(len(ids), 0)
	})
	// The number of pointer levels does not matter.
	gtest.C(t, func(t *gtest.T) {
		var ids []**int
		err := structsResult.Structs(&ids)
		t.Assert(gerror.Code(err), gcode.CodeInvalidParameter)
		t.Assert(strings.Contains(err.Error(), `but got "**int"`), true)
		t.Assert(len(ids), 0)
	})
	gtest.C(t, func(t *gtest.T) {
		var names []**string
		err := structsResult.Structs(&names)
		t.Assert(gerror.Code(err), gcode.CodeInvalidParameter)
		t.Assert(strings.Contains(err.Error(), `but got "**string"`), true)
		t.Assert(len(names), 0)
	})
	gtest.C(t, func(t *gtest.T) {
		var names []string
		t.AssertNE(structsResult.Structs(&names), nil)
		t.Assert(len(names), 0)
	})
	gtest.C(t, func(t *gtest.T) {
		var values []any
		t.AssertNE(structsResult.Structs(&values), nil)
		t.Assert(len(values), 0)
	})
	gtest.C(t, func(t *gtest.T) {
		var values [][]byte
		t.AssertNE(structsResult.Structs(&values), nil)
		t.Assert(len(values), 0)
	})
	gtest.C(t, func(t *gtest.T) {
		var values [][]string
		t.AssertNE(structsResult.Structs(&values), nil)
		t.Assert(len(values), 0)
	})
	// The error does not depend on whether records are found.
	gtest.C(t, func(t *gtest.T) {
		var ids []uint64
		t.AssertNE(Result{}.Structs(&ids), nil)
		t.AssertNE(Result(nil).Structs(&ids), nil)

		var pointers []**int
		t.AssertNE(Result{}.Structs(&pointers), nil)
	})
}

// Test_Result_Structs_NamedTypeSlice tests that Result.Structs keeps converting
// records to named non-struct types with UnmarshalValue or with a converter
// registered to GetConverter.
func Test_Result_Structs_NamedTypeSlice(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var names []structsUnmarshalValueName
		t.AssertNil(structsResult.Structs(&names))
		t.Assert(names, []structsUnmarshalValueName{"john", "smith"})
	})
	gtest.C(t, func(t *gtest.T) {
		var names []*structsUnmarshalValueName
		t.AssertNil(structsResult.Structs(&names))
		t.Assert(len(names), 2)
		t.Assert(*names[0], "john")
		t.Assert(*names[1], "smith")
	})
	gtest.C(t, func(t *gtest.T) {
		var names []**structsUnmarshalValueName
		t.AssertNil(structsResult.Structs(&names))
		t.Assert(len(names), 2)
		t.Assert(**names[0], "john")
		t.Assert(**names[1], "smith")
	})
	gtest.C(t, func(t *gtest.T) {
		GetConverter().RegisterAnyConverterFunc(func(from any, to reflect.Value) error {
			record, ok := from.(Record)
			if !ok {
				return gerror.Newf(`unsupported value type "%T"`, from)
			}
			to.SetString(record["name"].String())
			return nil
		}, reflect.TypeFor[structsConverterName]())
		var names []structsConverterName
		t.AssertNil(structsResult.Structs(&names))
		t.Assert(names, []structsConverterName{"john", "smith"})
	})
}

// Test_Result_Structs_StructPointerPointerSlice tests that Result.Structs keeps
// converting records to *[]**struct.
func Test_Result_Structs_StructPointerPointerSlice(t *testing.T) {
	type User struct {
		Id   int
		Name string
	}
	gtest.C(t, func(t *gtest.T) {
		var users []**User
		t.AssertNil(structsResult.Structs(&users))
		t.Assert(len(users), 2)
		t.Assert((**users[0]).Id, 1)
		t.Assert((**users[1]).Name, "smith")
	})
}
