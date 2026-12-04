// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file tests that the soft delete condition of a LEFT JOIN table is moved into its ON
// clause for select statements, keeping the LEFT JOIN semantics and the Model side-effect free.
// See https://github.com/gogf/gf/issues/4754.

package gdb

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

// Test_Model_SoftDelete_LeftJoin_Sql asserts the SQL generated for a LEFT JOIN model: the soft
// delete condition of the joined table belongs to its ON clause, and the condition of the main
// table stays in the WHERE clause.
func Test_Model_SoftDelete_LeftJoin_Sql(t *testing.T) {
	var ctx = context.Background()
	gtest.C(t, func(t *gtest.T) {
		db := newDialectFakeDB("id", "deleted_at")
		model := db.Model("a", "x").LeftJoin("b", "y", "y.id=x.id")
		sqlWithHolder, _ := model.getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
		t.Assert(sqlWithHolder,
			`SELECT * FROM "a" AS "x" LEFT JOIN "b" AS "y" `+
				`ON ("y"."deleted_at" IS NULL) AND (y.id=x.id) WHERE "x"."deleted_at" IS NULL`)
		sqlWithHolder, _ = model.getFormattedSqlAndArgs(ctx, SelectTypeCount, false)
		t.Assert(sqlWithHolder,
			`SELECT COUNT(1) FROM "a" AS "x" LEFT JOIN "b" AS "y" `+
				`ON ("y"."deleted_at" IS NULL) AND (y.id=x.id) WHERE "x"."deleted_at" IS NULL`)
	})
}

// Test_Model_SoftDelete_LeftJoin_Reuse asserts that generating the SQL of the same Model several
// times, as Count and All do, neither duplicates the condition nor changes the Model.
func Test_Model_SoftDelete_LeftJoin_Reuse(t *testing.T) {
	var ctx = context.Background()
	gtest.C(t, func(t *gtest.T) {
		db := newDialectFakeDB("id", "deleted_at")
		model := db.Model("a", "x").LeftJoin("b", "y", "y.id=x.id")
		tables := model.tables
		expectSql := `SELECT * FROM "a" AS "x" LEFT JOIN "b" AS "y" ` +
			`ON ("y"."deleted_at" IS NULL) AND (y.id=x.id) WHERE "x"."deleted_at" IS NULL`
		expectCount := `SELECT COUNT(1) FROM "a" AS "x" LEFT JOIN "b" AS "y" ` +
			`ON ("y"."deleted_at" IS NULL) AND (y.id=x.id) WHERE "x"."deleted_at" IS NULL`
		for i := 0; i < 2; i++ {
			sqlWithHolder, _ := model.getFormattedSqlAndArgs(ctx, SelectTypeCount, false)
			t.Assert(sqlWithHolder, expectCount)
			sqlWithHolder, _ = model.getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
			t.Assert(sqlWithHolder, expectSql)
		}
		t.Assert(model.tables, tables)
	})
}

// Test_Model_SoftDelete_JoinOperators_Sql asserts that only LEFT JOIN tables move their soft
// delete condition into the ON clause: INNER and RIGHT JOIN tables keep it in the WHERE clause,
// and Unscoped disables every soft delete condition.
func Test_Model_SoftDelete_JoinOperators_Sql(t *testing.T) {
	var ctx = context.Background()
	gtest.C(t, func(t *gtest.T) {
		for _, c := range []struct {
			model  *Model
			expect string
		}{
			{
				newDialectFakeDB("id", "deleted_at").Model("a", "x").InnerJoin("b", "y", "y.id=x.id"),
				`SELECT * FROM "a" AS "x" INNER JOIN "b" AS "y" ON (y.id=x.id) ` +
					`WHERE "x"."deleted_at" IS NULL AND "y"."deleted_at" IS NULL`,
			},
			{
				newDialectFakeDB("id", "deleted_at").Model("a", "x").RightJoin("b", "y", "y.id=x.id"),
				`SELECT * FROM "a" AS "x" RIGHT JOIN "b" AS "y" ON (y.id=x.id) ` +
					`WHERE "x"."deleted_at" IS NULL AND "y"."deleted_at" IS NULL`,
			},
			{
				newDialectFakeDB("id", "deleted_at").Model("a", "x").
					LeftJoin("b", "y", "y.id=x.id").InnerJoin("c", "z", "z.id=x.id"),
				`SELECT * FROM "a" AS "x" LEFT JOIN "b" AS "y" ` +
					`ON ("y"."deleted_at" IS NULL) AND (y.id=x.id) INNER JOIN "c" AS "z" ON (z.id=x.id) ` +
					`WHERE "x"."deleted_at" IS NULL AND "z"."deleted_at" IS NULL`,
			},
			{
				newDialectFakeDB("id", "deleted_at").Model("a", "x").LeftJoin("b", "y", "y.id=x.id").Unscoped(),
				`SELECT * FROM "a" AS "x" LEFT JOIN "b" AS "y" ON (y.id=x.id)`,
			},
			{
				newDialectFakeDB("id", "deleted_at").Model("a", "x").LeftJoin("test.b", "y", "y.id=x.id"),
				`SELECT * FROM "a" AS "x" LEFT JOIN "test"."b" AS "y" ` +
					`ON ("y"."deleted_at" IS NULL) AND (y.id=x.id) WHERE "x"."deleted_at" IS NULL`,
			},
			{
				newDialectFakeDB("id", "deleted_at").Model("a", "x").LeftJoin("SELECT id FROM b", "y", "y.id=x.id"),
				`SELECT * FROM "a" AS "x" LEFT JOIN (SELECT id FROM b) AS "y" ON (y.id=x.id) ` +
					`WHERE "x"."deleted_at" IS NULL`,
			},
			{
				newDialectFakeDB("id", "deleted_at").Model("a x, b y"),
				`SELECT * FROM "a" x,"b" y WHERE "x"."deleted_at" IS NULL AND "y"."deleted_at" IS NULL`,
			},
		} {
			sqlWithHolder, _ := c.model.getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
			t.Assert(sqlWithHolder, c.expect)
		}
	})
}

// Test_Model_SoftDelete_LeftJoin_RawTables asserts the soft delete condition of a LEFT JOIN
// written in the tables string: join keywords are matched case-sensitively as before, so a
// lowercase join string is not detected as a join and keeps the old single-table fallback;
// a LEFT JOIN whose ON condition is not parenthesized keeps the WHERE behavior.
func Test_Model_SoftDelete_LeftJoin_RawTables(t *testing.T) {
	var ctx = context.Background()
	gtest.C(t, func(t *gtest.T) {
		for _, c := range []struct {
			tables string
			expect string
		}{
			{
				// Lowercase join keywords are not detected, exactly as before issue #4754:
				// the whole tables string falls back to the single-table condition.
				`a x left outer join b y on(y.id=x.id)`,
				`SELECT * FROM "a" x left outer join b y on(y.id=x.id) WHERE "deleted_at" IS NULL`,
			},
			{
				`a x LEFT OUTER JOIN b y ON (y.id=x.id)`,
				`SELECT * FROM "a" x LEFT OUTER JOIN b y ON ("y"."deleted_at" IS NULL) AND (y.id=x.id) ` +
					`WHERE "x"."deleted_at" IS NULL`,
			},
			{
				`a x LEFT JOIN b y ON y.id=x.id`,
				`SELECT * FROM "a" x LEFT JOIN b y ON y.id=x.id ` +
					`WHERE "x"."deleted_at" IS NULL AND "y"."deleted_at" IS NULL`,
			},
		} {
			db := newDialectFakeDB("id", "deleted_at")
			sqlWithHolder, _ := db.Model(c.tables).getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
			t.Assert(sqlWithHolder, c.expect)
		}
	})
}

// Test_Model_SoftDelete_LeftJoin_OrCondition_Sql asserts that the soft delete condition is
// prepended as its own parenthesized group and the original ON condition stays in its own
// group, so an OR branch of the original condition cannot bypass the soft delete condition.
func Test_Model_SoftDelete_LeftJoin_OrCondition_Sql(t *testing.T) {
	var ctx = context.Background()
	gtest.C(t, func(t *gtest.T) {
		db := newDialectFakeDB("id", "deleted_at")
		model := db.Model("a", "x").LeftJoin("b", "y", "y.id=x.id OR y.parent_id=x.id")
		sqlWithHolder, _ := model.getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
		t.Assert(sqlWithHolder,
			`SELECT * FROM "a" AS "x" LEFT JOIN "b" AS "y" `+
				`ON ("y"."deleted_at" IS NULL) AND (y.id=x.id OR y.parent_id=x.id) `+
				`WHERE "x"."deleted_at" IS NULL`)
	})
}

// Test_Model_SoftDelete_NaturalJoin_RawTables asserts that the base table of a NATURAL JOIN
// tables string is resolved without mistaking the join type word for an alias: the WHERE
// condition is the same as the one produced before issue #4754.
func Test_Model_SoftDelete_NaturalJoin_RawTables(t *testing.T) {
	var ctx = context.Background()
	gtest.C(t, func(t *gtest.T) {
		db := newDialectFakeDB("id", "deleted_at")
		sqlWithHolder, _ := db.Model("user u NATURAL JOIN user_detail ud").
			getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
		t.Assert(sqlWithHolder,
			`SELECT * FROM "user" u NATURAL JOIN user_detail ud WHERE "u"."deleted_at" IS NULL`)
	})
}

// Test_Model_SoftDelete_LeftJoin_WriteCondition asserts that GetDeleteCondition, used by update
// and delete statements, keeps returning the conditions of all the joined tables for WHERE.
func Test_Model_SoftDelete_LeftJoin_WriteCondition(t *testing.T) {
	var ctx = context.Background()
	gtest.C(t, func(t *gtest.T) {
		db := newDialectFakeDB("id", "deleted_at")
		model := db.Model("a", "x").LeftJoin("b", "y", "y.id=x.id")
		condition := model.softTimeMaintainer().GetDeleteCondition(ctx)
		t.Assert(condition, `"x"."deleted_at" IS NULL AND "y"."deleted_at" IS NULL`)
	})
}
