// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file benchmarks joining the field names of a wide table with ','.

package gdb

import (
	"context"
	"strconv"
	"testing"
)

// benchFieldsDB is a dialectFakeDB that returns the same table fields for each call without
// recording it, so that the benchmarks do not measure the fake.
type benchFieldsDB struct {
	*dialectFakeDB
	fields map[string]*TableField
}

// TableFields returns the table fields of the fake.
func (d *benchFieldsDB) TableFields(_ context.Context, _ string, _ ...string) (map[string]*TableField, error) {
	return d.fields, nil
}

// newBenchFieldsModel returns a model of a table with benchScanColumns columns, and the names of
// the columns.
func newBenchFieldsModel(b *testing.B) (*Model, []string) {
	columns := make([]string, 0, benchScanColumns)
	for i := range benchScanColumns {
		columns = append(columns, "field_"+strconv.Itoa(i))
	}
	fake := newDialectFakeDB(columns...)
	fields, err := fake.TableFields(context.Background(), "t")
	if err != nil {
		b.Fatal(err)
	}
	db := &benchFieldsDB{dialectFakeDB: fake, fields: fields}
	db.Core.db = db
	return db.Model("t"), columns
}

// Benchmark_Model_Fields_WideTable joins the fields that a query selects by name, as scanning into
// a struct of all columns does.
func Benchmark_Model_Fields_WideTable(b *testing.B) {
	model, columns := newBenchFieldsModel(b)
	model = model.Fields(columns)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if model.getFieldsFiltered() == "" {
			b.Fatal("no fields")
		}
	}
}

// Benchmark_Model_FieldsEx_WideTable joins the fields that a query selects by excluding one.
func Benchmark_Model_FieldsEx_WideTable(b *testing.B) {
	model, columns := newBenchFieldsModel(b)
	model = model.FieldsEx(columns[0])
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if model.getFieldsFiltered() == "" {
			b.Fatal("no fields")
		}
	}
}

// Benchmark_Model_GetFieldsStr_WideTable joins all fields of the table.
func Benchmark_Model_GetFieldsStr_WideTable(b *testing.B) {
	model, _ := newBenchFieldsModel(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if model.GetFieldsStr() == "" {
			b.Fatal("no fields")
		}
	}
}

// Benchmark_Model_GetFieldsExStr_WideTable joins the fields of the table except one.
func Benchmark_Model_GetFieldsExStr_WideTable(b *testing.B) {
	model, columns := newBenchFieldsModel(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		fields, err := model.GetFieldsExStr(columns[0])
		if err != nil {
			b.Fatal(err)
		}
		if fields == "" {
			b.Fatal("no fields")
		}
	}
}
