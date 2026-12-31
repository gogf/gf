// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file tests soft delete condition parsing when Model tables contain parenthesized subqueries.

package gdb

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

// Test_Model_SoftTime_Subquery_GetDeleteCondition verifies that GetDeleteCondition ignores
// parenthesized subqueries containing commas or JOINs and does not issue bogus TableFields lookups.
func Test_Model_SoftTime_Subquery_GetDeleteCondition(t *testing.T) {
	ctx := context.Background()

	// A parenthesis in a comment must not hide the outer join.
	gtest.C(t, func(t *gtest.T) {
		for _, subquery := range []string{
			`(SELECT /* ( */ id FROM t)`,
			`(SELECT '/*' AS label, id FROM t)`,
		} {
			db := newDialectFakeDB("id", "deleted_at")
			outer := db.Model(subquery + " AS u LEFT JOIN orders o ON (o.id=u.id)")
			t.Assert(outer.softTimeMaintainer().GetDeleteCondition(ctx), `"o"."deleted_at" IS NULL`)
		}
	})

	gtest.C(t, func(t *gtest.T) {
		db := newDialectFakeDB("id", "name", "age")
		subModel := db.Model("test_bug").Fields("name", "age")
		outer := db.Model("? as u", subModel)
		lookupsBefore := len(db.lookups)

		cond := outer.softTimeMaintainer().GetDeleteCondition(ctx)
		t.Assert(cond, "")
		t.Assert(len(db.lookups), lookupsBefore)
	})

	gtest.C(t, func(t *gtest.T) {
		db := newDialectFakeDB("id", "name", "age")
		subModel := db.Model("test_bug").Group("name").Group("age").Having("age > ", 1)
		outer := db.Model("? as u", subModel)
		lookupsBefore := len(db.lookups)

		cond := outer.softTimeMaintainer().GetDeleteCondition(ctx)
		t.Assert(cond, "")
		t.Assert(len(db.lookups), lookupsBefore)
	})

	gtest.C(t, func(t *gtest.T) {
		db := newDialectFakeDB("id", "name", "deleted_at")
		subModel := db.Model("a").LeftJoin("b", "b.id=a.id").Fields("a.id", "b.name")
		outer := db.Model("? as u", subModel)
		lookupsBefore := len(db.lookups)

		cond := outer.softTimeMaintainer().GetDeleteCondition(ctx)
		t.Assert(cond, "")
		t.Assert(len(db.lookups), lookupsBefore)
	})

	gtest.C(t, func(t *gtest.T) {
		db := newDialectFakeDB("id", "name", "deleted_at")
		subModel := db.Model("test_bug").Fields("id", "name")
		outer := db.Model("? as u", subModel).LeftJoin("other o", "o.id=u.id")
		lookupsBefore := len(db.lookups)

		cond := outer.softTimeMaintainer().GetDeleteCondition(ctx)
		t.Assert(cond, `"o"."deleted_at" IS NULL`)
		t.Assert(db.lookups[lookupsBefore:], []string{"#other"})
	})

	gtest.C(t, func(t *gtest.T) {
		db := newDialectFakeDB("id", "name", "deleted_at")
		subModel := db.Model("test_bug").Fields("id", "name")
		outer := db.Model("? as u, other o", subModel)
		lookupsBefore := len(db.lookups)

		cond := outer.softTimeMaintainer().GetDeleteCondition(ctx)
		t.Assert(cond, `"o"."deleted_at" IS NULL`)
		t.Assert(db.lookups[lookupsBefore:], []string{"#other"})
	})

	gtest.C(t, func(t *gtest.T) {
		db := newDialectFakeDB("id", "name", "deleted_at")
		subModel := db.Model("test_bug").Where("name", "a)b,c").Fields("id", "name")
		outer := db.Model("? as u", subModel)
		lookupsBefore := len(db.lookups)

		cond := outer.softTimeMaintainer().GetDeleteCondition(ctx)
		t.Assert(cond, "")
		t.Assert(len(db.lookups), lookupsBefore)
	})
}

// Test_MaskParenthesizedContent verifies parenthesized content masking with nested parentheses,
// quoted literals, and escaped quotes.
func Test_MaskParenthesizedContent(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(maskParenthesizedContent(`user u, user_detail ud`), `user u, user_detail ud`)
		t.Assert(maskParenthesizedContent(`"t""1" u /* ) */ JOIN b ON (u.id=b.id)`), `"t""1" u   JOIN b ON ()`)
		t.Assert(maskParenthesizedContent(`(SELECT 1 /* unfinished`), "(")
		t.Assert(maskParenthesizedContent(`(SELECT 1 -- unfinished`), "(")
		t.Assert(maskParenthesizedContent("(SELECT -- (\n id FROM t) AS u"), "() AS u")
		t.Assert(
			maskParenthesizedContent(`(SELECT COALESCE(a, b) FROM t1 WHERE s = 'x)''y\)z') as u`),
			`() as u`,
		)
		t.Assert(
			maskParenthesizedContent(`"t1" a LEFT JOIN (SELECT x, y FROM "t2") as b ON (b.id = a.id)`),
			`"t1" a LEFT JOIN () as b ON ()`,
		)
		t.Assert(
			maskParenthesizedContent(`"t""1" u`),
			`"t""1" u`,
		)
	})
}
