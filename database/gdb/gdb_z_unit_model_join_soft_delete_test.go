// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file tests the SQL of structured joins and the scope of the soft delete
// condition: base tables in WHERE, left and inner joins in their own ON clauses,
// and right joins in WHERE with the base tables in their ON clause.

package gdb

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func Test_Model_Join_StructuredSQL(t *testing.T) {
	var ctx = context.Background()
	gtest.C(t, func(t *gtest.T) {
		db := newDialectFakeDB("id")
		for _, c := range []struct {
			model  *Model
			expect string
		}{
			{
				db.Model("a").LeftJoin("b", "b.id=a.id"),
				`SELECT * FROM "a" LEFT JOIN "b" ON (b.id=a.id)`,
			},
			{
				db.Model("a").InnerJoin("b", "l", "l.id=a.id"),
				`SELECT * FROM "a" INNER JOIN "b" AS "l" ON (l.id=a.id)`,
			},
			{
				db.Model("a").RightJoin("b"),
				`SELECT * FROM "a" RIGHT JOIN "b"`,
			},
			{
				db.Model("a", "x").LeftJoin("b", "y", "y.id=x.id"),
				`SELECT * FROM "a" AS "x" LEFT JOIN "b" AS "y" ON (y.id=x.id)`,
			},
			{
				db.Model("a").LeftJoin("SELECT id FROM b", "bb", "bb.id=a.id"),
				`SELECT * FROM "a" LEFT JOIN (SELECT id FROM b) AS "bb" ON (bb.id=a.id)`,
			},
		} {
			sqlWithHolder, _ := c.model.getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
			t.Assert(sqlWithHolder, c.expect)
		}
	})
}

func Test_Model_Join_SoftDeleteScope(t *testing.T) {
	var ctx = context.Background()
	gtest.C(t, func(t *gtest.T) {
		db := newDialectFakeDB("id", "deleted_at")
		for _, c := range []struct {
			model  *Model
			expect string
		}{
			{
				db.Model("a").LeftJoin("b", "b.id=a.id"),
				`SELECT * FROM "a" LEFT JOIN "b" ON (b.id=a.id) AND ("b"."deleted_at" IS NULL) WHERE "a"."deleted_at" IS NULL`,
			},
			{
				db.Model("a", "x").LeftJoin("b", "y", "y.id=x.id"),
				`SELECT * FROM "a" AS "x" LEFT JOIN "b" AS "y" ON (y.id=x.id) AND ("y"."deleted_at" IS NULL) WHERE "x"."deleted_at" IS NULL`,
			},
			{
				db.Model("a").InnerJoin("b", "b.id=a.id"),
				`SELECT * FROM "a" INNER JOIN "b" ON (b.id=a.id) AND ("b"."deleted_at" IS NULL) WHERE "a"."deleted_at" IS NULL`,
			},
			{
				db.Model("a").RightJoin("b", "b.id=a.id"),
				`SELECT * FROM "a" RIGHT JOIN "b" ON (b.id=a.id) AND ("a"."deleted_at" IS NULL) ` +
					`WHERE "a"."deleted_at" IS NULL AND "b"."deleted_at" IS NULL`,
			},
			{
				db.Model("a").RightJoin("b"),
				`SELECT * FROM "a" RIGHT JOIN "b" ON ("a"."deleted_at" IS NULL) ` +
					`WHERE "a"."deleted_at" IS NULL AND "b"."deleted_at" IS NULL`,
			},
			{
				db.Model("a").LeftJoin("b", "b.id=a.id").RightJoin("c", "c.id=a.id"),
				`SELECT * FROM "a" LEFT JOIN "b" ON (b.id=a.id) AND ("b"."deleted_at" IS NULL) ` +
					`RIGHT JOIN "c" ON (c.id=a.id) AND ("a"."deleted_at" IS NULL) ` +
					`WHERE "a"."deleted_at" IS NULL AND "c"."deleted_at" IS NULL`,
			},
			{
				db.Model("a").LeftJoin("b"),
				`SELECT * FROM "a" LEFT JOIN "b" ON ("b"."deleted_at" IS NULL) WHERE "a"."deleted_at" IS NULL`,
			},
			{
				db.Model("a").Unscoped().LeftJoin("b", "b.id=a.id"),
				`SELECT * FROM "a" LEFT JOIN "b" ON (b.id=a.id)`,
			},
			{
				db.Model("a").LeftJoin("b", "b.id=a.id").InnerJoin("c", "c.id=a.id"),
				`SELECT * FROM "a" LEFT JOIN "b" ON (b.id=a.id) AND ("b"."deleted_at" IS NULL) ` +
					`INNER JOIN "c" ON (c.id=a.id) AND ("c"."deleted_at" IS NULL) WHERE "a"."deleted_at" IS NULL`,
			},
			{
				db.Model("a").LeftJoin("b", "b.id=a.id").As("Y"),
				`SELECT * FROM "a" LEFT JOIN "b" AS Y ON (b.id=a.id) AND ("Y"."deleted_at" IS NULL) WHERE "a"."deleted_at" IS NULL`,
			},
			{
				db.Model("a u").LeftJoin("b l", "l.id=u.id"),
				`SELECT * FROM "a" u LEFT JOIN "b" l ON (l.id=u.id) AND ("l"."deleted_at" IS NULL) WHERE "u"."deleted_at" IS NULL`,
			},
			{
				db.Model("a, d").LeftJoin("b", "b.id=a.id"),
				`SELECT * FROM "a","d" LEFT JOIN "b" ON (b.id=a.id) AND ("b"."deleted_at" IS NULL) ` +
					`WHERE "a"."deleted_at" IS NULL AND "d"."deleted_at" IS NULL`,
			},
			{
				db.Model("a").LeftJoin("SELECT id FROM b", "bb", "bb.id=a.id"),
				`SELECT * FROM "a" LEFT JOIN (SELECT id FROM b) AS "bb" ON (bb.id=a.id) WHERE "a"."deleted_at" IS NULL`,
			},
		} {
			sqlWithHolder, _ := c.model.getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
			t.Assert(sqlWithHolder, c.expect)
		}
	})
}
