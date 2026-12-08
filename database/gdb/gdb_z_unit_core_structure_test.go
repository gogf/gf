// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// Unit tests for standalone database field type formatting and local type inference helpers.

package gdb

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

// Test_FormatDBTypeName verifies standalone extraction of normalized database type names and patterns.
func Test_FormatDBTypeName(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var cases = []struct {
			fieldType   string
			wantName    string
			wantPattern string
		}{
			{"int(10) unsigned", "int", "10"},
			{"VARCHAR(100)", "varchar", "100"},
			{"decimal(10, 2)", "decimal", "10, 2"},
			{"unsigned int", "int", ""},
			{"UNSIGNED BIGINT", "bigint", ""},
			{"double precision", "double", ""},
			{"timestamp", "timestamp", ""},
			{"", "", ""},
		}
		core := &Core{}
		for _, tc := range cases {
			typeName, typePattern := FormatDBTypeName(tc.fieldType)
			t.Assert(typeName, tc.wantName)
			t.Assert(typePattern, tc.wantPattern)

			coreName, corePattern := core.GetFormattedDBTypeNameForField(tc.fieldType)
			t.Assert(coreName, tc.wantName)
			t.Assert(corePattern, tc.wantPattern)
		}
	})
}

// Test_CheckLocalTypeForFieldType verifies offline mapping from multi-dialect SQL types to LocalType.
func Test_CheckLocalTypeForFieldType(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var cases = []struct {
			fieldType string
			want      LocalType
		}{
			// Integer types (including PostgreSQL aliases)
			{"int(10)", LocalTypeInt},
			{"int(10) unsigned", LocalTypeUint},
			{"int2", LocalTypeInt},
			{"int4", LocalTypeInt},
			{"integer", LocalTypeInt},
			{"integer unsigned", LocalTypeUint},
			{"bigint(20)", LocalTypeInt64},
			{"bigint(20) unsigned", LocalTypeUint64},
			{"int8", LocalTypeInt64},
			{"int8 unsigned", LocalTypeUint64},
			{"bigserial", LocalTypeInt64},
			{"serial", LocalTypeInt},

			// Floating-point and numeric types (including PostgreSQL and Oracle)
			{"real", LocalTypeFloat32},
			{"float", LocalTypeFloat64},
			{"double", LocalTypeFloat64},
			{"float4", LocalTypeFloat64},
			{"float8", LocalTypeFloat64},
			{"double precision", LocalTypeFloat64},
			{"decimal(10,2)", LocalTypeString},
			{"numeric(12,4)", LocalTypeString},
			{"number(10)", LocalTypeString},
			{"money", LocalTypeString},

			// Boolean and bit types
			{"bool", LocalTypeBool},
			{"boolean", LocalTypeBool},
			{"bit(1)", LocalTypeBool},
			{"bit(8)", LocalTypeInt64Bytes},
			{"bit(8) unsigned", LocalTypeUint64Bytes},

			// Date and time types (including MSSQL)
			{"date", LocalTypeDate},
			{"time", LocalTypeTime},
			{"datetime", LocalTypeDatetime},
			{"timestamp", LocalTypeDatetime},
			{"timestamptz", LocalTypeDatetime},
			{"datetime2", LocalTypeDatetime},
			{"datetimeoffset", LocalTypeDatetime},
			{"smalldatetime", LocalTypeDatetime},

			// JSON types
			{"json", LocalTypeJson},
			{"jsonb", LocalTypeJsonb},

			// Fallback text/string types (including Oracle CLOB, MSSQL NTEXT/XML)
			{"varchar(255)", LocalTypeString},
			{"character varying(100)", LocalTypeString},
			{"clob", LocalTypeString},
			{"ntext", LocalTypeString},
			{"xml", LocalTypeString},
			{"string", LocalTypeString},

			// Binary/byte types (including PostgreSQL BYTEA, MSSQL IMAGE, Oracle RAW)
			{"binary(16)", LocalTypeBytes},
			{"blob", LocalTypeBytes},
			{"bytea", LocalTypeBytes},
			{"image", LocalTypeBytes},
			{"raw(16)", LocalTypeBytes},

			// Big integer types
			{"int128", LocalTypeBigInt},
			{"uint256", LocalTypeBigInt},

			// Fallback pattern-matched types
			{"my_float_type", LocalTypeFloat64},
			{"my_bool_type", LocalTypeBool},
			{"my_int_type", LocalTypeInt},
			{"my_int_type unsigned", LocalTypeUint},
			{"my_time_type", LocalTypeDatetime},
			{"my_date_type", LocalTypeDatetime},

			// Fallback unknown type
			{"custom_enum_type", LocalTypeString},
		}
		var (
			ctx  = context.Background()
			core = &Core{}
		)
		for _, tc := range cases {
			got, err := CheckLocalTypeForFieldType(tc.fieldType)
			t.AssertNil(err)
			t.Assert(got, tc.want)

			coreGot, coreErr := core.CheckLocalTypeForField(ctx, tc.fieldType, nil)
			t.AssertNil(coreErr)
			t.Assert(coreGot, tc.want)
		}
	})
}
