// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// go test *.go -bench=".*"

package gstr_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
	"github.com/gogf/gf/v2/text/gstr"
)

func Test_Pos(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		s1 := "abcdEFGabcdefg"
		t.Assert(gstr.Pos(s1, "ab"), 0)
		t.Assert(gstr.Pos(s1, "ab", 2), 7)
		t.Assert(gstr.Pos(s1, "abd", 0), -1)
		t.Assert(gstr.Pos(s1, "e", -4), 11)
	})
	gtest.C(t, func(t *gtest.T) {
		s1 := "我爱China very much"
		t.Assert(gstr.Pos(s1, "爱"), 3)
		t.Assert(gstr.Pos(s1, "C"), 6)
		t.Assert(gstr.Pos(s1, "China"), 6)
	})
}

func Test_PosRune(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		s1 := "abcdEFGabcdefg"
		t.Assert(gstr.PosRune(s1, "ab"), 0)
		t.Assert(gstr.PosRune(s1, "ab", 2), 7)
		t.Assert(gstr.PosRune(s1, "abd", 0), -1)
		t.Assert(gstr.PosRune(s1, "e", -4), 11)
	})
	gtest.C(t, func(t *gtest.T) {
		s1 := "我爱China very much"
		t.Assert(gstr.PosRune(s1, "爱"), 1)
		t.Assert(gstr.PosRune(s1, "C"), 2)
		t.Assert(gstr.PosRune(s1, "China"), 2)
	})
}

func Test_PosI(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		s1 := "abcdEFGabcdefg"
		t.Assert(gstr.PosI(s1, "zz"), -1)
		t.Assert(gstr.PosI(s1, "ab"), 0)
		t.Assert(gstr.PosI(s1, "ef", 2), 4)
		t.Assert(gstr.PosI(s1, "abd", 0), -1)
		t.Assert(gstr.PosI(s1, "E", -4), 11)
	})
	gtest.C(t, func(t *gtest.T) {
		s1 := "我爱China very much"
		t.Assert(gstr.PosI(s1, "爱"), 3)
		t.Assert(gstr.PosI(s1, "c"), 6)
		t.Assert(gstr.PosI(s1, "china"), 6)
	})
	// The lower case of "İ" and of an invalid byte has another byte length.
	gtest.C(t, func(t *gtest.T) {
		t.Assert(gstr.PosI("İabc", "ABC"), 2)
		t.Assert(gstr.PosI("İİabc", "ABC", 2), 4)
		t.Assert(gstr.PosI("\xffabc", "ABC"), 1)
		t.Assert(gstr.PosI("İstanbul", "İSTANBUL"), 0)
		t.Assert(gstr.PosIRune("İabc", "ABC"), 1)
	})
	// A letter matches its other case, even if the two have different byte lengths.
	gtest.C(t, func(t *gtest.T) {
		t.Assert(gstr.PosI("İstanbul", "istanbul"), 0)
		t.Assert(gstr.PosI("istanbul", "İstanbul"), 0)
		t.Assert(gstr.PosI("abk", "K"), 2)
		t.Assert(gstr.PosI("abK", "k"), 2)
		t.Assert(gstr.PosI("xÅ", "å"), 1)
		t.Assert(gstr.PosI("xω", "Ω"), 1)
		t.Assert(gstr.PosI("İİx", "X"), 4)
		t.Assert(gstr.ContainsI("İstanbul", "ISTANBUL"), true)
		// A part of a character is not a match.
		t.Assert(gstr.PosI("世界", "\xb8"), -1)
		t.Assert(gstr.PosI("世界\xb8", "\xb8"), 6)
	})
}

func Test_PosIRune(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		s1 := "abcdEFGabcdefg"
		t.Assert(gstr.PosIRune(s1, "zz"), -1)
		t.Assert(gstr.PosIRune(s1, "ab"), 0)
		t.Assert(gstr.PosIRune(s1, "ef", 2), 4)
		t.Assert(gstr.PosIRune(s1, "abd", 0), -1)
		t.Assert(gstr.PosIRune(s1, "E", -4), 11)
	})
	gtest.C(t, func(t *gtest.T) {
		s1 := "我爱China very much"
		t.Assert(gstr.PosIRune(s1, "爱"), 1)
		t.Assert(gstr.PosIRune(s1, "c"), 2)
		t.Assert(gstr.PosIRune(s1, "china"), 2)
	})
}

func Test_PosR(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		s1 := "abcdEFGabcdefg"
		s2 := "abcdEFGz1cdeab"
		t.Assert(gstr.PosR(s1, "zz"), -1)
		t.Assert(gstr.PosR(s1, "ab"), 7)
		t.Assert(gstr.PosR(s2, "ab", -2), 12)
		// The cut is clamped to the haystack length at -1, and stops before the
		// trailing "ab" at -3.
		t.Assert(gstr.PosR(s2, "ab", -1), 12)
		t.Assert(gstr.PosR(s2, "ab", -3), 0)
		t.Assert(gstr.PosR("hello world", "wo", -5), 6)
		t.Assert(gstr.PosR(s1, "ef"), 11)
		t.Assert(gstr.PosR(s1, "abd", 0), -1)
		t.Assert(gstr.PosR(s1, "e", -4), -1)
	})
	gtest.C(t, func(t *gtest.T) {
		s1 := "我爱China very much"
		t.Assert(gstr.PosR(s1, "爱"), 3)
		t.Assert(gstr.PosR(s1, "C"), 6)
		t.Assert(gstr.PosR(s1, "China"), 6)
	})
}

func Test_PosRRune(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		s1 := "abcdEFGabcdefg"
		s2 := "abcdEFGz1cdeab"
		t.Assert(gstr.PosRRune(s1, "zz"), -1)
		t.Assert(gstr.PosRRune(s1, "ab"), 7)
		t.Assert(gstr.PosRRune(s2, "ab", -2), 12)
		t.Assert(gstr.PosRRune(s1, "ef"), 11)
		t.Assert(gstr.PosRRune(s1, "abd", 0), -1)
		t.Assert(gstr.PosRRune(s1, "e", -4), -1)
	})
	gtest.C(t, func(t *gtest.T) {
		s1 := "我爱China very much"
		t.Assert(gstr.PosRRune(s1, "爱"), 1)
		t.Assert(gstr.PosRRune(s1, "C"), 2)
		t.Assert(gstr.PosRRune(s1, "China"), 2)
	})
}

func Test_PosRI(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		s1 := "abcdEFGabcdefg"
		s2 := "abcdEFGz1cdeab"
		t.Assert(gstr.PosRI(s1, "zz"), -1)
		t.Assert(gstr.PosRI(s1, "AB"), 7)
		t.Assert(gstr.PosRI(s2, "AB", -2), 12)
		// The cut is clamped to the haystack length at -1, and stops before the
		// trailing "ab" at -3.
		t.Assert(gstr.PosRI(s2, "AB", -1), 12)
		t.Assert(gstr.PosRI(s2, "AB", -3), 0)
		t.Assert(gstr.PosRI("Hello World", "wo", -5), 6)
		// strings.ToLower grows Ⱥ (2 bytes) to ⱥ (3 bytes).
		t.Assert(gstr.PosRI("Hello ȺWorld", "Ⱥ", -7), 6)
		// The cut uses the original needle length, so the trailing Ⱥ is excluded.
		t.Assert(gstr.PosRI("ȺaȺ", "Ⱥ", -3), 0)
		// The Kelvin sign (U+212A) is 3 bytes and lowers to "k" (1 byte); at
		// offset -2 only byte 0 is a valid start.
		t.Assert(gstr.PosRI("kk", "K", -2), 0)
		// A rune that folds to fewer bytes must not truncate the valid match.
		t.Assert(gstr.PosRI("İstanbul İstanbul", "istanbul", -9), 10)
		t.Assert(gstr.PosRI("abK", "k", -3), 2)
		t.Assert(gstr.PosRI("ⱥⱥ", "Ⱥ", -3), 3)
		// A rejected later match must not discard an overlapping earlier one.
		t.Assert(gstr.PosRI("kkk", "KK", -3), 0)
		t.Assert(gstr.PosRI("iii", "İi", -3), 0)
		// An empty needle clamps to the start bound (offset + length).
		t.Assert(gstr.PosRI("abc", "", -1), 2)
		t.Assert(gstr.PosRI("abc", "", -3), 0)
		t.Assert(gstr.PosRI(s1, "EF"), 11)
		t.Assert(gstr.PosRI(s1, "abd", 0), -1)
		t.Assert(gstr.PosRI(s1, "e", -5), 4)
	})
	gtest.C(t, func(t *gtest.T) {
		s1 := "我爱China very much"
		t.Assert(gstr.PosRI(s1, "爱"), 3)
		t.Assert(gstr.PosRI(s1, "C"), 19)
		t.Assert(gstr.PosRI(s1, "China"), 6)
	})
	// The lower case of "İ" and of an invalid byte has another byte length.
	gtest.C(t, func(t *gtest.T) {
		t.Assert(gstr.PosRI("abcİABC", "abc"), 5)
		t.Assert(gstr.PosRI("\xffabc", "ABC"), 1)
		t.Assert(gstr.PosRIRune("abcİABC", "abc"), 4)
		t.Assert(gstr.PosRI("İstanbul İstanbul", "istanbul"), 10)
		t.Assert(gstr.PosRI("istanbul istanbul", "İstanbul"), 9)
		t.Assert(gstr.PosRI("\xb8世界", "\xb8"), 0)
	})
}

// Test_PosRI_NegativeOffsetRepeatedMatches keeps the first match when all later starts are excluded.
func Test_PosRI_NegativeOffsetRepeatedMatches(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		haystack := strings.Repeat("a", 50000)
		needle := strings.Repeat("a", 25000)
		t.Assert(gstr.PosRI(haystack, needle, -50000), 0)
	})
}

// Benchmark_PosRI_NegativeOffsetRepeatedMatches measures scaling with matches past the bound.
func Benchmark_PosRI_NegativeOffsetRepeatedMatches(b *testing.B) {
	for _, size := range []int{5000, 50000, 500000} {
		b.Run(strconv.Itoa(size), func(b *testing.B) {
			haystack := strings.Repeat("a", size)
			needle := strings.Repeat("a", size/2)
			b.SetBytes(int64(size))
			b.ReportAllocs()
			for b.Loop() {
				gstr.PosRI(haystack, needle, -size)
			}
		})
	}
}

func Test_PosRIRune(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		s1 := "abcdEFGabcdefg"
		s2 := "abcdEFGz1cdeab"
		t.Assert(gstr.PosRIRune(s1, "zz"), -1)
		t.Assert(gstr.PosRIRune(s1, "AB"), 7)
		t.Assert(gstr.PosRIRune(s2, "AB", -2), 12)
		t.Assert(gstr.PosRIRune(s1, "EF"), 11)
		t.Assert(gstr.PosRIRune(s1, "abd", 0), -1)
		t.Assert(gstr.PosRIRune(s1, "e", -5), 4)
	})
	gtest.C(t, func(t *gtest.T) {
		s1 := "我爱China very much"
		t.Assert(gstr.PosRIRune(s1, "爱"), 1)
		t.Assert(gstr.PosRIRune(s1, "C"), 15)
		t.Assert(gstr.PosRIRune(s1, "China"), 2)
	})
}

// A two-byte character before the match must count as one rune.
func Test_PosRune_TwoByteChar(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		s1 := "éa"
		t.Assert(gstr.PosRune(s1, "a"), 1)
		t.Assert(gstr.PosIRune(s1, "A"), 1)
		t.Assert(gstr.PosRRune(s1, "a"), 1)
		t.Assert(gstr.PosRIRune(s1, "A"), 1)
		t.Assert(gstr.PosRune("aéb", "é"), 1)
		t.Assert(gstr.PosRune("ab", "b"), 1)
		t.Assert(gstr.PosRune("ab", "c"), -1)

		// pos==2 that is two ASCII bytes must not regress.
		t.Assert(gstr.PosRune("ab_", "_"), 2)
		t.Assert(gstr.PosIRune("ab_", "_"), 2)
		t.Assert(gstr.PosRRune("ab_", "_"), 2)
		t.Assert(gstr.PosRIRune("ab_", "_"), 2)

		// multiple two-byte runes before the match.
		t.Assert(gstr.PosRune("éàü_", "_"), 3)

		// mixed widths: one 3-byte CJK + one 2-byte + one ASCII before match.
		t.Assert(gstr.PosRune("我éa!", "!"), 3)

		// PosRRune: last occurrence with two-byte chars before.
		t.Assert(gstr.PosRRune("éaéa", "a"), 3)

		// PosRIRune: case-insensitive last occurrence.
		t.Assert(gstr.PosRIRune("éAéA", "a"), 3)
	})
}
