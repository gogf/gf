// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gdb

import (
	"context"
	"reflect"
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

// Test_SelectCacheItem_BinaryColumns verifies that the binary column values read from cache
// are the same as the ones read from database, for the cache adapters that serialize the
// result, for example the redis adapter.
// See https://github.com/gogf/gf/issues/2790
func Test_SelectCacheItem_BinaryColumns(t *testing.T) {
	// cacheBinaryColumn is the destination struct of the cached result.
	type cacheBinaryColumn struct {
		Id   int
		Test []byte
		Name string
	}
	var (
		// The `name` value of the first row is valid base64 on purpose.
		resultFromDatabase = Result{
			{"id": gvar.New(1), "test": gvar.New([]byte{0, 0, 0}), "name": gvar.New("AAAA")},
			{"id": gvar.New(2), "test": gvar.New([]byte{17, 17, 17}), "name": gvar.New("smith")},
		}
		expected = []cacheBinaryColumn{
			{Id: 1, Test: []byte{0, 0, 0}, Name: "AAAA"},
			{Id: 2, Test: []byte{17, 17, 17}, Name: "smith"},
		}
		restoreCases = []struct {
			name     string
			value    any
			expected any
		}{
			{
				name:     "marker shape is restored to binary",
				value:    map[string]any{cacheBinaryValueKey: "AAAA"},
				expected: []byte{0, 0, 0},
			},
			{
				name:     "plain base64 string keeps as it is",
				value:    "AAAA",
				expected: "AAAA",
			},
			{
				name:     "bare base64 string written by older versions keeps as it is",
				value:    "ERER",
				expected: "ERER",
			},
			{
				name:     "binary value of memory adapter is not decoded again",
				value:    []byte("AAAA"),
				expected: []byte("AAAA"),
			},
			{
				name:     "marker with extra keys keeps as it is",
				value:    map[string]any{cacheBinaryValueKey: "AAAA", "other": 1},
				expected: map[string]any{cacheBinaryValueKey: "AAAA", "other": 1},
			},
			{
				name:     "marker whose value is not in base64 keeps as it is",
				value:    map[string]any{cacheBinaryValueKey: "not base64!"},
				expected: map[string]any{cacheBinaryValueKey: "not base64!"},
			},
			{
				name:     "nil value keeps as it is",
				value:    nil,
				expected: nil,
			},
		}
	)

	// The result read from cache is the same as the one read from database.
	gtest.C(t, func(t *gtest.T) {
		var fromDatabase []cacheBinaryColumn
		t.AssertNil(resultFromDatabase.Structs(&fromDatabase))
		t.AssertEQ(fromDatabase, expected)

		// The binary values are wrapped, and the original result is not polluted.
		var encodedResult = encodeBinaryValues(resultFromDatabase)
		t.Assert(reflect.DeepEqual(resultFromDatabase[0]["test"].Val(), []byte{0, 0, 0}), true)
		t.Assert(reflect.DeepEqual(
			encodedResult[0]["test"].Val(), map[string]any{cacheBinaryValueKey: "AAAA"},
		), true)
		t.Assert(encodedResult[0]["name"].Val(), "AAAA")

		// The cache item serialized by the cache adapter, and read back from cache.
		encoded, err := json.Marshal(&selectCacheItem{Result: encodedResult})
		t.AssertNil(err)
		t.Assert(string(encoded), `{"Result":[`+
			`{"id":1,"name":"AAAA","test":{"__gfBytes":"AAAA"}},`+
			`{"id":2,"name":"smith","test":{"__gfBytes":"ERER"}}`+
			`],"FirstResultColumn":""}`)

		// The cache item read back from cache, the same as scanning the cached value.
		var cached selectCacheItem
		t.AssertNil(gvar.New(string(encoded)).Scan(&cached))
		cached.restoreBinaryValues(context.Background())
		var fromCache []cacheBinaryColumn
		t.AssertNil(cached.Result.Structs(&fromCache))
		t.AssertEQ(fromCache, expected)
	})

	// A cached value that cannot be decoded leaves the cache item nil, which the cache
	// reading treats as a cache miss instead of an error.
	gtest.C(t, func(t *gtest.T) {
		var (
			nilItem *selectCacheItem
			item    *selectCacheItem
		)
		t.AssertNil(gvar.New(nilItem).Scan(&item))
		t.AssertNil(item)
	})

	// The cached format of a result without binary values keeps as before.
	gtest.C(t, func(t *gtest.T) {
		var encodedResult = encodeBinaryValues(Result{{"name": gvar.New("john")}})
		encoded, err := json.Marshal(&selectCacheItem{Result: encodedResult})
		t.AssertNil(err)
		t.Assert(string(encoded), `{"Result":[{"name":"john"}],"FirstResultColumn":""}`)
	})

	// The binary values restored from cache.
	for _, c := range restoreCases {
		t.Run("Restore/"+c.name, func(t *testing.T) {
			gtest.C(t, func(t *gtest.T) {
				var item = &selectCacheItem{Result: Result{{"test": gvar.New(c.value)}}}
				item.restoreBinaryValues(context.Background())
				t.Assert(reflect.DeepEqual(item.Result[0]["test"].Val(), c.expected), true)
			})
		})
	}
}
