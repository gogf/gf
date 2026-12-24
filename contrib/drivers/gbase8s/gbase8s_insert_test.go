// Insert failures before and after a write have different result contracts.

package gbase8s

import (
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/test/gtest"
)

// Invalid conflict input must be rejected before looking up the primary key.
func TestConflictInputErrors(t *testing.T) {
	db, _ := newRecordedDB(t)
	d := &Driver{Core: db.GetCore()}
	for _, tt := range []struct {
		name      string
		row       gdb.Map
		duplicate gdb.Map
		code      gcode.Code
	}{
		{"folded collision", gdb.Map{"id": 1, "ID": 2}, nil, gcode.CodeInvalidParameter},
		{"null key", gdb.Map{"id": nil}, nil, gcode.CodeInvalidParameter},
		{"qualified column", gdb.Map{"items.id": 1}, nil, gcode.CodeNotSupported},
		{"raw value", gdb.Map{"id": gdb.Raw("DEFAULT")}, nil, gcode.CodeNotSupported},
		{"different source", gdb.Map{"id": 1}, gdb.Map{"note": "id"}, gcode.CodeNotSupported},
		{"missing source", gdb.Map{"id": 1}, gdb.Map{"note": "note"}, gcode.CodeInvalidParameter},
	} {
		t.Run(tt.name, func(t *testing.T) {
			gtest.C(t, func(t *gtest.T) {
				result, err := d.DoInsert(t.Context(), nil, "items", gdb.List{tt.row}, gdb.DoInsertOption{
					InsertOption: gdb.InsertOptionSave, OnConflict: []string{"id"}, OnDuplicateMap: tt.duplicate,
				})
				t.Assert(gerror.Code(err), tt.code)
				t.AssertNil(result)
			})
		})
	}
}

// Neither MERGE nor generated key retrieval supports qualified targets or multiple rows.
func TestSpecialInsertTargets(t *testing.T) {
	db, _ := newRecordedDB(t)
	gtest.C(t, func(t *gtest.T) {
		d := &Driver{Core: db.GetCore()}
		for _, option := range []gdb.DoInsertOption{
			{ReturnGeneratedID: true},
			{InsertOption: gdb.InsertOptionSave, OnConflict: []string{"id"}},
		} {
			result, err := d.DoInsert(t.Context(), nil, "app.items", gdb.List{{"note": "one"}}, option)
			t.Assert(gerror.Code(err), gcode.CodeNotSupported)
			t.AssertNil(result)
			result, err = d.DoInsert(t.Context(), nil, "items", gdb.List{{"note": "one"}, {"note": "two"}}, option)
			t.Assert(gerror.Code(err), gcode.CodeNotSupported)
			t.AssertNil(result)
		}
	})
}

// A catalog failure must not be mistaken for an absent key or allow a write.
func TestInsertCatalogErrors(t *testing.T) {
	db, mock := newRecordedDB(t)
	gtest.C(t, func(t *gtest.T) {
		link, err := db.GetCore().MasterLink()
		t.AssertNil(err)
		pool, err := db.Master()
		t.AssertNil(err)
		var (
			d         = &Driver{Core: db.GetCore()}
			failure   = errors.New("catalog unavailable")
			merge     = gdb.DoInsertOption{InsertOption: gdb.InsertOptionSave, OnConflict: []string{"id"}}
			generated = gdb.DoInsertOption{ReturnGeneratedID: true}
		)
		for _, tt := range []struct {
			query  string
			option gdb.DoInsertOption
		}{
			{mergePrimaryKeyQuery, merge},
			{generatedKeyFieldsQuery, generated},
		} {
			mock.ExpectQuery(tt.query).WithArgs("items").WillReturnError(failure)
			result, err := d.DoInsert(t.Context(), link, "items", gdb.List{{"id": 1}}, tt.option)
			t.Assert(errors.Is(err, failure), true)
			t.AssertNil(result)
			t.Assert(pool.Stats().InUse, 0)
		}
		for _, tt := range []struct {
			query  string
			option gdb.DoInsertOption
			row    gdb.Map
			fields *sqlmock.Rows
		}{
			{mergePrimaryKeyQuery, merge, gdb.Map{"id": 1}, sqlmock.NewRows([]string{"table_owner", "column_name"})},
			{mergePrimaryKeyQuery, merge, gdb.Map{"id": 1}, sqlmock.NewRows([]string{"table_owner", "column_name"}).AddRow("bad.owner", "id")},
			{generatedKeyFieldsQuery, generated, gdb.Map{"note": "a"}, serialFields("app", 0)},
			{generatedKeyFieldsQuery, generated, gdb.Map{"note": "a"}, serialFields("bad.owner", 1)},
			{generatedKeyFieldsQuery, generated, gdb.Map{"note": gdb.Raw("DEFAULT")}, serialFields("app", 1)},
		} {
			mock.ExpectQuery(tt.query).WithArgs("items").WillReturnRows(tt.fields)
			result, err := d.DoInsert(t.Context(), link, "items", gdb.List{tt.row}, tt.option)
			t.Assert(gerror.Code(err), gcode.CodeNotSupported)
			t.AssertNil(result)
			t.Assert(pool.Stats().InUse, 0)
		}
	})
}

// The serial column is not necessarily a primary key.
func serialFields(owner string, primary int) *sqlmock.Rows {
	return sqlmock.NewRows([]string{"table_owner", "column_name", "is_primary"}).AddRow(owner, "id", primary)
}

// An invalid generated key must not hide the successful insert or expose the native ROWID.
func TestInvalidGeneratedKey(t *testing.T) {
	db, mock := newRecordedDB(t)
	gtest.C(t, func(t *gtest.T) {
		link, err := db.GetCore().MasterLink()
		t.AssertNil(err)
		pool, err := db.Master()
		t.AssertNil(err)
		d := &Driver{Core: db.GetCore()}
		for _, key := range []string{"0", "9223372036854775808"} {
			mock.ExpectQuery(generatedKeyFieldsQuery).WithArgs("items").WillReturnRows(serialFields("app", 1))
			mock.ExpectExec("INSERT INTO `app`.`items`(`note`) VALUES(:1)").WithArgs("one").WillReturnResult(sqlmock.NewResult(99, 1))
			mock.ExpectQuery(generatedKeyQuery).WithoutArgs().WillReturnRows(sqlmock.NewRows([]string{"generated_key"}).AddRow(key))
			result, err := d.DoInsert(t.Context(), link, "items", gdb.List{{"note": "one"}}, gdb.DoInsertOption{ReturnGeneratedID: true})
			t.Assert(gerror.Code(err), gcode.CodeDbOperationError)
			t.Assert(pool.Stats().InUse, 0)
			t.AssertNE(result, nil)
			n, err := result.RowsAffected()
			t.AssertNil(err)
			t.Assert(n, int64(1))
			id, err := result.LastInsertId()
			t.Assert(gerror.Code(err), gcode.CodeNotSupported)
			t.Assert(id, int64(0))
		}
	})
}
