// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gdb

import (
	"context"
	"reflect"
	"sort"
	"testing"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/internal/json"
	"github.com/gogf/gf/v2/test/gtest"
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

// Test_SelectCacheItem_BinaryColumns verifies that the binary column values of a cached
// SELECT result are the same as the ones read from database, for the cache adapters that
// serialize the result into a string, for example the redis adapter.
func Test_SelectCacheItem_BinaryColumns(t *testing.T) {
	// cacheBinaryColumn is the destination struct of the cached result, in which the
	// column `test` is a binary one.
	type cacheBinaryColumn struct {
		Id   int
		Test []byte
		Name string
	}
	var (
		markCases = []struct {
			name     string
			result   Result
			expected []string
		}{
			{
				name:     "no binary column",
				result:   Result{{"id": gvar.New(1), "name": gvar.New("john")}},
				expected: nil,
			},
			{
				name:     "one binary column",
				result:   Result{{"test": gvar.New([]byte{0, 0, 0})}},
				expected: []string{"test"},
			},
			{
				name: "multiple rows and columns without duplication",
				result: Result{
					{"a": gvar.New([]byte{1}), "b": gvar.New([]byte{2}), "c": gvar.New("john")},
					{"a": gvar.New([]byte{3}), "b": gvar.New([]byte{4})},
				},
				expected: []string{"a", "b"},
			},
			{
				name:     "nil binary value",
				result:   Result{{"test": gvar.New([]byte(nil))}},
				expected: []string{"test"},
			},
			{
				name:     "empty result",
				result:   Result{},
				expected: nil,
			},
		}
		restoreCases = []struct {
			name     string
			result   Result
			binary   []string
			expected map[string]any
		}{
			{
				name:     "base64 string is restored to binary",
				result:   Result{{"test": gvar.New("AAAA")}},
				binary:   []string{"test"},
				expected: map[string]any{"test": []byte{0, 0, 0}},
			},
			{
				name:     "binary value of memory adapter is not decoded again",
				result:   Result{{"test": gvar.New([]byte("AAAA"))}},
				binary:   []string{"test"},
				expected: map[string]any{"test": []byte("AAAA")},
			},
			{
				name:     "string column that is not recorded keeps as it is",
				result:   Result{{"note": gvar.New("AAAA")}},
				expected: map[string]any{"note": "AAAA"},
			},
			{
				name:     "value that is not in base64 keeps as it is",
				result:   Result{{"test": gvar.New("not base64!")}},
				binary:   []string{"test"},
				expected: map[string]any{"test": "not base64!"},
			},
			{
				name:     "nil value keeps as it is",
				result:   Result{{"test": gvar.New(nil)}},
				binary:   []string{"test"},
				expected: map[string]any{"test": nil},
			},
			{
				name:     "column that is missing in the row is ignored",
				result:   Result{{"id": gvar.New(1)}},
				binary:   []string{"test"},
				expected: map[string]any{"id": 1},
			},
		}
	)

	// The cached format of a result without binary columns keeps as before.
	gtest.C(t, func(t *gtest.T) {
		var item = &selectCacheItem{Result: Result{{"name": gvar.New("john")}}}
		item.markBinaryColumns()
		t.AssertNil(item.Binary)
		encoded, err := json.Marshal(item)
		t.AssertNil(err)
		t.Assert(string(encoded), `{"Result":[{"name":"john"}],"FirstResultColumn":""}`)
	})

	// The binary columns recorded before saving the result to cache.
	for _, c := range markCases {
		t.Run("Mark/"+c.name, func(t *testing.T) {
			gtest.C(t, func(t *gtest.T) {
				var item = &selectCacheItem{Result: c.result}
				item.markBinaryColumns()
				// The recording order is not fixed as the columns are iterated from a map.
				sort.Strings(item.Binary)
				t.Assert(reflect.DeepEqual(item.Binary, c.expected), true)
			})
		})
	}

	// The binary columns restored after reading the result from cache.
	for _, c := range restoreCases {
		t.Run("Restore/"+c.name, func(t *testing.T) {
			gtest.C(t, func(t *gtest.T) {
				var item = &selectCacheItem{Result: c.result, Binary: c.binary}
				item.restoreBinaryColumns(context.Background())
				t.Assert(len(item.Result[0]), len(c.expected))
				for columnName, expectedValue := range c.expected {
					t.Assert(reflect.DeepEqual(item.Result[0][columnName].Val(), expectedValue), true)
				}
			})
		})
	}
}
