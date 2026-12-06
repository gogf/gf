// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// go test *.go -bench=".*" -benchmem

package gutil

import (
	"runtime"
	"testing"
)

var (
	mapReflectBenchSource = map[string]int{
		"a": 1, "b": 2, "c": 3, "d": 4, "e": 5, "f": 6, "g": 7, "h": 8,
	}
	mapReflectBenchKeys   []string
	mapReflectBenchValues []any
	mapReflectBenchSlice  []any
)

func Benchmark_Keys(b *testing.B) {
	b.Run("Single", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			mapReflectBenchKeys = Keys(mapReflectBenchSource)
		}
	})
	b.Run("Parallel", func(b *testing.B) {
		b.RunParallel(func(pb *testing.PB) {
			var keys []string
			for pb.Next() {
				keys = Keys(mapReflectBenchSource)
			}
			runtime.KeepAlive(keys)
		})
	})
}

func Benchmark_Values(b *testing.B) {
	b.Run("Single", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			mapReflectBenchValues = Values(mapReflectBenchSource)
		}
	})
	b.Run("Parallel", func(b *testing.B) {
		b.RunParallel(func(pb *testing.PB) {
			var values []any
			for pb.Next() {
				values = Values(mapReflectBenchSource)
			}
			runtime.KeepAlive(values)
		})
	})
}

func Benchmark_MapToSlice(b *testing.B) {
	b.Run("Single", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			mapReflectBenchSlice = MapToSlice(mapReflectBenchSource)
		}
	})
	b.Run("Parallel", func(b *testing.B) {
		b.RunParallel(func(pb *testing.PB) {
			var values []any
			for pb.Next() {
				values = MapToSlice(mapReflectBenchSource)
			}
			runtime.KeepAlive(values)
		})
	})
}
