// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package tpl_test

import (
	"context"
	"fmt"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/test/gtest"
	"github.com/gogf/gf/v2/text/gstr"
	"github.com/gogf/gf/v2/util/guid"
	"github.com/gogf/gf/v2/util/gutil"

	"github.com/gogf/gf/cmd/gf/v2/internal/cmd/gen/tpl"
)

const testSQLiteTableSQL = `
CREATE TABLE table_user (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    passport   VARCHAR(45) NOT NULL,
    password   VARCHAR(128) NOT NULL,
    nickname   VARCHAR(45),
    email      VARCHAR(100),
    score      DECIMAL(10,2) NOT NULL,
    create_at  TIMESTAMP,
    update_at  TIMESTAMP
);`

// assertRegexp asserts that content matches the given regular expression.
func assertRegexp(t *gtest.T, pattern, content string) {
	t.Assert(regexp.MustCompile(pattern).MatchString(content), true)
}

// createSQLiteTestDB creates an isolated SQLite database file and table for offline tests.
func createSQLiteTestDB(t *gtest.T, dbPath string) string {
	link := fmt.Sprintf("sqlite::@file(%s)", dbPath)
	db, err := gdb.New(gdb.ConfigNode{Link: link})
	t.AssertNil(err)
	defer func() {
		t.AssertNil(db.Close(context.Background()))
	}()
	_, err = db.Exec(context.Background(), testSQLiteTableSQL)
	t.AssertNil(err)
	return link
}

func TestTpl_OfflineSQLite(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			ctx     = context.Background()
			tempDir = gfile.Temp(guid.S())
			outPath = filepath.Join(tempDir, "output")
			dbPath  = filepath.Join(tempDir, "test.sqlite3")
		)
		t.AssertNil(gfile.Mkdir(tempDir))
		defer func() {
			t.AssertNil(gfile.Remove(tempDir))
		}()

		link := createSQLiteTestDB(t, dbPath)
		in := tpl.CGenTplInput{
			Path:              outPath,
			TplPath:           "./testdata",
			Link:              link,
			Tables:            "table_user",
			ImportPrefix:      "github.com/example/project",
			DescriptionTag:    true,
			JsonOmitemptyAuto: true,
			FieldMapping: map[string]tpl.CustomAttributeType{
				"table_user.password": {
					Tags: map[string]string{
						"json":     "-",
						"validate": "required,min=8",
						"binding":  "required",
					},
				},
				"table_user.score": {
					Tags: map[string]string{
						"json": "score,omitempty",
					},
				},
				"nickname": {
					Tags: map[string]string{
						"validate": "max=45",
					},
				},
			},
		}
		t.AssertNil(gutil.FillStructWithDefault(&in))
		// Default value of withOrmTag must remain true for backward compatibility.
		t.Assert(in.WithOrmTag, true)

		_, err := tpl.CGenTpl{}.Tpl(ctx, in)
		t.AssertNil(err)

		for _, filePath := range []string{
			filepath.Join(outPath, "dao", "table_user.go"),
			filepath.Join(outPath, "dao", "internal", "table_user.go"),
			filepath.Join(outPath, "model", "do", "table_user.go"),
			filepath.Join(outPath, "model", "entity", "table_user.go"),
		} {
			t.Assert(gfile.Exists(filePath), true)
		}

		entityContent := gfile.GetContents(filepath.Join(outPath, "model", "entity", "table_user.go"))
		t.Assert(gstr.Contains(entityContent, `"github.com/gogf/gf/v2/os/gtime"`), true)
		t.Assert(gstr.Contains(entityContent, `json:"-"`), true)
		t.Assert(gstr.Contains(entityContent, `orm:"password"`), true)
		t.Assert(gstr.Contains(entityContent, `description:"`), true)
		t.Assert(gstr.Contains(entityContent, `binding:"required"`), true)
		t.Assert(gstr.Contains(entityContent, `validate:"required,min=8"`), true)
		// fieldMapping keyed by "table.field" must apply custom tags.
		assertRegexp(t, `Nickname\s+string`, entityContent)
		t.Assert(gstr.Contains(entityContent, `json:"nickname,omitempty"`), true)
		t.Assert(gstr.Contains(entityContent, `validate:"max=45"`), true)
		// fieldMapping without Type must not erase the resolved local type.
		assertRegexp(t, `Score\s+float64`, entityContent)
		t.Assert(gstr.Contains(entityContent, `json:"score,omitempty"`), true)
		// Non-null field should not get omitempty from jsonOmitemptyAuto.
		assertRegexp(t, `Passport\s+string`, entityContent)
		t.Assert(gstr.Contains(entityContent, `json:"passport"`), true)
	})
}

func TestTpl_OfflineSQLite_FieldMappingTypeAndImport(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			ctx     = context.Background()
			tempDir = gfile.Temp(guid.S())
			outPath = filepath.Join(tempDir, "output")
			dbPath  = filepath.Join(tempDir, "test.sqlite3")
		)
		t.AssertNil(gfile.Mkdir(tempDir))
		defer func() {
			t.AssertNil(gfile.Remove(tempDir))
		}()

		link := createSQLiteTestDB(t, dbPath)
		in := tpl.CGenTplInput{
			Path:         outPath,
			TplPath:      "./testdata",
			Link:         link,
			Tables:       "table_user",
			ImportPrefix: "github.com/example/project",
			FieldMapping: map[string]tpl.CustomAttributeType{
				"table_user.email": {
					Type:   "time.Time",
					Import: "time",
					Tags: map[string]string{
						"json": "email,omitempty",
					},
				},
			},
		}
		t.AssertNil(gutil.FillStructWithDefault(&in))

		_, err := tpl.CGenTpl{}.Tpl(ctx, in)
		t.AssertNil(err)

		entityContent := gfile.GetContents(filepath.Join(outPath, "model", "entity", "table_user.go"))
		t.Assert(gstr.Contains(entityContent, `"time"`), true)
		assertRegexp(t, `Email\s+time\.Time`, entityContent)
		t.Assert(gstr.Contains(entityContent, `json:"email,omitempty"`), true)
	})
}

func TestTpl_OfflineSQLite_TagSwitches(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			ctx     = context.Background()
			tempDir = gfile.Temp(guid.S())
			outPath = filepath.Join(tempDir, "output")
			dbPath  = filepath.Join(tempDir, "test.sqlite3")
		)
		t.AssertNil(gfile.Mkdir(tempDir))
		defer func() {
			t.AssertNil(gfile.Remove(tempDir))
		}()

		link := createSQLiteTestDB(t, dbPath)
		in := tpl.CGenTplInput{
			Path:           outPath,
			TplPath:        "./testdata",
			Link:           link,
			Tables:         "table_user",
			ImportPrefix:   "github.com/example/project",
			WithOrmTag:     false,
			NoJsonTag:      true,
			JsonOmitempty:  true,
			DescriptionTag: false,
		}
		t.AssertNil(gutil.FillStructWithDefault(&in))
		// Explicit false must survive default filling because default is true.
		in.WithOrmTag = false

		_, err := tpl.CGenTpl{}.Tpl(ctx, in)
		t.AssertNil(err)

		entityContent := gfile.GetContents(filepath.Join(outPath, "model", "entity", "table_user.go"))
		t.Assert(gstr.Contains(entityContent, `orm:"`), false)
		t.Assert(gstr.Contains(entityContent, `json:"`), false)
		t.Assert(gstr.Contains(entityContent, `description:"`), false)
	})
}

func TestTpl_Errors(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		ctx := context.Background()
		_, err := tpl.CGenTpl{}.Tpl(ctx, tpl.CGenTplInput{})
		t.AssertNE(err, nil)
		t.Assert(gstr.Contains(err.Error(), "tplPath is required"), true)

		tempDir := gfile.Temp(guid.S())
		t.AssertNil(gfile.Mkdir(tempDir))
		defer func() {
			t.AssertNil(gfile.Remove(tempDir))
		}()

		dbPath := filepath.Join(tempDir, "test.sqlite3")
		link := createSQLiteTestDB(t, dbPath)

		_, err = tpl.CGenTpl{}.Tpl(ctx, tpl.CGenTplInput{
			Path:    filepath.Join(tempDir, "output"),
			TplPath: filepath.Join(tempDir, "not-exists"),
			Link:    link,
		})
		t.AssertNE(err, nil)

		badTplDir := filepath.Join(tempDir, "bad_tpl")
		t.AssertNil(gfile.Mkdir(badTplDir))
		t.AssertNil(gfile.PutContents(filepath.Join(badTplDir, "bad.tpl"), `{{.table.Name`))
		_, err = tpl.CGenTpl{}.Tpl(ctx, tpl.CGenTplInput{
			Path:    filepath.Join(tempDir, "output"),
			TplPath: badTplDir,
			Link:    link,
			Tables:  "table_user",
		})
		t.AssertNE(err, nil)

		goodTplDir := filepath.Join(tempDir, "good_tpl")
		t.AssertNil(gfile.Mkdir(goodTplDir))
		t.AssertNil(gfile.PutContents(filepath.Join(goodTplDir, "entity.tpl"), "package entity"))
		for _, c := range []struct {
			pattern string
			errText string
		}{
			{pattern: "{{if false}}x{{end}}", errText: "generated file name is empty"},
			{pattern: "{{.table.Name", errText: "parse fileNamePattern failed"},
			{pattern: "../{{.table.Name}}", errText: "invalid generated file name"},
		} {
			_, err = tpl.CGenTpl{}.Tpl(ctx, tpl.CGenTplInput{
				Path:            filepath.Join(tempDir, "output"),
				TplPath:         goodTplDir,
				Link:            link,
				Tables:          "table_user",
				FileNamePattern: c.pattern,
			})
			t.AssertNE(err, nil)
			t.Assert(gstr.Contains(err.Error(), c.errText), true)
		}
	})
}

func TestTpl_InvalidLinkReturnsError(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		ctx := context.Background()
		tempDir := gfile.Temp(guid.S())
		t.AssertNil(gfile.Mkdir(tempDir))
		defer func() {
			t.AssertNil(gfile.Remove(tempDir))
		}()

		_, err := tpl.CGenTpl{}.Tpl(ctx, tpl.CGenTplInput{
			Path:    filepath.Join(tempDir, "output"),
			TplPath: "./testdata",
			Link:    "unknown-driver:test",
			Tables:  "table_user",
		})
		t.AssertNE(err, nil)
	})
}

func TestTpl_OfflineSQLite_FileNameCase(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			ctx     = context.Background()
			tempDir = gfile.Temp(guid.S())
			outPath = filepath.Join(tempDir, "output")
			dbPath  = filepath.Join(tempDir, "test.sqlite3")
		)
		t.AssertNil(gfile.Mkdir(tempDir))
		defer func() {
			t.AssertNil(gfile.Remove(tempDir))
		}()

		link := createSQLiteTestDB(t, dbPath)
		in := tpl.CGenTplInput{
			Path:         outPath,
			TplPath:      "./testdata",
			Link:         link,
			Tables:       "table_user",
			ImportPrefix: "github.com/example/project",
			FileNameCase: "CamelLower",
		}
		t.AssertNil(gutil.FillStructWithDefault(&in))

		_, err := tpl.CGenTpl{}.Tpl(ctx, in)
		t.AssertNil(err)

		for _, filePath := range []string{
			filepath.Join(outPath, "dao", "tableUser.go"),
			filepath.Join(outPath, "dao", "internal", "tableUser.go"),
			filepath.Join(outPath, "model", "do", "tableUser.go"),
			filepath.Join(outPath, "model", "entity", "tableUser.go"),
		} {
			t.Assert(gfile.Exists(filePath), true)
		}
	})
}

func TestTpl_OfflineSQLite_FileNamePattern(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			ctx           = context.Background()
			tempDir       = gfile.Temp(guid.S())
			outPath       = filepath.Join(tempDir, "output")
			dbPath        = filepath.Join(tempDir, "test.sqlite3")
			tplPath       = filepath.Join(tempDir, "templates")
			controllerDir = filepath.Join(tplPath, "controller")
		)
		t.AssertNil(gfile.Mkdir(tempDir))
		defer func() {
			t.AssertNil(gfile.Remove(tempDir))
		}()
		t.AssertNil(gfile.Mkdir(controllerDir))
		tplContent := "package controller\n\n// {{.table.Name}} {{.tpl.Name}} {{.tpl.FileName}} {{.tpl.RelativePath}}\n"
		t.AssertNil(gfile.PutContents(filepath.Join(controllerDir, "controller.tpl"), tplContent))
		t.AssertNil(gfile.PutContents(filepath.Join(controllerDir, "service.tpl"), tplContent))

		link := createSQLiteTestDB(t, dbPath)
		in := tpl.CGenTplInput{
			Path:            outPath,
			TplPath:         tplPath,
			Link:            link,
			Tables:          "table_user",
			ImportPrefix:    "github.com/example/project",
			FileNamePattern: "{{.table.OutputName}}_{{.tpl.Name}}",
		}
		t.AssertNil(gutil.FillStructWithDefault(&in))

		_, err := tpl.CGenTpl{}.Tpl(ctx, in)
		t.AssertNil(err)

		for _, name := range []string{"controller", "service"} {
			filePath := filepath.Join(outPath, "controller", "table_user_"+name+".go")
			t.Assert(gfile.Exists(filePath), true)
			content := gfile.GetContents(filePath)
			t.Assert(gstr.Contains(content, "table_user "+name+" "+name+".tpl controller"), true)
		}
	})
}

func TestTpl_DefaultWithOrmTag(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		in := tpl.CGenTplInput{}
		t.AssertNil(gutil.FillStructWithDefault(&in))
		t.Assert(in.WithOrmTag, true)
		t.Assert(in.Path, "./output")
		t.Assert(in.JsonCase, "CamelLower")
		t.Assert(in.Group, "default")
	})
}

func TestTpl_OfflineSQLite_DuplicateOutputFileName(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			ctx     = context.Background()
			tempDir = gfile.Temp(guid.S())
			outPath = filepath.Join(tempDir, "output")
			tplPath = filepath.Join(tempDir, "templates")
			dbPath  = filepath.Join(tempDir, "test.sqlite3")
		)
		t.AssertNil(gfile.Mkdir(tplPath))
		defer func() {
			t.AssertNil(gfile.Remove(tempDir))
		}()
		// Both templates render to the same output file name.
		t.AssertNil(gfile.PutContents(filepath.Join(tplPath, "entity.tpl"), "package entity\n"))
		t.AssertNil(gfile.PutContents(filepath.Join(tplPath, "{{.table.OutputName}}.tpl"), "package entity\n"))

		link := createSQLiteTestDB(t, dbPath)
		in := tpl.CGenTplInput{
			Path:    outPath,
			TplPath: tplPath,
			Link:    link,
			Tables:  "table_user",
		}
		t.AssertNil(gutil.FillStructWithDefault(&in))

		_, err := tpl.CGenTpl{}.Tpl(ctx, in)
		t.AssertNE(err, nil)
		t.Assert(gstr.Contains(err.Error(), "duplicate output file path"), true)
	})
}

func TestTpl_OfflineSQLite_TemplateFileNameExpression(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			ctx     = context.Background()
			tempDir = gfile.Temp(guid.S())
			outPath = filepath.Join(tempDir, "output")
			tplPath = filepath.Join(tempDir, "templates")
			dbPath  = filepath.Join(tempDir, "test.sqlite3")
		)
		t.AssertNil(gfile.Mkdir(tplPath))
		defer func() {
			t.AssertNil(gfile.Remove(tempDir))
		}()
		t.AssertNil(gfile.PutContents(filepath.Join(tplPath, "entity.tpl"), "package entity\n"))
		t.AssertNil(gfile.PutContents(
			filepath.Join(tplPath, "{{.table.OutputName}}.gen.tpl"),
			"package entity\n\n// {{.table.Name}}\n",
		))

		link := createSQLiteTestDB(t, dbPath)
		in := tpl.CGenTplInput{
			Path:    outPath,
			TplPath: tplPath,
			Link:    link,
			Tables:  "table_user",
		}
		t.AssertNil(gutil.FillStructWithDefault(&in))

		_, err := tpl.CGenTpl{}.Tpl(ctx, in)
		t.AssertNil(err)

		// Ordinary templates keep the default <output table name>.go naming.
		t.Assert(gfile.Exists(filepath.Join(outPath, "table_user.go")), true)
		genPath := filepath.Join(outPath, "table_user.gen.go")
		t.Assert(gfile.Exists(genPath), true)
		t.Assert(gstr.Contains(gfile.GetContents(genPath), "// table_user"), true)
	})
}

func TestTplInit_DefaultInput(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		in := tpl.CGenTplInitInput{}
		t.AssertNil(gutil.FillStructWithDefault(&in))
		t.Assert(in.TplPath, "./templates")
		t.Assert(in.Force, false)
	})
}

func TestTplInit_WriteError(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		tempDir := gfile.Temp(guid.S())
		t.AssertNil(gfile.Mkdir(tempDir))
		defer func() {
			t.AssertNil(gfile.Remove(tempDir))
		}()
		blockedPath := filepath.Join(tempDir, "blocked")
		t.AssertNil(gfile.PutContents(blockedPath, "x"))

		_, err := tpl.CGenTpl{}.Init(context.Background(), tpl.CGenTplInitInput{TplPath: blockedPath})
		t.AssertNE(err, nil)
	})
}

func TestTplInit_SkipAndForceOverwrite(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			ctx       = context.Background()
			tempDir   = gfile.Temp(guid.S())
			tplPath   = filepath.Join(tempDir, "templates")
			entityTpl = filepath.Join(tplPath, "model", "entity", "{{.table.OutputName}}.gen.tpl")
		)
		t.AssertNil(gfile.Mkdir(tempDir))
		defer func() {
			t.AssertNil(gfile.Remove(tempDir))
		}()

		_, err := tpl.CGenTpl{}.Init(ctx, tpl.CGenTplInitInput{TplPath: tplPath})
		t.AssertNil(err)
		for _, relativePath := range []string{
			"controller/{{.table.OutputName}}.gen.tpl",
			"dao/{{.table.OutputName}}.gen.tpl",
			"dao/internal/{{.table.OutputName}}.gen.tpl",
			"model/do/{{.table.OutputName}}.gen.tpl",
			"model/entity/{{.table.OutputName}}.gen.tpl",
		} {
			filePath := filepath.Join(tplPath, filepath.FromSlash(relativePath))
			t.Assert(gfile.Exists(filePath), true)
			t.Assert(gfile.GetContents(filePath) != "", true)
		}
		originalContent := gfile.GetContents(entityTpl)
		t.Assert(gstr.Contains(originalContent, "{{.table.NameCaseCamel}}"), true)

		// Existing files are skipped by default.
		t.AssertNil(gfile.PutContents(entityTpl, "custom content"))
		_, err = tpl.CGenTpl{}.Init(ctx, tpl.CGenTplInitInput{TplPath: tplPath})
		t.AssertNil(err)
		t.Assert(gfile.GetContents(entityTpl), "custom content")

		// Force overwrites existing files with built-in content.
		_, err = tpl.CGenTpl{}.Init(ctx, tpl.CGenTplInitInput{TplPath: tplPath, Force: true})
		t.AssertNil(err)
		t.Assert(gfile.GetContents(entityTpl), originalContent)
	})
}

func TestTplInit_GenerateWithBuiltinTemplates(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			ctx     = context.Background()
			tempDir = gfile.Temp(guid.S())
			tplPath = filepath.Join(tempDir, "templates")
			outPath = filepath.Join(tempDir, "output")
			dbPath  = filepath.Join(tempDir, "test.sqlite3")
		)
		t.AssertNil(gfile.Mkdir(tempDir))
		defer func() {
			t.AssertNil(gfile.Remove(tempDir))
		}()

		_, err := tpl.CGenTpl{}.Init(ctx, tpl.CGenTplInitInput{TplPath: tplPath})
		t.AssertNil(err)

		link := createSQLiteTestDB(t, dbPath)
		in := tpl.CGenTplInput{
			Path:         outPath,
			TplPath:      tplPath,
			Link:         link,
			Tables:       "table_user",
			ImportPrefix: "github.com/example/project/internal",
		}
		t.AssertNil(gutil.FillStructWithDefault(&in))

		_, err = tpl.CGenTpl{}.Tpl(ctx, in)
		t.AssertNil(err)

		var (
			fset    = token.NewFileSet()
			goFiles = []string{
				filepath.Join(outPath, "dao", "table_user.gen.go"),
				filepath.Join(outPath, "dao", "internal", "table_user.gen.go"),
				filepath.Join(outPath, "model", "do", "table_user.gen.go"),
				filepath.Join(outPath, "model", "entity", "table_user.gen.go"),
				filepath.Join(outPath, "controller", "table_user.gen.go"),
			}
		)
		for _, filePath := range goFiles {
			t.Assert(gfile.Exists(filePath), true)
			_, parseErr := parser.ParseFile(fset, filePath, nil, parser.AllErrors)
			t.AssertNil(parseErr)
		}
		t.Assert(gfile.Exists(filepath.Join(outPath, "service", "table_user.gen.go")), false)

		t.Assert(gstr.Contains(
			gfile.GetContents(goFiles[3]),
			"type TableUser struct",
		), true)

		var (
			daoContent        = gfile.GetContents(goFiles[0])
			controllerContent = gfile.GetContents(goFiles[4])
		)
		t.Assert(gstr.Contains(daoContent, "func (d tableUserDao) Create(ctx context.Context, data g.Map) (int64, error)"), true)
		t.Assert(gstr.Contains(daoContent, "func (d tableUserDao) Update(ctx context.Context, where g.Map, data g.Map) (int64, error)"), true)
		t.Assert(gstr.Contains(daoContent, "func (d tableUserDao) Delete(ctx context.Context, where g.Map) (int64, error)"), true)
		t.Assert(gstr.Contains(daoContent, "func (d tableUserDao) Get(ctx context.Context, where g.Map) (*entity.TableUser, error)"), true)
		t.Assert(gstr.Contains(daoContent, "func (d tableUserDao) List("), true)
		t.Assert(gstr.Contains(daoContent, "query.Page(page, size).ScanAndCount(&records, &total, true)"), true)
		t.Assert(gstr.Contains(daoContent, "query.OrderDesc(d.Columns().Id)"), true)
		t.Assert(gstr.Contains(daoContent, "Fill with you ideas below"), false)
		t.Assert(gstr.Contains(daoContent, "Fill this file as you wish"), false)
		t.Assert(gstr.Contains(controllerContent, "func (c *TableUserController) Create"), true)
		t.Assert(gstr.Contains(controllerContent, `"github.com/example/project/internal/dao"`), true)
		t.Assert(gstr.Contains(controllerContent, "dao.TableUser.Create(ctx, r.GetMap())"), true)
		t.Assert(gstr.Contains(controllerContent, "dao.TableUser.Update(ctx, where, data)"), true)
		t.Assert(gstr.Contains(controllerContent, "dao.TableUser.Delete(ctx, where)"), true)
		t.Assert(gstr.Contains(controllerContent, "dao.TableUser.Get(ctx, where)"), true)
		t.Assert(gstr.Contains(controllerContent, "dao.TableUser.List(ctx, where, page, size)"), true)
		t.Assert(gstr.Contains(controllerContent, "dao.TableUser.Ctx(ctx)"), false)
		t.Assert(gstr.Contains(controllerContent, "/model/entity"), false)
		t.Assert(gstr.Contains(controllerContent, "g.DB("), false)
		t.Assert(gstr.Contains(controllerContent, `"github.com/example/project/internal/service"`), false)
		t.Assert(gstr.Contains(controllerContent, "func getTableUserWhere"), true)
		t.Assert(gstr.Contains(controllerContent, `where["id"] = r.Get("id").String()`), true)
		t.Assert(gstr.Contains(controllerContent, `delete(data, "id")`), true)
		t.Assert(gstr.Contains(controllerContent, `"passport"`), true)
		t.Assert(gstr.Contains(controllerContent, `r.GetQuery("page", 1).Int()`), true)
		t.Assert(gstr.Contains(controllerContent, `r.GetQuery("size", 10).Int()`), true)
	})
}
