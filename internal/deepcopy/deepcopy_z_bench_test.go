// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package deepcopy

import (
	"runtime"
	"strconv"
	"testing"
)

var (
	deepcopyBenchSource = func() map[string]int {
		m := make(map[string]int, 256)
		for i := 0; i < 256; i++ {
			m[strconv.Itoa(i)] = i
		}
		return m
	}()
	deepcopyBenchResult any
)

func Benchmark_CopyMap(b *testing.B) {
	b.Run("Single", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			deepcopyBenchResult = Copy(deepcopyBenchSource)
		}
	})
	b.Run("Parallel", func(b *testing.B) {
		b.RunParallel(func(pb *testing.PB) {
			var result any
			for pb.Next() {
				result = Copy(deepcopyBenchSource)
			}
			runtime.KeepAlive(result)
		})
	})
}
