// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file provides offline unit tests for field mapping, tag building and table metadata helpers.
package tpl

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gview"
	"github.com/gogf/gf/v2/test/gtest"
)

type mockDB struct {
	gdb.DB
	tables       []string
	tablesErr    error
	fields       map[string]map[string]*gdb.TableField
	fieldsErr    error
	localTypes   map[string]gdb.LocalType
	localTypeErr error
}

func (m *mockDB) Tables(_ context.Context, _ ...string) ([]string, error) {
	if m.tablesErr != nil {
		return nil, m.tablesErr
	}
	return m.tables, nil
}

func (m *mockDB) TableFields(_ context.Context, table string, _ ...string) (map[string]*gdb.TableField, error) {
	if m.fieldsErr != nil {
		return nil, m.fieldsErr
	}
	if fields, ok := m.fields[table]; ok {
		return fields, nil
	}
	return nil, errors.New("table not found")
}

func (m *mockDB) CheckLocalTypeForField(_ context.Context, fieldType string, _ any) (gdb.LocalType, error) {
	if m.localTypeErr != nil {
		return gdb.LocalTypeUndefined, m.localTypeErr
	}
	if localType, ok := m.localTypes[fieldType]; ok {
		return localType, nil
	}
	return gdb.LocalTypeString, nil
}

func newTestFields() map[string]*gdb.TableField {
	return map[string]*gdb.TableField{
		"id": {
			Index: 0,
			Name:  "id",
			Type:  "int(11)",
		},
		"name": {
			Index:   1,
			Name:    "name",
			Type:    "varchar(64)",
			Comment: "user name",
		},
	}
}

func TestFindFieldMapping(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		mapping := map[string]CustomAttributeType{
			"user.password": {Type: "string", Tags: map[string]string{"json": "-"}},
			"nickname":      {Type: "string", Tags: map[string]string{"validate": "max=45"}},
		}

		item, ok := findFieldMapping(mapping, "user", "password")
		t.Assert(ok, true)
		t.Assert(item.Tags["json"], "-")

		item, ok = findFieldMapping(mapping, "user", "nickname")
		t.Assert(ok, true)
		t.Assert(item.Tags["validate"], "max=45")

		_, ok = findFieldMapping(mapping, "user", "missing")
		t.Assert(ok, false)

		// Table-scoped key must win over the legacy field-name key.
		conflict := map[string]CustomAttributeType{
			"user.password": {Type: "table.type"},
			"password":      {Type: "field.type"},
		}
		item, ok = findFieldMapping(conflict, "user", "password")
		t.Assert(ok, true)
		t.Assert(item.Type, "table.type")

		item, ok = findFieldMapping(conflict, "other", "password")
		t.Assert(ok, true)
		t.Assert(item.Type, "field.type")

		item, ok = findFieldMapping(conflict, "", "password")
		t.Assert(ok, true)
		t.Assert(item.Type, "field.type")

		_, ok = findFieldMapping(nil, "user", "password")
		t.Assert(ok, false)
	})
}

func TestTableField_GetLocalTypeName(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			ctx = context.Background()
			db  = &mockDB{
				localTypes: map[string]gdb.LocalType{
					"timestamp": gdb.LocalTypeDatetime,
					"json":      gdb.LocalTypeJson,
					"jsonb":     gdb.LocalTypeJsonb,
					"int64bin":  gdb.LocalTypeInt64Bytes,
					"uint64bin": gdb.LocalTypeUint64Bytes,
				},
			}
		)

		// Type mapping by base type name.
		field := &TableField{TableField: gdb.TableField{Name: "amount", Type: "decimal(10,2)"}}
		importStr := field.GetLocalTypeName(ctx, db, Input{
			TableName: "user",
			TypeMapping: map[string]CustomAttributeType{
				"decimal": {Type: "decimal.Decimal", Import: "github.com/shopspring/decimal"},
			},
		})
		t.Assert(field.LocalType, "decimal.Decimal")
		t.Assert(importStr, "github.com/shopspring/decimal")

		// Type mapping without parentheses.
		field.Type = "numeric unsigned"
		importStr = field.GetLocalTypeName(ctx, db, Input{
			TypeMapping: map[string]CustomAttributeType{
				"numeric": {Type: "float64"},
			},
		})
		t.Assert(field.LocalType, "float64")
		t.Assert(importStr, "")

		// Table-scoped field mapping overrides type mapping.
		field.Type = "decimal(10,2)"
		importStr = field.GetLocalTypeName(ctx, db, Input{
			TableName: "user",
			TypeMapping: map[string]CustomAttributeType{
				"decimal": {Type: "float64"},
			},
			FieldMapping: map[string]CustomAttributeType{
				"user.amount": {Type: "money.Amount", Import: "example.com/money"},
			},
		})
		t.Assert(field.LocalType, "money.Amount")
		t.Assert(importStr, "example.com/money")

		// Field-name fallback still works and clears previous import when new import is empty.
		importStr = field.GetLocalTypeName(ctx, db, Input{
			TypeMapping: map[string]CustomAttributeType{
				"decimal": {Type: "decimal.Decimal", Import: "github.com/shopspring/decimal"},
			},
			FieldMapping: map[string]CustomAttributeType{
				"amount": {Type: "int64"},
			},
		})
		t.Assert(field.LocalType, "int64")
		t.Assert(importStr, "")

		// Tags-only mapping must not erase resolved type/import.
		importStr = field.GetLocalTypeName(ctx, db, Input{
			TableName: "user",
			TypeMapping: map[string]CustomAttributeType{
				"decimal": {Type: "decimal.Decimal", Import: "github.com/shopspring/decimal"},
			},
			FieldMapping: map[string]CustomAttributeType{
				"user.amount": {Tags: map[string]string{"validate": "gt=0"}},
			},
		})
		t.Assert(field.LocalType, "decimal.Decimal")
		t.Assert(importStr, "github.com/shopspring/decimal")

		// Type mapping short-circuits database lookup even if CheckLocalTypeForField would fail.
		db.localTypeErr = errors.New("should not be called")
		field.GetLocalTypeName(ctx, db, Input{
			TypeMapping: map[string]CustomAttributeType{
				"decimal": {Type: "float64"},
			},
		})
		t.Assert(field.LocalType, "float64")
		db.localTypeErr = nil

		// Database default types.
		field.Type = "timestamp"
		importStr = field.GetLocalTypeName(ctx, db, Input{StdTime: true})
		t.Assert(field.LocalType, "time.Time")
		t.Assert(importStr, "")

		field.Type = "timestamp"
		importStr = field.GetLocalTypeName(ctx, db, Input{StdTime: false})
		t.Assert(field.LocalType, "*gtime.Time")
		t.Assert(importStr, "github.com/gogf/gf/v2/os/gtime")

		field.Type = "json"
		importStr = field.GetLocalTypeName(ctx, db, Input{GJsonSupport: true})
		t.Assert(field.LocalType, "*gjson.Json")
		t.Assert(importStr, "github.com/gogf/gf/v2/encoding/gjson")

		field.Type = "jsonb"
		importStr = field.GetLocalTypeName(ctx, db, Input{GJsonSupport: false})
		t.Assert(field.LocalType, "string")
		t.Assert(importStr, "")

		field.Type = "int64bin"
		importStr = field.GetLocalTypeName(ctx, db, Input{})
		t.Assert(field.LocalType, "int64")
		t.Assert(importStr, "")

		field.Type = "uint64bin"
		importStr = field.GetLocalTypeName(ctx, db, Input{})
		t.Assert(field.LocalType, "uint64")
		t.Assert(importStr, "")
	})
}

func TestTableField_BuildTags(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		field := &TableField{
			TableField: gdb.TableField{
				Name:    "password",
				Null:    true,
				Comment: `User "Password"`,
			},
			JsonCase: "CamelLower",
		}

		t.Assert(field.IsNullable(), true)
		t.Assert(field.JsonTag(false, false), "password")
		t.Assert(field.JsonTag(true, false), "password,omitempty")
		t.Assert(field.JsonTag(false, true), "password,omitempty")
		t.Assert(field.OrmTag(), "password")
		t.Assert(field.DescriptionTag(), `User \"Password\"`)
		t.Assert(field.CustomTag("json"), "")
		t.Assert(field.BuildTags(TagBuildInput{WithOrmTag: true}), "`json:\"password\" orm:\"password\"`")

		// Default withOrmTag true should include orm tag even for nullable fields.
		t.Assert(field.BuildTags(TagBuildInput{
			WithOrmTag:        true,
			JsonOmitemptyAuto: true,
			DescriptionTag:    true,
		}), "`json:\"password,omitempty\" orm:\"password\" description:\"User \\\"Password\\\"\"`")

		// No tags at all.
		t.Assert(field.BuildTags(TagBuildInput{}), "`json:\"password\"`")
		t.Assert(field.BuildTags(TagBuildInput{NoJsonTag: true}), "")

		// Custom tags override standard tags and remaining tags are sorted.
		field.CustomTags = map[string]string{
			"json":        "-",
			"orm":         "pwd",
			"description": "Password",
			"validate":    "required,min=8",
			"binding":     "required",
		}
		t.Assert(field.CustomTag("validate"), "required,min=8")
		t.Assert(field.JsonTag(true, true), "-")
		t.Assert(field.OrmTag(), "pwd")
		t.Assert(field.DescriptionTag(), "Password")
		t.Assert(field.BuildTags(TagBuildInput{
			WithOrmTag:     true,
			DescriptionTag: true,
		}), "`json:\"-\" orm:\"pwd\" description:\"Password\" binding:\"required\" validate:\"required,min=8\"`")

		// Disable standard tags while keeping custom tags.
		t.Assert(field.BuildTags(TagBuildInput{
			NoJsonTag: true,
		}), "`binding:\"required\" validate:\"required,min=8\"`")

		// Non-nullable field ignores omitemptyAuto.
		nonNull := &TableField{
			TableField: gdb.TableField{Name: "id", Null: false},
			JsonCase:   "CamelLower",
		}
		t.Assert(nonNull.IsNullable(), false)
		t.Assert(nonNull.JsonTag(false, true), "id")
	})
}

// TestTableField_TagRoundTrip exercises the Go literal and the reflect tag grammar.
func TestTableField_TagRoundTrip(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		for _, value := range []string{"say \"hi\"", "a\\b\nwith `ticks`"} {
			field := &TableField{CustomTags: map[string]string{
				"json": value, "orm": value, "description": value, "validate": value,
			}}
			tag, err := strconv.Unquote(field.BuildTags(TagBuildInput{WithOrmTag: true, DescriptionTag: true}))
			t.AssertNil(err)
			for name := range field.CustomTags {
				got, ok := reflect.StructTag(tag).Lookup(name)
				t.Assert(ok, true)
				t.Assert(got, value)
			}
		}
	})
}

func TestTableField_NameHelpers(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		field := &TableField{
			TableField: gdb.TableField{Name: "user_id"},
			JsonCase:   "CamelLower",
		}
		t.Assert(field.NameJsonCase(), "userId")
		t.Assert(field.NameCaseConvert("SnakeScreaming"), "USER_ID")
		t.Assert(field.NameCaseCamel(), "UserId")
		t.Assert(field.NameCaseCamelLower(), "userId")
		t.Assert(field.NameCaseSnake(), "user_id")
		t.Assert(field.NameCaseKebabScreaming(), "USER-ID")

		sorted := TableFields{
			{TableField: gdb.TableField{Name: "b"}},
			{TableField: gdb.TableField{Name: "a"}},
		}
		t.Assert(sorted.Len(), 2)
		sorted.Swap(0, 1)
		t.Assert(sorted[0].Name, "a")
		t.Assert(sorted.Less(0, 1), true)
	})
}

func TestTable_ToTableFields(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			table = &Table{
				Name:         "user",
				FieldsSource: newTestFields(),
				db: &mockDB{
					localTypes: map[string]gdb.LocalType{
						"int(11)":     gdb.LocalTypeInt,
						"varchar(64)": gdb.LocalTypeString,
					},
				},
				Imports: make(map[string]struct{}),
			}
			in = CGenTplInput{
				JsonCase: "CamelLower",
				FieldMapping: map[string]CustomAttributeType{
					"user.id":      {Type: "custom.ID", Import: "example.com/custom"},
					"name":         {Tags: map[string]string{"validate": "required"}},
					"user.missing": {Type: "string"},
				},
			}
		)

		table.toTableFields(in)
		t.Assert(len(table.Fields), 2)
		t.Assert(table.Fields[0].LocalType, "custom.ID")
		t.Assert(len(table.Fields[0].CustomTags), 0)
		t.Assert(table.Fields[1].LocalType, "string")
		t.Assert(table.Fields[1].CustomTags["validate"], "required")
		t.Assert(table.Imports["example.com/custom"], struct{}{})

		// Calling again should be a no-op.
		table.toTableFields(CGenTplInput{JsonCase: "Snake"})
		t.Assert(table.Fields[0].JsonCase, "CamelLower")
	})
}

func TestTable_MetadataHelpers(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		table := &Table{
			Name:           "Table_User",
			OutputName:     "table_user",
			OutputNameCase: "Snake",
		}
		t.Assert(table.Show(), "table name is Table_User")
		t.Assert(table.NameCase(), "table_user")
		t.Assert(table.NameCaseCamel(), "TableUser")
		t.Assert(table.NameCaseCamelLower(), "tableUser")
		t.Assert(table.NameCaseSnake(), "table_user")
		t.Assert(table.NameCaseKebabScreaming(), "TABLE-USER")
		t.Assert(table.FileName(), "table_user.go")

		table.Fields = TableFields{
			{TableField: gdb.TableField{Name: "b", Default: "2"}, JsonCase: "CamelLower"},
			{TableField: gdb.TableField{Name: "a", Default: "1"}, JsonCase: "CamelLower"},
		}
		table.SortFields(false)
		t.Assert(table.Fields[0].Name, "a")
		table.SortFields(true)
		t.Assert(table.Fields[0].Name, "b")

		jsonStr := table.FieldsJsonStr("CamelLower")
		t.Assert(strings.Contains(jsonStr, `"b": "2"`), true)
		t.Assert(strings.Contains(jsonStr, `"a": "1"`), true)

		tagInput := table.GetTagInput(CGenTplInput{WithOrmTag: true})
		t.Assert(tagInput.in.WithOrmTag, true)

		pkTable := &Table{
			Fields: TableFields{
				{TableField: gdb.TableField{Name: "id", Key: "pri"}},
				{TableField: gdb.TableField{Name: "tenant_id", Key: "PRI"}},
				{TableField: gdb.TableField{Name: "name"}},
			},
		}
		t.Assert(pkTable.Fields[0].IsPrimaryKey(), true)
		t.Assert(pkTable.Fields[1].IsPrimaryKey(), true)
		t.Assert(pkTable.Fields[2].IsPrimaryKey(), false)
		t.Assert(len(pkTable.PrimaryKeyFields()), 2)
		t.Assert(pkTable.PrimaryKeyFields()[0].Name, "id")
		t.Assert(pkTable.PrimaryKeyFields()[1].Name, "tenant_id")
	})
}

func TestBuiltinCRUDTemplates_NoPrimaryKey(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		controllerTemplate, err := builtinTemplatesFS.ReadFile(
			"templates/controller/{{.table.OutputName}}.gen.tpl",
		)
		t.AssertNil(err)
		daoTemplate, err := builtinTemplatesFS.ReadFile(
			"templates/dao/{{.table.OutputName}}.gen.tpl",
		)
		t.AssertNil(err)
		table := &Table{
			Name:           "table_log",
			OutputName:     "table_log",
			ImportPrefix:   "github.com/example/project/internal",
			OutputNameCase: "Snake",
			Fields: TableFields{
				{TableField: gdb.TableField{Name: "message"}, LocalType: "string"},
			},
		}
		view := gview.New()
		tplData := map[string]any{"table": table}

		renderedController, err := view.ParseContent(
			context.Background(), string(controllerTemplate), tplData,
		)
		t.AssertNil(err)
		t.Assert(strings.Contains(renderedController, `where := r.Get("where").Map()`), true)
		t.Assert(strings.Contains(renderedController, "dao.TableLog.List(ctx, where, page, size)"), true)
		t.Assert(strings.Contains(renderedController, "primary key field"), false)

		renderedDao, err := view.ParseContent(
			context.Background(), string(daoTemplate), tplData,
		)
		t.AssertNil(err)
		t.Assert(strings.Contains(renderedDao, "func (d tableLogDao) List("), true)
		t.Assert(strings.Contains(renderedDao, "ScanAndCount(&records, &total, true)"), true)
		t.Assert(strings.Contains(renderedDao, "OrderDesc("), false)
	})
}

func TestTplObj_GetTables(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			ctx = context.Background()
			db  = &mockDB{
				tables: []string{"user", "user_detail", "order"},
				fields: map[string]map[string]*gdb.TableField{
					"user":        newTestFields(),
					"user_detail": newTestFields(),
					"order":       newTestFields(),
				},
			}
		)

		tplObj := &TplObj{
			ctx: ctx,
			in:  CGenTplInput{Tables: "user,user_detail"},
			db:  db,
		}
		tables, err := tplObj.GetTables()
		t.AssertNil(err)
		t.Assert(len(tables), 2)

		tplObj.in = CGenTplInput{Tables: "user,user_detail", TablesEx: "user_detail"}
		tables, err = tplObj.GetTables()
		t.AssertNil(err)
		t.Assert(len(tables), 1)
		t.Assert(tables[0].Name, "user")

		tplObj.in = CGenTplInput{Tables: "user_detail", FileNameCase: "CamelLower"}
		tables, err = tplObj.GetTables()
		t.AssertNil(err)
		t.Assert(len(tables), 1)
		t.Assert(tables[0].FileName(), "userDetail.go")

		tplObj.in = CGenTplInput{TableNamePattern: "^user"}
		tables, err = tplObj.GetTables()
		t.AssertNil(err)
		t.Assert(len(tables), 2)

		// Invalid regexp falls back to unfiltered table list.
		tplObj.in = CGenTplInput{TableNamePattern: "["}
		tables, err = tplObj.GetTables()
		t.AssertNil(err)
		t.Assert(len(tables), 3)

		// TableFields errors are skipped.
		db.fieldsErr = errors.New("fields error")
		tplObj.in = CGenTplInput{}
		tables, err = tplObj.GetTables()
		t.AssertNil(err)
		t.Assert(len(tables), 0)
		tplObj.in.Clear = true
		_, err = tplObj.GetTables()
		t.AssertNE(err, nil)
		db.fieldsErr = nil

		db.tablesErr = errors.New("tables error")
		_, err = tplObj.GetTables()
		t.AssertNE(err, nil)
	})
}

func TestTplObj_RenderFileName(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			ctx     = context.Background()
			view    = gview.New()
			table   = &Table{Name: "table_user", OutputName: "table_user", OutputNameCase: "CamelLower"}
			tplInfo = TemplateFile{
				Name:         "controller",
				FileName:     "controller.tpl",
				RelativePath: "controller",
			}
			tplData = map[string]any{
				"table": table,
				"tpl":   tplInfo,
			}
			tplObj = &TplObj{}
		)

		fileName, err := tplObj.renderFileName(ctx, view, table, tplData, tplInfo)
		t.AssertNil(err)
		t.Assert(fileName, "tableUser.go")

		tplObj.in.FileNamePattern = "{{.table.OutputName}}_{{.tpl.Name}}"
		fileName, err = tplObj.renderFileName(ctx, view, table, tplData, tplInfo)
		t.AssertNil(err)
		t.Assert(fileName, "table_user_controller.go")

		tplObj.in.FileNamePattern = "{{.tpl.Name}}.go"
		fileName, err = tplObj.renderFileName(ctx, view, table, tplData, tplInfo)
		t.AssertNil(err)
		t.Assert(fileName, "controller.go")

		tplObj.in.FileNamePattern = "{{.table.OutputName}}.gen.go"
		fileName, err = tplObj.renderFileName(ctx, view, table, tplData, tplInfo)
		t.AssertNil(err)
		t.Assert(fileName, "table_user.gen.go")

		tplObj.in.FileNamePattern = "  {{.table.OutputName}}  "
		fileName, err = tplObj.renderFileName(ctx, view, table, tplData, tplInfo)
		t.AssertNil(err)
		t.Assert(fileName, "table_user.go")

		tplObj.in.FileNamePattern = "{{if false}}x{{end}}"
		_, err = tplObj.renderFileName(ctx, view, table, tplData, tplInfo)
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "generated file name is empty"), true)

		tplObj.in.FileNamePattern = "{{.table.Name"
		_, err = tplObj.renderFileName(ctx, view, table, tplData, tplInfo)
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "parse fileNamePattern failed"), true)

		tplObj.in.FileNamePattern = "../{{.table.OutputName}}"
		_, err = tplObj.renderFileName(ctx, view, table, tplData, tplInfo)
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "invalid generated file name"), true)

		// Template file name expressions generate custom output suffixes.
		tplObj.in.FileNamePattern = ""
		tplInfo.Name = "{{.table.OutputName}}.gen"
		tplInfo.FileName = "{{.table.OutputName}}.gen.tpl"
		tplData["tpl"] = tplInfo
		fileName, err = tplObj.renderFileName(ctx, view, table, tplData, tplInfo)
		t.AssertNil(err)
		t.Assert(fileName, "table_user.gen.go")

		// fileNamePattern takes precedence over template file name expression.
		tplObj.in.FileNamePattern = "{{.table.OutputName}}.custom"
		fileName, err = tplObj.renderFileName(ctx, view, table, tplData, tplInfo)
		t.AssertNil(err)
		t.Assert(fileName, "table_user.custom.go")

		// Invalid results rendered from template file names return errors.
		tplObj.in.FileNamePattern = ""
		for _, c := range []struct {
			name    string
			errText string
		}{
			{name: "{{if false}}x{{end}}", errText: "generated file name is empty"},
			{name: "{{.table.OutputName", errText: "parse template file name failed"},
			{name: `{{printf "%s" ".."}}`, errText: "invalid generated file name"},
			{name: `{{printf "%c" 47}}x`, errText: "invalid generated file name"},
		} {
			tplInfo.Name = c.name
			tplInfo.FileName = c.name + ".tpl"
			tplData["tpl"] = tplInfo
			_, err = tplObj.renderFileName(ctx, view, table, tplData, tplInfo)
			t.AssertNE(err, nil)
			t.Assert(strings.Contains(err.Error(), c.errText), true)
		}
	})
}

func TestIsFileNameTemplate(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(isFileNameTemplate("entity"), false)
		t.Assert(isFileNameTemplate("entity.gen"), false)
		t.Assert(isFileNameTemplate("{{.table.OutputName}}.gen"), true)
		t.Assert(isFileNameTemplate("broken{{.table.OutputName"), true)
	})
}

func TestLoadBuiltinTemplates(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		templates, err := loadBuiltinTemplates()
		t.AssertNil(err)
		var paths []string
		for _, template := range templates {
			paths = append(paths, template.Path)
			t.Assert(template.Content != "", true)
		}
		t.Assert(len(paths), 5)
		t.Assert(paths, []string{
			"controller/{{.table.OutputName}}.gen.tpl",
			"dao/internal/{{.table.OutputName}}.gen.tpl",
			"dao/{{.table.OutputName}}.gen.tpl",
			"model/do/{{.table.OutputName}}.gen.tpl",
			"model/entity/{{.table.OutputName}}.gen.tpl",
		})
	})
}

func TestTplObj_TableOutputName(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		tplObj := &TplObj{in: CGenTplInput{Prefix: "pre_", RemovePrefix: "pre_"}}
		t.Assert(tplObj.TableOutputName("user"), "user")

		tplObj.in = CGenTplInput{Prefix: "pre_"}
		t.Assert(tplObj.TableOutputName("user"), "pre_user")

		tplObj.in = CGenTplInput{RemovePrefix: "user_"}
		t.Assert(tplObj.TableOutputName("user_detail"), "detail")
	})
}

func TestCGenTplInput_GetDBInvalidLink(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		_, err := (CGenTplInput{Link: "unknown-driver:test"}).GetDB()
		t.AssertNE(err, nil)
	})
}

func TestTplObj_ShowParamsAndGetTplFileList(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		tplObj := &TplObj{
			in:         CGenTplInput{TplPath: "./testdata", Path: "./output"},
			TplPathAbs: "./testdata",
		}
		tplObj.ShowParams()
		files, err := tplObj.GetTplFileList()
		t.AssertNil(err)
		t.Assert(len(files) > 0, true)
	})
}

func TestTpl_DefaultTypeMappingDoesNotMutateInput(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		typeMapping := map[string]CustomAttributeType{
			"decimal": {Type: "decimal.Decimal"},
		}
		merged := mergeTypeMapping(typeMapping)
		t.Assert(merged["decimal"].Type, "decimal.Decimal")
		t.Assert(merged["money"].Type, "float64")
		_, exists := typeMapping["money"]
		t.Assert(exists, false)
	})
}

func TestFilterTablesHelpers(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		tables := []string{"user", "user_detail", "order"}
		t.Assert(filterTablesByName(tables, ""), tables)
		t.Assert(filterTablesByName(tables, "^user"), []string{"user", "user_detail"})
		t.Assert(filterTablesByName(tables, "["), tables)
		t.Assert(filterTablesByInclude(tables, ""), tables)
		t.Assert(filterTablesByInclude(tables, "order,user"), []string{"user", "order"})
		t.Assert(filterTablesByExclude(tables, ""), tables)
		t.Assert(filterTablesByExclude(tables, "user_detail"), []string{"user", "order"})
	})
}

func TestTableField_GetLocalTypeName_DefaultMappingError(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		defer func() {
			r := recover()
			t.AssertNE(r, nil)
		}()
		field := &TableField{TableField: gdb.TableField{Name: "id", Type: "int"}}
		field.GetLocalTypeName(context.Background(), &mockDB{
			localTypeErr: errors.New("check failed"),
		}, Input{})
	})
}

func TestCGenTplHelpConstants(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(strings.Contains(CGenTplAd, `"gfcli.gen.tpl"`), true)
		t.Assert(strings.Contains(CGenTplAd, "gfcli.gen.dao"), false)
		t.Assert(strings.Contains(CGenTplAd, "{{.table.OutputName}}.gen.tpl"), true)
		t.Assert(strings.Contains(CGenTplEg, "gf gen tpl init"), true)
		t.Assert(strings.Contains(CGenTplBriefFileNameCase, "used unchanged"), true)
		t.Assert(strings.Contains(CGenTplBriefFileNamePattern, "tpl.Name"), true)
		t.Assert(strings.Contains(CGenTplBriefFileNamePattern, "takes precedence"), true)
		t.Assert(strings.Contains(CGenTplInitConfig, "gfcli.gen.tpl.init"), true)
		t.Assert(strings.Contains(CGenTplInitEg, "gf gen tpl init"), true)
	})
}

func TestTableField_NilCustomTags(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var field TableField
		t.Assert(field.CustomTag("json"), "")
		t.Assert(field.JsonTag(false, false), "")
	})
}
