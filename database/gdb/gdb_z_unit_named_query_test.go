// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file unit-tests named SQL parameter binding and the public DB/TX methods.

package gdb

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/test/gtest"
)

// Compile-time interface checks ensuring test fakes and transaction satisfy interfaces.
var (
	_ DB = (*namedFakeDB)(nil)
	_ TX = (*TXCore)(nil)
)

// namedTestTask models structs using sqlx-style tag names.
type namedTestTask struct {
	ID         int64  `db:"id" orm:"orm_id"`
	UserID     string `db:"user_id"`
	Name       string
	Payload    time.Time `db:"created_at"`
	Extra      string    `db:"-"`
	privateVal string
}

// NamedTestBase is an exported embedding helper with a tagged field.
type NamedTestBase struct {
	BaseID int64 `db:"base_id"`
}

// namedTestEmbedded tests flattening of embedded struct and orm tags.
type namedTestEmbedded struct {
	NamedTestBase
	Code string `orm:"code_col"`
}

// namedTestCustomKey tests maps whose key type aliases string.
type namedTestCustomKey string

// namedTestCtxKey is a context key type used to verify transaction context routing.
type namedTestCtxKey struct{}

// namedFakeDB intercepts DoQuery and DoExec and embeds Core for offline testing.
type namedFakeDB struct {
	*Core
	querySQL    string
	queryArgs   []any
	queryResult Result
	queryErr    error
	queryCalls  int
	execSQL     string
	execArgs    []any
	execResult  sql.Result
	execErr     error
	execCalls   int
	lastLink    Link
	lastContext context.Context
}

// newNamedFakeDB creates an offline fake DB bound recursively to its embedded Core.db.
func newNamedFakeDB() *namedFakeDB {
	fake := &namedFakeDB{
		Core: &Core{},
	}
	fake.Core.db = fake
	return fake
}

// Open overrides DB.Open since no connection should ever be opened by unit tests.
func (d *namedFakeDB) Open(_ *ConfigNode) (*sql.DB, error) {
	return nil, nil
}

// DoQuery records query parameter information and returns the fake result.
func (d *namedFakeDB) DoQuery(ctx context.Context, link Link, querySQL string, args ...any) (Result, error) {
	d.queryCalls++
	d.lastContext = ctx
	d.lastLink = link
	d.querySQL = querySQL
	d.queryArgs = args
	if d.queryErr != nil {
		return nil, d.queryErr
	}
	return d.queryResult, nil
}

// DoExec records statement parameter information and returns a fresh result.
func (d *namedFakeDB) DoExec(ctx context.Context, link Link, querySQL string, args ...any) (sql.Result, error) {
	d.execCalls++
	d.lastContext = ctx
	d.lastLink = link
	d.execSQL = querySQL
	d.execArgs = args
	if d.execErr != nil {
		return nil, d.execErr
	}
	return new(SqlResult), nil
}

func assertNamedOK(t *gtest.T, inSQL string, params any, wantSQL string, wantArgs []any) {
	gotSQL, gotArgs, err := bindNamedSQL(inSQL, params)
	t.AssertNil(err)
	t.AssertEQ(gotSQL, wantSQL)
	t.AssertEQ(gotArgs, wantArgs)
}

// assertNamedErr asserts bindNamedSQL fails returning an error with wantCode gcode number.
func assertNamedErr(t *gtest.T, inSQL string, params any, wantCode int) {
	_, _, err := bindNamedSQL(inSQL, params)
	t.AssertNE(err, nil)
	t.AssertEQ(gerror.Code(err).Code(), wantCode)
}

// Test_NamedSQL_LexerBound verifies simple literal quote and repeated matching.
func Test_NamedSQL_LexerBound(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		assertNamedOK(t, "SELECT ':keep', :id", map[string]any{"id": 7}, "SELECT ':keep', ?", []any{7})
		assertNamedErr(t, "SELECT :absent", map[string]any{}, gcode.CodeMissingParameter.Code())
	})
}

// Test_NeonFix_SingleQuoteBackslashEscapes verifies recognition of backslash-escaped and adjacent quotes.
func Test_NeonFix_SingleQuoteBackslashEscapes(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		assertNamedOK(t, `SELECT 'abc\'' || :x`, map[string]any{"x": "bound"}, `SELECT 'abc\'' || ?`, []any{"bound"})
		assertNamedOK(t, `SELECT 'a\\''b' || :x`, map[string]any{"x": 5}, `SELECT 'a\\''b' || ?`, []any{5})
		assertNamedOK(t, `SELECT 'a\\' || :x2`, map[string]any{"x2": "ok"}, `SELECT 'a\\' || ?`, []any{"ok"})
	})
}

// Test_NeonFix_OuterFieldShadowsEmbedded verifies outer direct fields take precedence over embedded fields.
func Test_NeonFix_OuterFieldShadowsEmbedded(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		type embedBase struct {
			ID     int64  `db:"id"`
			InnerL string `db:"label"`
		}
		type outerChild struct {
			embedBase
			ID int64 `db:"id"`
		}
		assertNamedOK(t, "SELECT :id, :label", outerChild{embedBase: embedBase{ID: 1, InnerL: "inner"}, ID: 2}, "SELECT ?, ?", []any{int64(2), "inner"})
	})
}

// Test_NeonFix_UnexportedEmbeddedExportedFields verifies exported fields promoted from unexported bases bind.
func Test_NeonFix_UnexportedEmbeddedExportedFields(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		type unexportedBase struct {
			InnerValue string `db:"inner_value"`
		}
		type outerType struct {
			unexportedBase
		}
		assertNamedOK(t, "SELECT :inner_value", outerType{unexportedBase{InnerValue: "promoted"}}, "SELECT ?", []any{"promoted"})
	})
}

// Test_NeonFix_IgnoreOrmDashAndUnexportedEmbeddedScalar verifies tag '-' consistency and no unsafe Interface panic.
func Test_NeonFix_IgnoreOrmDashAndScalarEmbed(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		type plainHelperTag struct {
			OrmHidden string `orm:"-"`
			DbWins    string `db:"visible_name" orm:"-"`
		}
		input := plainHelperTag{OrmHidden: "ignore", DbWins: "visible"}
		assertNamedErr(t, "SELECT :OrmHidden", input, gcode.CodeMissingParameter.Code())
		assertNamedErr(t, "SELECT :visible_orm_name", input, gcode.CodeMissingParameter.Code())
		assertNamedOK(t, "SELECT :visible_name", input, "SELECT ?", []any{"visible"})

		type localInt int
		type aliasEmbeds struct {
			localInt
		}
		assertNamedErr(t, "SELECT :UnknownField", aliasEmbeds{localInt(3)}, gcode.CodeMissingParameter.Code())
	})
}

// Test_NeonFix_BreadthFirstEmbeddingLevels verifies breadth-first priority across sibling embedding branches.
func Test_NeonFix_BreadthFirstEmbeddingLevels(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		type leafDeepLevel struct {
			Value string `db:"shared_key"`
		}
		type firstBranchEmbed struct {
			leafDeepLevel
		}
		type secondBranchEmbed struct {
			Value string `db:"shared_key"`
		}
		type rootEmbedding struct {
			firstBranchEmbed
			secondBranchEmbed
		}
		// secondBranchEmbed.Value is promoted from a shallower enclosing embedding depth than firstBranchEmbed's leafDeepLevel.Value.
		input := rootEmbedding{
			firstBranchEmbed:  firstBranchEmbed{leafDeepLevel{Value: "deep-branch"}},
			secondBranchEmbed: secondBranchEmbed{Value: "shallow-branch"},
		}
		assertNamedOK(t, "SELECT :shared_key", input, "SELECT ?", []any{"shallow-branch"})
	})
}

// Test_NamedSQL_LexicalBoundaries verifies casts, identifiers, comments and placeholder name characters.
func Test_NamedSQL_LexicalBoundaries(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		assertNamedOK(t,
			"SELECT :age::integer, :_opt2, value::text FROM \"t:skip\" WHERE a = ':lit' -- :lineSkip\n/* :blockSkip\n :blockSkip2 */ AND b = :b",
			map[string]any{"age": 30, "_opt2": "ok", "b": "tail"},
			"SELECT ?::integer, ?, value::text FROM \"t:skip\" WHERE a = ':lit' -- :lineSkip\n/* :blockSkip\n :blockSkip2 */ AND b = ?",
			[]any{30, "ok", "tail"},
		)
		assertNamedOK(t,
			"SELECT `col:name`, \"quote:name2\", 'no\\' :no1', :ok WHERE x := 1",
			map[string]any{"ok": "yes"},
			"SELECT `col:name`, \"quote:name2\", 'no\\' :no1', ? WHERE x := 1",
			[]any{"yes"},
		)
	})
}

// Test_NamedSQL_MapsAndStructAliases verifies map key exactness and struct tag/name aliases.
func Test_NamedSQL_MapsAndStructAliases(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		assertNamedOK(t, "SELECT :a, :b_2, :a", map[string]any{"a": 7, "b_2": 0}, "SELECT ?, ?, ?", []any{7, 0, 7})
		assertNamedOK(t, "SELECT :n, :m", map[string]any{"n": nil, "m": nil}, "SELECT ?, ?", []any{nil, nil})

		aliasDict := map[namedTestCustomKey]int{namedTestCustomKey("count"): 5}
		assertNamedOK(t, "SELECT :count", aliasDict, "SELECT ?", []any{5})

		payload := time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)
		task := &namedTestTask{ID: 12, UserID: "u1", Name: "", Payload: payload}
		assertNamedOK(
			t,
			"SELECT :id, :orm_id, :user_id, :name, :Name, :created_at",
			task,
			"SELECT ?, ?, ?, ?, ?, ?",
			[]any{int64(12), int64(12), "u1", "", "", payload},
		)
		cmb := namedTestEmbedded{NamedTestBase: NamedTestBase{BaseID: 99}, Code: "code-9"}
		assertNamedOK(t, "SELECT :base_id, :code_col, :Code", cmb, "SELECT ?, ?, ?", []any{int64(99), "code-9", "code-9"})
	})
}

// Test_NamedSQL_BindErrorMatrix verifies CodeMissingParameter (54) vs CodeInvalidParameter (53) outcomes.
func Test_NamedSQL_BindErrorMatrix(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		missing := gcode.CodeMissingParameter.Code()
		invalid := gcode.CodeInvalidParameter.Code()
		assertNamedErr(t, "SELECT :missing", map[string]any{"extra": 1}, missing)
		assertNamedErr(t, "SELECT :missCase", map[string]any{"miss_case": 1}, missing)
		assertNamedErr(t, "SELECT :miss", map[string]any{"Miss": 1}, missing)
		assertNamedErr(t, "SELECT :Extra", &namedTestTask{Extra: "x"}, missing)
		assertNamedErr(t, "SELECT :privateVal", &namedTestTask{privateVal: "x"}, missing)
		assertNamedErr(t, "SELECT :userId", map[string]any{"user_id": "u"}, missing)
		assertNamedErr(t, "SELECT :userId", &namedTestTask{UserID: "u"}, missing)
		assertNamedErr(t, "SELECT :id", nil, invalid)
		assertNamedErr(t, "SELECT :id", (*namedTestTask)(nil), invalid)
		assertNamedErr(t, "SELECT :k", map[int]int{1: 2}, invalid)
		assertNamedErr(t, "SELECT :id", "scalar", invalid)
		var nilStringMap map[string]int
		assertNamedErr(t, "SELECT :k", nilStringMap, missing)
	})
}

// Test_DBNamedMethodsDispatch verifies public DB methods forward positional SQL, args, context and nil link.
func Test_DBNamedMethodsDispatch(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		fake := newNamedFakeDB()
		fake.queryResult = Result{}
		var db DB = fake
		ctx := context.WithValue(context.Background(), namedTestCtxKey{}, "db-ctx")
		ids := []int{3, 5, 8}

		rows, qErr := db.NamedQuery(ctx, "SELECT * FROM t WHERE u = :uid AND id IN (:ids)", map[string]any{"uid": "u1", "ids": ids})
		t.AssertNil(qErr)
		t.Assert(rows != nil, true)
		t.AssertEQ(fake.queryCalls, 1)
		t.AssertEQ(fake.querySQL, "SELECT * FROM t WHERE u = ? AND id IN (?)")
		t.AssertEQ(fake.queryArgs, []any{"u1", ids})
		t.Assert(fake.lastLink == nil, true)
		t.Assert(fake.lastContext == ctx, true)

		res, eErr := db.NamedExec(ctx, "UPDATE t SET st = :st WHERE uid = :uid", map[string]any{"st": 0, "uid": "u2"})
		t.AssertNil(eErr)
		t.AssertNE(res, nil)
		t.AssertEQ(fake.execSQL, "UPDATE t SET st = ? WHERE uid = ?")
		t.AssertEQ(fake.execArgs, []any{0, "u2"})
	})
}

// Test_DBNamedMethodsErrors verifies failed binds skip driver calls and driver errors propagate unchanged.
func Test_DBNamedMethodsErrors(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		fake := newNamedFakeDB()
		var db DB = fake
		ctx := context.Background()

		beforeExec := fake.execCalls
		missRes, missErr := db.NamedExec(ctx, "UPDATE t SET a = :absent", map[string]any{})
		t.AssertNil(missRes)
		t.AssertNE(missErr, nil)
		t.AssertEQ(gerror.Code(missErr).Code(), gcode.CodeMissingParameter.Code())
		t.AssertEQ(fake.execCalls, beforeExec)

		qErr := errors.New("simulated query error")
		fake.queryErr = qErr
		qRows, qOutErr := db.NamedQuery(ctx, "SELECT :id", map[string]any{"id": 1})
		t.AssertNil(qRows)
		t.Assert(qOutErr == qErr, true)

		eErr := errors.New("simulated exec error")
		fake.execErr = eErr
		eRes, eOutErr := db.NamedExec(ctx, "DELETE FROM t WHERE id = :id", map[string]any{"id": 2})
		t.AssertNil(eRes)
		t.Assert(eOutErr == eErr, true)
	})
}

// Test_TXNamedMethodsRoutes verifies public TX interface methods route through transaction context and link.
func Test_TXNamedMethodsRoutes(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		fake := newNamedFakeDB()
		txCtx := context.WithValue(context.Background(), namedTestCtxKey{}, "tx-ctx")
		var tx TX = &TXCore{db: fake, ctx: txCtx}

		rows, qErr := tx.NamedQuery("SELECT * FROM t WHERE user_id = :u", map[string]any{"u": "tx-u"})
		t.AssertNil(qErr)
		t.AssertNil(rows)
		t.AssertEQ(fake.querySQL, "SELECT * FROM t WHERE user_id = ?")
		t.AssertEQ(fake.queryArgs, []any{"tx-u"})
		t.Assert(fake.lastLink != nil, true)
		t.Assert(fake.lastContext == txCtx, true)

		res, xErr := tx.NamedExec("UPDATE t SET st = :st", map[string]any{"st": 2})
		t.AssertNil(xErr)
		t.AssertNE(res, nil)
		t.AssertEQ(fake.execSQL, "UPDATE t SET st = ?")
		t.AssertEQ(fake.execArgs, []any{2})
		t.Assert(fake.lastLink != nil, true)

		before := fake.queryCalls
		txMissRows, txMissErr := tx.NamedQuery("SELECT :absent", map[string]any{})
		t.AssertNil(txMissRows)
		t.AssertNE(txMissErr, nil)
		t.AssertEQ(gerror.Code(txMissErr).Code(), gcode.CodeMissingParameter.Code())
		t.AssertEQ(fake.queryCalls, before)

		fake.execErr = errors.New("tx driver exec failure")
		eRes, eErr := tx.NamedExec("DELETE FROM t WHERE id = :id", map[string]int{"id": 4})
		t.AssertNil(eRes)
		t.Assert(eErr != nil && eErr.Error() == fake.execErr.Error(), true)
	})
}

// Test_NamedSQL_EmbeddedTagOverrideAndNilPointers covers tagged anonymous structs and nil embedded pointers.
func Test_NamedSQL_EmbeddedTagOverrideAndNilPointers(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		tagged := struct {
			NamedTestBase `db:"base_box" orm:"orm_box"`
		}{NamedTestBase{BaseID: 7}}
		assertNamedOK(t, "SELECT :base_box, :orm_box", tagged, "SELECT ?, ?", []any{tagged.NamedTestBase, tagged.NamedTestBase})
		assertNamedErr(t, "SELECT :base_id", tagged, gcode.CodeMissingParameter.Code())

		type ptrBox struct {
			*NamedTestBase
			Label string `db:"label"`
		}
		nonNil := ptrBox{NamedTestBase: &NamedTestBase{BaseID: 8}, Label: "present"}
		assertNamedOK(t, "SELECT :base_id, :label", nonNil, "SELECT ?, ?", []any{int64(8), "present"})

		nilBox := ptrBox{Label: "only-label"}
		assertNamedOK(t, "SELECT :label", nilBox, "SELECT ?", []any{"only-label"})
		assertNamedErr(t, "SELECT :base_id", nilBox, gcode.CodeMissingParameter.Code())
	})
}

// Test_NamedSQL_DelimitedEscapesAndShortCircuits covers escaped identifiers and early-return bind failures.
func Test_NamedSQL_DelimitedEscapesAndShortCircuits(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		assertNamedOK(t,
			`SELECT "a""b :colSkip", `+"`x``y :tickSkip`"+`, :real FROM t /* tail *`,
			map[string]any{"real": 11, "colSkip": 99, "tickSkip": 0},
			`SELECT "a""b :colSkip", `+"`x``y :tickSkip`"+`, ? FROM t /* tail *`,
			[]any{11},
		)

		fake := newNamedFakeDB()
		var db DB = fake
		ctx := context.Background()
		qRows, qErr := db.NamedQuery(ctx, "SELECT :absent", map[string]any{})
		t.AssertNil(qRows)
		t.AssertNE(qErr, nil)
		t.AssertEQ(gerror.Code(qErr).Code(), gcode.CodeMissingParameter.Code())
		t.AssertEQ(fake.queryCalls, 0)

		var tx TX = &TXCore{db: fake, ctx: ctx}
		eRes, eErr := tx.NamedExec("UPDATE t SET a = :absent", map[string]any{})
		t.AssertNil(eRes)
		t.AssertNE(eErr, nil)
		t.AssertEQ(gerror.Code(eErr).Code(), gcode.CodeMissingParameter.Code())
		t.AssertEQ(fake.execCalls, 0)
	})
}
