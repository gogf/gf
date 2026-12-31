// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// go test *.go -bench=".*"

package gregex_test

import (
	"regexp"
	"testing"

	"github.com/gogf/gf/v2/text/gregex"
)

var pattern = `(\w+).+\-\-\s*(.+)`

var src = `GF is best! -- John`

func Benchmark_GF_IsMatchString(b *testing.B) {
	for i := 0; i < b.N; i++ {
		gregex.IsMatchString(pattern, src)
	}
}

func Benchmark_GF_IsMatchString_Parallel(b *testing.B) {
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			gregex.IsMatchString(pattern, src)
		}
	})
}

func Benchmark_GF_ReplaceString(b *testing.B) {
	for i := 0; i < b.N; i++ {
		if _, err := gregex.ReplaceString(`\s+`, " ", src); err != nil {
			b.Fatal(err)
		}
	}
}

func Benchmark_GF_ReplaceStringFunc(b *testing.B) {
	for i := 0; i < b.N; i++ {
		if _, err := gregex.ReplaceStringFunc(`\s+`, src, func(s string) string {
			return s
		}); err != nil {
			b.Fatal(err)
		}
	}
}

func Benchmark_GF_MatchString(b *testing.B) {
	for i := 0; i < b.N; i++ {
		gregex.MatchString(pattern, src)
	}
}

func Benchmark_Compile(b *testing.B) {
	var wcdRegexp = regexp.MustCompile(pattern)
	for i := 0; i < b.N; i++ {
		wcdRegexp.MatchString(src)
	}
}

func Benchmark_Compile_Actual(b *testing.B) {
	for i := 0; i < b.N; i++ {
		wcdRegexp := regexp.MustCompile(pattern)
		wcdRegexp.MatchString(src)
	}
}
