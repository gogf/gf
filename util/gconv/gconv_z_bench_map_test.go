// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// go test *.go -bench=".*" -benchmem

package gconv

import (
	"runtime"
	"testing"
)

var (
	mapToMapSource = map[string]any{"a": 1, "b": 2, "c": 3, "d": 4, "e": 5, "f": 6, "g": 7, "h": 8}

	mapToMapResult map[string]int
)

func Benchmark_MapToMap(b *testing.B) {
	b.Run("Single", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			var dst map[string]int
			_ = MapToMap(mapToMapSource, &dst)
			mapToMapResult = dst
		}
	})
	b.Run("Parallel", func(b *testing.B) {
		b.RunParallel(func(pb *testing.PB) {
			var dst map[string]int
			for pb.Next() {
				_ = MapToMap(mapToMapSource, &dst)
			}
			runtime.KeepAlive(dst)
		})
	})
}
