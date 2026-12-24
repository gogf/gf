// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// Package gentpl implements the "gf gen tpl" command, which generates go files
// from database table metadata and templates. Templates are read from the
// <hack>/template directory when present, otherwise the embedded builtin
// templates are used.
package gentpl

import (
	"context"
	"path/filepath"
	"strings"

	"golang.org/x/mod/modfile"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/text/gstr"
	"github.com/gogf/gf/v2/util/gtag"

	"github.com/gogf/gf/cmd/gf/v2/internal/utility/mlog"
	"github.com/gogf/gf/cmd/gf/v2/internal/utility/utils"
)

type (
	// CGenTpl is the command object for `gf gen tpl` and its subcommands.
	CGenTpl struct {
		g.Meta `name:"tpl"`
	}
	// CGenTplInput is the input for `gf gen tpl`.
	CGenTplInput struct {
		g.Meta          `name:"tpl" config:"{CGenTplConfig}" brief:"{CGenTplBrief}" eg:"{CGenTplEg}"`
		Path            string   `name:"path"         short:"p" brief:"{CGenTplBriefPath}"         d:"internal"`
		Link            string   `name:"link"         short:"l" brief:"{CGenTplBriefLink}"`
		Group           string   `name:"group"        short:"g" brief:"{CGenTplBriefGroup}"        d:"default"`
		Tables          string   `name:"tables"          short:"t"  brief:"{CGenTplBriefTables}"`
		TablesEx        string   `name:"tablesEx"        short:"x"  brief:"{CGenTplBriefTablesEx}"`
		ShardingPattern []string `name:"shardingPattern" short:"sp" brief:"{CGenTplBriefShardingPattern}"`
		ImportPrefix    string   `name:"importPrefix"    short:"i"  brief:"{CGenTplBriefImportPrefix}"`
	}
	// CGenTplOutput is the output for `gf gen tpl`.
	CGenTplOutput struct{}
)

const (
	CGenTplConfig = `gfcli.gen.tpl`
	CGenTplBrief  = `generate go files from database tables and templates`
	CGenTplEg     = `
gf gen tpl -l "mysql:root:12345678@tcp(127.0.0.1:3306)/test"
gf gen tpl -l "mysql:root:12345678@tcp(127.0.0.1:3306)/test" -t user,user_detail
gf gen tpl init
`
	CGenTplBriefPath            = `output directory path for generated go files`
	CGenTplBriefLink            = `database configuration, the same as the ORM configuration of GoFrame`
	CGenTplBriefGroup           = `database configuration group name`
	CGenTplBriefTables          = `generate files only for given tables, multiple table names separated with ','`
	CGenTplBriefTablesEx        = `generate files excluding given tables, multiple table names separated with ','`
	CGenTplBriefShardingPattern = `sharding pattern for table name, e.g. "users_?" will merge tables "users_001,users_002,..." into "users"`
	CGenTplBriefImportPrefix    = `import path of the output directory, it is detected from go.mod in default`
)

func init() {
	gtag.Sets(g.MapStrStr{
		`CGenTplConfig`:               CGenTplConfig,
		`CGenTplBrief`:                CGenTplBrief,
		`CGenTplEg`:                   CGenTplEg,
		`CGenTplBriefPath`:            CGenTplBriefPath,
		`CGenTplBriefLink`:            CGenTplBriefLink,
		`CGenTplBriefGroup`:           CGenTplBriefGroup,
		`CGenTplBriefTables`:          CGenTplBriefTables,
		`CGenTplBriefTablesEx`:        CGenTplBriefTablesEx,
		`CGenTplBriefShardingPattern`: CGenTplBriefShardingPattern,
		`CGenTplBriefImportPrefix`:    CGenTplBriefImportPrefix,
	})
}

// Tpl generates go files for tables with the effective templates.
func (c CGenTpl) Tpl(ctx context.Context, in CGenTplInput) (out *CGenTplOutput, err error) {
	db, err := openTplDB(in)
	if err != nil {
		return nil, err
	}
	importPrefix := gstr.TrimRight(gstr.Replace(in.ImportPrefix, `\`, `/`), `/`)
	if importPrefix == "" {
		goModPath := utils.GetModPath()
		if importPrefix = tplImportPrefixFromGoMod(goModPath, gfile.Abs(in.Path)); importPrefix == "" {
			return nil, gerror.New(`importPrefix is not set and there is no go.mod to detect it`)
		}
	}
	tables, err := loadTplTables(ctx, db, in, importPrefix)
	if err != nil {
		return nil, err
	}
	if err = promptInitTplTemplates(); err != nil {
		return nil, err
	}
	templates, err := loadTplTemplates()
	if err != nil {
		return nil, err
	}
	generatedFiles, err := generateTplFiles(ctx, in.Path, importPrefix, tables, templates)
	if err != nil {
		return nil, err
	}
	for _, generatedFile := range generatedFiles {
		utils.GoFmt(generatedFile)
	}
	mlog.Print("done!")
	return &CGenTplOutput{}, nil
}

// tplImportPrefixFromGoMod calculates the import path of the output directory
// by the given go.mod file path, it returns empty if the output directory is not in the module.
func tplImportPrefixFromGoMod(goModPath, outputPath string) string {
	if goModPath == "" {
		return ""
	}
	mod, err := modfile.Parse(goModPath, gfile.GetBytes(goModPath), nil)
	if err != nil || mod.Module == nil {
		return ""
	}
	relPath, err := filepath.Rel(gfile.Dir(goModPath), outputPath)
	if err != nil || strings.HasPrefix(filepath.ToSlash(relPath), "../") || relPath == ".." {
		return ""
	}
	importPrefix := mod.Module.Mod.Path
	if relPath != "." {
		importPrefix += "/" + filepath.ToSlash(relPath)
	}
	return importPrefix
}

// openTplDB creates and returns the database instance for reading table metadata.
func openTplDB(in CGenTplInput) (db gdb.DB, err error) {
	if in.Link != "" {
		groupName := gtime.TimestampNanoStr()
		if err := gdb.AddConfigNode(groupName, gdb.ConfigNode{Link: in.Link}); err != nil {
			return nil, gerror.Wrapf(err, `database configuration failed`)
		}
		db, err := gdb.Instance(groupName)
		if err != nil {
			return nil, gerror.Wrapf(err, `database initialization failed`)
		}
		return db, nil
	}
	// g.DB panics when no database configuration is available,
	// convert the panic to an error so the command exits with a normal failure.
	defer func() {
		if exception := recover(); exception != nil {
			db = nil
			err = gerror.Newf(`database initialization failed, please check the database configuration: %v`, exception)
		}
	}()
	if db = g.DB(in.Group); db == nil {
		return nil, gerror.New(`database initialization failed, please check the database configuration`)
	}
	return db, nil
}
