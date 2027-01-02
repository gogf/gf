// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gdb

import (
	"testing"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/test/gtest"
	"github.com/gogf/gf/v2/text/gstr"
)

// Test_Issue4699 tests negative values for Limit/Page/Offset should be treated as zero.
// See https://github.com/gogf/gf/issues/4699
func Test_Issue4699(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		// Create a base model for testing
		m := &Model{}

		// Test Limit with single negative parameter
		m1 := m.Limit(-1)
		t.AssertEQ(m1.limit, 0)

		// Test Limit with two parameters (start, limit) where both are negative
		m2 := m.Limit(-10, -5)
		t.AssertEQ(m2.start, 0)
		t.AssertEQ(m2.limit, 0)

		// Test Limit with mixed parameters (negative start, positive limit)
		m3 := m.Limit(-10, 5)
		t.AssertEQ(m3.start, 0)
		t.AssertEQ(m3.limit, 5)

		// Test Page with negative limit
		m4 := m.Page(1, -10)
		t.AssertEQ(m4.start, 0)
		t.AssertEQ(m4.limit, 0)

		// Test Page with negative limit on page 2
		m5 := m.Page(2, -10)
		t.AssertEQ(m5.start, 0) // (2-1) * 0 = 0
		t.AssertEQ(m5.limit, 0)

		// Test Offset with negative value
		m6 := m.Offset(-5)
		t.AssertEQ(m6.offset, 0)

		// Test Offset with positive value (sanity check)
		m7 := m.Offset(10)
		t.AssertEQ(m7.offset, 10)
	})
}

// Test_ScanValidateSingleFieldSpecified tests that validateSingleFieldSpecified
// and isSingleFieldSpecified correctly accept/reject various field configurations,
// especially the gdb.Raw case which bypasses len(m.fields) checks.
func Test_ScanValidateSingleFieldSpecified(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		// No fields at all → reject.
		m0 := &Model{}
		t.AssertNE(m0.validateSingleFieldSpecified(), nil)
		t.Assert(m0.isSingleFieldSpecified(), false)

		// Exactly one normal field → accept.
		m1 := &Model{fields: []any{"name"}}
		t.AssertNil(m1.validateSingleFieldSpecified())
		t.Assert(m1.isSingleFieldSpecified(), true)

		// Two normal fields → reject.
		m2 := &Model{fields: []any{"name", "age"}}
		t.AssertNE(m2.validateSingleFieldSpecified(), nil)
		t.Assert(m2.isSingleFieldSpecified(), false)

		// gdb.Raw("name,age") stored as one field entry → reject,
		// because it may expand to multiple columns at the SQL level.
		m3 := &Model{fields: []any{Raw("name,age")}}
		t.AssertNE(m3.validateSingleFieldSpecified(), nil)
		t.Assert(m3.isSingleFieldSpecified(), false)

		// FieldsEx only → accepted. FieldsEx can narrow the result to a single
		// column; with a nil db the column-count check is skipped, so validation
		// passes. isSingleFieldSpecified still reports false because FieldsEx is
		// not an explicit single-field declaration.
		m4 := &Model{fieldsEx: []any{"id"}}
		t.AssertNil(m4.validateSingleFieldSpecified())
		t.Assert(m4.isSingleFieldSpecified(), false)

		// gdb.Raw("name") as single field → accept, because it resolves to a
		// single column and is not an expanding field.
		m5 := &Model{fields: []any{Raw("name")}}
		t.AssertNil(m5.validateSingleFieldSpecified())
		t.Assert(m5.isSingleFieldSpecified(), true)

		// Wildcard "*" → reject (expands to all columns).
		m6 := &Model{fields: []any{"*"}}
		t.AssertNE(m6.validateSingleFieldSpecified(), nil)
		t.Assert(m6.isSingleFieldSpecified(), false)

		// Table-qualified wildcard "a.*" → reject (expands to all columns of alias a).
		m7 := &Model{fields: []any{"a.*"}}
		t.AssertNE(m7.validateSingleFieldSpecified(), nil)
		t.Assert(m7.isSingleFieldSpecified(), false)

		// COUNT(*) → accept (aggregate function, always produces one column).
		m8 := &Model{fields: []any{"COUNT(*)"}}
		t.AssertNil(m8.validateSingleFieldSpecified())
		t.Assert(m8.isSingleFieldSpecified(), true)

		// Fields and FieldsEx naming the same field → reject, because the only
		// field is filtered out and the projection would be empty.
		m9 := &Model{fields: []any{"name"}, fieldsEx: []any{"name"}}
		t.AssertNE(m9.validateSingleFieldSpecified(), nil)
		t.Assert(m9.isSingleFieldSpecified(), false)

		// FieldsEx naming another field → accept.
		m10 := &Model{fields: []any{"name"}, fieldsEx: []any{"age"}}
		t.AssertNil(m10.validateSingleFieldSpecified())
		t.Assert(m10.isSingleFieldSpecified(), true)

		// Explicit fields are counted after excluding columns. A surviving
		// wildcard or raw multi-column expression is still ambiguous.
		for _, fields := range [][]any{{"id", "name"}, {"name", "id"}} {
			m := &Model{fields: fields, fieldsEx: []any{"id", "id"}}
			t.AssertNil(m.validateSingleFieldSpecified())
			t.Assert(m.isSingleFieldSpecified(), true)
		}
		for _, fields := range [][]any{{"id", "age"}, {"id", "name", "title"}, {"id", "*"}, {"id", Raw("name,title")}} {
			m := &Model{fields: fields, fieldsEx: []any{"id", "age"}}
			t.AssertNE(m.validateSingleFieldSpecified(), nil)
			t.Assert(m.isSingleFieldSpecified(), false)
		}
	})
}

// Test_ScanIsExpandingFieldStr tests the field string parsing that decides whether a
// single Fields entry can expand to multiple result columns.
func Test_ScanIsExpandingFieldStr(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		// Wildcards, also with surrounding spaces.
		t.Assert(isExpandingFieldStr("*"), true)
		t.Assert(isExpandingFieldStr(" * "), true)
		t.Assert(isExpandingFieldStr("a.*"), true)
		t.Assert(isExpandingFieldStr(" a.* "), true)

		// Top-level commas.
		t.Assert(isExpandingFieldStr("name,age"), true)
		t.Assert(isExpandingFieldStr("name, age"), true)

		// Commas nested in parentheses are function arguments, not column separators.
		t.Assert(isExpandingFieldStr("COUNT(DISTINCT `id`,`username`)"), false)
		t.Assert(isExpandingFieldStr("COUNT(*)"), false)

		// Commas inside quoted identifiers or string literals are not separators.
		t.Assert(isExpandingFieldStr("`a,b`"), false)
		t.Assert(isExpandingFieldStr(`"a,b"`), false)
		t.Assert(isExpandingFieldStr("'a,b'"), false)
		t.Assert(isExpandingFieldStr("[a,b]"), false)
		t.Assert(isExpandingFieldStr("CONCAT(`a,b`, 'x,y')"), false)

		// Plain single columns.
		t.Assert(isExpandingFieldStr("name"), false)
		t.Assert(isExpandingFieldStr("a.name"), false)
	})
}

// Test_ScanValidateFieldsExSingleColumn tests validateFieldsExSingleColumn with a real
// DB, so that the column-count check is actually exercised instead of being skipped
// by a nil db.
func Test_ScanValidateFieldsExSingleColumn(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		db := newDialectFakeDB("id", "name", "age")

		// FieldsEx leaves exactly one column → accept.
		t.AssertNil(db.Model("a").FieldsEx("id", "name").validateSingleFieldSpecified())

		// FieldsEx leaves two columns → reject.
		err := db.Model("a").FieldsEx("id").validateSingleFieldSpecified()
		t.AssertNE(err, nil)
		t.Assert(gstr.Contains(err.Error(), "FieldsEx leaves 2 columns"), true)

		// A repeated exclusion is counted only once.
		err = db.Model("a").FieldsEx("id", "id").validateSingleFieldSpecified()
		t.AssertNE(err, nil)
		t.Assert(gstr.Contains(err.Error(), "FieldsEx leaves 2 columns"), true)

		// An unknown field does not reduce the column count.
		err = db.Model("a").FieldsEx("unknown").validateSingleFieldSpecified()
		t.AssertNE(err, nil)
		t.Assert(gstr.Contains(err.Error(), "FieldsEx leaves 3 columns"), true)

		// A single table with an alias is still a single table operation.
		t.AssertNil(db.Model("a u").FieldsEx("id", "name").validateSingleFieldSpecified())
		t.AssertNil(db.Model("a AS u").FieldsEx("id", "name").validateSingleFieldSpecified())
	})
	gtest.C(t, func(t *gtest.T) {
		// In a join statement the columns of all joined tables are counted.
		db := newDialectFakeDB("id", "name")
		err := db.Model("a").LeftJoin("b", "b.id=a.id").
			FieldsEx("a.id", "a.name", "b.id").
			validateSingleFieldSpecified()
		t.AssertNil(err)

		err = db.Model("a").LeftJoin("b", "b.id=a.id").
			FieldsEx("a.id", "a.name").
			validateSingleFieldSpecified()
		t.AssertNE(err, nil)
		t.Assert(gstr.Contains(err.Error(), "FieldsEx leaves 2 columns"), true)
	})
}

// Test_Issue4747 tests that Record.Struct and Result.Structs convert nested
// Result values wrapped by gvar.Var at every level.
// See https://github.com/gogf/gf/issues/4747
func Test_Issue4747(t *testing.T) {
	type BuyTrack struct {
		BuyTrackId     *uint    `json:"buy_track_id"`
		BuyTrackName   *string  `json:"buy_track_name"`
		BuyTrackWeight *float64 `json:"buy_track_weight"`
	}
	type Track struct {
		TrackId      *uint      `json:"track_id"`
		TrackWeight  *float64   `json:"track_weight"`
		BuyTrackList []BuyTrack `json:"buy_track_list"`
	}
	type Item struct {
		ItemId    *uint   `json:"item_id"`
		TrackList []Track `json:"track_list"`
	}
	var (
		buyTrackList = Result{{
			"buy_track_id":     gvar.New(1),
			"buy_track_name":   gvar.New("1111"),
			"buy_track_weight": gvar.New("2.5"),
		}}
		trackList = Result{{
			"track_id":       gvar.New(2),
			"track_weight":   gvar.New("3.5"),
			"buy_track_list": gvar.New(buyTrackList),
		}}
		item = Record{
			"item_id":    gvar.New(3),
			"track_list": gvar.New(trackList),
		}
	)
	gtest.C(t, func(t *gtest.T) {
		var info Item
		t.AssertNil(item.Struct(&info))
		t.Assert(*info.ItemId, 3)
		t.Assert(len(info.TrackList), 1)
		t.Assert(*info.TrackList[0].TrackId, 2)
		t.Assert(*info.TrackList[0].TrackWeight, 3.5)
		t.Assert(len(info.TrackList[0].BuyTrackList), 1)
		t.Assert(*info.TrackList[0].BuyTrackList[0].BuyTrackId, 1)
		t.Assert(*info.TrackList[0].BuyTrackList[0].BuyTrackName, "1111")
		t.Assert(*info.TrackList[0].BuyTrackList[0].BuyTrackWeight, 2.5)
	})
	gtest.C(t, func(t *gtest.T) {
		var list []Item
		t.AssertNil(Result{item}.Structs(&list))
		t.Assert(len(list), 1)
		t.Assert(*list[0].ItemId, 3)
		t.Assert(len(list[0].TrackList), 1)
		t.Assert(*list[0].TrackList[0].TrackWeight, 3.5)
		t.Assert(len(list[0].TrackList[0].BuyTrackList), 1)
		t.Assert(*list[0].TrackList[0].BuyTrackList[0].BuyTrackWeight, 2.5)
	})
	// Record.Map keeps the nested Result as it is.
	gtest.C(t, func(t *gtest.T) {
		_, ok := item.Map()["track_list"].(Result)
		t.Assert(ok, true)
	})
}

// Test_Issue4787 tests that Result.Structs fills map slices with the record
// values, the same as Result.List, instead of leaving empty maps.
// See https://github.com/gogf/gf/issues/4787
func Test_Issue4787(t *testing.T) {
	var result = Result{
		{"id": gvar.New(1), "name": gvar.New("john")},
		{"id": gvar.New(2), "name": gvar.New("smith")},
	}
	gtest.C(t, func(t *gtest.T) {
		var list []map[string]any
		t.AssertNil(result.Structs(&list))
		t.Assert(len(list), 2)
		t.AssertEQ(list[0]["id"], 1)
		t.AssertEQ(list[0]["name"], "john")
		t.AssertEQ(list[1]["id"], 2)
		t.AssertEQ(list[1]["name"], "smith")
	})
	gtest.C(t, func(t *gtest.T) {
		var list []*map[string]any
		t.AssertNil(result.Structs(&list))
		t.Assert(len(list), 2)
		t.AssertEQ((*list[0])["name"], "john")
		t.AssertEQ((*list[1])["name"], "smith")
	})
	gtest.C(t, func(t *gtest.T) {
		var list []map[string]string
		t.AssertNil(result.Structs(&list))
		t.Assert(len(list), 2)
		t.AssertEQ(list[0]["id"], "1")
		t.AssertEQ(list[1]["name"], "smith")
	})
}

// Test_Issue4401 tests that scanning JSON/map fields containing nested primitive
// slice fields converts plain non-iVal slices, JSON strings, bytes, and nil cleanly.
// See https://github.com/gogf/gf/issues/4401
func Test_Issue4401(t *testing.T) {
	type SharedRelation struct {
		Key         string  `json:"key"`
		SharedOrgId []int64 `json:"sharedOrgId"`
		SharedDepId []int64 `json:"sharedDepId"`
	}
	type SsoRoleItem struct {
		Id             int64                      `json:"id"`
		Name           string                     `json:"name"`
		Pk             []string                   `json:"pk"`
		SharedRelation map[string]*SharedRelation `json:"sharedRelation"`
	}

	gtest.C(t, func(t *gtest.T) {
		record := Record{
			"id":             gvar.New(1),
			"name":           gvar.New("admin"),
			"pk":             gvar.New(`["read","write"]`),
			"sharedRelation": gvar.New(`{"CRM_CLIENT_TITLE:R":{"key":"CRM_CLIENT_TITLE:R","sharedDepId":null,"sharedOrgId":[1,2]}}`),
		}
		var data *SsoRoleItem
		t.AssertNil(record.Struct(&data))
		t.AssertNE(data, nil)
		t.AssertEQ(data.Id, int64(1))
		t.AssertEQ(data.Name, "admin")
		t.AssertEQ(data.Pk, []string{"read", "write"})
		rel := data.SharedRelation["CRM_CLIENT_TITLE:R"]
		t.AssertNE(rel, nil)
		t.AssertEQ(rel.Key, "CRM_CLIENT_TITLE:R")
		t.AssertEQ(rel.SharedOrgId, []int64{1, 2})
		t.AssertNil(rel.SharedDepId)
	})

	gtest.C(t, func(t *gtest.T) {
		type Inner struct {
			Tags   []string  `json:"tags"`
			Ids    []int64   `json:"ids"`
			Scores []float64 `json:"scores"`
			Empty  []int32   `json:"empty"`
		}
		var out Inner
		src := map[string]any{
			"tags":   `["go","gf"]`,
			"ids":    []byte(`[10,20]`),
			"scores": []any{1.5, 2.5},
			"empty":  gvar.New(nil),
		}
		t.AssertNil(GetConverter().Struct(src, &out))
		t.AssertEQ(out.Tags, []string{"go", "gf"})
		t.AssertEQ(out.Ids, []int64{10, 20})
		t.AssertEQ(out.Scores, []float64{1.5, 2.5})
		t.AssertNil(out.Empty)
	})

	gtest.C(t, func(t *gtest.T) {
		type Bad struct {
			Ids []int64 `json:"ids"`
		}
		var out Bad
		t.AssertNE(GetConverter().Struct(map[string]any{"ids": 123}, &out), nil)
	})
}
