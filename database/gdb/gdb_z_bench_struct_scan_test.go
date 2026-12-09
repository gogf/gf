// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gdb

import (
	"context"
	"database/sql"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/container/gvar"
)

const (
	// benchScanRows is the number of rows of each scanned result set.
	benchScanRows = 500
	// benchScanColumns is the number of columns of a wide table.
	benchScanColumns = 120
	// benchScanPartialStep selects every benchScanPartialStep-th column for a query
	// that selects only some columns of the wide table.
	benchScanPartialStep = 6
)

// benchScanStructType returns a struct type for a row of the wide table: attribute
// "Field<i>" is tagged with column "field_<i>", int64 for even columns and string for
// odd ones. Column names carry a symbol as most real ones do, which matters to fuzzy
// matching.
func benchScanStructType() reflect.Type {
	fields := make([]reflect.StructField, 0, benchScanColumns)
	for i := range benchScanColumns {
		fieldType := reflect.TypeFor[int64]()
		if i%2 == 1 {
			fieldType = reflect.TypeFor[string]()
		}
		fields = append(fields, reflect.StructField{
			Name: "Field" + strconv.Itoa(i),
			Type: fieldType,
			Tag:  reflect.StructTag(`orm:"field_` + strconv.Itoa(i) + `"`),
		})
	}
	return reflect.StructOf(fields)
}

// benchScanResult returns a result of the wide table with the columns every `step`-th
// column, whose values match the attribute types of benchScanStructType.
func benchScanResult(step int) Result {
	result := make(Result, 0, benchScanRows)
	for row := range benchScanRows {
		record := make(Record)
		for i := 0; i < benchScanColumns; i += step {
			var value any = int64(row*1000 + i)
			if i%2 == 1 {
				value = "value-" + strconv.Itoa(i)
			}
			record["field_"+strconv.Itoa(i)] = gvar.New(value)
		}
		result = append(result, record)
	}
	return result
}

// benchResultStructs converts `result` into structs of `structType` b.N times.
func benchResultStructs(b *testing.B, result Result, structType reflect.Type) {
	sliceType := reflect.SliceOf(reflect.PointerTo(structType))
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if err := result.Structs(reflect.New(sliceType).Interface()); err != nil {
			b.Fatal(err)
		}
	}
}

// Benchmark_Core_RowsToResult_WideRows reads a result set of a wide table into a Result.
func Benchmark_Core_RowsToResult_WideRows(b *testing.B) {
	db, err := sql.Open(
		mockScanRowsDriverName,
		strconv.Itoa(benchScanRows)+":"+strings.Join(mockScanRowsColumns(benchScanColumns), ","),
	)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() {
		if err := db.Close(); err != nil {
			b.Error(err)
		}
	})
	var (
		core = &Core{}
		ctx  = context.Background()
	)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		rows, err := db.Query("select")
		if err != nil {
			b.Fatal(err)
		}
		if _, err = core.RowsToResult(ctx, rows); err != nil {
			b.Fatal(err)
		}
	}
}

// Benchmark_Result_Structs_AllColumns converts records holding all columns of a wide
// table into structs, as scanning a query that selects all columns.
func Benchmark_Result_Structs_AllColumns(b *testing.B) {
	benchResultStructs(b, benchScanResult(1), benchScanStructType())
}

// Benchmark_Result_Structs_SomeColumns converts records holding some columns of a wide
// table into structs of the whole table, as scanning a query that selects some columns:
// every attribute without its column falls back to fuzzy matching.
func Benchmark_Result_Structs_SomeColumns(b *testing.B) {
	benchResultStructs(b, benchScanResult(benchScanPartialStep), benchScanStructType())
}
