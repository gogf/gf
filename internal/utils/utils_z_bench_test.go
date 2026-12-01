// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package utils_test

import (
	"regexp"
	"runtime"
	"testing"

	"github.com/gogf/gf/v2/internal/utils"
)

var (
	replaceCharReg, _ = regexp.Compile(`[\-\.\_\s]+`)

	removeSymbolsResult string
)

func Benchmark_RemoveSymbols(b *testing.B) {
	for _, testCase := range []struct {
		name, s string
	}{
		{name: "WithSymbols", s: `-a-b._a c1!@#$%^&*()_+:";'.,'01`},
		{name: "WithoutSymbols", s: `abac101`},
		{name: "Unicode", s: `-a-b我._a c1!@#$%^&*是()_+:帅";'.,哥'01`},
	} {
		b.Run(testCase.name, func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				removeSymbolsResult = utils.RemoveSymbols(testCase.s)
			}
		})
		b.Run(testCase.name+"_Parallel", func(b *testing.B) {
			b.RunParallel(func(pb *testing.PB) {
				var result string
				for pb.Next() {
					result = utils.RemoveSymbols(testCase.s)
				}
				runtime.KeepAlive(result)
			})
		})
	}
}

func Benchmark_RegularReplaceChars(b *testing.B) {
	for i := 0; i < b.N; i++ {
		replaceCharReg.ReplaceAllString(`-a-b._a c1!@#$%^&*()_+:";'.,'01`, "")
	}
}
