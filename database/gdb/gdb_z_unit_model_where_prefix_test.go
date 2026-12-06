// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file tests the column prefix automatically added to the where conditions of a join query.

package gdb

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

// Test_Model_Where_AutoPrefix asserts that the conditions of a map Where on a join query are
// prefixed with the main table reference, including its alias and schema.
func Test_Model_Where_AutoPrefix(t *testing.T) {
	var ctx = context.Background()
	gtest.C(t, func(t *gtest.T) {
		db := newDialectFakeDB("id", "lang")
		sql, _ := db.Model("a x").
			LeftJoin("b", "b.id=x.id").
			Where(map[string]any{"id": 1}).
			getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
		t.Assert(sql, `SELECT * FROM "a" x LEFT JOIN "b" ON (b.id=x.id) WHERE "x"."id"=?`)
	})
	gtest.C(t, func(t *gtest.T) {
		db := newDialectFakeDB("id", "lang")
		sql, _ := db.Model("a", "x").
			LeftJoin("b", "b.id=x.id").
			Where(map[string]any{"id": 1}).
			getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
		t.Assert(sql, `SELECT * FROM "a" AS "x" LEFT JOIN "b" ON (b.id=x.id) WHERE "x"."id"=?`)
	})
	gtest.C(t, func(t *gtest.T) {
		db := newDialectFakeDB("id", "lang")
		sql, _ := db.Model("a").
			LeftJoin("b", "b.id=a.id").
			Where(map[string]any{"id": 1}).
			getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
		t.Assert(sql, `SELECT * FROM "a" LEFT JOIN "b" ON (b.id=a.id) WHERE "a"."id"=?`)
	})
	gtest.C(t, func(t *gtest.T) {
		db := newDialectFakeDB("id", "lang")
		sql, _ := db.Model("s.a").
			LeftJoin("s.b", "s.b.id=s.a.id").
			Where(map[string]any{"id": 1}).
			getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
		t.Assert(sql, `SELECT * FROM "s"."a" LEFT JOIN "s"."b" ON (s.b.id=s.a.id) WHERE "s"."a"."id"=?`)
	})
	gtest.C(t, func(t *gtest.T) {
		db := newDialectFakeDB("id", "lang")
		sql, _ := db.Model("a, d").
			LeftJoin("b", "b.id=a.id").
			Where(map[string]any{"id": 1}).
			getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
		t.Assert(sql, `SELECT * FROM "a","d" LEFT JOIN "b" ON (b.id=a.id) WHERE "a"."id"=?`)
	})
	gtest.C(t, func(t *gtest.T) {
		db := newDialectFakeDB("id", "lang")
		sql, _ := db.Model("a x").
			LeftJoin("b", "b.id=x.id").
			Where(map[string]any{"x.id": 1}).
			getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
		t.Assert(sql, `SELECT * FROM "a" x LEFT JOIN "b" ON (b.id=x.id) WHERE x.id=?`)
	})
}
