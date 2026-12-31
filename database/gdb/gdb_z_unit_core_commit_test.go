// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file tests the SQL formatting gate of Core.DoCommit: the formatted SQL is built only
// when debug logging or internal tracing consumes it, and a failed execution still carries
// the formatted SQL in the returned error.

package gdb

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/gogf/gf/v2/net/gtrace"
	"github.com/gogf/gf/v2/os/glog"
	"github.com/gogf/gf/v2/test/gtest"
)

// commitTestLink is a Link returning the configured result and error on execution.
type commitTestLink struct {
	result sql.Result
	err    error
}

func (l *commitTestLink) QueryContext(_ context.Context, _ string, _ ...any) (*sql.Rows, error) {
	return nil, l.err
}

func (l *commitTestLink) ExecContext(_ context.Context, _ string, _ ...any) (sql.Result, error) {
	return l.result, l.err
}

func (l *commitTestLink) PrepareContext(_ context.Context, _ string) (*sql.Stmt, error) {
	return nil, l.err
}

func (l *commitTestLink) IsOnMaster() bool    { return true }
func (l *commitTestLink) IsTransaction() bool { return false }

// commitTestResult is a sql.Result reporting one affected row.
type commitTestResult struct{}

func (r *commitTestResult) LastInsertId() (int64, error) { return 0, nil }
func (r *commitTestResult) RowsAffected() (int64, error) { return 1, nil }

// newCommitTestDB returns a fake DB whose logger writes into the returned buffer.
func newCommitTestDB() (*dialectFakeDB, *bytes.Buffer) {
	var buf bytes.Buffer
	db := newDialectFakeDB()
	logger := glog.New()
	logger.SetWriter(&buf)
	logger.SetStdoutPrint(false)
	logger.SetLevel(glog.LEVEL_ALL)
	db.logger = logger
	return db, &buf
}

// Test_Core_FormatUpsert_Counter checks the SQL for both forms of a decrement.
func Test_Core_FormatUpsert_Counter(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		db := newDialectFakeDB("stock")
		counter := Counter{Field: "stock", Value: -3}
		for _, value := range []any{counter, &counter} {
			clause, err := db.FormatUpsert([]string{"stock"}, nil, DoInsertOption{
				OnDuplicateMap: Map{"stock": value},
			})
			t.AssertNil(err)
			t.Assert(clause, `ON DUPLICATE KEY UPDATE "stock"="stock"-3`)
		}
	})
}

func Test_Core_DoCommit_FormatSqlGate(t *testing.T) {
	var (
		ctx     = context.Background()
		sqlText = "UPDATE t SET a=?"
		args    = []any{1}
		format  = FormatSqlWithArgs(sqlText, args)
	)
	// With debug and internal tracing off, nothing consumes the formatted SQL.
	gtest.C(t, func(t *gtest.T) {
		db, buf := newCommitTestDB()
		_, err := db.DoCommit(ctx, DoCommitInput{
			Link: &commitTestLink{result: &commitTestResult{}},
			Sql:  sqlText,
			Args: args,
			Type: SqlTypeExecContext,
		})
		t.AssertNil(err)
		t.Assert(buf.Len(), 0)
	})
	// With debug on, the formatted SQL reaches the logger.
	gtest.C(t, func(t *gtest.T) {
		db, buf := newCommitTestDB()
		db.SetDebug(true)
		_, err := db.DoCommit(ctx, DoCommitInput{
			Link: &commitTestLink{result: &commitTestResult{}},
			Sql:  sqlText,
			Args: args,
			Type: SqlTypeExecContext,
		})
		t.AssertNil(err)
		t.Assert(strings.Contains(buf.String(), format), true)
	})
	// A failed execution carries the formatted SQL in the error even with debug off.
	gtest.C(t, func(t *gtest.T) {
		db, buf := newCommitTestDB()
		_, err := db.DoCommit(ctx, DoCommitInput{
			Link: &commitTestLink{err: errors.New("commit failed")},
			Sql:  sqlText,
			Args: args,
			Type: SqlTypeExecContext,
		})
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), format), true)
		t.Assert(buf.Len(), 0)
	})
	// With internal tracing on, the formatted SQL reaches the span.
	gtest.C(t, func(t *gtest.T) {
		if !gtrace.IsTracingInternal() {
			t.Skip("internal tracing is disabled")
		}
		var (
			originalProvider = otel.GetTracerProvider()
			recorder         = tracetest.NewSpanRecorder()
			provider         = sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
		)
		otel.SetTracerProvider(provider)
		defer func() {
			otel.SetTracerProvider(originalProvider)
			_ = provider.Shutdown(ctx)
		}()
		db, buf := newCommitTestDB()
		_, err := db.DoCommit(ctx, DoCommitInput{
			Link: &commitTestLink{result: &commitTestResult{}},
			Sql:  sqlText,
			Args: args,
			Type: SqlTypeExecContext,
		})
		t.AssertNil(err)
		spans := recorder.Ended()
		t.Assert(len(spans), 1)
		var statement string
		for _, attr := range spans[0].Attributes() {
			if attr.Key == "db.statement" {
				statement = attr.Value.AsString()
			}
		}
		t.Assert(statement, format)
		t.Assert(buf.Len(), 0)
	})
}
