// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package utils_test

import (
	"fmt"
	"io"
	"reflect"
	"strings"
	"testing"
	"unsafe"

	"github.com/gogf/gf/v2/internal/utils"
	"github.com/gogf/gf/v2/test/gtest"
)

func Test_ReadCloser(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			n    int
			b    = make([]byte, 3)
			body = utils.NewReadCloser([]byte{1, 2, 3, 4}, false)
		)
		n, _ = body.Read(b)
		t.Assert(b[:n], []byte{1, 2, 3})
		n, _ = body.Read(b)
		t.Assert(b[:n], []byte{4})

		n, _ = body.Read(b)
		t.Assert(b[:n], []byte{})
		n, _ = body.Read(b)
		t.Assert(b[:n], []byte{})
	})
	gtest.C(t, func(t *gtest.T) {
		var (
			r    []byte
			body = utils.NewReadCloser([]byte{1, 2, 3, 4}, false)
		)
		r, _ = io.ReadAll(body)
		t.Assert(r, []byte{1, 2, 3, 4})
		r, _ = io.ReadAll(body)
		t.Assert(r, []byte{})
	})
	gtest.C(t, func(t *gtest.T) {
		var (
			n    int
			r    []byte
			b    = make([]byte, 3)
			body = utils.NewReadCloser([]byte{1, 2, 3, 4}, true)
		)
		n, _ = body.Read(b)
		t.Assert(b[:n], []byte{1, 2, 3})
		n, _ = body.Read(b)
		t.Assert(b[:n], []byte{4})

		n, _ = body.Read(b)
		t.Assert(b[:n], []byte{1, 2, 3})
		n, _ = body.Read(b)
		t.Assert(b[:n], []byte{4})

		r, _ = io.ReadAll(body)
		t.Assert(r, []byte{1, 2, 3, 4})
		r, _ = io.ReadAll(body)
		t.Assert(r, []byte{1, 2, 3, 4})
	})
}

func Test_RemoveSymbols(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(utils.RemoveSymbols(`-a-b._a c1!@#$%^&*()_+:";'.,'01`), `abac101`)
		t.Assert(utils.RemoveSymbols(`-a-b我._a c1!@#$%^&*是()_+:帅";'.,哥'01`), `ab我ac1是帅哥01`)
		t.Assert(utils.RemoveSymbols(``), ``)
		t.Assert(utils.RemoveSymbols(`abcXYZ123`), `abcXYZ123`)
		t.Assert(utils.RemoveSymbols(`a😀b`), `a😀b`)
		// Invalid UTF-8 bytes are decoded as utf8.RuneError and kept.
		t.Assert(utils.RemoveSymbols("a\xffb\xfe"), "a�b�")
	})
}

func Test_EqualFoldWithoutChars(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(utils.EqualFoldWithoutChars(`UserName`, `user_name`), true)
		t.Assert(utils.EqualFoldWithoutChars(`-a-b._a c1!@#`, `ABAC1`), true)
		t.Assert(utils.EqualFoldWithoutChars(`我_是-帅哥`, `我是帅哥`), true)
		t.Assert(utils.EqualFoldWithoutChars(``, ``), true)
		t.Assert(utils.EqualFoldWithoutChars(``, `_-. `), true)
		t.Assert(utils.EqualFoldWithoutChars(`user_name`, `user_names`), false)
		t.Assert(utils.EqualFoldWithoutChars(`user_names`, `user_name`), false)
		t.Assert(utils.EqualFoldWithoutChars(`user_id`, `user_ip`), false)
		t.Assert(utils.EqualFoldWithoutChars(`a`, ``), false)
		// Non-ASCII runes follow simple Unicode case-folding, as strings.EqualFold does.
		t.Assert(utils.EqualFoldWithoutChars("K", `k`), true) // Kelvin sign.
		t.Assert(utils.EqualFoldWithoutChars(`Σ`, `ς`), true)
		t.Assert(utils.EqualFoldWithoutChars(`ß`, `ẞ`), true)
		t.Assert(utils.EqualFoldWithoutChars(`Σ`, `s`), false)
		// Invalid UTF-8 bytes are compared as utf8.RuneError, which RemoveSymbols keeps.
		t.Assert(utils.EqualFoldWithoutChars("a\xffb", "A�B"), true)
	})
	// It agrees with comparing the symbol-removed strings by strings.EqualFold.
	gtest.C(t, func(t *gtest.T) {
		var (
			samples = []string{
				``, `_`, `a`, `A`, `ab`, `a_b`, `A-B`, `a.b `, `ba`,
				`user_name`, `UserName`, `USERNAME`, `user_name_1`, `UserName1`,
				"K", `k`, `K`, `Σ`, `σ`, `ς`, `ß`, `ẞ`, `ss`,
				`我`, `我_是`, `我是`, "a\xffb", "a�b", `😀`, `_😀_`,
			}
			mismatches []string
		)
		for _, s1 := range samples {
			for _, s2 := range samples {
				expect := strings.EqualFold(utils.RemoveSymbols(s1), utils.RemoveSymbols(s2))
				if utils.EqualFoldWithoutChars(s1, s2) != expect {
					mismatches = append(mismatches, fmt.Sprintf("%q vs %q", s1, s2))
				}
			}
		}
		t.Assert(strings.Join(mismatches, "; "), "")
	})
}

func Test_CanCallIsNil(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			iValue         = "gf"
			iChan          = make(chan struct{})
			iFunc          = func() {}
			iMap           = map[string]struct{}{}
			iPtr           = &iValue
			iSlice         = make([]struct{}, 0)
			iUnsafePointer = unsafe.Pointer(&iValue)
		)

		t.Assert(utils.CanCallIsNil(reflect.ValueOf(iValue)), false)
		t.Assert(utils.CanCallIsNil(reflect.ValueOf(iChan)), true)
		t.Assert(utils.CanCallIsNil(reflect.ValueOf(iFunc)), true)
		t.Assert(utils.CanCallIsNil(reflect.ValueOf(iMap)), true)
		t.Assert(utils.CanCallIsNil(reflect.ValueOf(iPtr)), true)
		t.Assert(utils.CanCallIsNil(reflect.ValueOf(iSlice)), true)
		t.Assert(utils.CanCallIsNil(reflect.ValueOf(iUnsafePointer)), true)
	})
}

func Test_IsNumeric(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(utils.IsNumeric("12345"), true)
		t.Assert(utils.IsNumeric("-12345"), true)
		t.Assert(utils.IsNumeric("+12345"), true)
		t.Assert(utils.IsNumeric("123.45"), true)
		t.Assert(utils.IsNumeric("-123.45"), true)
		t.Assert(utils.IsNumeric("+123.45"), true)
		t.Assert(utils.IsNumeric("1+23"), false)
		t.Assert(utils.IsNumeric("123a45"), false)
		t.Assert(utils.IsNumeric("123.45.67"), false)
		t.Assert(utils.IsNumeric(""), false)
		t.Assert(utils.IsNumeric("1e10"), false)
		t.Assert(utils.IsNumeric("123 45"), false)
		t.Assert(utils.IsNumeric("!!!"), false)
		t.Assert(utils.IsNumeric("-a23"), false)
		t.Assert(utils.IsNumeric("+a23"), false)
		t.Assert(utils.IsNumeric("1+23"), false)
		t.Assert(utils.IsNumeric("1-23"), false)
		t.Assert(utils.IsNumeric("123."), false)
		t.Assert(utils.IsNumeric(".123"), false)
		t.Assert(utils.IsNumeric("123.a"), false)
		t.Assert(utils.IsNumeric("a.123"), false)
		t.Assert(utils.IsNumeric("+"), false)
		t.Assert(utils.IsNumeric("-"), false)
		t.Assert(utils.IsNumeric("."), false)
		t.Assert(utils.IsNumeric("-."), false)
		t.Assert(utils.IsNumeric("+."), false)
		t.Assert(utils.IsNumeric("-.1"), false)
		t.Assert(utils.IsNumeric("+.1"), false)
	})
}

func TestIsASCII(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.AssertEQ(utils.IsASCII("test"), true)
		t.AssertEQ(utils.IsASCII("测试"), false)
		t.AssertEQ(utils.IsASCII("テスト"), false)
		t.AssertEQ(utils.IsASCII("테스트"), false)
		t.AssertEQ(utils.IsASCII("😁😭❤️😓"), false)
	})
}

func Test_IsPlainQueryKey(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(utils.IsPlainQueryKey("name"), true)
		t.Assert(utils.IsPlainQueryKey("名字"), true)
		t.Assert(utils.IsPlainQueryKey("%6Eames"), false)
		t.Assert(utils.IsPlainQueryKey("a+b"), false)
		t.Assert(utils.IsPlainQueryKey(""), false)
		t.Assert(utils.IsPlainQueryKey("a b"), false)
		t.Assert(utils.IsPlainQueryKey("a.b"), false)
		t.Assert(utils.IsPlainQueryKey("names[]"), false)
		t.Assert(utils.IsPlainQueryKey("'a'"), false)
		t.Assert(utils.IsPlainQueryKey("\xff"), false)
	})
}
