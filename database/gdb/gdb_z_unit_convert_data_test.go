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
	"testing"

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
