// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gentpl

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/os/gview"
	"github.com/gogf/gf/v2/test/gtest"
	"github.com/gogf/gf/v2/text/gstr"
	"github.com/gogf/gf/v2/util/guid"
)

// tplMockDB mocks table metadata queries of gdb.DB for gen tpl unit tests.
type tplMockDB struct {
	gdb.DB
	tables       []string
	tablesErr    error
	fields       map[string]map[string]*gdb.TableField
	fieldsErr    error
	localTypes   map[string]gdb.LocalType
	localTypeErr error
}

func (m *tplMockDB) Tables(_ context.Context, _ ...string) ([]string, error) {
	if m.tablesErr != nil {
		return nil, m.tablesErr
	}
	return m.tables, nil
}

func (m *tplMockDB) TableFields(_ context.Context, table string, _ ...string) (map[string]*gdb.TableField, error) {
	if m.fieldsErr != nil {
		return nil, m.fieldsErr
	}
	fields, ok := m.fields[table]
	if !ok {
		return nil, errors.New("table not found: " + table)
	}
	return fields, nil
}

func (m *tplMockDB) CheckLocalTypeForField(_ context.Context, fieldType string, _ any) (gdb.LocalType, error) {
	if m.localTypeErr != nil {
		return gdb.LocalTypeUndefined, m.localTypeErr
	}
	localType, ok := m.localTypes[fieldType]
	if !ok {
		return gdb.LocalTypeUndefined, errors.New("unknown field type: " + fieldType)
	}
	return localType, nil
}

func Test_TplFieldLocalType(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			ctx = context.Background()
			db  = &tplMockDB{
				localTypes: map[string]gdb.LocalType{
					"date":      gdb.LocalTypeDate,
					"datetime":  gdb.LocalTypeDatetime,
					"time":      gdb.LocalTypeTime,
					"int64raw":  gdb.LocalTypeInt64Bytes,
					"uint64raw": gdb.LocalTypeUint64Bytes,
					"json":      gdb.LocalTypeJson,
					"jsonb":     gdb.LocalTypeJsonb,
					"varchar":   gdb.LocalTypeString,
					"uuid":      gdb.LocalTypeUUID,
					"uuid_arr":  gdb.LocalTypeUUIDSlice,
					"int128":    gdb.LocalTypeBigInt,
				},
			}
		)
		type testCase struct {
			fieldType  string
			localType  string
			importPath string
		}
		for _, c := range []testCase{
			{"date", "*gtime.Time", "github.com/gogf/gf/v2/os/gtime"},
			{"datetime", "*gtime.Time", "github.com/gogf/gf/v2/os/gtime"},
			{"time", "*gtime.Time", "github.com/gogf/gf/v2/os/gtime"},
			{"int64raw", "int64", ""},
			{"uint64raw", "uint64", ""},
			{"json", "string", ""},
			{"jsonb", "string", ""},
			{"varchar", "string", ""},
			{"uuid", "uuid.UUID", "github.com/google/uuid"},
			{"uuid_arr", "[]uuid.UUID", "github.com/google/uuid"},
			{"int128", "string", ""},
		} {
			localTypeName, importPath, err := tplFieldLocalType(ctx, db, c.fieldType)
			t.AssertNil(err)
			t.Assert(localTypeName, c.localType)
			t.Assert(importPath, c.importPath)
		}

		db.localTypeErr = errors.New("boom")
		_, _, err := tplFieldLocalType(ctx, db, "varchar")
		t.AssertNE(err, nil)
	})
}

func Test_GroupTplShardingTables(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		groups, err := groupTplShardingTables(
			[]string{"a_1", "a_2", "a_b_1", "a_b_2", "a_c_1", "log"},
			[]string{"a_?", "a_b_?", "a_c_?"},
		)
		t.AssertNil(err)
		t.Assert(len(groups), 4)
		t.Assert(groups[0], tplTableGroup{tableName: "a_1", name: "a", sharding: true, shardingPrefix: "a_"})
		t.Assert(groups[1], tplTableGroup{tableName: "a_b_1", name: "a_b", sharding: true, shardingPrefix: "a_b_"})
		t.Assert(groups[2], tplTableGroup{tableName: "a_c_1", name: "a_c", sharding: true, shardingPrefix: "a_c_"})
		t.Assert(groups[3], tplTableGroup{tableName: "log", name: "log"})

		groups, err = groupTplShardingTables([]string{"a_1", "log"}, nil)
		t.AssertNil(err)
		t.Assert(len(groups), 2)
		t.Assert(groups[0], tplTableGroup{tableName: "a_1", name: "a_1"})
		t.Assert(groups[1], tplTableGroup{tableName: "log", name: "log"})

		_, err = groupTplShardingTables([]string{"a_1"}, []string{"?"})
		t.AssertNE(err, nil)
		t.Assert(gstr.Contains(err.Error(), "invalid sharding pattern"), true)
	})
}

func Test_NewTplTable(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			ctx = context.Background()
			db  = &tplMockDB{
				localTypes: map[string]gdb.LocalType{
					"int":       gdb.LocalTypeInt,
					"varchar":   gdb.LocalTypeString,
					"timestamp": gdb.LocalTypeDatetime,
				},
				fields: map[string]map[string]*gdb.TableField{
					"user_info": {
						"c_col": {Index: 2, Name: "c_col", Type: "varchar", Comment: "line1\nline2"},
						"a_col": {Index: 0, Name: "a_col", Type: "int"},
						"b_id":  {Index: 1, Name: "b_id", Type: "timestamp", Key: "PRI"},
					},
				},
			}
		)
		table, err := newTplTable(ctx, db, "user_info", "default", "example.com/internal")
		t.AssertNil(err)
		t.Assert(table.Name, "user_info")
		t.Assert(table.Group, "default")
		t.Assert(table.ImportPrefix, "example.com/internal")
		t.Assert(table.NameCaseCamel(), "UserInfo")
		t.Assert(table.NameCaseCamelLower(), "userInfo")
		t.Assert(len(table.Fields), 3)

		// Fields are sorted by column index in ascending order.
		t.Assert(table.Fields[0].Name, "a_col")
		t.Assert(table.Fields[1].Name, "b_id")
		t.Assert(table.Fields[2].Name, "c_col")
		t.Assert(table.Fields[0].NameCaseCamel(), "ACol")
		t.Assert(table.Fields[0].Tag, "`json:\"aCol\" orm:\"a_col\"`")
		t.Assert(table.Fields[1].IsPrimaryKey(), true)
		t.Assert(table.Fields[1].LocalType, "*gtime.Time")
		// Multi-line comments are merged into one line.
		t.Assert(table.Fields[2].Comment, "line1 line2")
		t.Assert(table.Imports, []string{"github.com/gogf/gf/v2/os/gtime"})

		primaryKeyFields := table.PrimaryKeyFields()
		t.Assert(len(primaryKeyFields), 1)
		t.Assert(primaryKeyFields[0].Name, "b_id")

		// Upper case names from databases like oracle and dm.
		db.fields["USER_INFO"] = map[string]*gdb.TableField{
			"USER_NAME": {Index: 0, Name: "USER_NAME", Type: "varchar"},
		}
		upperTable, err := newTplTable(ctx, db, "USER_INFO", "default", "example.com/internal")
		t.AssertNil(err)
		t.Assert(upperTable.NameCaseCamel(), "UserInfo")
		t.Assert(upperTable.Fields[0].NameCaseCamel(), "UserName")
		t.Assert(upperTable.Fields[0].Tag, "`json:\"userName\" orm:\"USER_NAME\"`")

		// Errors.
		db.fieldsErr = errors.New("boom")
		_, err = newTplTable(ctx, db, "user_info", "default", "")
		t.AssertNE(err, nil)
		t.Assert(gstr.Contains(err.Error(), `fetching fields of table "user_info" failed`), true)
		db.fieldsErr = nil
		db.localTypeErr = errors.New("boom")
		_, err = newTplTable(ctx, db, "user_info", "default", "")
		t.AssertNE(err, nil)
		t.Assert(gstr.Contains(err.Error(), "checking local type"), true)
	})
}

func Test_LoadTplTables_Errors(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			ctx = context.Background()
		)
		_, err := loadTplTables(ctx, &tplMockDB{tablesErr: errors.New("boom")}, CGenTplInput{}, "")
		t.AssertNE(err, nil)

		_, err = loadTplTables(ctx, &tplMockDB{tables: []string{}}, CGenTplInput{}, "")
		t.AssertNE(err, nil)
		t.Assert(err.Error(), "no tables matched")

		_, err = loadTplTables(ctx, &tplMockDB{tables: []string{"missing"}}, CGenTplInput{}, "")
		t.AssertNE(err, nil)
		t.Assert(gstr.Contains(err.Error(), `fetching fields of table "missing" failed`), true)
	})
}

func Test_FilterTplTableNames(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		names := []string{"table_user", "table_order", "table_order_item", "log"}
		t.Assert(filterTplTableNames(names, "table_user, table_order", ""), []string{"table_user", "table_order"})
		t.Assert(filterTplTableNames(names, "table_order*", ""), []string{"table_order", "table_order_item"})
		t.Assert(filterTplTableNames(names, "", "table_*, log"), []string{})
		t.Assert(filterTplTableNames(names, "", "log"), []string{"table_user", "table_order", "table_order_item"})
		t.Assert(filterTplTableNames(names, "table_*", "table_order*"), []string{"table_user"})
		t.Assert(filterTplTableNames(names, "table?user", ""), []string{"table_user"})
	})
}

func Test_MatchTplTablePattern(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(matchTplTablePattern("table_user", "table_user"), true)
		t.Assert(matchTplTablePattern("table_user", "table_"), false)
		t.Assert(matchTplTablePattern("table_user", "table_*"), true)
		t.Assert(matchTplTablePattern("table_user", "*user"), true)
		t.Assert(matchTplTablePattern("table_user", "table_?ser"), true)
		t.Assert(matchTplTablePattern("table_user", "table_?user"), false)
	})
}

func Test_FormatTplName(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(formatTplName("table_user", false), "TableUser")
		t.Assert(formatTplName("table_user", true), "tableUser")
		t.Assert(formatTplName("USER_NAME", false), "UserName")
		t.Assert(formatTplName("USER_NAME", true), "userName")
		t.Assert(formatTplComment(" line1\nline2\r\nline3 "), "line1 line2  line3")
	})
}

func Test_TplImportPrefixFromGoMod(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			projPath  = gfile.Temp(guid.S())
			goModPath = filepath.Join(projPath, "go.mod")
		)
		t.AssertNil(gfile.Mkdir(projPath))
		defer func() {
			t.AssertNil(gfile.Remove(projPath))
		}()
		t.AssertNil(gfile.PutContents(goModPath, "module example.com/demo\n\ngo 1.26.0\n"))

		t.Assert(tplImportPrefixFromGoMod(goModPath, filepath.Join(projPath, "internal")), "example.com/demo/internal")
		t.Assert(tplImportPrefixFromGoMod(goModPath, filepath.Join(projPath, "internal", "sub")), "example.com/demo/internal/sub")
		t.Assert(tplImportPrefixFromGoMod(goModPath, projPath), "example.com/demo")
		// The output directory is outside of the module.
		t.Assert(tplImportPrefixFromGoMod(goModPath, filepath.Join(gfile.Dir(projPath), "outside")), "")
		// No go.mod.
		t.Assert(tplImportPrefixFromGoMod("", filepath.Join(projPath, "internal")), "")

		// Invalid go.mod.
		badPath := gfile.Temp(guid.S())
		t.AssertNil(gfile.Mkdir(badPath))
		defer func() {
			t.AssertNil(gfile.Remove(badPath))
		}()
		t.AssertNil(gfile.PutContents(filepath.Join(badPath, "go.mod"), "module\n"))
		t.Assert(tplImportPrefixFromGoMod(filepath.Join(badPath, "go.mod"), filepath.Join(badPath, "internal")), "")
	})
}

func Test_OpenTplDB(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		// Invalid link configuration.
		_, err := openTplDB(CGenTplInput{Link: "not-a-valid-link"})
		t.AssertNE(err, nil)
		t.Assert(gstr.Contains(err.Error(), "database configuration failed"), true)

		// Configured group without link.
		projPath := gfile.Temp(guid.S())
		t.AssertNil(gfile.Mkdir(projPath))
		defer func() {
			t.AssertNil(gfile.Remove(projPath))
		}()
		savedConfig := gdb.GetAllConfig()
		t.AssertNil(gdb.SetConfig(gdb.Config{
			"tpl_test": gdb.ConfigGroup{
				{Link: "sqlite::@file(" + filepath.ToSlash(filepath.Join(projPath, "db.sqlite3")) + ")"},
			},
		}))
		defer func() {
			t.AssertNil(gdb.SetConfig(savedConfig))
		}()
		db, err := openTplDB(CGenTplInput{Group: "tpl_test"})
		t.AssertNil(err)
		t.AssertNE(db, nil)

		// No link and no database configuration.
		t.AssertNil(gdb.SetConfig(gdb.Config{}))
		_, err = openTplDB(CGenTplInput{Group: "default"})
		t.AssertNE(err, nil)
		t.Assert(gstr.Contains(err.Error(), "database initialization failed"), true)
	})
}

func Test_RenderTplFileName(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			ctx  = context.Background()
			view = gview.New()
			data = g.Map{"table": &Table{Name: "table_user"}}
		)
		for _, c := range []struct {
			name     string
			fileName string
			expect   string
		}{
			{"table_user", "table_user.tpl", "table_user.go"},
			{"table_user.go", "table_user.go.tpl", "table_user.go"},
			{"{{.table.Name}}", "{{.table.Name}}.tpl", "table_user.go"},
			{"{{.table.Name}}.gen", "{{.table.Name}}.gen.tpl", "table_user.gen.go"},
		} {
			name, err := renderTplFileName(ctx, view, &TemplateFile{Name: c.name, FileName: c.fileName}, data)
			t.AssertNil(err)
			t.Assert(name, c.expect)
		}

		for _, invalidName := range []string{"{{``}}", "{{`  `}}", ".", "..", "a/b", `a\b`} {
			_, err := renderTplFileName(ctx, view, &TemplateFile{Name: invalidName, FileName: invalidName + ".tpl"}, data)
			t.AssertNE(err, nil)
			t.Assert(gstr.Contains(err.Error(), "invalid generated file name"), true)
		}

		_, err := renderTplFileName(ctx, view, &TemplateFile{Name: "{{if}}", FileName: "bad.tpl"}, data)
		t.AssertNE(err, nil)
		t.Assert(gstr.Contains(err.Error(), "parsing file name of template"), true)
	})
}

func Test_LoadTplTemplates_Source(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		projPath := gfile.Temp(guid.S())
		t.AssertNil(gfile.Mkdir(projPath))
		defer func() {
			t.AssertNil(gfile.Remove(projPath))
		}()
		t.AssertNil(gfile.PutContents(
			filepath.Join(projPath, "hack", "template", "docs", "{{.table.Name}}.gen.tpl"), "package docs\n",
		))
		origWd := gfile.Pwd()
		defer func() {
			t.AssertNil(gfile.Chdir(origWd))
		}()
		t.AssertNil(gfile.Chdir(projPath))

		templates, err := loadTplTemplates()
		t.AssertNil(err)
		t.Assert(len(templates), 6)
		for _, tpl := range templates {
			if tpl.RelativePath == "docs" {
				t.Assert(gfile.Exists(tpl.source), true)
				t.Assert(gstr.Contains(filepath.ToSlash(tpl.source), "hack/template/docs/"), true)
			} else {
				t.Assert(tpl.source, tplSourceBuiltin)
			}
		}
	})
}
