// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file tests the converting of record data with table field metadata: one record looks
// up the table fields once, however many fields it has.

package gdb

import (
	"context"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/test/gtest"
)

// Test_Core_ConvertDataForRecord_TableFieldsOnce asserts that a record is converted with
// one table fields lookup for the whole record, instead of one for every field.
func Test_Core_ConvertDataForRecord_TableFieldsOnce(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			ctx = context.Background()
			db  = newDialectFakeDB("id", "name", "created_at")
		)
		data, err := db.ConvertDataForRecord(ctx, Map{
			"id":         1,
			"name":       "john",
			"created_at": "2024-01-01 00:00:00",
		}, "t")
		t.AssertNil(err)
		t.Assert(data["id"], 1)
		t.Assert(data["name"], "john")
		t.Assert(data["created_at"], "2024-01-01 00:00:00")
		t.Assert(db.lookups, []string{"#t"})
	})
}

// errorFieldsFakeDB returns the given fields along with an error from TableFields.
type errorFieldsFakeDB struct {
	*dialectFakeDB
	fields map[string]*TableField
	err    error
}

func newErrorFieldsFakeDB(fields map[string]*TableField, err error) *errorFieldsFakeDB {
	db := &errorFieldsFakeDB{
		dialectFakeDB: newDialectFakeDB(),
		fields:        fields,
		err:           err,
	}
	db.Core.db = db
	return db
}

func (d *errorFieldsFakeDB) TableFields(_ context.Context, table string, schema ...string) (map[string]*TableField, error) {
	d.lookups = append(d.lookups, strings.Join(schema, ",")+"#"+table)
	return d.fields, d.err
}

// Test_Core_ConvertDataForRecord_TableFieldsError asserts that the fields returned along with
// an error are not used for the converting, and that an empty record skips the lookup.
func Test_Core_ConvertDataForRecord_TableFieldsError(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			ctx = context.Background()
			// The partial fields would format the value as a date if they were used.
			db = newErrorFieldsFakeDB(map[string]*TableField{
				"created_at": {Index: 0, Name: "created_at", Type: "date"},
			}, gerror.New("metadata failed"))
			value = gtime.New("2024-01-02 03:04:05")
		)
		data, err := db.ConvertDataForRecord(ctx, Map{"created_at": value}, "t")
		t.AssertNil(err)
		t.Assert(data["created_at"], value.Time)
		t.Assert(db.lookups, []string{"#t"})
	})

	gtest.C(t, func(t *gtest.T) {
		var (
			ctx = context.Background()
			db  = newDialectFakeDB("id", "name")
		)
		data, err := db.ConvertDataForRecord(ctx, Map{}, "t")
		t.AssertNil(err)
		t.Assert(len(data), 0)
		t.Assert(len(db.lookups), 0)
	})
}
