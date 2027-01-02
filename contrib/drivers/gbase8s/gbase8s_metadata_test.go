// This file tests catalog metadata parsing, lookup, and cache normalization.

package gbase8s

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/test/gtest"
)

// TestCatalogTableName tests the object name resolved inside the selected database.
func TestCatalogTableName(t *testing.T) {
	for _, tt := range []struct {
		table string
		owner string
		name  string
	}{
		{"orders", "", "orders"},
		{"Other.orders", "Other", "orders"},
		{"`Other`.`a.b`", "Other", "a.b"},
		{"`select`", "", "select"},
		{"`a``b`", "", "a`b"},
	} {
		gtest.C(t, func(t *gtest.T) {
			owner, name, err := catalogTableName(tt.table)
			t.AssertNil(err)
			t.Assert(owner, tt.owner)
			t.Assert(name, tt.name)
		})
	}
	for _, table := range []string{"", "`broken", "a..b", "a.b.c", "a; b", "a b", "``"} {
		gtest.C(t, func(t *gtest.T) {
			_, _, err := catalogTableName(table)
			t.AssertNE(err, nil)
		})
	}
}

// TestCatalogField verifies catalog aliases, defaults and identity metadata.
func TestCatalogField(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		row := gdb.Record{
			"COLUMN_NAME": gvar.New("id"), "COLUMN_TYPE": gvar.New("bigint"),
			"IS_NULLABLE": gvar.New("NO"), "COLUMN_KEY": gvar.New("PRI"),
			"EXTRA": gvar.New("auto_increment"), "COLUMN_COMMENT": gvar.New("identifier"),
		}
		field, err := catalogField(row, 3)
		t.AssertNil(err)
		t.Assert(field, &gdb.TableField{Index: 3, Name: "id", Type: "bigint", Key: "PRI", Extra: "auto_increment", Comment: "identifier"})
		row["IS_NULLABLE"] = gvar.New("YES")
		row["COLUMN_DEFAULT"] = gvar.New("")
		field, err = catalogField(row, 0)
		t.AssertNil(err)
		t.Assert(field.Null, true)
		t.Assert(field.Default, "")
		_, err = catalogField(nil, 0)
		t.AssertNE(err, nil)
	})
}

// TestCatalogInvalidTableNames checks that validation also applies to cache mutations.
func TestCatalogInvalidTableNames(t *testing.T) {
	for _, tc := range []struct {
		table string
		code  gcode.Code
	}{
		{"sample..items", gcode.CodeInvalidParameter},
		{"other.items", gcode.CodeNotSupported},
	} {
		t.Run(tc.table, func(t *testing.T) {
			db, _ := newRecordedDB(t)
			gtest.C(t, func(t *gtest.T) {
				var (
					ctx         = context.Background()
					core        = db.GetCore()
					seed        = map[string]*gdb.TableField{"id": {Name: "id", Type: "integer"}}
					replacement = map[string]*gdb.TableField{"note": {Name: "note", Type: "varchar(40)"}}
				)
				t.AssertNil(core.SetTableFields(ctx, "Items", seed))

				// Bypass the wrapper's cache validation to check the driver's own validation too.
				d := &Driver{Core: core}
				fields, err := d.TableFields(ctx, tc.table)
				t.Assert(gerror.Code(err), tc.code)
				t.AssertNil(fields)
				t.Assert(gerror.Code(core.SetTableFields(ctx, tc.table, replacement)), tc.code)
				t.Assert(gerror.Code(core.ClearTableFields(ctx, tc.table)), tc.code)

				fields, err = db.TableFields(ctx, "`sample`.`ITEMS`")
				t.AssertNil(err)
				t.Assert(fields, seed)
			})
		})
	}
}

// TestCatalogInvalidFieldRows checks that invalid responses do not leave partial cached results.
func TestCatalogInvalidFieldRows(t *testing.T) {
	db, mock := newRecordedDB(t)
	gtest.C(t, func(t *gtest.T) {
		ctx := context.Background()
		for _, tc := range []struct {
			column, typ, message string
		}{
			{"note", "", "gbase8s column catalog returned incomplete metadata"},
			{"id", "bigint", "gbase8s catalog returned ambiguous column metadata"},
		} {
			rows := sqlmock.NewRows([]string{"column_name", "column_type"}).
				AddRow("id", "integer").AddRow(tc.column, tc.typ)
			mock.ExpectQuery(fieldsQuery).WithArgs("items").WillReturnRows(rows)
			fields, err := db.TableFields(ctx, "items")
			t.Assert(gerror.Code(err), gcode.CodeDbOperationError)
			t.Assert(err.Error(), tc.message)
			t.AssertNil(fields)
		}

		mock.ExpectQuery(fieldsQuery).WithArgs("items").WillReturnRows(sampleFields())
		fields, err := db.TableFields(ctx, "items")
		t.AssertNil(err)
		t.Assert(len(fields), 3)
	})
}

// TestCatalogLinkError verifies that opening an unavailable database returns the connection error.
func TestCatalogLinkError(t *testing.T) {
	db, _, _ := newRoutedDB(t)
	gtest.C(t, func(t *gtest.T) {
		tables, err := db.Tables(context.Background(), "missing")
		t.AssertNE(err, nil)
		t.Assert(err.Error(), "unexpected database: missing")
		t.AssertNil(tables)
	})
}

// TestCatalogTableNameForFields checks qualifier preservation and the fallback for a derived table.
func TestCatalogTableNameForFields(t *testing.T) {
	db, _ := newRecordedDB(t)
	gtest.C(t, func(t *gtest.T) {
		t.Assert(db.GetTableNameForFields("  \"sample\".`Order.Items` AS i  "), "\"sample\".`Order.Items`")
		t.Assert(db.GetTableNameForFields("items."), "items")
		t.Assert(db.GetTableNameForFields("(SELECT id FROM items) AS i"), "")
	})
}
