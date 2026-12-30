// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file tests the text of the field lists that a model joins with ',': the fields to select,
// with and without FieldsEx, and the results of GetFieldsStr and GetFieldsExStr.

package gdb

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

// Test_Model_FieldsStr_Quoting asserts that plain names are quoted, and that raw fields and fields
// with a bracket, a dot or a space are joined as they are.
func Test_Model_FieldsStr_Quoting(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			raw   = Raw("id")
			cases = []struct {
				fields []any
				expect string
			}{
				{nil, ``},
				{[]any{"id"}, `"id"`},
				{[]any{"id", "user_name"}, `"id","user_name"`},
				{[]any{"COUNT(1)", "SUM(score) AS total"}, `COUNT(1),SUM(score) AS total`},
				{[]any{"u.id", "id uid"}, `u.id,id uid`},
				{[]any{raw, &raw, Raw("a,b")}, `id,id,a,b`},
				{[]any{"id", "u.lang", raw, "MAX(id)", "name"}, `"id",u.lang,id,MAX(id),"name"`},
			}
		)
		for _, c := range cases {
			model := newDialectFakeDB().Model("t")
			for _, field := range c.fields {
				model = model.Fields(field)
			}
			t.Assert(model.getFieldsAsStr(), c.expect)
		}
	})
}

// Test_Model_FieldsStr_EmptyField asserts that empty fields before the first non-empty one add no
// ',', and that each later one does.
func Test_Model_FieldsStr_EmptyField(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			empty = Raw("")
			cases = []struct {
				fields []any
				expect string
			}{
				{[]any{empty}, ``},
				{[]any{empty, empty}, ``},
				{[]any{empty, "id"}, `"id"`},
				{[]any{empty, empty, "id", "lang"}, `"id","lang"`},
				{[]any{"id", empty, "lang"}, `"id",,"lang"`},
				{[]any{"id", empty}, `"id",`},
			}
		)
		for _, c := range cases {
			model := newDialectFakeDB().Model("t")
			for _, field := range c.fields {
				model = model.Fields(field)
			}
			t.Assert(model.getFieldsAsStr(), c.expect)
			// The fields go through the other loop if FieldsEx is given.
			t.Assert(model.FieldsEx("none").getFieldsFiltered(), c.expect)
		}
	})
}

// Test_Model_FieldsStr_Sql asserts the select and count statements built from the joined fields.
func Test_Model_FieldsStr_Sql(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			ctx   = context.Background()
			db    = newDialectFakeDB("id", "lang", "name")
			model = db.Model("t").Fields(Raw("")).Fields("id", "lang", "MAX(name) n")
		)
		sql, _ := model.getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
		t.Assert(sql, `SELECT "id","lang",MAX(name) n FROM "t"`)
		sql, _ = db.Model("t").Fields("lang").getFormattedSqlAndArgs(ctx, SelectTypeCount, false)
		t.Assert(sql, `SELECT COUNT("lang") FROM "t"`)
		sql, _ = db.Model("t").FieldsEx("lang").getFormattedSqlAndArgs(ctx, SelectTypeDefault, false)
		t.Assert(sql, `SELECT "id","name" FROM "t"`)
	})
}

// Test_Model_FieldsStr_FieldsEx asserts the fields that remain after FieldsEx excludes some of the
// table fields or of the given fields.
func Test_Model_FieldsStr_FieldsEx(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			db    = newDialectFakeDB("id", "lang", "name")
			cases = []struct {
				model  *Model
				expect string
			}{
				{db.Model("t").FieldsEx("id"), `"lang","name"`},
				{db.Model("t").FieldsEx("lang"), `"id","name"`},
				{db.Model("t").FieldsEx("name"), `"id","lang"`},
				{db.Model("t").FieldsEx("id", "lang", "name"), ``},
				{db.Model("t").Fields("id", "MAX(id) m", "name").FieldsEx("id"), `MAX(id) m,"name"`},
			}
		)
		for _, c := range cases {
			t.Assert(c.model.getFieldsFiltered(), c.expect)
		}
	})
}

// Test_Model_GetFieldsStr asserts that GetFieldsStr returns all table fields in sequence, each with
// the given prefix.
func Test_Model_GetFieldsStr(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(newDialectFakeDB("id").Model("t").GetFieldsStr(), `"id"`)

		model := newDialectFakeDB("id", "lang", "name").Model("t")
		t.Assert(model.GetFieldsStr(), `"id","lang","name"`)
		t.Assert(model.GetFieldsStr("u."), `"u"."id","u"."lang","u"."name"`)
		t.Assert(model.GetFieldsStr("u_"), `"u_id","u_lang","u_name"`)
	})
}

// Test_Model_GetFieldsExStr asserts that GetFieldsExStr returns the table fields in sequence without
// the excluded ones, each with the given prefix.
func Test_Model_GetFieldsExStr(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			model = newDialectFakeDB("id", "lang", "name").Model("t")
			cases = []struct {
				fieldsEx string
				prefix   []string
				expect   string
			}{
				{"", nil, `"id","lang","name"`},
				{"id", nil, `"lang","name"`},
				{"lang", nil, `"id","name"`},
				{"name", nil, `"id","lang"`},
				{"id, lang", nil, `"name"`},
				{"id,lang,name", nil, ``},
				{"lang", []string{"u."}, `"u"."id","u"."name"`},
			}
		)
		for _, c := range cases {
			fields, err := model.GetFieldsExStr(c.fieldsEx, c.prefix...)
			t.AssertNil(err)
			t.Assert(fields, c.expect)
		}
	})
}
