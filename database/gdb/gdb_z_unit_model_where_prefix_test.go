// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file tests the column prefix automatically added to the where and having conditions of a
// join query.

package gdb

import (
	"context"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

// Test_Model_Where_AutoPrefix asserts that the conditions of a map Where on a join query are
// prefixed with the alias of the main table, or with its name without the schema parts.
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
		sql, _ := db.Model("a").As("x").
			LeftJoin("b", "b.id=x.id").
			Where(map[string]any{"id": 1}).
			getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
		t.Assert(sql, `SELECT * FROM "a" AS x LEFT JOIN "b" ON (b.id=x.id) WHERE "x"."id"=?`)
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
		t.Assert(sql, `SELECT * FROM "s"."a" LEFT JOIN "s"."b" ON (s.b.id=s.a.id) WHERE "a"."id"=?`)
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
	// A struct condition keeps its fields, which are mapped by the table of the alias: the first
	// lookup is the field mapping of the condition.
	gtest.C(t, func(t *gtest.T) {
		db := newDialectFakeDB("id", "lang")
		type query struct{ Id int }
		sql, _ := db.Model("a x").
			LeftJoin("b", "b.id=x.id").
			Where(query{Id: 1}).
			getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
		t.Assert(sql, `SELECT * FROM "a" x LEFT JOIN "b" ON (b.id=x.id) WHERE "x"."id"=?`)
		t.Assert(db.lookups[0], "#a")
	})
	gtest.C(t, func(t *gtest.T) {
		db := newDialectFakeDB("id", "lang")
		type query struct{ Id int }
		sql, _ := db.Model("a").As("x").
			LeftJoin("b", "b.id=x.id").
			Where(query{Id: 1}).
			getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
		t.Assert(sql, `SELECT * FROM "a" AS x LEFT JOIN "b" ON (b.id=x.id) WHERE "x"."id"=?`)
		t.Assert(db.lookups[0], "#a")
	})
	gtest.C(t, func(t *gtest.T) {
		db := newDialectFakeDB("id", "lang")
		type query struct{ Id int }
		sql, _ := db.Model("s.a").
			LeftJoin("s.b", "s.b.id=s.a.id").
			Where(query{Id: 1}).
			getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
		t.Assert(sql, `SELECT * FROM "s"."a" LEFT JOIN "s"."b" ON (s.b.id=s.a.id) WHERE "a"."id"=?`)
		t.Assert(db.lookups[0], "#a")
	})
	// SQL Server quotes identifiers with brackets; a qualified main table keeps a single table
	// part in the condition prefix there too.
	gtest.C(t, func(t *gtest.T) {
		db := newDialectFakeDB("id", "lang")
		db.chars = &[2]string{"[", "]"}
		sql, _ := db.Model("s.a").
			LeftJoin("s.b", "s.b.id=s.a.id").
			Where(map[string]any{"id": 1}).
			getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
		t.Assert(sql, `SELECT * FROM [s].[a] LEFT JOIN [s].[b] ON (s.b.id=s.a.id) WHERE [a].[id]=?`)
	})
	gtest.C(t, func(t *gtest.T) {
		db := newDialectFakeDB("id", "lang")
		db.chars = &[2]string{"[", "]"}
		sql, _ := db.Model("s.a", "x").
			LeftJoin("s.b", "s.b.id=x.id").
			Where(map[string]any{"id": 1}).
			getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
		t.Assert(sql, `SELECT * FROM [s].[a] AS [x] LEFT JOIN [s].[b] ON (s.b.id=x.id) WHERE [x].[id]=?`)
	})
}

// Test_Model_Having_AutoPrefix asserts that a struct Having on a join query is mapped by the
// table of the main-table alias and prefixed with that alias.
func Test_Model_Having_AutoPrefix(t *testing.T) {
	var ctx = context.Background()
	gtest.C(t, func(t *gtest.T) {
		db := newDialectFakeDB("id", "lang")
		type query struct{ Id int }
		sql, _ := db.Model("a x").
			LeftJoin("b", "b.id=x.id").
			Having(query{Id: 1}).
			getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
		t.Assert(sql, `SELECT * FROM "a" x LEFT JOIN "b" ON (b.id=x.id) HAVING "x"."id"=?`)
		t.Assert(db.lookups[0], "#a")
	})
	gtest.C(t, func(t *gtest.T) {
		db := newDialectFakeDB("id", "lang")
		type query struct{ Id int }
		sql, _ := db.Model("s.a").
			LeftJoin("s.b", "s.b.id=s.a.id").
			Having(query{Id: 1}).
			getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
		t.Assert(sql, `SELECT * FROM "s"."a" LEFT JOIN "s"."b" ON (s.b.id=s.a.id) HAVING "a"."id"=?`)
	})
}

// perTableFieldsFakeDB returns the fields of each table by its name.
type perTableFieldsFakeDB struct {
	*dialectFakeDB
	tableColumns map[string][]string
}

func newPerTableFieldsFakeDB(tableColumns map[string][]string) *perTableFieldsFakeDB {
	db := &perTableFieldsFakeDB{
		dialectFakeDB: newDialectFakeDB(),
		tableColumns:  tableColumns,
	}
	db.Core.db = db
	return db
}

func (d *perTableFieldsFakeDB) TableFields(_ context.Context, table string, schema ...string) (map[string]*TableField, error) {
	d.lookups = append(d.lookups, strings.Join(schema, ",")+"#"+table)
	columns := d.tableColumns[table]
	fields := make(map[string]*TableField, len(columns))
	for i, column := range columns {
		fields[column] = &TableField{Index: i, Name: column, Type: "datetime"}
	}
	return fields, nil
}

// Test_Model_WherePrefix_AliasShadowsTableName asserts that the alias of a joined table shadows
// the bare name of the main table: the conditions with the prefix `a` are mapped by the joined
// table `b` that is aliased as `a`, not by the main table `a`.
func Test_Model_WherePrefix_AliasShadowsTableName(t *testing.T) {
	var ctx = context.Background()
	gtest.C(t, func(t *gtest.T) {
		db := newPerTableFieldsFakeDB(map[string][]string{
			"a": {"id", "lang"},
			"b": {"id", "title"},
		})
		type query struct {
			Id    int
			Title string
		}
		sql, args := db.Model("a x").
			LeftJoin("b", "a", "x.id=a.id").
			WherePrefix("a", query{Id: 1, Title: "t"}).
			getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
		t.Assert(sql, `SELECT * FROM "a" x LEFT JOIN "b" AS "a" ON (x.id=a.id) WHERE a."id"=? AND a."title"=?`)
		t.Assert(args, []any{1, "t"})
		t.Assert(db.lookups[0], "#b")
	})
}
