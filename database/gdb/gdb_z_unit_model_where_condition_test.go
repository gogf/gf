// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file tests the automatic prefix that a join query adds to where condition keys: it applies
// to plain field names only, for the map form and the []any key-value form alike.

package gdb

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

// Test_Model_Where_AutoPrefix_ExpressionKey asserts that the automatic prefix is added to plain
// field names only, leaving expression keys to the caller.
func Test_Model_Where_AutoPrefix_ExpressionKey(t *testing.T) {
	var ctx = context.Background()
	gtest.C(t, func(t *gtest.T) {
		db := newDialectFakeDB("id", "name")
		sql, _ := db.Model("a").
			LeftJoin("b", "b.id=a.id").
			Where(map[string]any{"id": 1}).
			getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
		t.Assert(sql, `SELECT * FROM "a" LEFT JOIN "b" ON (b.id=a.id) WHERE "a"."id"=?`)
	})
	gtest.C(t, func(t *gtest.T) {
		db := newDialectFakeDB("id", "name")
		sql, _ := db.Model("a").
			LeftJoin("b", "b.id=a.id").
			Where(map[string]any{"LENGTH(name)": 3}).
			getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
		t.Assert(sql, `SELECT * FROM "a" LEFT JOIN "b" ON (b.id=a.id) WHERE LENGTH(name)=?`)
	})
	gtest.C(t, func(t *gtest.T) {
		db := newDialectFakeDB("id", "name")
		sql, _ := db.Model("a").
			LeftJoin("b", "b.id=a.id").
			Where(map[string]any{"id >": 1}).
			getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
		t.Assert(sql, `SELECT * FROM "a" LEFT JOIN "b" ON (b.id=a.id) WHERE id > ?`)
	})
	gtest.C(t, func(t *gtest.T) {
		db := newDialectFakeDB("id", "name")
		sql, _ := db.Model("a").
			LeftJoin("b", "b.id=a.id").
			Where(map[string]any{"b.id": 1}).
			getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
		t.Assert(sql, `SELECT * FROM "a" LEFT JOIN "b" ON (b.id=a.id) WHERE b.id=?`)
	})
}

// Test_Model_Where_Slice_AutoPrefix asserts that the []any key-value form takes the same automatic
// prefix as the map form.
func Test_Model_Where_Slice_AutoPrefix(t *testing.T) {
	var ctx = context.Background()
	gtest.C(t, func(t *gtest.T) {
		db := newDialectFakeDB("id", "name")
		sql, _ := db.Model("a").
			LeftJoin("b", "b.id=a.id").
			Where([]any{"id", 1, "b.name", "john"}).
			getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
		t.Assert(sql, `SELECT * FROM "a" LEFT JOIN "b" ON (b.id=a.id) WHERE "a"."id"=? AND b.name=?`)
	})
	gtest.C(t, func(t *gtest.T) {
		// Without a join, no prefix is added.
		db := newDialectFakeDB("id", "name")
		sql, _ := db.Model("a").
			Where([]any{"id", 1}).
			getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
		t.Assert(sql, `SELECT * FROM "a" WHERE "id"=?`)
	})
}
