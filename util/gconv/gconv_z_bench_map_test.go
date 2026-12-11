// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// go test *.go -bench=".*" -benchmem

package gconv

import (
	"runtime"
	"strconv"
	"testing"
)

var (
	mapToMapSource = map[string]any{"a": 1, "b": 2, "c": 3, "d": 4, "e": 5, "f": 6, "g": 7, "h": 8}

	mapToMapResult    map[string]int
	mapToMapResultAny map[string]any
)

func Benchmark_MapToMap(b *testing.B) {
	b.Run("Single", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			var dst map[string]int
			if err := MapToMap(mapToMapSource, &dst); err != nil {
				b.Fatal(err)
			}
			mapToMapResult = dst
		}
	})
	b.Run("Parallel", func(b *testing.B) {
		b.RunParallel(func(pb *testing.PB) {
			var dst map[string]int
			for pb.Next() {
				if err := MapToMap(mapToMapSource, &dst); err != nil {
					b.Fatal(err)
				}
			}
			runtime.KeepAlive(dst)
		})
	})
}

// benchMapSize is the number of entries of the benchmark maps.
const benchMapSize = 32

// Benchmark_MapToMap_StringInt converts a map whose keys are already of the target
// type, with the value type being converted.
func Benchmark_MapToMap_StringInt(b *testing.B) {
	params := make(map[string]int, benchMapSize)
	for i := 0; i < benchMapSize; i++ {
		params["key_"+strconv.Itoa(i)] = i
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		var dst map[string]any
		if err := MapToMap(params, &dst); err != nil {
			b.Fatal(err)
		}
		mapToMapResultAny = dst
	}
}

// Benchmark_Map_StructNestedMap converts a struct holding map attributes.
func Benchmark_Map_StructNestedMap(b *testing.B) {
	type nestedStruct struct {
		Plain  map[string]int
		Nested map[string]map[string]int
	}
	var (
		value = nestedStruct{
			Plain:  make(map[string]int, benchMapSize),
			Nested: map[string]map[string]int{"inner": make(map[string]int, benchMapSize)},
		}
		inner = value.Nested["inner"]
	)
	for i := 0; i < benchMapSize; i++ {
		key := "key_" + strconv.Itoa(i)
		value.Plain[key] = i
		inner[key] = i
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if result := MapDeep(value); result == nil {
			b.Fatal("nil map")
		}
	}
}

// Benchmark_Struct_SliceOfPointers converts a slice of maps into a slice of struct pointers.
func Benchmark_Struct_SliceOfPointers(b *testing.B) {
	type Item struct {
		Id   int
		Name string
	}
	type container struct {
		Items []*Item
	}
	items := make([]any, 0, benchMapSize)
	for i := 0; i < benchMapSize; i++ {
		items = append(items, map[string]any{"Id": i, "Name": "name_" + strconv.Itoa(i)})
	}
	params := map[string]any{"Items": items}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		var result container
		if err := Struct(params, &result); err != nil {
			b.Fatal(err)
		}
	}
}
