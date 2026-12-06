// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gdb

import (
	"context"
	"database/sql"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gogf/gf/v2/os/gcache"
)

// benchMetadataDB simulates database metadata queries that take real time.
type benchMetadataDB struct {
	*Core
	tables []string
	delay  time.Duration
}

func (d *benchMetadataDB) Open(_ *ConfigNode) (*sql.DB, error) {
	return nil, nil
}

func (d *benchMetadataDB) TableFields(
	_ context.Context, _ string, _ ...string,
) (map[string]*TableField, error) {
	time.Sleep(d.delay)
	return map[string]*TableField{
		"id": {Index: 0, Name: "id", Type: "int(11)"},
	}, nil
}

func (d *benchMetadataDB) Tables(_ context.Context, _ ...string) ([]string, error) {
	return d.tables, nil
}

func newBenchMetadataDB(delay time.Duration, tables ...string) *DriverWrapperDB {
	db := &benchMetadataDB{delay: delay, tables: tables}
	core := &Core{
		group:         "bench",
		config:        &ConfigNode{},
		innerMemCache: gcache.New(),
	}
	db.Core = core
	core.db = db
	return &DriverWrapperDB{DB: db}
}

func BenchmarkDriverWrapperDB_TableFields(b *testing.B) {
	db := newBenchMetadataDB(time.Millisecond)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := db.TableFields(context.Background(), fmt.Sprintf("table_%d", i)); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkDriverWrapperDB_TableFieldsParallel(b *testing.B) {
	db := newBenchMetadataDB(time.Millisecond)
	var tableIndex atomic.Uint64
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			table := fmt.Sprintf("table_%d", tableIndex.Add(1))
			if _, err := db.TableFields(context.Background(), table); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func benchTableNames() []string {
	tables := make([]string, 10000)
	for i := range tables {
		tables[i] = fmt.Sprintf("table_%d", i)
	}
	return tables
}

func BenchmarkCoreHasTable(b *testing.B) {
	db := newBenchMetadataDB(0, benchTableNames()...)
	if _, err := db.GetCore().GetTablesWithCache(); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := db.GetCore().HasTable("table_9999"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkCoreHasTableParallel(b *testing.B) {
	db := newBenchMetadataDB(0, benchTableNames()...)
	if _, err := db.GetCore().GetTablesWithCache(); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			if _, err := db.GetCore().HasTable("table_9999"); err != nil {
				b.Fatal(err)
			}
		}
	})
}
