// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gdb

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"io"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

const (
	mockScanRowsDriverName = "gdb-mock-scan-rows"
	// mockScanRowsNullColumn is the column name that always yields NULL.
	mockScanRowsNullColumn = "null"
)

func init() {
	sql.Register(mockScanRowsDriverName, &mockScanRowsDriver{})
}

// mockScanRowsDriver produces a result set of int64 columns, so that Core.RowsToResult
// can be exercised without a real database. The DSN is "<rows>:<column>,<column>,...";
// the value of column i in row r (counting from 1) is r*1000+i, except that a column
// named mockScanRowsNullColumn always yields NULL.
type mockScanRowsDriver struct{}

// Open parses the DSN into the row count and the column names of the result set.
func (d *mockScanRowsDriver) Open(dsn string) (driver.Conn, error) {
	rowsPart, columnsPart, ok := strings.Cut(dsn, ":")
	if !ok {
		return nil, fmt.Errorf(`invalid dsn "%s"`, dsn)
	}
	rowCount, err := strconv.Atoi(rowsPart)
	if err != nil {
		return nil, err
	}
	return &mockScanRowsConn{rowCount: rowCount, columns: strings.Split(columnsPart, ",")}, nil
}

// mockScanRowsConn is the connection that serves the configured result set.
type mockScanRowsConn struct {
	rowCount int
	columns  []string
}

// Prepare returns a statement that ignores the query and serves the configured result set.
func (c *mockScanRowsConn) Prepare(query string) (driver.Stmt, error) {
	return &mockScanRowsStmt{conn: c}, nil
}

// Close implements driver.Conn.
func (c *mockScanRowsConn) Close() error { return nil }

// Begin implements driver.Conn; transactions are not supported.
func (c *mockScanRowsConn) Begin() (driver.Tx, error) { return nil, driver.ErrSkip }

// mockScanRowsStmt is the statement that serves the configured result set.
type mockScanRowsStmt struct {
	conn *mockScanRowsConn
}

// Close implements driver.Stmt.
func (s *mockScanRowsStmt) Close() error { return nil }

// NumInput implements driver.Stmt; the statement takes no arguments.
func (s *mockScanRowsStmt) NumInput() int { return 0 }

// Exec implements driver.Stmt; only queries are supported.
func (s *mockScanRowsStmt) Exec(args []driver.Value) (driver.Result, error) {
	return nil, driver.ErrSkip
}

// Query implements driver.Stmt and returns a fresh result set.
func (s *mockScanRowsStmt) Query(args []driver.Value) (driver.Rows, error) {
	return &mockScanRowsRows{conn: s.conn}, nil
}

// mockScanRowsRows is the result set of the configured rows and columns.
type mockScanRowsRows struct {
	conn *mockScanRowsConn
	sent int
}

// Columns implements driver.Rows.
func (r *mockScanRowsRows) Columns() []string { return r.conn.columns }

// Close implements driver.Rows.
func (r *mockScanRowsRows) Close() error { return nil }

// ColumnTypeScanType keeps the produced values on the builtin type fast path of
// Core.columnValueToLocalValue, so that this test needs no real database driver.
func (r *mockScanRowsRows) ColumnTypeScanType(index int) reflect.Type {
	return reflect.TypeFor[int64]()
}

// Next implements driver.Rows.
func (r *mockScanRowsRows) Next(dest []driver.Value) error {
	if r.sent >= r.conn.rowCount {
		return io.EOF
	}
	r.sent++
	for i, column := range r.conn.columns {
		if column == mockScanRowsNullColumn {
			dest[i] = nil
			continue
		}
		dest[i] = int64(r.sent*1000 + i)
	}
	return nil
}

// mockScanRowsColumns returns `count` column names "c0", "c1", ...
func mockScanRowsColumns(count int) []string {
	columns := make([]string, 0, count)
	for i := range count {
		columns = append(columns, "c"+strconv.Itoa(i))
	}
	return columns
}

// mockScanRowsQuery opens the mock database with `dsn` and queries its result set.
func mockScanRowsQuery(t *gtest.T, dsn string) *sql.Rows {
	db, err := sql.Open(mockScanRowsDriverName, dsn)
	t.AssertNil(err)
	// sql.Open starts a connection opener goroutine that only exits on Close.
	t.Cleanup(func() {
		t.AssertNil(db.Close())
	})
	rows, err := db.Query("select")
	t.AssertNil(err)
	return rows
}

// Test_Core_RowsToResult_Columns asserts that every column of every row lands in its record.
func Test_Core_RowsToResult_Columns(t *testing.T) {
	// A wide row keeps all of its columns.
	gtest.C(t, func(t *gtest.T) {
		columns := mockScanRowsColumns(40)
		result, err := (&Core{}).RowsToResult(
			context.Background(), mockScanRowsQuery(t, "3:"+strings.Join(columns, ",")),
		)
		t.AssertNil(err)
		t.Assert(len(result), 3)
		for row, record := range result {
			t.Assert(len(record), len(columns))
			for i, column := range columns {
				t.Assert(record[column].Int(), (row+1)*1000+i)
			}
		}
	})
	// A NULL column is kept as a nil entry.
	gtest.C(t, func(t *gtest.T) {
		result, err := (&Core{}).RowsToResult(
			context.Background(), mockScanRowsQuery(t, "1:id,"+mockScanRowsNullColumn),
		)
		t.AssertNil(err)
		t.Assert(len(result), 1)
		t.Assert(len(result[0]), 2)
		t.Assert(result[0]["id"].Int(), 1000)
		value, ok := result[0][mockScanRowsNullColumn]
		t.Assert(ok, true)
		t.Assert(value == nil, true)
	})
	// Columns of the same name keep the value of the last one, as a record holds one
	// entry per name.
	gtest.C(t, func(t *gtest.T) {
		result, err := (&Core{}).RowsToResult(context.Background(), mockScanRowsQuery(t, "1:id,id"))
		t.AssertNil(err)
		t.Assert(len(result), 1)
		t.Assert(len(result[0]), 1)
		t.Assert(result[0]["id"].Int(), 1001)
	})
}
