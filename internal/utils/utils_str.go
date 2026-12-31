// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package utils

import (
	"bytes"
	"strings"
	"unicode"
	"unicode/utf8"
)

// DefaultTrimChars are the characters which are stripped by Trim* functions in default.
var DefaultTrimChars = string([]byte{
	'\t', // Tab.
	'\v', // Vertical tab.
	'\n', // New line (line feed).
	'\r', // Carriage return.
	'\f', // New page.
	' ',  // Ordinary space.
	0x00, // NUL-byte.
	0x85, // Delete.
	0xA0, // Non-breaking space.
})

// IsLetterUpper checks whether the given byte b is in upper case.
func IsLetterUpper(b byte) bool {
	if b >= byte('A') && b <= byte('Z') {
		return true
	}
	return false
}

// IsLetterLower checks whether the given byte b is in lower case.
func IsLetterLower(b byte) bool {
	if b >= byte('a') && b <= byte('z') {
		return true
	}
	return false
}

// IsLetter checks whether the given byte b is a letter.
func IsLetter(b byte) bool {
	return IsLetterUpper(b) || IsLetterLower(b)
}

// IsNumeric checks whether the given string s is numeric.
// Note that float string like "123.456" is also numeric.
func IsNumeric(s string) bool {
	var (
		dotCount = 0
		length   = len(s)
	)
	if length == 0 {
		return false
	}
	for i := 0; i < length; i++ {
		if (s[i] == '-' || s[i] == '+') && i == 0 {
			if length == 1 {
				return false
			}
			continue
		}
		if s[i] == '.' {
			dotCount++
			if i > 0 && i < length-1 && s[i-1] >= '0' && s[i-1] <= '9' {
				continue
			} else {
				return false
			}
		}
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return dotCount <= 1
}

// UcFirst returns a copy of the string s with the first letter mapped to its upper case.
func UcFirst(s string) string {
	if len(s) == 0 {
		return s
	}
	if IsLetterLower(s[0]) {
		return string(s[0]-32) + s[1:]
	}
	return s
}

// ReplaceByMap returns a copy of `origin`,
// which is replaced by a map in unordered way, case-sensitively.
func ReplaceByMap(origin string, replaces map[string]string) string {
	for k, v := range replaces {
		origin = strings.ReplaceAll(origin, k, v)
	}
	return origin
}

// RemoveSymbols removes all symbols from string and lefts only numbers and letters.
func RemoveSymbols(s string) string {
	return strings.Map(func(r rune) rune {
		if isSymbolKept(r) {
			return r
		}
		return -1
	}, s)
}

// isSymbolKept reports whether RemoveSymbols keeps rune `r`.
func isSymbolKept(r rune) bool {
	return r > unicode.MaxASCII || (r >= '0' && r <= '9') || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z')
}

// EqualFoldWithoutChars checks string `s1` and `s2` equal case-insensitively,
// with/without chars '-'/'_'/'.'/' '.
//
// It returns the same result as strings.EqualFold(RemoveSymbols(s1), RemoveSymbols(s2)),
// but compares the strings in place without allocating, as struct converting calls it
// for every attribute that matches no parameter key exactly.
func EqualFoldWithoutChars(s1, s2 string) bool {
	var i, j int
	for {
		// Take the next rune of each string that RemoveSymbols would keep, -1 when none is left.
		var r1, r2 rune = -1, -1
		for i < len(s1) {
			r, size := utf8.DecodeRuneInString(s1[i:])
			i += size
			if isSymbolKept(r) {
				r1 = r
				break
			}
		}
		for j < len(s2) {
			r, size := utf8.DecodeRuneInString(s2[j:])
			j += size
			if isSymbolKept(r) {
				r2 = r
				break
			}
		}
		if r1 < 0 || r2 < 0 {
			// Equal only if both strings run out of kept runes together.
			return r1 == r2
		}
		if !equalFoldRune(r1, r2) {
			return false
		}
	}
}

// equalFoldRune reports whether runes `r1` and `r2` are equal under simple Unicode
// case-folding, which is the rule strings.EqualFold applies to each pair of runes.
func equalFoldRune(r1, r2 rune) bool {
	if r1 == r2 {
		return true
	}
	// Make r1 < r2 to simplify what follows.
	if r2 < r1 {
		r1, r2 = r2, r1
	}
	// Fast check for ASCII: r1 must be the upper case of r2.
	if r2 < utf8.RuneSelf {
		return 'A' <= r1 && r1 <= 'Z' && r2 == r1+'a'-'A'
	}
	// General case. SimpleFold(x) returns the next equivalent rune > x or wraps
	// around to smaller values.
	r := unicode.SimpleFold(r1)
	for r != r1 && r < r2 {
		r = unicode.SimpleFold(r)
	}
	return r == r2
}

// IsPlainQueryKey reports whether `key` is stored unchanged as a single key by gstr.Parse:
// it is valid UTF-8 without URL escapes, spaces, dots, `[` or quotes. Keys with a `%` or `+`
// are conservatively treated as not plain, so both raw and decoded query keys can be passed.
func IsPlainQueryKey(key string) bool {
	if key == "" || !utf8.ValidString(key) {
		return false
	}
	return !strings.ContainsAny(key, "%+ .['\"")
}

// SplitAndTrim splits string `str` by a string `delimiter` to an array,
// and calls Trim to every element of this array. It ignores the elements
// which are empty after Trim.
func SplitAndTrim(str, delimiter string, characterMask ...string) []string {
	array := make([]string, 0, strings.Count(str, delimiter)+1)
	for v := range strings.SplitSeq(str, delimiter) {
		v = Trim(v, characterMask...)
		if v != "" {
			array = append(array, v)
		}
	}
	return array
}

// Trim strips whitespace (or other characters) from the beginning and end of a string.
// The optional parameter `characterMask` specifies the additional stripped characters.
func Trim(str string, characterMask ...string) string {
	trimChars := DefaultTrimChars
	if len(characterMask) > 0 {
		trimChars += characterMask[0]
	}
	return strings.Trim(str, trimChars)
}

// FormatCmdKey formats string `s` as command key using uniformed format.
// It converts the string to lowercase and replaces all underscores with dots.
// For example:
//   - "my_custom_key" becomes "my.custom.key"
//   - "SERVER_ADDRESS" becomes "server.address"
//   - "a.b_c.d" becomes "a.b.c.d"
func FormatCmdKey(s string) string {
	return strings.ToLower(strings.ReplaceAll(s, "_", "."))
}

// FormatEnvKey formats string `s` as environment key using uniformed format.
func FormatEnvKey(s string) string {
	return strings.ToUpper(strings.ReplaceAll(s, ".", "_"))
}

// StripSlashes un-quotes a quoted string by AddSlashes.
func StripSlashes(str string) string {
	var buf bytes.Buffer
	l, skip := len(str), false
	for i, char := range str {
		if skip {
			skip = false
		} else if char == '\\' {
			if i+1 < l && str[i+1] == '\\' {
				skip = true
			}
			continue
		}
		buf.WriteRune(char)
	}
	return buf.String()
}

// IsASCII checks whether given string is ASCII characters.
func IsASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] > unicode.MaxASCII {
			return false
		}
	}
	return true
}
