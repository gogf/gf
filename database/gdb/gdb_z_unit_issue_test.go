// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gdb

import (
	"context"
	stdjson "encoding/json"
	"fmt"
	"reflect"
	"sort"
	"sync"
	"testing"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/internal/json"
	"github.com/gogf/gf/v2/os/gcache"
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

// memoryCacheDB is a minimal DB serving only the SELECT cache-hit path in tests.
type memoryCacheDB struct {
	DB
	core   *Core
	cache  *gcache.Cache
	group  string
	schema string
}

// GetCache returns the test cache.
func (d *memoryCacheDB) GetCache() *gcache.Cache { return d.cache }

// GetCore returns the test core.
func (d *memoryCacheDB) GetCore() *Core { return d.core }

// GetGroup returns the test group.
func (d *memoryCacheDB) GetGroup() string { return d.group }

// GetSchema returns the test schema.
func (d *memoryCacheDB) GetSchema() string { return d.schema }

// GetChars returns empty identifier quotes.
func (d *memoryCacheDB) GetChars() (charLeft string, charRight string) { return "", "" }

// cacheBinaryColumn mirrors the test table rows used to verify binary cache results.
type cacheBinaryColumn struct {
	Id   int
	Test []byte
	Name string
}

var (
	// cacheTestResult has a first-row name that is deliberately valid base64.
	cacheTestResult = Result{
		{"id": gvar.New(1), "test": gvar.New([]byte{0, 0, 0}), "name": gvar.New("AAAA")},
		{"id": gvar.New(2), "test": gvar.New([]byte{17, 17, 17}), "name": gvar.New("smith")},
	}
	cacheTestRows = []cacheBinaryColumn{
		{Id: 1, Test: []byte{0, 0, 0}, Name: "AAAA"},
		{Id: 2, Test: []byte{17, 17, 17}, Name: "smith"},
	}
)

// newMemoryCacheModel creates a Model backed by an in-memory cache for unit tests.
func newMemoryCacheModel() (ctx context.Context, cacheObj *gcache.Cache, model *Model, sql string) {
	ctx = context.Background()
	cacheObj = gcache.New()
	core := &Core{}
	db := &memoryCacheDB{
		core:  core,
		cache: cacheObj,
		group: "default",
	}
	core.db = db // guessPrimaryTableName reaches the DB through the unexported core field.
	model = &Model{
		db:           db,
		tables:       "issue2790",
		cacheEnabled: true,
	}
	sql = "SELECT * FROM issue2790"
	return
}

// assertSelectCacheRoundTrip asserts exact JSON encoding, restores the item with
// UnmarshalUseNumber, and checks that re-encoding the restored item is idempotent.
func assertSelectCacheRoundTrip(t *gtest.T, result Result, expectedJSON string) selectCacheItem {
	encoded, err := json.Marshal(&selectCacheItem{Result: result})
	t.AssertNil(err)
	t.Assert(string(encoded), expectedJSON)

	var cached selectCacheItem
	t.AssertNil(json.UnmarshalUseNumber(encoded, &cached))
	encodedAgain, err := json.Marshal(&cached)
	t.AssertNil(err)
	t.Assert(string(encodedAgain), expectedJSON)
	return cached
}

// escapeCell describes one column in a marker-escaping round-trip scenario.
type escapeCell struct {
	column        string
	value         any
	expectedJSON  string // serialized "<column>":<json> fragment
	expectedValue any    // restored Go value after JSON unmarshal
}

// assertEscapingScenario verifies that user values colliding with binary markers
// round-trip alongside a real []byte column, without mutating the original result.
func assertEscapingScenario(t *testing.T, cells []escapeCell) {
	t.Helper()
	gtest.C(t, func(t *gtest.T) {
		allCells := append([]escapeCell{{
			column:        "binary",
			value:         []byte{0, 0, 0},
			expectedJSON:  `"binary":{"__gfBytes":"AAAA"}`,
			expectedValue: []byte{0, 0, 0},
		}}, cells...)
		sort.Slice(allCells, func(i, j int) bool {
			return allCells[i].column < allCells[j].column
		})

		var (
			row          = Record{}
			expectedJSON = `{"Result":[{`
		)
		for i, cell := range allCells {
			row[cell.column] = gvar.New(cell.value)
			if i > 0 {
				expectedJSON += ","
			}
			expectedJSON += cell.expectedJSON
		}
		expectedJSON += `}],"FirstResultColumn":"","BinaryVersion":1}`

		cached := assertSelectCacheRoundTrip(t, Result{row}, expectedJSON)
		// Encoding must never mutate the original Result.
		t.Assert(reflect.DeepEqual(row["binary"].Val(), []byte{0, 0, 0}), true)
		for _, cell := range allCells {
			t.Assert(reflect.DeepEqual(cached.Result[0][cell.column].Val(), cell.expectedValue), true)
		}
	})
}

// Test_SelectCacheItem_LegacyJSON verifies that unversioned cells are user data,
// even when an object looks exactly like a marker emitted by the new encoder.
func Test_SelectCacheItem_LegacyJSON(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		ctx, cacheObj, model, sql := newMemoryCacheModel()
		const legacy = `{"Result":[{"test":{"__gfBytes":"AAAA"},"empty":{"__gfNilBytes":true},"nested":{"__gfEscaped":{"a":"b"}}}],"FirstResultColumn":"test"}`
		t.AssertNil(cacheObj.Set(ctx, model.makeSelectCacheKey(sql), legacy, 0))
		result, err := model.getSelectResultFromCache(ctx, sql)
		t.AssertNil(err)
		t.Assert(len(result), 1)
		t.Assert(result[0]["test"].Val(), map[string]any{cacheBinaryValueKey: "AAAA"})
		t.Assert(result[0]["empty"].Val(), map[string]any{cacheNilBytesKey: true})
		t.Assert(result[0]["nested"].Val(), map[string]any{cacheEscapedValueKey: map[string]any{"a": "b"}})
	})
}

// Test_SelectCacheItem_BinaryColumns covers the core binary cache serialization
// path (issue #2790): exact JSON format, Scan round-trip and numeric preservation.
func Test_SelectCacheItem_BinaryColumns(t *testing.T) {
	t.Run("EncodeJSON", func(t *testing.T) {
		gtest.C(t, func(t *gtest.T) {
			cached := assertSelectCacheRoundTrip(t, cacheTestResult, `{"Result":[`+
				`{"id":1,"name":"AAAA","test":{"__gfBytes":"AAAA"}},`+
				`{"id":2,"name":"smith","test":{"__gfBytes":"ERER"}}`+
				`],"FirstResultColumn":"","BinaryVersion":1}`)
			t.Assert(reflect.DeepEqual(cacheTestResult[0]["test"].Val(), []byte{0, 0, 0}), true)
			t.Assert(reflect.DeepEqual(cached.Result[0]["test"].Val(), []byte{0, 0, 0}), true)
		})
	})

	// Scan round-trip, the same as a JSON adapter cache Get.
	t.Run("ScanRoundTrip", func(t *testing.T) {
		gtest.C(t, func(t *gtest.T) {
			encoded, err := json.Marshal(&selectCacheItem{Result: cacheTestResult})
			t.AssertNil(err)
			var cached selectCacheItem
			t.AssertNil(gvar.New(string(encoded)).Scan(&cached))
			var fromCache []cacheBinaryColumn
			t.AssertNil(cached.Result.Structs(&fromCache))
			t.Assert(reflect.DeepEqual(fromCache, cacheTestRows), true)
		})
	})

	t.Run("NumberPreserved", func(t *testing.T) {
		gtest.C(t, func(t *gtest.T) {
			cached := assertSelectCacheRoundTrip(
				t, Result{{"id": gvar.New(1)}},
				`{"Result":[{"id":1}],"FirstResultColumn":""}`,
			)
			number, ok := cached.Result[0]["id"].Val().(stdjson.Number)
			t.Assert(ok, true)
			t.Assert(number.String(), "1")
		})
	})

	t.Run("TypedNilAndInvalidJSON", func(t *testing.T) {
		gtest.C(t, func(t *gtest.T) {
			var (
				nilItem *selectCacheItem
				item    *selectCacheItem
			)
			t.AssertNil(gvar.New(nilItem).Scan(&item))
			t.AssertNil(item)
			t.AssertNE((&selectCacheItem{}).UnmarshalJSON([]byte("{invalid")), nil)
		})
	})

	t.Run("NoBinaryKeepsFormat", func(t *testing.T) {
		gtest.C(t, func(t *gtest.T) {
			assertSelectCacheRoundTrip(
				t, Result{{"name": gvar.New("john")}},
				`{"Result":[{"name":"john"}],"FirstResultColumn":""}`,
			)
		})
	})
}

// Test_SelectCacheItem_RestoreMarkers covers restoreBinaryValues decision boundaries.
func Test_SelectCacheItem_RestoreMarkers(t *testing.T) {
	var cases = []struct {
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
			name:     "marker whose value is not a string keeps as it is",
			value:    map[string]any{cacheBinaryValueKey: 123},
			expected: map[string]any{cacheBinaryValueKey: 123},
		},
		{
			name:     "nil value keeps as it is",
			value:    nil,
			expected: nil,
		},
		{
			name:     "nil bytes marker is restored to nil []byte",
			value:    map[string]any{cacheNilBytesKey: true},
			expected: []byte(nil),
		},
		{
			name:     "nil bytes marker with false keeps as it is",
			value:    map[string]any{cacheNilBytesKey: false},
			expected: map[string]any{cacheNilBytesKey: false},
		},
		{
			name:     "nil bytes marker with int keeps as it is",
			value:    map[string]any{cacheNilBytesKey: 123},
			expected: map[string]any{cacheNilBytesKey: 123},
		},
		{
			name:     "escaped marker is unwrapped once without recursion",
			value:    map[string]any{cacheEscapedValueKey: map[string]any{cacheBinaryValueKey: "AAAA"}},
			expected: map[string]any{cacheBinaryValueKey: "AAAA"},
		},
		{
			name: "escaped marker with extra keys keeps as it is",
			value: map[string]any{
				cacheEscapedValueKey: map[string]any{cacheBinaryValueKey: "AAAA"},
				"other":              "xxx",
			},
			expected: map[string]any{
				cacheEscapedValueKey: map[string]any{cacheBinaryValueKey: "AAAA"},
				"other":              "xxx",
			},
		},
		{
			name:     "escaped marker with non-map value keeps as it is",
			value:    map[string]any{cacheEscapedValueKey: "AAAA"},
			expected: map[string]any{cacheEscapedValueKey: "AAAA"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			gtest.C(t, func(t *gtest.T) {
				var result = Result{{"test": gvar.New(c.value)}}
				t.AssertNil(restoreBinaryValues(result))
				t.Assert(reflect.DeepEqual(result[0]["test"].Val(), c.expected), true)
			})
		})
	}
}

// markerShapePayload serializes to a binary marker shape as a top-level struct.
type markerShapePayload struct {
	GfBytes string `json:"__gfBytes"`
}

// markerShapeMarshaler serializes to a binary marker shape via MarshalJSON.
type markerShapeMarshaler struct{}

// MarshalJSON returns a JSON object shaped like a binary marker.
func (markerShapeMarshaler) MarshalJSON() ([]byte, error) {
	return []byte(`{"__gfBytes":"AAAA"}`), nil
}

// Test_SelectCacheItem_MarkerEscaping covers collisions between binary markers and
// real column values, nil/empty []byte preservation, and encoding idempotency.
// Each scenario round-trips the colliding values in the same row as a real []byte.
func Test_SelectCacheItem_MarkerEscaping(t *testing.T) {
	type escapedShapePayload struct {
		A string
	}
	type namedMarkerMap map[string]any
	var (
		userBinaryMarker   = map[string]any{cacheBinaryValueKey: "AAAA"}
		userEscapedMarker  = map[string]any{cacheEscapedValueKey: userBinaryMarker}
		userNilBytesMarker = map[string]any{cacheNilBytesKey: true}
		payload            = escapedShapePayload{A: "x"}
		stringKeyMarker    = map[string]string{cacheBinaryValueKey: "AAAA"}
	)

	t.Run("MapStringAny", func(t *testing.T) {
		assertEscapingScenario(t, []escapeCell{
			{
				column: "id", value: 1,
				expectedJSON:  `"id":1`,
				expectedValue: stdjson.Number("1"),
			},
			{
				column: "nilBinary", value: []byte(nil),
				expectedJSON:  `"nilBinary":{"__gfNilBytes":true}`,
				expectedValue: []byte(nil),
			},
			{
				column: "emptyBinary", value: []byte{},
				expectedJSON:  `"emptyBinary":{"__gfBytes":""}`,
				expectedValue: []byte{},
			},
			{
				column: "userMarker", value: userBinaryMarker,
				expectedJSON:  `"userMarker":{"__gfEscaped":{"__gfBytes":"AAAA"}}`,
				expectedValue: userBinaryMarker,
			},
			{
				column: "userEscaped", value: userEscapedMarker,
				expectedJSON:  `"userEscaped":{"__gfEscaped":{"__gfEscaped":{"__gfBytes":"AAAA"}}}`,
				expectedValue: userEscapedMarker,
			},
			{
				column: "userNilBytes", value: userNilBytesMarker,
				expectedJSON:  `"userNilBytes":{"__gfEscaped":{"__gfNilBytes":true}}`,
				expectedValue: userNilBytesMarker,
			},
			{
				column: "plainMap", value: map[string]any{cacheBinaryValueKey: "AAAA", "other": "x"},
				expectedJSON:  `"plainMap":{"__gfBytes":"AAAA","other":"x"}`,
				expectedValue: map[string]any{cacheBinaryValueKey: "AAAA", "other": "x"},
			},
			{
				column: "plainString", value: "AAAA",
				expectedJSON:  `"plainString":"AAAA"`,
				expectedValue: "AAAA",
			},
			{
				column: "unknownMarker", value: map[string]any{"__gfUnknown": "AAAA"},
				expectedJSON:  `"unknownMarker":{"__gfUnknown":"AAAA"}`,
				expectedValue: map[string]any{"__gfUnknown": "AAAA"},
			},
		})
	})

	// string-key map types other than map[string]any.
	t.Run("NonAnyMap", func(t *testing.T) {
		assertEscapingScenario(t, []escapeCell{
			{
				column: "stringKey", value: stringKeyMarker,
				expectedJSON:  `"stringKey":{"__gfEscaped":{"__gfBytes":"AAAA"}}`,
				expectedValue: map[string]any{cacheBinaryValueKey: "AAAA"},
			},
			{
				column: "namedMarker", value: namedMarkerMap{cacheBinaryValueKey: "AAAA"},
				expectedJSON:  `"namedMarker":{"__gfEscaped":{"__gfBytes":"AAAA"}}`,
				expectedValue: map[string]any{cacheBinaryValueKey: "AAAA"},
			},
			{
				column: "namedEscaped", value: namedMarkerMap{cacheEscapedValueKey: stringKeyMarker},
				expectedJSON: `"namedEscaped":{"__gfEscaped":{"__gfEscaped":{"__gfBytes":"AAAA"}}}`,
				expectedValue: map[string]any{
					cacheEscapedValueKey: map[string]any{cacheBinaryValueKey: "AAAA"},
				},
			},
			{
				column: "nonStringKey", value: map[int]string{1: "AAAA"},
				expectedJSON:  `"nonStringKey":{"1":"AAAA"}`,
				expectedValue: map[string]any{"1": "AAAA"},
			},
			{
				column: "multiKey", value: map[string]string{cacheBinaryValueKey: "AAAA", "other": "x"},
				expectedJSON:  `"multiKey":{"__gfBytes":"AAAA","other":"x"}`,
				expectedValue: map[string]any{cacheBinaryValueKey: "AAAA", "other": "x"},
			},
			{
				column: "wrongValueMap", value: map[string]int{cacheBinaryValueKey: 1},
				expectedJSON:  `"wrongValueMap":{"__gfBytes":1}`,
				expectedValue: map[string]any{cacheBinaryValueKey: stdjson.Number("1")},
			},
		})
	})

	// Escaping is decided by the serialized JSON shape, not the Go type.
	t.Run("SerializedShape", func(t *testing.T) {
		assertEscapingScenario(t, []escapeCell{
			{
				column: "structEscaped", value: map[string]any{cacheEscapedValueKey: payload},
				expectedJSON:  `"structEscaped":{"__gfEscaped":{"__gfEscaped":{"A":"x"}}}`,
				expectedValue: map[string]any{cacheEscapedValueKey: map[string]any{"A": "x"}},
			},
			{
				column: "intKeyEscaped", value: map[string]any{cacheEscapedValueKey: map[int]string{1: "AAAA"}},
				expectedJSON:  `"intKeyEscaped":{"__gfEscaped":{"__gfEscaped":{"1":"AAAA"}}}`,
				expectedValue: map[string]any{cacheEscapedValueKey: map[string]any{"1": "AAAA"}},
			},
			{
				column: "rawBytes", value: map[string]any{cacheBinaryValueKey: stdjson.RawMessage(`"AAAA"`)},
				expectedJSON:  `"rawBytes":{"__gfEscaped":{"__gfBytes":"AAAA"}}`,
				expectedValue: map[string]any{cacheBinaryValueKey: "AAAA"},
			},
			{
				column: "rawNilBytes", value: map[string]any{cacheNilBytesKey: stdjson.RawMessage(`true`)},
				expectedJSON:  `"rawNilBytes":{"__gfEscaped":{"__gfNilBytes":true}}`,
				expectedValue: map[string]any{cacheNilBytesKey: true},
			},
			{
				column: "rawStringEscaped", value: map[string]any{cacheEscapedValueKey: stdjson.RawMessage(`"AAAA"`)},
				expectedJSON:  `"rawStringEscaped":{"__gfEscaped":"AAAA"}`,
				expectedValue: map[string]any{cacheEscapedValueKey: "AAAA"},
			},
			{
				column: "structInvalidBytes", value: map[string]any{cacheBinaryValueKey: payload},
				expectedJSON:  `"structInvalidBytes":{"__gfBytes":{"A":"x"}}`,
				expectedValue: map[string]any{cacheBinaryValueKey: map[string]any{"A": "x"}},
			},
			{
				column: "topLevelStruct", value: markerShapePayload{GfBytes: "AAAA"},
				expectedJSON:  `"topLevelStruct":{"__gfEscaped":{"__gfBytes":"AAAA"}}`,
				expectedValue: map[string]any{cacheBinaryValueKey: "AAAA"},
			},
			{
				column: "topLevelMarshaler", value: markerShapeMarshaler{},
				expectedJSON:  `"topLevelMarshaler":{"__gfEscaped":{"__gfBytes":"AAAA"}}`,
				expectedValue: map[string]any{cacheBinaryValueKey: "AAAA"},
			},
		})
		gtest.C(t, func(t *gtest.T) {
			// Unmarshalable values are never mistaken for markers.
			t.Assert(needsEscape(map[string]any{cacheBinaryValueKey: make(chan int)}), false)
			t.Assert(needsEscape(nil), false)
			t.Assert(matchesMarkerShape(cacheBinaryValueKey, nil), false)
		})
	})
}

// needsEscapeGeneral is the serialization-shape check without the map[string]any
// fast path. It serves as the oracle for verifying fast-path equivalence.
func needsEscapeGeneral(value any) bool {
	rv := reflect.ValueOf(value)
	if !rv.IsValid() {
		return false
	}
	switch rv.Kind() {
	case reflect.Map, reflect.Struct, reflect.Pointer, reflect.Interface, reflect.Slice, reflect.Array:
	default:
		if _, ok := value.(interface{ MarshalJSON() ([]byte, error) }); !ok {
			return false
		}
	}
	content, err := json.Marshal(value)
	if err != nil || len(content) == 0 || content[0] != '{' {
		return false
	}
	var object map[string]stdjson.RawMessage
	if err := json.Unmarshal(content, &object); err != nil || len(object) != 1 {
		return false
	}
	for key, raw := range object {
		if matchesMarkerShape(key, raw) {
			return true
		}
	}
	return false
}

// Test_SelectCacheItem_EncodeFastPath verifies that the map[string]any fast path
// agrees with the serialization-shape check and that the single-pass lazy copy
// preserves every row and column of multi-row results.
func Test_SelectCacheItem_EncodeFastPath(t *testing.T) {
	t.Run("FastPathEquivalence", func(t *testing.T) {
		gtest.C(t, func(t *gtest.T) {
			var values = []any{
				nil,
				"AAAA",
				true,
				1,
				map[string]any(nil),
				map[string]any{},
				map[string]any{cacheBinaryValueKey: "AAAA"},
				map[string]any{cacheBinaryValueKey: stdjson.RawMessage(`"AAAA"`)},
				map[string]any{cacheBinaryValueKey: 123},
				map[string]any{cacheNilBytesKey: true},
				map[string]any{cacheNilBytesKey: false},
				map[string]any{cacheNilBytesKey: stdjson.RawMessage(`true`)},
				map[string]any{cacheEscapedValueKey: map[string]any{cacheBinaryValueKey: "AAAA"}},
				map[string]any{cacheEscapedValueKey: map[string]any(nil)},
				map[string]any{cacheEscapedValueKey: stdjson.RawMessage(`"AAAA"`)},
				map[string]any{cacheBinaryValueKey: "AAAA", "other": 1},
				map[string]any{"__gfUnknown": "AAAA"},
				map[string]string{cacheBinaryValueKey: "AAAA"},
				markerShapePayload{GfBytes: "AAAA"},
				markerShapeMarshaler{},
			}
			for _, value := range values {
				t.Assert(needsEscape(value), needsEscapeGeneral(value))
			}
		})
	})

	t.Run("SinglePassLazyCopy", func(t *testing.T) {
		gtest.C(t, func(t *gtest.T) {
			var result = Result{
				{"id": gvar.New(1), "payload": gvar.New(map[string]any{"a": "b"})},
				{"id": gvar.New(2), "payload": gvar.New(map[string]any{"a": "c"})},
				{"id": gvar.New(3), "payload": gvar.New(map[string]any{cacheBinaryValueKey: "AAAA"})},
				{"id": gvar.New(4), "payload": gvar.New(map[string]any{"a": "d"})},
			}
			var cached = assertSelectCacheRoundTrip(t, result, `{"Result":[`+
				`{"id":1,"payload":{"a":"b"}},`+
				`{"id":2,"payload":{"a":"c"}},`+
				`{"id":3,"payload":{"__gfEscaped":{"__gfBytes":"AAAA"}}},`+
				`{"id":4,"payload":{"a":"d"}}`+
				`],"FirstResultColumn":"","BinaryVersion":1}`)
			t.Assert(reflect.DeepEqual(cached.Result[0]["payload"].Val(), map[string]any{"a": "b"}), true)
			t.Assert(reflect.DeepEqual(cached.Result[1]["payload"].Val(), map[string]any{"a": "c"}), true)
			t.Assert(reflect.DeepEqual(cached.Result[2]["payload"].Val(), map[string]any{cacheBinaryValueKey: "AAAA"}), true)
			t.Assert(reflect.DeepEqual(cached.Result[3]["payload"].Val(), map[string]any{"a": "d"}), true)
			// Encoding must not mutate the shared original result.
			t.Assert(reflect.DeepEqual(result[2]["payload"].Val(), map[string]any{cacheBinaryValueKey: "AAAA"}), true)
		})
	})
}

// Test_SelectCacheItem_CachedItemErrors verifies how invalid cached JSON is handled:
// JSON null is a cache miss, while unmarshalable or corrupted items surface an error.
func Test_SelectCacheItem_CachedItemErrors(t *testing.T) {
	var cases = []struct {
		name    string
		cached  string
		wantErr bool
	}{
		{name: "JSONNullIsCacheMiss", cached: "null", wantErr: false},
		{name: "InvalidJSON", cached: "{invalid", wantErr: true},
		{name: "UnknownBinaryVersion", cached: `{"BinaryVersion":2}`, wantErr: true},
		{
			name:    "CorruptedBinaryMarker",
			cached:  `{"Result":[{"test":{"__gfBytes":"not base64!"}}],"FirstResultColumn":"","BinaryVersion":1}`,
			wantErr: true,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			gtest.C(t, func(t *gtest.T) {
				ctx, cacheObj, model, sql := newMemoryCacheModel()
				t.AssertNil(cacheObj.Set(ctx, model.makeSelectCacheKey(sql), c.cached, 0))

				result, err := model.getSelectResultFromCache(ctx, sql)
				if c.wantErr {
					t.AssertNE(err, nil)
				} else {
					t.AssertNil(err)
				}
				t.AssertNil(result)
			})
		})
	}
}

// Test_SelectCacheItem_MemoryAdapterConcurrentReads verifies that concurrent cache
// hits do not mutate the shared cached item.
func Test_SelectCacheItem_MemoryAdapterConcurrentReads(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		ctx, cacheObj, model, sql := newMemoryCacheModel()
		// Seed through the production save path.
		t.AssertNil(model.saveSelectResultToCache(
			ctx, SelectTypeDefault, cacheTestResult, sql,
		))
		cacheKey := model.makeSelectCacheKey(sql)

		const goroutineCount = 32
		var (
			wg      sync.WaitGroup
			start   = make(chan struct{})
			errChan = make(chan error, goroutineCount)
		)
		for range goroutineCount {
			wg.Go(func() {
				<-start
				result, err := model.getSelectResultFromCache(ctx, sql)
				if err != nil {
					errChan <- err
					return
				}
				var rows []cacheBinaryColumn
				if err := result.Structs(&rows); err != nil {
					errChan <- err
					return
				}
				if !reflect.DeepEqual(rows, cacheTestRows) {
					errChan <- fmt.Errorf("unexpected cached rows: %#v", rows)
				}
			})
		}
		close(start)
		wg.Wait()
		close(errChan)
		for err := range errChan {
			t.AssertNil(err)
		}

		// The shared pointer and binary values remain unchanged after concurrent reads.
		var firstItem *selectCacheItem
		v, err := cacheObj.Get(ctx, cacheKey)
		t.AssertNil(err)
		t.AssertNil(v.Scan(&firstItem))
		v, err = cacheObj.Get(ctx, cacheKey)
		t.AssertNil(err)
		var secondItem *selectCacheItem
		t.AssertNil(v.Scan(&secondItem))
		t.Assert(firstItem == secondItem, true)
		var fromCache []cacheBinaryColumn
		t.AssertNil(firstItem.Result.Structs(&fromCache))
		t.Assert(reflect.DeepEqual(fromCache, cacheTestRows), true)
	})
}
