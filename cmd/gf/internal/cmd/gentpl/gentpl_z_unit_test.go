// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gentpl

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/gogf/gf/contrib/drivers/sqlite/v2"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/test/gtest"
	"github.com/gogf/gf/v2/text/gstr"
	"github.com/gogf/gf/v2/util/guid"

	"github.com/gogf/gf/cmd/gf/v2/internal/utility/allyes"
)

const (
	tplTestCreateUserSql = `CREATE TABLE table_user (
		id INTEGER PRIMARY KEY,
		passport TEXT,
		created_at DATETIME
	)`
	tplTestCreateLogSql = `CREATE TABLE log (
		msg TEXT,
		code INTEGER
	)`
	tplTestCreateShardUsersSql = `CREATE TABLE users_%s (
		id INTEGER PRIMARY KEY,
		name TEXT
	)`
)

// tplTestProject is a temporary go project with a sqlite database.
type tplTestProject struct {
	t             *gtest.T
	path          string
	link          string
	origWd        string
	origStdin     *os.File
	stdinFile     *os.File
	stdinFilePath string
}

// newTplTestProject creates a temporary project, switches the working directory into it.
// The standard input is redirected to an empty file, which answers "no" to any prompt
// and keeps the tests deterministic and non-blocking.
func newTplTestProject(t *gtest.T, withGoMod bool, sqlStatements ...string) *tplTestProject {
	projPath := gfile.Temp(guid.S())
	t.AssertNil(gfile.Mkdir(projPath))
	if withGoMod {
		t.AssertNil(gfile.PutContents(
			filepath.Join(projPath, "go.mod"), "module example.com/demo\n\ngo 1.26.0\n",
		))
	}
	link := fmt.Sprintf("sqlite::@file(%s/db.sqlite3)", projPath)
	db, err := gdb.New(gdb.ConfigNode{Link: link})
	t.AssertNil(err)
	for _, sql := range sqlStatements {
		_, err = db.Exec(context.Background(), sql)
		t.AssertNil(err)
	}
	project := &tplTestProject{
		t:             t,
		path:          projPath,
		link:          link,
		origWd:        gfile.Pwd(),
		origStdin:     os.Stdin,
		stdinFilePath: filepath.Join(projPath, "stdin.txt"),
	}
	t.AssertNil(gfile.PutContents(project.stdinFilePath, ""))
	project.stdinFile, err = os.Open(project.stdinFilePath)
	t.AssertNil(err)
	os.Stdin = project.stdinFile
	t.AssertNil(gfile.Chdir(projPath))
	return project
}

func (p *tplTestProject) close() {
	p.t.AssertNil(gfile.Chdir(p.origWd))
	os.Stdin = p.origStdin
	p.t.AssertNil(p.stdinFile.Close())
	// The sqlite database file may still be held open by the connection pool on windows.
	if err := gfile.Remove(p.path); err != nil {
		p.t.Log(`removing the temporary project failed: `, err)
	}
}

// setStdin sets the standard input content for the next prompt.
func (p *tplTestProject) setStdin(content string) {
	p.t.AssertNil(p.stdinFile.Close())
	p.t.AssertNil(gfile.PutContents(p.stdinFilePath, content))
	stdinFile, err := os.Open(p.stdinFilePath)
	p.t.AssertNil(err)
	os.Stdin = stdinFile
	p.stdinFile = stdinFile
}

// gen runs the `gf gen tpl` command with defaults filled.
func (p *tplTestProject) gen(in CGenTplInput) error {
	if in.Path == "" {
		in.Path = "internal"
	}
	if in.Link == "" {
		in.Link = p.link
	}
	if in.Group == "" {
		in.Group = "default"
	}
	_, err := CGenTpl{}.Tpl(context.Background(), in)
	return err
}

func (p *tplTestProject) putTemplate(relativePath, content string) {
	p.t.AssertNil(gfile.PutContents(
		filepath.Join(p.path, "hack", "template", filepath.FromSlash(relativePath)), content,
	))
}

func (p *tplTestProject) readOutput(relativePath string) string {
	return gfile.GetContents(filepath.Join(p.path, filepath.FromSlash(relativePath)))
}

func Test_Gen_Tpl_Sqlite3(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		p := newTplTestProject(t, true, tplTestCreateUserSql)
		defer p.close()

		err := p.gen(CGenTplInput{Tables: "table_user"})
		t.AssertNil(err)

		files, err := gfile.ScanDir(p.path, "*.go", true)
		t.AssertNil(err)
		t.Assert(len(files), 4)

		entity := p.readOutput("internal/model/entity/table_user.gen.go")
		t.Assert(gstr.Contains(entity, `package entity`), true)
		t.Assert(gstr.Contains(entity, `"github.com/gogf/gf/v2/os/gtime"`), true)
		t.Assert(gstr.Contains(entity, "type TableUser struct"), true)
		t.Assert(gstr.Contains(entity, "`json:\"id\" orm:\"id\"`"), true)
		t.Assert(gstr.Contains(entity, "`json:\"createdAt\" orm:\"created_at\"`"), true)
		t.Assert(gstr.Contains(entity, "CreatedAt *gtime.Time"), true)
		// Fields are generated in column order.
		t.Assert(
			gstr.Contains(entity, "Id ") &&
				gstr.Contains(entity, "Passport") &&
				gstr.Contains(entity, "CreatedAt") &&
				findIndex(entity, "Id ") < findIndex(entity, "Passport") &&
				findIndex(entity, "Passport") < findIndex(entity, "CreatedAt"),
			true,
		)

		dao := p.readOutput("internal/dao/table_user.gen.go")
		t.Assert(gstr.Contains(dao, `"example.com/demo/internal/dao/internal"`), true)
		t.Assert(gstr.Contains(dao, "Create("), false)

		daoInternal := p.readOutput("internal/dao/internal/table_user.gen.go")
		t.Assert(gstr.Contains(daoInternal, `"table_user"`), true)
		t.Assert(gstr.Contains(daoInternal, `"default"`), true)
		t.Assert(gstr.Contains(daoInternal, "handlers []gdb.ModelHandler"), true)
		t.Assert(gstr.Contains(daoInternal, "NewTableUserDao(handlers ...gdb.ModelHandler)"), true)
		t.Assert(gstr.Contains(daoInternal, "for _, handler := range dao.handlers"), true)

		do := p.readOutput("internal/model/do/table_user.gen.go")
		t.Assert(gstr.Contains(do, "orm:\"table:table_user, do:true\""), true)
		t.Assert(gstr.Contains(do, "`orm:\"id\"`"), true)
		t.Assert(gstr.Contains(do, "`orm:\"created_at\"`"), true)
		t.Assert(gstr.Contains(do, "json:"), false)
		t.Assert(gfile.Exists(filepath.Join(p.path, "internal", "dao", "table_user.custom.go")), false)
	})
}

func Test_Gen_Tpl_TemplateOverride(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		p := newTplTestProject(t, true, tplTestCreateUserSql)
		defer p.close()

		// A user template with the same relative path overrides the builtin template.
		p.putTemplate(
			"model/entity/{{.table.Name}}.gen.tpl",
			"package entity\n\ntype {{.table.NameCaseCamel}}Custom struct{}\n",
		)
		// An extra user template is added to the template set.
		p.putTemplate(
			"docs/{{.table.Name}}.gen.tpl",
			"package docs\n\n// table {{.table.Name}} has {{len .table.Fields}} fields\n",
		)
		// A template at the template root outputs to the output root.
		p.putTemplate("{{.table.Name}}_root.tpl", "package root\n")

		err := p.gen(CGenTplInput{Tables: "table_user"})
		t.AssertNil(err)

		entity := p.readOutput("internal/model/entity/table_user.gen.go")
		t.Assert(gstr.Contains(entity, "TableUserCustom"), true)
		docs := p.readOutput("internal/docs/table_user.gen.go")
		t.Assert(gstr.Contains(docs, "table table_user has 3 fields"), true)
		t.Assert(gfile.Exists(filepath.Join(p.path, "internal", "table_user_root.go")), true)
		// The other builtin templates are still used.
		do := p.readOutput("internal/model/do/table_user.gen.go")
		t.Assert(gstr.Contains(do, "type TableUser struct"), true)
	})
}

func Test_Gen_Tpl_Sharding(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		p := newTplTestProject(t, true,
			fmt.Sprintf(tplTestCreateShardUsersSql, "0001"),
			fmt.Sprintf(tplTestCreateShardUsersSql, "0002"),
			tplTestCreateLogSql,
		)
		defer p.close()

		err := p.gen(CGenTplInput{ShardingPattern: []string{"users_?"}})
		t.AssertNil(err)

		files, err := gfile.ScanDir(p.path, "*.gen.go", true)
		t.AssertNil(err)
		t.Assert(len(files), 8)
		t.Assert(gfile.Exists(filepath.Join(p.path, "internal", "dao", "users.gen.go")), true)
		t.Assert(gfile.Exists(filepath.Join(p.path, "internal", "dao", "users.custom.go")), true)
		t.Assert(gfile.Exists(filepath.Join(p.path, "internal", "dao", "users_0001.gen.go")), false)
		t.Assert(gfile.Exists(filepath.Join(p.path, "internal", "dao", "log.custom.go")), false)

		dao := p.readOutput("internal/dao/users.gen.go")
		t.Assert(gstr.Contains(dao, "internal.NewUsersDao(usersModelHandlers()...)"), true)
		daoLog := p.readOutput("internal/dao/log.gen.go")
		t.Assert(gstr.Contains(daoLog, "internal.NewLogDao()"), true)
		t.Assert(gstr.Contains(daoLog, "ModelHandlers"), false)

		custom := p.readOutput("internal/dao/users.custom.go")
		t.Assert(gstr.Contains(custom, "func usersModelHandlers() []gdb.ModelHandler"), true)
		t.Assert(gstr.Contains(custom, "func usersShardingHandler(m *gdb.Model) *gdb.Model"), true)
		t.Assert(gstr.Contains(custom, `Prefix: "users_"`), true)
		t.Assert(gstr.Contains(custom, "[]gdb.ModelHandler{usersShardingHandler}"), true)

		entity := p.readOutput("internal/model/entity/users.gen.go")
		t.Assert(gstr.Contains(entity, "type Users struct"), true)
		daoInternal := p.readOutput("internal/dao/internal/users.gen.go")
		t.Assert(gstr.Contains(daoInternal, `"users"`), true)
		t.Assert(gstr.Contains(daoInternal, "users_0001"), false)

		// The custom file is generated once and never overwritten.
		customPath := filepath.Join(p.path, "internal", "dao", "users.custom.go")
		t.AssertNil(gfile.PutContents(customPath, "package dao\n\n// custom marker\n"))
		err = p.gen(CGenTplInput{ShardingPattern: []string{"users_?"}})
		t.AssertNil(err)
		t.Assert(gfile.GetContents(customPath), "package dao\n\n// custom marker\n")
	})
	gtest.C(t, func(t *gtest.T) {
		// Without sharding pattern, physical tables are generated as normal tables.
		p := newTplTestProject(t, true,
			fmt.Sprintf(tplTestCreateShardUsersSql, "0001"),
			fmt.Sprintf(tplTestCreateShardUsersSql, "0002"),
		)
		defer p.close()

		err := p.gen(CGenTplInput{Tables: "users_0001"})
		t.AssertNil(err)
		t.Assert(gfile.Exists(filepath.Join(p.path, "internal", "dao", "users_0001.gen.go")), true)
		t.Assert(gfile.Exists(filepath.Join(p.path, "internal", "dao", "users_0001.custom.go")), false)
	})
}

func Test_Gen_Tpl_NoPrimaryKey(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		p := newTplTestProject(t, true, tplTestCreateLogSql)
		defer p.close()

		err := p.gen(CGenTplInput{Tables: "log"})
		t.AssertNil(err)

		dao := p.readOutput("internal/dao/log.gen.go")
		t.Assert(gstr.Contains(dao, "logDao"), true)
		t.Assert(gstr.Contains(dao, "Create("), false)
		daoInternal := p.readOutput("internal/dao/internal/log.gen.go")
		t.Assert(gstr.Contains(daoInternal, "NewLogDao(handlers ...gdb.ModelHandler)"), true)
	})
}

func Test_Gen_Tpl_MultiTables(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		p := newTplTestProject(t, true, tplTestCreateUserSql, tplTestCreateLogSql)
		defer p.close()

		err := p.gen(CGenTplInput{})
		t.AssertNil(err)

		files, err := gfile.ScanDir(p.path, "*.gen.go", true)
		t.AssertNil(err)
		t.Assert(len(files), 8)
		t.Assert(gfile.Exists(filepath.Join(p.path, "internal", "model", "entity", "table_user.gen.go")), true)
		t.Assert(gfile.Exists(filepath.Join(p.path, "internal", "model", "entity", "log.gen.go")), true)
	})
}

func Test_Gen_Tpl_NoTablesMatched(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		p := newTplTestProject(t, true, tplTestCreateUserSql)
		defer p.close()

		err := p.gen(CGenTplInput{Tables: "not_exist"})
		t.AssertNE(err, nil)
		t.Assert(gstr.Contains(err.Error(), "no tables matched"), true)
	})
}

func Test_Gen_Tpl_ImportPrefixNotDetected(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		p := newTplTestProject(t, false, tplTestCreateUserSql)
		defer p.close()

		// The output directory is far outside of any go module.
		err := p.gen(CGenTplInput{
			Path:   "../../../../../tpl_out_" + guid.S(),
			Tables: "table_user",
		})
		t.AssertNE(err, nil)
		t.Assert(gstr.Contains(err.Error(), "importPrefix is not set"), true)
	})
}

func Test_Gen_Tpl_ExplicitImportPrefix(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		p := newTplTestProject(t, false, tplTestCreateUserSql)
		defer p.close()

		err := p.gen(CGenTplInput{
			Tables:       "table_user",
			ImportPrefix: `example.com/custom\internal\`,
		})
		t.AssertNil(err)
		dao := p.readOutput("internal/dao/table_user.gen.go")
		t.Assert(gstr.Contains(dao, `"example.com/custom/internal/dao/internal"`), true)
	})
}

// Test_Gen_Tpl_ColumnCollision verifies that generated field names are unique.
func Test_Gen_Tpl_ColumnCollision(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		p := newTplTestProject(t, true, "CREATE TABLE users (user_id INTEGER, userId TEXT)")
		defer p.close()
		err := p.gen(CGenTplInput{})
		t.AssertNE(err, nil)
		for _, name := range []string{"user_id", "userId", "UserId"} {
			t.Assert(gstr.Contains(err.Error(), name), true)
		}
		t.Assert(gfile.Exists(filepath.Join(p.path, "internal", "dao", "users.gen.go")), false)
	})
}

func Test_Gen_Tpl_TemplateErrors(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		// Invalid generated file name.
		p := newTplTestProject(t, true, tplTestCreateUserSql)
		p.putTemplate("docs/{{`..`}}.tpl", "package docs\n")
		err := p.gen(CGenTplInput{Tables: "table_user"})
		t.AssertNE(err, nil)
		t.Assert(gstr.Contains(err.Error(), "invalid generated file name"), true)
		p.close()

		// Empty generated file name.
		p = newTplTestProject(t, true, tplTestCreateUserSql)
		p.putTemplate("docs/{{``}}.tpl", "package docs\n")
		err = p.gen(CGenTplInput{Tables: "table_user"})
		t.AssertNE(err, nil)
		t.Assert(gstr.Contains(err.Error(), "invalid generated file name"), true)
		p.close()

		// Invalid template file name expression.
		p = newTplTestProject(t, true, tplTestCreateUserSql)
		p.putTemplate("docs/{{.table.Missing}}.gen.tpl", "package docs\n")
		err = p.gen(CGenTplInput{Tables: "table_user"})
		t.AssertNE(err, nil)
		t.Assert(gstr.Contains(err.Error(), "parsing file name of template"), true)
		p.close()

		// Invalid template content.
		p = newTplTestProject(t, true, tplTestCreateUserSql)
		p.putTemplate("docs/{{.table.Name}}.gen.tpl", "package docs\n{{if}}")
		err = p.gen(CGenTplInput{Tables: "table_user"})
		t.AssertNE(err, nil)
		t.Assert(gstr.Contains(err.Error(), "parsing template"), true)
		p.close()

		// Invalid Go in a later template must not publish earlier files.
		p = newTplTestProject(t, true, tplTestCreateUserSql)
		p.putTemplate("zz/broken.tpl", "package broken\nfunc incomplete(")
		err = p.gen(CGenTplInput{Tables: "table_user"})
		t.AssertNE(err, nil)
		t.Assert(gstr.Contains(err.Error(), "broken.go"), true)
		t.Assert(gfile.Exists(filepath.Join(p.path, "internal", "dao")), false)
		p.close()

		// Duplicate output file path.
		p = newTplTestProject(t, true, tplTestCreateUserSql, tplTestCreateLogSql)
		p.putTemplate("docs/fixed.tpl", "package docs\n")
		existing := filepath.Join(p.path, "internal", "docs", "fixed.go")
		t.AssertNil(gfile.PutContents(existing, "package docs // handwritten\n"))
		err = p.gen(CGenTplInput{})
		t.AssertNE(err, nil)
		t.Assert(gstr.Contains(err.Error(), "duplicate output file"), true)
		t.Assert(gfile.GetContents(existing), "package docs // handwritten\n")
		t.Assert(gfile.Exists(filepath.Join(p.path, "internal", "dao")), false)
		// A single target must also leave handwritten content alone.
		err = p.gen(CGenTplInput{Tables: "log"})
		t.AssertNE(err, nil)
		t.Assert(gstr.Contains(err.Error(), "handwritten"), true)
		t.Assert(gfile.GetContents(existing), "package docs // handwritten\n")
		t.Assert(gfile.Exists(filepath.Join(p.path, "internal", "dao")), false)
		p.close()
	})
}

func Test_Gen_Tpl_Init(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		projPath := gfile.Temp(guid.S())
		t.AssertNil(gfile.Mkdir(projPath))
		defer func() {
			t.AssertNil(gfile.Remove(projPath))
		}()

		origWd := gfile.Pwd()
		defer func() {
			t.AssertNil(gfile.Chdir(origWd))
		}()
		t.AssertNil(gfile.Chdir(projPath))

		_, err := CGenTpl{}.Init(context.Background(), CGenTplInitInput{})
		t.AssertNil(err)

		expected := []string{
			"hack/template/dao/internal/{{.table.Name}}.gen.tpl",
			"hack/template/dao/{{.table.Name}}.custom.tpl",
			"hack/template/dao/{{.table.Name}}.gen.tpl",
			"hack/template/model/do/{{.table.Name}}.gen.tpl",
			"hack/template/model/entity/{{.table.Name}}.gen.tpl",
		}
		for _, relativePath := range expected {
			t.Assert(gfile.Exists(filepath.Join(projPath, filepath.FromSlash(relativePath))), true)
		}

		// Existing template files are not overwritten.
		customPath := filepath.Join(projPath, filepath.FromSlash(expected[0]))
		t.AssertNil(gfile.PutContents(customPath, "custom"))
		_, err = CGenTpl{}.Init(context.Background(), CGenTplInitInput{})
		t.AssertNil(err)
		t.Assert(gfile.GetContents(customPath), "custom")

		// Templates under hack/template are discovered after init.
		templates, err := loadTplTemplates()
		t.AssertNil(err)
		t.Assert(len(templates), 5)
	})
}

func Test_Gen_Tpl_PromptInitTemplates(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		// Answer yes: the builtin templates are written to hack/template.
		p := newTplTestProject(t, true, tplTestCreateUserSql)
		defer p.close()
		p.setStdin("y\n")
		err := p.gen(CGenTplInput{Tables: "table_user"})
		t.AssertNil(err)
		t.Assert(gfile.Exists(filepath.Join(p.path, "hack", "template", "model", "entity", "{{.table.Name}}.gen.tpl")), true)
		files, err := gfile.ScanDir(p.path, "*.tpl", true)
		t.AssertNil(err)
		t.Assert(len(files), 5)
		files, err = gfile.ScanDir(p.path, "*.gen.go", true)
		t.AssertNil(err)
		t.Assert(len(files), 4)
	})
	gtest.C(t, func(t *gtest.T) {
		// Answer yes with an existing empty hack/template directory.
		p := newTplTestProject(t, true, tplTestCreateUserSql)
		defer p.close()
		t.AssertNil(gfile.Mkdir(filepath.Join(p.path, "hack", "template")))
		p.setStdin("y\n")
		err := p.gen(CGenTplInput{Tables: "table_user"})
		t.AssertNil(err)
		files, err := gfile.ScanDir(p.path, "*.tpl", true)
		t.AssertNil(err)
		t.Assert(len(files), 5)
	})
	gtest.C(t, func(t *gtest.T) {
		// Answer no: nothing is written, the builtin templates are used.
		p := newTplTestProject(t, true, tplTestCreateUserSql)
		defer p.close()
		p.setStdin("n\n")
		err := p.gen(CGenTplInput{Tables: "table_user"})
		t.AssertNil(err)
		t.Assert(gfile.Exists(filepath.Join(p.path, "hack")), false)
		files, err := gfile.ScanDir(p.path, "*.gen.go", true)
		t.AssertNil(err)
		t.Assert(len(files), 4)
	})
	gtest.C(t, func(t *gtest.T) {
		// Empty input (EOF) is treated as no.
		p := newTplTestProject(t, true, tplTestCreateUserSql)
		defer p.close()
		err := p.gen(CGenTplInput{Tables: "table_user"})
		t.AssertNil(err)
		t.Assert(gfile.Exists(filepath.Join(p.path, "hack")), false)
	})
}

func Test_Gen_Tpl_PromptInitTemplatesAllYes(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		p := newTplTestProject(t, true, tplTestCreateUserSql)
		defer p.close()
		t.Setenv(allyes.EnvName, "1")
		err := p.gen(CGenTplInput{Tables: "table_user"})
		t.AssertNil(err)
		t.Assert(gfile.Exists(filepath.Join(p.path, "hack", "template", "model", "entity", "{{.table.Name}}.gen.tpl")), true)
	})
}

func findIndex(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
