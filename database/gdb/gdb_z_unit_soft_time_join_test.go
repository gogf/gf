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
	"runtime"
	"strings"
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

// tableColumnsFakeDB is a partitionFakeDB that reports the columns of each table by its name,
// and none for a table it does not know.
type tableColumnsFakeDB struct {
	*partitionFakeDB
	tableColumns map[string][]string
	// fieldCalls counts the TableFields calls of each table.
	fieldCalls map[string]int
	// deleteQuoteCalls counts the GetChars calls made while buildDeleteCondition quotes the
	// identifiers of a soft delete condition, so the number of times a statement computes its
	// soft delete conditions is observable through it. GetChars calls made by any other code,
	// such as the lookup of the soft delete column, are not counted, so the count does not
	// change when that code does.
	deleteQuoteCalls int
}

// newTableColumnsFakeDB returns a tableColumnsFakeDB with the given columns of each table.
func newTableColumnsFakeDB(tableColumns map[string][]string) *tableColumnsFakeDB {
	db := &tableColumnsFakeDB{
		partitionFakeDB: newPartitionFakeDB(true),
		tableColumns:    tableColumns,
		fieldCalls:      make(map[string]int),
	}
	db.Core.db = db
	return db
}

// GetChars counts the quoting of identifiers made by buildDeleteCondition.
func (d *tableColumnsFakeDB) GetChars() (string, string) {
	if d.calledByBuildDeleteCondition() {
		d.deleteQuoteCalls++
	}
	return d.partitionFakeDB.GetChars()
}

// calledByBuildDeleteCondition returns whether buildDeleteCondition is in the current call stack.
func (d *tableColumnsFakeDB) calledByBuildDeleteCondition() bool {
	pcs := make([]uintptr, 16)
	frames := runtime.CallersFrames(pcs[:runtime.Callers(2, pcs)])
	for {
		frame, more := frames.Next()
		if strings.HasSuffix(frame.Function, ".buildDeleteCondition") {
			return true
		}
		if !more {
			return false
		}
	}
}

// TableFields returns the datetime columns of the table, none for an unknown table.
func (d *tableColumnsFakeDB) TableFields(_ context.Context, table string, _ ...string) (map[string]*TableField, error) {
	d.fieldCalls[table]++
	fields := make(map[string]*TableField)
	for i, column := range d.tableColumns[table] {
		fields[column] = &TableField{Index: i, Name: column, Type: "datetime"}
	}
	return fields, nil
}

// Test_Model_SoftDelete_LeftJoin_MainTableWithoutSoftDelete asserts that a main table without a
// soft delete column leaves no WHERE condition when only the LEFT JOIN table has one, which is
// moved into its ON clause without falling back to the table of a single-table Model.
func Test_Model_SoftDelete_LeftJoin_MainTableWithoutSoftDelete(t *testing.T) {
	var ctx = context.Background()
	gtest.C(t, func(t *gtest.T) {
		db := newTableColumnsFakeDB(map[string][]string{
			"a": {"id"},
			"b": {"id", "deleted_at"},
		})
		model := db.Model("a", "x").LeftJoin("b", "y", "y.id=x.id")
		sqlWithHolder, _ := model.getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
		t.Assert(sqlWithHolder,
			`SELECT * FROM "a" AS "x" LEFT JOIN "b" AS "y" ON ("y"."deleted_at" IS NULL) AND (y.id=x.id)`)
		sqlWithHolder, _ = model.getFormattedSqlAndArgs(ctx, SelectTypeCount, false)
		t.Assert(sqlWithHolder,
			`SELECT COUNT(1) FROM "a" AS "x" LEFT JOIN "b" AS "y" ON ("y"."deleted_at" IS NULL) AND (y.id=x.id)`)

		// The main table is looked up once per statement only as the base table of the joins,
		// without a second lookup as the table of a single-table Model.
		db = newTableColumnsFakeDB(map[string][]string{
			"a": {"id"},
			"b": {"id", "deleted_at"},
		})
		_, _ = db.Model("a", "x").LeftJoin("b", "y", "y.id=x.id").getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
		t.Assert(db.fieldCalls["a"], 1)
		t.Assert(db.fieldCalls["b"], 1)
	})
}

// Test_Model_SoftDelete_LeftJoin_Partition asserts that the partition clause follows the soft
// delete rewrite of the table expression: it stays right after the first table name, and the alias
// of the main table is not affected by it.
func Test_Model_SoftDelete_LeftJoin_Partition(t *testing.T) {
	var ctx = context.Background()
	gtest.C(t, func(t *gtest.T) {
		db := newTableColumnsFakeDB(map[string][]string{
			"a": {"id", "deleted_at"},
			"b": {"id", "deleted_at"},
		})
		model := db.Model("a", "x").Partition("p0").LeftJoin("b", "y", "y.id=x.id")
		sqlWithHolder, _ := model.getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
		t.Assert(sqlWithHolder,
			`SELECT * FROM "a" PARTITION (p0) AS "x" LEFT JOIN "b" AS "y" `+
				`ON ("y"."deleted_at" IS NULL) AND (y.id=x.id) WHERE "x"."deleted_at" IS NULL`)
		sqlWithHolder, _ = model.getFormattedSqlAndArgs(ctx, SelectTypeCount, false)
		t.Assert(sqlWithHolder,
			`SELECT COUNT(1) FROM "a" PARTITION (p0) AS "x" LEFT JOIN "b" AS "y" `+
				`ON ("y"."deleted_at" IS NULL) AND (y.id=x.id) WHERE "x"."deleted_at" IS NULL`)

		// The soft delete condition and the table expression are computed once per statement,
		// and the partition clause is formatted once.
		db = newTableColumnsFakeDB(map[string][]string{
			"a": {"id", "deleted_at"},
			"b": {"id", "deleted_at"},
		})
		_, _ = db.Model("a", "x").Partition("p0").LeftJoin("b", "y", "y.id=x.id").
			getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
		t.Assert(db.fieldCalls["a"], 1)
		t.Assert(db.fieldCalls["b"], 1)
		t.Assert(len(db.calls), 1)

		// Building the conditions of the two tables quotes the column and the table prefix of each,
		// 4 identifiers per computation, so a second computation of them, as before, raises the
		// count from 4 to 8.
		before := db.deleteQuoteCalls
		_, _ = db.Model("a", "x").LeftJoin("b", "y", "y.id=x.id").getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
		t.Assert(db.deleteQuoteCalls-before, 4)
	})
}

// Test_Model_SoftDelete_Join_RawTables asserts the tables strings: a bare JOIN resolves its base
// table like the other join types, and an ON condition not wrapped as a whole by one parenthesis
// group keeps the soft delete condition of the LEFT JOIN table in the WHERE clause.
func Test_Model_SoftDelete_Join_RawTables(t *testing.T) {
	var ctx = context.Background()
	gtest.C(t, func(t *gtest.T) {
		for _, c := range []struct {
			tables string
			expect string
		}{
			{
				`a x JOIN b y ON (y.id=x.id)`,
				`SELECT * FROM "a" x JOIN b y ON (y.id=x.id) WHERE "x"."deleted_at" IS NULL AND "y"."deleted_at" IS NULL`,
			},
			{
				`a x LEFT JOIN b y ON (y.id=x.id) OR (y.parent_id=x.id)`,
				`SELECT * FROM "a" x LEFT JOIN b y ON (y.id=x.id) OR (y.parent_id=x.id) ` +
					`WHERE "x"."deleted_at" IS NULL AND "y"."deleted_at" IS NULL`,
			},
			{
				`a x LEFT JOIN b y ON (y.id=x.id /* ) JOIN */) OR (y.parent_id=x.id)`,
				`SELECT * FROM "a" x LEFT JOIN b y ON (y.id=x.id /* ) JOIN */) OR (y.parent_id=x.id) ` +
					`WHERE "x"."deleted_at" IS NULL AND "y"."deleted_at" IS NULL`,
			},
			{
				"a x LEFT JOIN b y ON (y.id=x.id -- ) JOIN\n) OR (y.parent_id=x.id)",
				"SELECT * FROM \"a\" x LEFT JOIN b y ON (y.id=x.id -- ) JOIN\n) OR (y.parent_id=x.id) " +
					`WHERE "x"."deleted_at" IS NULL AND "y"."deleted_at" IS NULL`,
			},
			{
				`a x LEFT JOIN b y ON (y.id=x.id /* ) */ AND y.t='/*')`,
				`SELECT * FROM "a" x LEFT JOIN b y ON ("y"."deleted_at" IS NULL) AND (y.id=x.id /* ) */ AND y.t='/*') ` +
					`WHERE "x"."deleted_at" IS NULL`,
			},
			{
				`a x LEFT JOIN b y ON (y.id=x.id AND (y.t=')')) LEFT JOIN c z ON (z.id=x.id)`,
				`SELECT * FROM "a" x LEFT JOIN b y ON ("y"."deleted_at" IS NULL) AND (y.id=x.id AND (y.t=')')) ` +
					`LEFT JOIN c z ON ("z"."deleted_at" IS NULL) AND (z.id=x.id) WHERE "x"."deleted_at" IS NULL`,
			},
			{
				// A join that is only in a comment is not a join of the query.
				`a x LEFT JOIN b y ON (y.id=x.id /* LEFT JOIN c z ON (z.id=x.id) */)`,
				`SELECT * FROM "a" x LEFT JOIN b y ON ("y"."deleted_at" IS NULL) AND ` +
					`(y.id=x.id /* LEFT JOIN c z ON (z.id=x.id) */) WHERE "x"."deleted_at" IS NULL`,
			},
			{
				"a x -- LEFT JOIN c z ON (z.id=x.id)\nLEFT JOIN b y ON (y.id=x.id)",
				"SELECT * FROM \"a\" x -- LEFT JOIN c z ON (z.id=x.id)\nLEFT JOIN b y ON (\"y\".\"deleted_at\" IS NULL) AND " +
					`(y.id=x.id) WHERE "x"."deleted_at" IS NULL`,
			},
			{
				// An unfinished join in a comment does not hide the join after it.
				`a x /* LEFT JOIN c */ LEFT JOIN b y ON (y.id=x.id)`,
				`SELECT * FROM "a" x /* LEFT JOIN c */ LEFT JOIN b y ON ("y"."deleted_at" IS NULL) AND (y.id=x.id) ` +
					`WHERE "x"."deleted_at" IS NULL`,
			},
			{
				// The join inside the sub query belongs to it: c is out of scope of the outer query.
				`a x LEFT JOIN (SELECT b.id FROM b LEFT JOIN c ON (c.id=b.id)) AS y ON (y.id=x.id)`,
				`SELECT * FROM "a" x LEFT JOIN (SELECT b.id FROM b LEFT JOIN c ON (c.id=b.id)) AS y ON (y.id=x.id) ` +
					`WHERE "x"."deleted_at" IS NULL`,
			},
			{
				// Consecutive joins inside the sub query: the ON clause of its LEFT JOIN is kept as is.
				`a x LEFT JOIN (SELECT b.id FROM b LEFT JOIN c ON (c.id=b.id) LEFT JOIN d ON (d.id=b.id)) AS y ON (y.id=x.id)`,
				`SELECT * FROM "a" x LEFT JOIN (SELECT b.id FROM b LEFT JOIN c ON (c.id=b.id) LEFT JOIN d ON (d.id=b.id)) AS y ` +
					`ON (y.id=x.id) WHERE "x"."deleted_at" IS NULL`,
			},
			{
				// A join of a sub query inside the ON condition belongs to that sub query too.
				`a x LEFT JOIN b y ON (y.id IN (SELECT c.id FROM c LEFT JOIN d ON (d.id=c.id)))`,
				`SELECT * FROM "a" x LEFT JOIN b y ON ("y"."deleted_at" IS NULL) AND ` +
					`(y.id IN (SELECT c.id FROM c LEFT JOIN d ON (d.id=c.id))) WHERE "x"."deleted_at" IS NULL`,
			},
			{
				`a x LEFT JOIN (SELECT b.id FROM b JOIN c ON c.id=b.id) AS y ON (y.id=x.id) LEFT JOIN d z ON (z.id=x.id)`,
				`SELECT * FROM "a" x LEFT JOIN (SELECT b.id FROM b JOIN c ON c.id=b.id) AS y ON (y.id=x.id) ` +
					`LEFT JOIN d z ON ("z"."deleted_at" IS NULL) AND (z.id=x.id) WHERE "x"."deleted_at" IS NULL`,
			},
		} {
			db := newDialectFakeDB("id", "deleted_at")
			sqlWithHolder, _ := db.Model(c.tables).getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
			t.Assert(sqlWithHolder, c.expect)
		}
	})
}

// Test_isWrappedOnCondition checks the parenthesis test of an ON condition directly, including
// the fallbacks for a comment, a quote or a parenthesis group that the tables string never closes.
func Test_isWrappedOnCondition(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		for _, c := range []struct {
			tables string
			expect bool
		}{
			{`(y.id=x.id)`, true},
			{`(y.id=x.id) LEFT JOIN c z ON (z.id=x.id)`, true},
			{`(y.id=x.id) OR (y.parent_id=x.id)`, false},
			{`(y.id=x.id /* unterminated`, false},
			{`(y.id=x.id -- no newline`, false},
			{`(y.id=x.id`, false},
			{`(y.t=')`, false},
		} {
			t.Assert(isWrappedOnCondition(c.tables, 0), c.expect)
		}
	})
}

// Test_maskNestedTables checks that the content of every parenthesis group, quote and comment is
// blanked out without moving the rest of the tables string.
func Test_maskNestedTables(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		for _, c := range []struct {
			tables string
			expect string
		}{
			{"a x LEFT JOIN b y ON (y.id=x.id)", "a x LEFT JOIN b y ON (xxxxxxxxx)"},
			{"a JOIN (b JOIN (c)) y ON (1)", "a JOIN (xxxxxxxxxx) y ON (x)"},
			{"a JOIN `b c` y ON (y.t=')')", "a JOIN xxxxx y ON (xxxxxxx)"},
			{"a /* JOIN b */ JOIN c", "a              JOIN c"},
			{"a -- JOIN b\nJOIN c", "a          \nJOIN c"},
			{"a /* JOIN b", "a          "},
			{"a -- JOIN b", "a          "},
			{"a 'JOIN b", "a xxxxxxx"},
			{"a ) JOIN b", "a ) JOIN b"},
		} {
			t.Assert(maskNestedTables(c.tables), c.expect)
		}
	})
}
