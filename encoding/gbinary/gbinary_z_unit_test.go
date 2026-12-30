// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gbinary_test

import (
	"math"
	"strconv"
	"testing"

	"github.com/gogf/gf/v2/encoding/gbinary"
	"github.com/gogf/gf/v2/test/gtest"
)

type User struct {
	Name string
	Age  int
	Url  string
}

var testData = map[string]any{
	//"nil":         nil,
	"int":         int(123),
	"int8":        int8(-99),
	"int8.max":    math.MaxInt8,
	"int16":       int16(123),
	"int16.max":   math.MaxInt16,
	"int32":       int32(-199),
	"int32.max":   math.MaxInt32,
	"int64":       int64(123),
	"uint":        uint(123),
	"uint8":       uint8(123),
	"uint8.max":   math.MaxUint8,
	"uint16":      uint16(9999),
	"uint16.max":  math.MaxUint16,
	"uint32":      uint32(123),
	"uint64":      uint64(123),
	"bool.true":   true,
	"bool.false":  false,
	"string":      "hehe haha",
	"byte":        []byte("hehe haha"),
	"float32":     float32(123.456),
	"float32.max": math.MaxFloat32,
	"float64":     float64(123.456),
}

var testBitData = []int{0, 99, 122, 129, 222, 999, 22322}

func Test_EncodeAndDecode(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		for k, v := range testData {
			ve := gbinary.Encode(v)
			ve1 := gbinary.EncodeByLength(len(ve), v)

			//t.Logf("%s:%v, encoded:%v\n", k, v, ve)
			switch v.(type) {
			case int:
				t.Assert(gbinary.DecodeToInt(ve), v)
				t.Assert(gbinary.DecodeToInt(ve1), v)
			case int8:
				t.Assert(gbinary.DecodeToInt8(ve), v)
				t.Assert(gbinary.DecodeToInt8(ve1), v)
			case int16:
				t.Assert(gbinary.DecodeToInt16(ve), v)
				t.Assert(gbinary.DecodeToInt16(ve1), v)
			case int32:
				t.Assert(gbinary.DecodeToInt32(ve), v)
				t.Assert(gbinary.DecodeToInt32(ve1), v)
			case int64:
				t.Assert(gbinary.DecodeToInt64(ve), v)
				t.Assert(gbinary.DecodeToInt64(ve1), v)
			case uint:
				t.Assert(gbinary.DecodeToUint(ve), v)
				t.Assert(gbinary.DecodeToUint(ve1), v)
			case uint8:
				t.Assert(gbinary.DecodeToUint8(ve), v)
				t.Assert(gbinary.DecodeToUint8(ve1), v)
			case uint16:
				t.Assert(gbinary.DecodeToUint16(ve1), v)
				t.Assert(gbinary.DecodeToUint16(ve), v)
			case uint32:
				t.Assert(gbinary.DecodeToUint32(ve1), v)
				t.Assert(gbinary.DecodeToUint32(ve), v)
			case uint64:
				t.Assert(gbinary.DecodeToUint64(ve), v)
				t.Assert(gbinary.DecodeToUint64(ve1), v)
			case bool:
				t.Assert(gbinary.DecodeToBool(ve), v)
				t.Assert(gbinary.DecodeToBool(ve1), v)
			case string:
				t.Assert(gbinary.DecodeToString(ve), v)
				t.Assert(gbinary.DecodeToString(ve1), v)
			case float32:
				t.Assert(gbinary.DecodeToFloat32(ve), v)
				t.Assert(gbinary.DecodeToFloat32(ve1), v)
			case float64:
				t.Assert(gbinary.DecodeToFloat64(ve), v)
				t.Assert(gbinary.DecodeToFloat64(ve1), v)
			default:
				if v == nil {
					continue
				}
				res := make([]byte, len(ve))
				err := gbinary.Decode(ve, res)
				if err != nil {
					t.Errorf("test data: %s, %v, error:%v", k, v, err)
				}
				t.Assert(res, v)
			}
		}
	})
}

func Test_EncodeStruct(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		user := User{"wenzi1", 999, "www.baidu.com"}
		ve := gbinary.Encode(user)
		s := gbinary.DecodeToString(ve)
		t.Assert(s, s)
	})
}

func Test_Bits(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		for i := range testBitData {
			bits := make([]gbinary.Bit, 0)
			res := gbinary.EncodeBits(bits, testBitData[i], 64)

			t.Assert(gbinary.DecodeBits(res), testBitData[i])
			t.Assert(gbinary.DecodeBitsToUint(res), uint(testBitData[i]))

			t.Assert(gbinary.DecodeBytesToBits(gbinary.EncodeBitsToBytes(res)), res)
		}
	})
}

func Test_EncodeBitsToBytes(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(gbinary.EncodeBitsToBytes(nil), []byte{})
		// Bits are encoded left to right and padded with zeros to the byte boundary.
		t.Assert(gbinary.EncodeBitsToBytes([]gbinary.Bit{1, 1, 0}), []byte{0xC0})
		t.Assert(gbinary.EncodeBitsToBytes([]gbinary.Bit{1, 0, 1, 0, 1, 0, 1, 0}), []byte{0xAA})
		t.Assert(gbinary.EncodeBitsToBytes([]gbinary.Bit{1, 0, 1, 0, 1, 0, 1, 0, 1}), []byte{0xAA, 0x80})

		// The input slice, including its spare capacity, must not be modified.
		backing := []gbinary.Bit{1, 1, 0, 1, 1, 1}
		t.Assert(gbinary.EncodeBitsToBytes(backing[:3]), []byte{0xC0})
		t.Assert(backing, []gbinary.Bit{1, 1, 0, 1, 1, 1})
	})
}

func Test_EncodeAndDecodeInt(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		type intCase struct {
			value    int
			byteSize int
		}
		cases := []intCase{
			{math.MinInt8, 1},
			{-1, 1},
			{0, 1},
			{math.MaxInt8, 1},
			{math.MinInt16, 2},
			{-1000, 2},
			{math.MinInt8 - 1, 2},
			{math.MaxInt8 + 1, 2},
			{math.MaxInt16, 2},
			{math.MinInt32, 4},
			{-100000, 4},
			{math.MinInt16 - 1, 4},
			{math.MaxInt16 + 1, 4},
			{math.MaxInt32, 4},
		}
		if strconv.IntSize == 64 {
			// Compute 64-bit boundary values via int64 variables so this compiles on 32-bit targets.
			var (
				belowMinInt32 = int64(math.MinInt32) - 1
				aboveMaxInt32 = int64(math.MaxInt32) + 1
			)
			cases = append(cases,
				intCase{math.MinInt, 8},
				intCase{int(belowMinInt32), 8},
				intCase{int(aboveMaxInt32), 8},
				intCase{math.MaxInt, 8},
			)
		}

		for _, tc := range cases {
			encoded := gbinary.EncodeInt(tc.value)
			t.Assert(len(encoded), tc.byteSize)
			t.Assert(gbinary.DecodeToInt(encoded), tc.value)

			leEncoded := gbinary.LeEncodeInt(tc.value)
			t.Assert(len(leEncoded), tc.byteSize)
			t.Assert(gbinary.LeDecodeToInt(leEncoded), tc.value)

			beEncoded := gbinary.BeEncodeInt(tc.value)
			t.Assert(len(beEncoded), tc.byteSize)
			t.Assert(gbinary.BeDecodeToInt(beEncoded), tc.value)

			// Verify Encode / LeEncode / BeEncode dispatch for int as well.
			t.Assert(gbinary.DecodeToInt(gbinary.Encode(tc.value)), tc.value)
			t.Assert(gbinary.LeDecodeToInt(gbinary.LeEncode(tc.value)), tc.value)
			t.Assert(gbinary.BeDecodeToInt(gbinary.BeEncode(tc.value)), tc.value)
		}
	})
}

func Test_DecodeToInt_RawBytes(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		cases := []struct {
			le     []byte
			signed int
			raw    uint
		}{
			{[]byte{0x7f}, 127, 127},
			{[]byte{0x80}, -128, 128},
			{[]byte{0xff}, -1, 255},
			{[]byte{0xff, 0x7f}, 32767, 32767},
			{[]byte{0x18, 0xfc}, -1000, 64536},
			{[]byte{0xff, 0xff}, -1, 65535},
			{[]byte{0x60, 0x79, 0xfe, 0xff}, -100000, 4294867296},
			{[]byte{0xff, 0xff, 0xff, 0xff}, -1, math.MaxUint32},
			{[]byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}, -1, math.MaxUint},
		}
		for _, tc := range cases {
			t.Assert(gbinary.DecodeToInt(tc.le), tc.signed)
			t.Assert(gbinary.DecodeToUint(tc.le), tc.raw)
			t.Assert(gbinary.LeDecodeToInt(tc.le), tc.signed)
			t.Assert(gbinary.LeDecodeToUint(tc.le), tc.raw)

			be := make([]byte, len(tc.le))
			for i, b := range tc.le {
				be[len(be)-1-i] = b
			}
			t.Assert(gbinary.BeDecodeToInt(be), tc.signed)
			t.Assert(gbinary.BeDecodeToUint(be), tc.raw)
		}
	})
}
