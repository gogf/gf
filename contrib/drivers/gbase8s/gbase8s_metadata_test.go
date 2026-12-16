package gbase8s

import (
	"testing"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/database/gdb"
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
