// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// Package tpl implements the `gf gen tpl` command for rendering Go source files
// from database table metadata and user-provided templates.
package tpl

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	_ "github.com/gogf/gf/contrib/drivers/clickhouse/v2"
	_ "github.com/gogf/gf/contrib/drivers/mssql/v2"
	_ "github.com/gogf/gf/contrib/drivers/mysql/v2"
	_ "github.com/gogf/gf/contrib/drivers/oracle/v2"
	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	_ "github.com/gogf/gf/contrib/drivers/sqlite/v2"
	"golang.org/x/tools/imports"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/os/gview"
	"github.com/gogf/gf/v2/util/gtag"

	"github.com/gogf/gf/cmd/gf/v2/internal/utility/mlog"
)

const (
	CGenTplConfig = `gfcli.gen.tpl`
	CGenTplUsage  = `gf gen tpl [OPTION]`
	CGenTplBrief  = `automatically generate template files`
	CGenTplEg     = `
gf gen tpl
gf gen tpl -l "mysql:root:12345678@tcp(127.0.0.1:3306)/test"
gf gen tpl -p ./model -g user-center -t user,user_detail,user_login
gf gen tpl -r user_
gf gen tpl -fc CamelLower
gf gen tpl -fp "{{.table.OutputName}}_{{.tpl.Name}}.go"
gf gen tpl init
`
	CGenTplAd = `
CONFIGURATION SUPPORT
    Options are also supported by configuration file.
    It's suggested using configuration file instead of command line arguments making producing.
    The configuration node name is "gfcli.gen.tpl", which also supports multiple databases, for example(config.yaml):
	gfcli:
	  gen:
		tpl:
		- link:     "mysql:root:12345678@tcp(127.0.0.1:3306)/test"
		  tables:   "order,products"
		  jsonCase: "CamelLower"
		- link:   "mysql:root:12345678@tcp(127.0.0.1:3306)/primary"
		  path:   "./my-app"
		  prefix: "primary_"
		  tables: "user, userDetail"
		  typeMapping:
			decimal:
			  type:   decimal.Decimal
			  import: github.com/shopspring/decimal
			numeric:
			  type: string
		  fieldMapping:
			table_name.field_name:
			  type:   decimal.Decimal
			  import: github.com/shopspring/decimal
			  tags:
			    json: "field_name,omitempty"
			    validate: "required"

TEMPLATE FILE NAMING
    A template file name may itself be a Go template expression, for example
    "{{.table.OutputName}}.gen.tpl" generates "table_user.gen.go", while ordinary
    template names keep the default "<output table name>.go" naming.
    fileNamePattern takes precedence over template file name expressions.
`
	CGenTplBriefPath              = `directory path for generated files`
	CGenTplBriefLink              = `database configuration, the same as the ORM configuration of GoFrame`
	CGenTplBriefTables            = `generate models only for given tables, multiple table names separated with ','`
	CGenTplBriefTablesEx          = `generate models excluding given tables, multiple table names separated with ','`
	CGenTplBriefPrefix            = `add prefix for all table of specified link/database tables`
	CGenTplBriefRemovePrefix      = `remove specified prefix of the table, multiple prefix separated with ','`
	CGenTplBriefRemoveFieldPrefix = `remove specified prefix of the field, multiple prefix separated with ','`
	CGenTplBriefStdTime           = `use time.Time from stdlib instead of gtime.Time for generated time/date fields of tables`
	CGenTplBriefWithTime          = `add created time for auto produced go files`
	CGenTplBriefGJsonSupport      = `use gJsonSupport to use *gjson.Json instead of string for generated json fields of tables`
	CGenTplBriefImportPrefix      = `custom import prefix for generated go files`
	CGenTplBriefDaoPath           = `directory path for storing generated dao files under path`
	CGenTplBriefDoPath            = `directory path for storing generated do files under path`
	CGenTplBriefEntityPath        = `directory path for storing generated entity files under path`
	CGenTplBriefOverwriteDao      = `overwrite all dao files both inside/outside internal folder`
	CGenTplBriefModelFile         = `custom file name for storing generated model content`
	CGenTplBriefModelFileForDao   = `custom file name generating model for DAO operations like Where/Data. It's empty in default`
	CGenTplBriefDescriptionTag    = `add comment to description tag for each field`
	CGenTplBriefNoJsonTag         = `no json tag will be added for each field`
	CGenTplBriefNoModelComment    = `no model comment will be added for each field`
	CGenTplBriefClear             = `remove stale files from this template set and configured group (disabled with --link)`
	CGenTplBriefTypeMapping       = `custom local type mapping for generated struct attributes relevant to fields of table`
	CGenTplBriefFieldMapping      = `custom local type mapping for generated struct attributes relevant to specific fields of table`
	CGenTplBriefGroup             = `
specifying the configuration group name of database for generated ORM instance,
it's not necessary and the default value is "default"
`
	CGenTplBriefJsonCase = `
generated json tag case for model struct, cases are as follows:
| Case            | Example            |
|---------------- |--------------------|
| Camel           | AnyKindOfString    |
| CamelLower      | anyKindOfString    | default
| Snake           | any_kind_of_string |
| SnakeScreaming  | ANY_KIND_OF_STRING |
| SnakeFirstUpper | rgb_code_md5       |
| Kebab           | any-kind-of-string |
| KebabScreaming  | ANY-KIND-OF-STRING |
`
	CGenTplBriefTplDaoIndexPath    = `template file path for dao index file`
	CGenTplBriefTplDaoInternalPath = `template file path for dao internal file`
	CGenTplBriefTplDaoDoPathPath   = `template file path for dao do file`
	CGenTplBriefTplDaoEntityPath   = `template file path for dao entity file`
	CGenTplBriefJsonOmitempty      = `add omitempty to all json tags`
	CGenTplBriefJsonOmitemptyAuto  = `automatically add omitempty to json tags for nullable fields`
	CGenTplBriefWithOrmTag         = `add orm tag for entity fields`
	CGenTplBriefFileNameCase       = `
generated file name case for table, cases are as follows:
| Case            | Example            |
|---------------- |--------------------|
| Camel           | AnyKindOfString    |
| CamelLower      | anyKindOfString    |
| Snake           | any_kind_of_string |
| SnakeScreaming  | ANY_KIND_OF_STRING |
| SnakeFirstUpper | RGB_CODE_MD5       |
| Kebab           | any-kind-of-string |
| KebabScreaming  | ANY-KIND-OF-STRING |
By default, the table output name is used unchanged.
`
	CGenTplBriefFileNamePattern = `
custom output file name pattern rendered as a Go template, e.g. "{{.table.OutputName}}_{{.tpl.Name}}.go".
It takes precedence over Go template expressions in template file names like "{{.table.OutputName}}.gen.tpl".
The ".go" suffix is appended automatically when omitted.
Available template data: table, tables, tagInput and tpl (fields: Name, FileName, RelativePath).
`
)

func init() {
	gtag.Sets(g.MapStrStr{
		`CGenTplConfig`:                  CGenTplConfig,
		`CGenTplUsage`:                   CGenTplUsage,
		`CGenTplBrief`:                   CGenTplBrief,
		`CGenTplEg`:                      CGenTplEg,
		`CGenTplAd`:                      CGenTplAd,
		`CGenTplBriefPath`:               CGenTplBriefPath,
		`CGenTplBriefLink`:               CGenTplBriefLink,
		`CGenTplBriefTables`:             CGenTplBriefTables,
		`CGenTplBriefTablesEx`:           CGenTplBriefTablesEx,
		`CGenTplBriefPrefix`:             CGenTplBriefPrefix,
		`CGenTplBriefRemovePrefix`:       CGenTplBriefRemovePrefix,
		`CGenTplBriefRemoveFieldPrefix`:  CGenTplBriefRemoveFieldPrefix,
		`CGenTplBriefStdTime`:            CGenTplBriefStdTime,
		`CGenTplBriefWithTime`:           CGenTplBriefWithTime,
		`CGenTplBriefDaoPath`:            CGenTplBriefDaoPath,
		`CGenTplBriefDoPath`:             CGenTplBriefDoPath,
		`CGenTplBriefEntityPath`:         CGenTplBriefEntityPath,
		`CGenTplBriefGJsonSupport`:       CGenTplBriefGJsonSupport,
		`CGenTplBriefImportPrefix`:       CGenTplBriefImportPrefix,
		`CGenTplBriefOverwriteDao`:       CGenTplBriefOverwriteDao,
		`CGenTplBriefModelFile`:          CGenTplBriefModelFile,
		`CGenTplBriefModelFileForDao`:    CGenTplBriefModelFileForDao,
		`CGenTplBriefDescriptionTag`:     CGenTplBriefDescriptionTag,
		`CGenTplBriefNoJsonTag`:          CGenTplBriefNoJsonTag,
		`CGenTplBriefNoModelComment`:     CGenTplBriefNoModelComment,
		`CGenTplBriefClear`:              CGenTplBriefClear,
		`CGenTplBriefTypeMapping`:        CGenTplBriefTypeMapping,
		`CGenTplBriefFieldMapping`:       CGenTplBriefFieldMapping,
		`CGenTplBriefGroup`:              CGenTplBriefGroup,
		`CGenTplBriefJsonCase`:           CGenTplBriefJsonCase,
		`CGenTplBriefTplDaoIndexPath`:    CGenTplBriefTplDaoIndexPath,
		`CGenTplBriefTplDaoInternalPath`: CGenTplBriefTplDaoInternalPath,
		`CGenTplBriefTplDaoDoPathPath`:   CGenTplBriefTplDaoDoPathPath,
		`CGenTplBriefTplDaoEntityPath`:   CGenTplBriefTplDaoEntityPath,
		`CGenTplBriefJsonOmitempty`:      CGenTplBriefJsonOmitempty,
		`CGenTplBriefJsonOmitemptyAuto`:  CGenTplBriefJsonOmitemptyAuto,
		`CGenTplBriefWithOrmTag`:         CGenTplBriefWithOrmTag,
		`CGenTplBriefFileNameCase`:       CGenTplBriefFileNameCase,
		`CGenTplBriefFileNamePattern`:    CGenTplBriefFileNamePattern,
	})
}

type (
	CGenTpl struct {
		g.Meta `name:"tpl"`
	}
	CGenTplInput struct {
		g.Meta            `name:"tpl" config:"{CGenTplConfig}" usage:"{CGenTplUsage}" brief:"{CGenTplBrief}" eg:"{CGenTplEg}" ad:"{CGenTplAd}"`
		Path              string `name:"path"                short:"p"  brief:"{CGenTplBriefPath}" d:"./output"`
		TplPath           string `name:"tplPath"             short:"tp" brief:"directory path for template files"`
		Link              string `name:"link"                short:"l"  brief:"{CGenTplBriefLink}"`
		Tables            string `name:"tables"              short:"t"  brief:"{CGenTplBriefTables}"`
		TablesEx          string `name:"tablesEx"            short:"x"  brief:"{CGenTplBriefTablesEx}"`
		Group             string `name:"group"               short:"g"  brief:"{CGenTplBriefGroup}" d:"default"`
		Prefix            string `name:"prefix"              short:"f"  brief:"{CGenTplBriefPrefix}"`
		RemovePrefix      string `name:"removePrefix"        short:"r"  brief:"{CGenTplBriefRemovePrefix}"`
		RemoveFieldPrefix string `name:"removeFieldPrefix"   short:"rf" brief:"{CGenTplBriefRemoveFieldPrefix}"`
		JsonCase          string `name:"jsonCase"            short:"j"  brief:"{CGenTplBriefJsonCase}" d:"CamelLower"`
		ImportPrefix      string `name:"importPrefix"        short:"i"  brief:"{CGenTplBriefImportPrefix}"`
		// TableNamePattern filters table names by regular expression.
		TableNamePattern string `name:"tableNamePattern"    short:"tn" brief:"regular expression pattern for filtering table names"`
		// DaoPath            string                         `name:"daoPath"             short:"d"  brief:"{CGenTplBriefDaoPath}" d:"dao"`
		// DoPath             string                         `name:"doPath"              short:"o"  brief:"{CGenTplBriefDoPath}" d:"model/do"`
		// EntityPath         string                         `name:"entityPath"          short:"e"  brief:"{CGenTplBriefEntityPath}" d:"model/entity"`
		// TplDaoIndexPath    string                         `name:"tplDaoIndexPath"     short:"t1" brief:"{CGenTplBriefTplDaoIndexPath}"`
		// TplDaoInternalPath string                         `name:"tplDaoInternalPath"  short:"t2" brief:"{CGenTplBriefTplDaoInternalPath}"`
		// TplDaoDoPath       string                         `name:"tplDaoDoPath"        short:"t3" brief:"{CGenTplBriefTplDaoDoPathPath}"`
		// TplDaoEntityPath   string                         `name:"tplDaoEntityPath"    short:"t4" brief:"{CGenTplBriefTplDaoEntityPath}"`
		StdTime           bool                           `name:"stdTime"             short:"s"  brief:"{CGenTplBriefStdTime}" orphan:"true"`
		WithTime          bool                           `name:"withTime"            short:"w"  brief:"{CGenTplBriefWithTime}" orphan:"true"`
		GJsonSupport      bool                           `name:"gJsonSupport"        short:"n"  brief:"{CGenTplBriefGJsonSupport}" orphan:"true"`
		OverwriteDao      bool                           `name:"overwriteDao"        short:"v"  brief:"{CGenTplBriefOverwriteDao}" orphan:"true"`
		DescriptionTag    bool                           `name:"descriptionTag"      short:"c"  brief:"{CGenTplBriefDescriptionTag}" orphan:"true"`
		NoJsonTag         bool                           `name:"noJsonTag"           short:"k"  brief:"{CGenTplBriefNoJsonTag}" orphan:"true"`
		NoModelComment    bool                           `name:"noModelComment"      short:"m"  brief:"{CGenTplBriefNoModelComment}" orphan:"true"`
		Clear             bool                           `name:"clear"               short:"a"  brief:"{CGenTplBriefClear}" orphan:"true"`
		JsonOmitempty     bool                           `name:"jsonOmitempty"       short:"jo" brief:"{CGenTplBriefJsonOmitempty}" orphan:"true"`
		JsonOmitemptyAuto bool                           `name:"jsonOmitemptyAuto"   short:"ja" brief:"{CGenTplBriefJsonOmitemptyAuto}" orphan:"true"`
		WithOrmTag        bool                           `name:"withOrmTag"          short:"wo" brief:"{CGenTplBriefWithOrmTag}" orphan:"true" d:"true"`
		FileNameCase      string                         `name:"fileNameCase"        short:"fc" brief:"{CGenTplBriefFileNameCase}"`
		FileNamePattern   string                         `name:"fileNamePattern"     short:"fp" brief:"{CGenTplBriefFileNamePattern}"`
		TypeMapping       map[string]CustomAttributeType `name:"typeMapping"         short:"y"  brief:"{CGenTplBriefTypeMapping}"  orphan:"true"`
		FieldMapping      map[string]CustomAttributeType `name:"fieldMapping"        short:"fm" brief:"{CGenTplBriefFieldMapping}" orphan:"true"`
	}
	CGenTplOutput struct{}

	CustomAttributeType struct {
		Type   string            `brief:"custom attribute type name"`
		Import string            `brief:"custom import for this type"`
		Tags   map[string]string `brief:"custom tags for this field, e.g. json, validate, binding"`
	}
)

// mergeTypeMapping merges user-provided type mapping with defaults into a new map
// without mutating the caller-provided map.
func mergeTypeMapping(custom map[string]CustomAttributeType) map[string]CustomAttributeType {
	merged := make(map[string]CustomAttributeType, len(defaultTypeMapping)+len(custom))
	for key, typeMapping := range custom {
		merged[key] = typeMapping
	}
	for key, typeMapping := range defaultTypeMapping {
		if _, ok := merged[key]; !ok {
			merged[key] = typeMapping
		}
	}
	return merged
}

var (
	defaultTypeMapping = map[string]CustomAttributeType{
		"decimal": {
			Type: "float64",
		},
		"money": {
			Type: "float64",
		},
		"numeric": {
			Type: "float64",
		},
		"smallmoney": {
			Type: "float64",
		},
	}
)

type (
	DBFieldTypeName = string
)

// TplObj description
type TplObj struct {
	ctx        context.Context
	in         CGenTplInput
	db         gdb.DB
	TplPathAbs string
}

// TemplateFile describes the current template file available in template data as `tpl`.
type TemplateFile struct {
	Name         string // Template file name without extension, e.g. "controller".
	FileName     string // Template file base name with extension, e.g. "controller.tpl".
	RelativePath string // Template directory relative to tplPath, slash-separated.
}

// NewTpl description
//
// createTime: 2025-01-25 16:36:43
func NewTpl(ctx context.Context, in CGenTplInput) (*TplObj, error) {
	db, err := in.GetDB()
	if err != nil {
		return nil, err
	}
	return &TplObj{
		ctx:        ctx,
		in:         in,
		db:         db,
		TplPathAbs: gfile.Abs(in.TplPath),
	}, nil
}

func (t *TplObj) ShowParams() {
	mlog.Debug("tplPath:", t.in.TplPath)
	mlog.Debug("output:", t.in.Path)
}

// GetTplFileList description
//
// createTime: 2025-01-25 16:43:06
func (t *TplObj) GetTplFileList() ([]string, error) {
	tplList, err := gfile.ScanDirFile(t.TplPathAbs, "*.tpl", true)
	if err != nil {
		return nil, err
	}
	return tplList, nil
}

func (c CGenTpl) Tpl(ctx context.Context, in CGenTplInput) (out *CGenTplOutput, err error) {
	if in.TplPath == "" {
		return nil, gerror.New("tplPath is required")
	}

	in.TypeMapping = mergeTypeMapping(in.TypeMapping)

	// Create output directory
	if !gfile.Exists(in.Path) {
		if err := gfile.Mkdir(in.Path); err != nil {
			return nil, gerror.Wrapf(err, "create output directory failed")
		}
	}

	tplObj, err := NewTpl(ctx, in)
	if err != nil {
		return nil, err
	}

	tplList, err := tplObj.GetTplFileList()
	if err != nil {
		return nil, gerror.Wrapf(err, "scan template files failed")
	}

	tables, err := tplObj.GetTables()
	if err != nil {
		return nil, err
	}
	templateDir, err := filepath.Rel(gfile.Abs(in.Path), tplObj.TplPathAbs)
	if err != nil {
		return nil, err
	}
	var (
		view           = gview.New()
		generatedFiles = make(map[string]string)
		contents       = make(map[string]string)
		// Keep direct output separate without storing connection details.
		prefix  = "// Code generated by gf gen tpl from " + strconv.Quote(filepath.ToSlash(templateDir))
		headers = make(map[string]bool)
	)
	if in.Link == "" {
		prefix += " for group " + strconv.Quote(in.Group) + " "
	} else {
		prefix += " for direct input "
	}

	for _, table := range tables {
		header := prefix + strconv.Quote(table.Name) + ". DO NOT EDIT."
		headers[header] = true
		// Create tag input for this table
		tagInput := TagBuildInput{
			NoJsonTag:         in.NoJsonTag,
			JsonOmitempty:     in.JsonOmitempty,
			JsonOmitemptyAuto: in.JsonOmitemptyAuto,
			WithOrmTag:        in.WithOrmTag,
			DescriptionTag:    in.DescriptionTag,
		}

		for _, tplFile := range tplList {
			mlog.Print("generating template file:", tplFile)
			relativePath := strings.TrimPrefix(gfile.Dir(tplFile), tplObj.TplPathAbs)
			relativePath = strings.TrimPrefix(relativePath, string(os.PathSeparator))
			table.PackageName = filepath.ToSlash(filepath.Join(in.ImportPrefix, relativePath))
			tplInfo := TemplateFile{
				Name:         strings.TrimSuffix(gfile.Basename(tplFile), gfile.Ext(tplFile)),
				FileName:     gfile.Basename(tplFile),
				RelativePath: filepath.ToSlash(relativePath),
			}
			tplData := g.Map{
				"table":    table,
				"tables":   tables,
				"tagInput": tagInput,
				"tpl":      tplInfo,
			}
			fileName, err := tplObj.renderFileName(ctx, view, table, tplData, tplInfo)
			if err != nil {
				return nil, err
			}
			filePath := filepath.Join(relativePath, fileName)
			outputKey := filepath.ToSlash(filepath.Clean(filePath))
			source := table.Name + "/" + tplInfo.FileName
			if existingSource, ok := generatedFiles[outputKey]; ok {
				return nil, gerror.Newf(
					"duplicate output file path %q generated by %s conflicts with %s",
					outputKey, source, existingSource,
				)
			}
			generatedFiles[outputKey] = source
			mlog.Print("generating table filePath:", filePath)

			res, err := view.Parse(ctx, tplFile, tplData)
			if err != nil {
				return nil, gerror.Wrapf(err, "parse template file %s failed", tplFile)
			}

			// Check the known marker, never a first line chosen by the formatter.
			target := filepath.Join(in.Path, filePath)
			data, readErr := os.ReadFile(target)
			if readErr != nil && !os.IsNotExist(readErr) {
				return nil, readErr
			}
			if readErr == nil && !strings.HasPrefix(string(data), header+"\n") {
				return nil, gerror.Newf("refusing to overwrite unrelated file %q", target)
			}
			// Format first so build constraints cannot displace the marker.
			formatted, formatErr := imports.Process(target, []byte(res), nil)
			if formatErr != nil {
				return nil, gerror.Wrapf(formatErr, "format generated file %s failed", filePath)
			}
			contents[filePath] = header + "\n\n" + string(formatted)
		}
	}

	// Publish only after every template and destination passed validation.
	for file, content := range contents {
		if err = tplObj.SaveFile(ctx, file, content); err != nil {
			return nil, gerror.Wrapf(err, "save generated file %s failed", file)
		}
	}
	// Direct connections can share a group and table names, so never prune their other paths.
	if in.Clear && in.Link == "" && len(contents) > 0 {
		allTables := in.Tables == "" && in.TablesEx == "" && in.TableNamePattern == ""
		err = filepath.WalkDir(in.Path, func(file string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil || !entry.Type().IsRegular() || filepath.Ext(file) != ".go" {
				return walkErr
			}
			rel, relErr := filepath.Rel(in.Path, file)
			if relErr != nil || contents[rel] != "" {
				return relErr
			}
			data, readErr := os.ReadFile(file)
			if readErr != nil {
				return readErr
			}
			header, _, _ := strings.Cut(string(data), "\n")
			if headers[header] || (allTables && strings.HasPrefix(header, prefix) && strings.HasSuffix(header, ". DO NOT EDIT.")) {
				return os.Remove(file)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}

	mlog.Print("template files generated successfully!")
	return &CGenTplOutput{}, nil
}

// renderFileName resolves the output file name for a table and template.
// The priority is: fileNamePattern, then Go template expression in the template
// file name, and finally the default table file name based on fileNameCase.
func (t *TplObj) renderFileName(ctx context.Context, view *gview.View, table *Table, tplData g.Map, tplInfo TemplateFile) (string, error) {
	if t.in.FileNamePattern != "" {
		return renderOutputFileName(ctx, view, t.in.FileNamePattern, tplData, tplInfo.FileName, "fileNamePattern")
	}
	if isFileNameTemplate(tplInfo.Name) {
		return renderOutputFileName(ctx, view, tplInfo.Name, tplData, tplInfo.FileName, "template file name")
	}
	return table.FileName(), nil
}

// isFileNameTemplate checks whether the template base name declares a Go template
// expression for generating the output file name.
func isFileNameTemplate(name string) bool {
	return strings.Contains(name, "{{") || strings.Contains(name, "}}")
}

// renderOutputFileName renders a file name template and validates the result.
// The ".go" suffix is appended automatically when omitted.
func renderOutputFileName(
	ctx context.Context, view *gview.View, pattern string, tplData g.Map, templateName, sourceName string,
) (string, error) {
	rendered, err := view.ParseContent(ctx, pattern, tplData)
	if err != nil {
		return "", gerror.Wrapf(err, "parse %s failed", sourceName)
	}
	fileName := strings.TrimSpace(rendered)
	if fileName == "" {
		return "", gerror.Newf("generated file name is empty for template %s", templateName)
	}
	if strings.ContainsAny(fileName, `/\`) || fileName == "." || fileName == ".." {
		return "", gerror.Newf("invalid generated file name %q for template %s", fileName, templateName)
	}
	if !strings.HasSuffix(fileName, ".go") {
		fileName += ".go"
	}
	return fileName, nil
}

// SaveFile description
//
// createTime: 2025-01-25 17:05:25
func (t *TplObj) SaveFile(ctx context.Context, path, content string) error {
	mlog.Print("saving file:", path)
	path = filepath.Join(t.in.Path, path)
	path = filepath.FromSlash(path)
	if err := gfile.PutContents(path, content); err != nil {
		return err
	}
	return nil
}

// GetDB description
//
// createTime: 2025-01-24 16:58:46
func (in CGenTplInput) GetDB() (db gdb.DB, err error) {
	// It uses user passed database configuration.
	if in.Link != "" {
		var tempGroup = gtime.TimestampNanoStr()
		if err = gdb.AddConfigNode(tempGroup, gdb.ConfigNode{
			Link: in.Link,
		}); err != nil {
			return nil, gerror.Wrapf(err, `add database config node failed`)
		}
		if db, err = gdb.Instance(tempGroup); err != nil {
			return nil, gerror.Wrapf(err, `database initialization failed`)
		}
	} else {
		db = g.DB(in.Group)
	}
	if db == nil {
		return nil, gerror.New(`database initialization failed, may be invalid database configuration`)
	}
	return
}
