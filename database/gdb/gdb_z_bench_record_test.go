// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file benchmarks wide-record converting, upsert formatting and FormatSqlWithArgs.

package gdb

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/container/gtype"
	"github.com/gogf/gf/v2/os/gcache"
	"github.com/gogf/gf/v2/os/glog"
)

const (
	// benchRecordColumns is the number of columns of the wide records.
	benchRecordColumns = 120
)

// benchRecordDB is a DB reporting the same prebuilt fields for any table, so that a
// benchmark measures the converting of a record instead of the building of fields.
type benchRecordDB struct {
	*Core
	fields map[string]*TableField
}

// newBenchRecordDB returns a benchRecordDB reporting `columns` fields named "field_<i>".
func newBenchRecordDB(columns int) *benchRecordDB {
	fields := make(map[string]*TableField, columns)
	for i := 0; i < columns; i++ {
		name := "field_" + strconv.Itoa(i)
		fields[name] = &TableField{Index: i, Name: name, Type: "int(10)"}
	}
	db := &benchRecordDB{
		Core: &Core{
			debug:         gtype.NewBool(),
			cache:         gcache.New(),
			logger:        glog.New(),
			config:        &ConfigNode{},
			innerMemCache: gcache.New(),
		},
		fields: fields,
	}
	db.Core.db = db
	return db
}

// Open is not used, as no statement is executed.
func (d *benchRecordDB) Open(_ *ConfigNode) (*sql.DB, error) {
	return nil, nil
}

// GetChars returns the quote characters of the fake.
func (d *benchRecordDB) GetChars() (string, string) {
	return `"`, `"`
}

// TableFields returns the prebuilt fields.
func (d *benchRecordDB) TableFields(_ context.Context, _ string, _ ...string) (map[string]*TableField, error) {
	return d.fields, nil
}

// Benchmark_Core_ConvertDataForRecord_WideRecord converts a record of a wide table, whose
// fields are looked up per record.
func Benchmark_Core_ConvertDataForRecord_WideRecord(b *testing.B) {
	var (
		ctx  = context.Background()
		db   = newBenchRecordDB(benchRecordColumns)
		data = make(map[string]any, benchRecordColumns)
	)
	for i := 0; i < benchRecordColumns; i++ {
		data["field_"+strconv.Itoa(i)] = i
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := db.ConvertDataForRecord(ctx, data, "t"); err != nil {
			b.Fatal(err)
		}
	}
}

// Benchmark_FormatSqlWithArgs_WideInsert formats an insert of a wide table, which a database
// operation with neither debug logging nor tracing no longer pays.
func Benchmark_FormatSqlWithArgs_WideInsert(b *testing.B) {
	var (
		sqlBuilder strings.Builder
		args       = make([]any, 0, benchRecordColumns)
	)
	sqlBuilder.WriteString("INSERT INTO t VALUES (")
	for i := 0; i < benchRecordColumns; i++ {
		if i > 0 {
			sqlBuilder.WriteByte(',')
		}
		sqlBuilder.WriteString("?")
		args = append(args, i)
	}
	sqlBuilder.WriteByte(')')
	sql := sqlBuilder.String()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if formatted := FormatSqlWithArgs(sql, args); formatted == "" {
			b.Fatal("empty formatted sql")
		}
	}
}

// Benchmark_Core_FormatUpsert_WideTable formats the upsert clause of a wide table.
func Benchmark_Core_FormatUpsert_WideTable(b *testing.B) {
	var (
		db      = newBenchRecordDB(0)
		columns = make([]string, 0, benchRecordColumns)
	)
	for i := 0; i < benchRecordColumns; i++ {
		columns = append(columns, "field_"+strconv.Itoa(i))
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := db.FormatUpsert(columns, nil, DoInsertOption{}); err != nil {
			b.Fatal(err)
		}
	}
}
