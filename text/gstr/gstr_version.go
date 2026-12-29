// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gstr

import (
	"strings"

	"github.com/gogf/gf/v2/util/gconv"
)

// IsGNUVersion checks and returns whether given `version` is valid GNU version string.
func IsGNUVersion(version string) bool {
	if version != "" && (version[0] == 'v' || version[0] == 'V') {
		version = version[1:]
	}
	if version == "" {
		return false
	}
	var array = strings.Split(version, ".")
	if len(array) > 3 {
		return false
	}
	for _, v := range array {
		if v == "" {
			return false
		}
		if !IsNumeric(v) {
			return false
		}
		if v[0] == '-' || v[0] == '+' {
			return false
		}
	}
	return true
}

// CompareVersion compares `a` and `b` as standard GNU version.
//
// It returns  1 if `a` > `b`.
//
// It returns -1 if `a` < `b`.
//
// It returns  0 if `a` = `b`.
//
// GNU standard version is like:
// v1.0
// 1
// 1.0.0
// v1.0.1
// v2.10.8
// 10.2.0
// etc.
func CompareVersion(a, b string) int {
	if a != "" && a[0] == 'v' {
		a = a[1:]
	}
	if b != "" && b[0] == 'v' {
		b = b[1:]
	}
	var (
		array1 = strings.Split(a, ".")
		array2 = strings.Split(b, ".")
		diff   int
	)
	diff = len(array2) - len(array1)
	for i := 0; i < diff; i++ {
		array1 = append(array1, "0")
	}
	diff = len(array1) - len(array2)
	for i := 0; i < diff; i++ {
		array2 = append(array2, "0")
	}
	v1 := 0
	v2 := 0
	for i := 0; i < len(array1); i++ {
		v1 = gconv.Int(array1[i])
		v2 = gconv.Int(array2[i])
		if v1 > v2 {
			return 1
		}
		if v1 < v2 {
			return -1
		}
	}
	return 0
}

// CompareVersionGo compares `a` and `b` as standard Golang version.
//
// It returns  1 if `a` > `b`.
//
// It returns -1 if `a` < `b`.
//
// It returns  0 if `a` = `b`.
//
// Golang standard version is like:
// 1.0.0
// v1.0.1
// v2.10.8
// 10.2.0
// v0.0.0-20190626092158-b2ccc519800e
// v1.12.2-0.20200413154443-b17e3a6804fa
// v4.20.0+incompatible
// etc.
//
// Docs: https://go.dev/doc/modules/version-numbers
func CompareVersionGo(a, b string) int {
	a = Trim(a)
	b = Trim(b)
	if a != "" && a[0] == 'v' {
		a = a[1:]
	}
	if b != "" && b[0] == 'v' {
		b = b[1:]
	}
	var (
		rawA = a
		rawB = b
	)
	if isPseudoVersion(a) {
		a = a[:PosR(a, "-")]
	}
	if isPseudoVersion(b) {
		b = b[:PosR(b, "-")]
	}
	if i := Pos(a, "+"); i > 0 {
		a = a[:i]
	}
	if i := Pos(b, "+"); i > 0 {
		b = b[:i]
	}
	coreA, preA, hasA := strings.Cut(a, "-")
	coreB, preB, hasB := strings.Cut(b, "-")
	if cmp := CompareVersion(coreA, coreB); cmp != 0 {
		return cmp
	}
	if hasA != hasB {
		if hasA {
			return -1
		}
		return 1
	}
	// Compare dot-separated prerelease identifiers only after the core.
	for preA != preB {
		if preA == "" {
			return -1
		}
		if preB == "" {
			return 1
		}
		var left, right string
		left, preA, _ = strings.Cut(preA, ".")
		right, preB, _ = strings.Cut(preB, ".")
		if left == right {
			continue
		}
		numA := strings.Trim(left, "0123456789") == ""
		numB := strings.Trim(right, "0123456789") == ""
		if numA != numB {
			if numA {
				return -1
			}
			return 1
		}
		if numA && len(left) != len(right) {
			if len(left) < len(right) {
				return -1
			}
			return 1
		}
		return strings.Compare(left, right)
	}

	// Specially in Golang:
	// "v4.20.1+incompatible" < "v4.20.1"
	inA, inB := Contains(rawA, "+incompatible"), Contains(rawB, "+incompatible")
	if inA && !inB {
		return -1
	}
	if !inA && inB {
		return 1
	}

	return 0
}

// isPseudoVersion reports whether the version, without its leading "v", has
// the form of a Go module pseudo-version so that its trailing commit hash can
// be dropped before comparing pre-release identifiers. It accepts the forms
// vX.0.0-yyyymmddhhmmss-abcdefabcdef, vX.Y.Z-pre.0.yyyymmddhhmmss-abcdefabcdef
// and vX.Y.(Z+1)-0.yyyymmddhhmmss-abcdefabcdef.
func isPseudoVersion(version string) bool {
	i := PosR(version, "-")
	if i <= 0 || len(version)-i-1 != 12 {
		return false
	}
	if strings.Trim(version[i+1:], "0123456789abcdef") != "" {
		return false
	}
	rest := version[:i]
	if len(rest) < 15 || strings.Trim(rest[len(rest)-14:], "0123456789") != "" {
		return false
	}
	switch rest[len(rest)-15] {
	case '-':
		parts := strings.Split(rest[:len(rest)-15], ".")
		if len(parts) != 3 || parts[0] == "" || parts[1] != "0" || parts[2] != "0" {
			return false
		}
		return strings.Trim(parts[0], "0123456789") == ""
	case '.':
		return len(rest) >= 17 && rest[len(rest)-16] == '0' &&
			(rest[len(rest)-17] == '.' || rest[len(rest)-17] == '-')
	}
	return false
}
