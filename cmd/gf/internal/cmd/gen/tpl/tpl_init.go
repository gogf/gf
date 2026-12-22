// This file implements the `gf gen tpl init` command for writing built-in templates.

package tpl

import (
	"context"
	"embed"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/util/gtag"

	"github.com/gogf/gf/cmd/gf/v2/internal/utility/mlog"
)

const (
	CGenTplInitConfig = `gfcli.gen.tpl.init`
	CGenTplInitUsage  = `gf gen tpl init [OPTION]`
	CGenTplInitBrief  = `initialize built-in template files`
	CGenTplInitEg     = `
gf gen tpl init
gf gen tpl init -tp ./templates
gf gen tpl init -tp ./templates -f
`
	CGenTplInitBriefTplPath = `directory path for template files`
	CGenTplInitBriefForce   = `overwrite existing template files`
)

// defaultTplInitPath is used when tplPath is not provided.
const defaultTplInitPath = "./templates"

// builtinTemplatesFS embeds the default templates written by `gf gen tpl init`.
//
//go:embed templates
var builtinTemplatesFS embed.FS

func init() {
	gtag.Sets(g.MapStrStr{
		`CGenTplInitConfig`:       CGenTplInitConfig,
		`CGenTplInitUsage`:        CGenTplInitUsage,
		`CGenTplInitBrief`:        CGenTplInitBrief,
		`CGenTplInitEg`:           CGenTplInitEg,
		`CGenTplInitBriefTplPath`: CGenTplInitBriefTplPath,
		`CGenTplInitBriefForce`:   CGenTplInitBriefForce,
	})
}

type (
	CGenTplInitInput struct {
		g.Meta  `name:"init" config:"{CGenTplInitConfig}" usage:"{CGenTplInitUsage}" brief:"{CGenTplInitBrief}" eg:"{CGenTplInitEg}"`
		TplPath string `name:"tplPath" short:"tp" brief:"{CGenTplInitBriefTplPath}" d:"./templates"`
		Force   bool   `name:"force"   short:"f"  brief:"{CGenTplInitBriefForce}" orphan:"true"`
	}
	CGenTplInitOutput struct{}
)

// builtinTemplateFile describes one embedded template file.
type builtinTemplateFile struct {
	Path    string
	Content string
}

// Init writes the built-in templates into tplPath, skipping existing files unless Force is set.
func (c CGenTpl) Init(_ context.Context, in CGenTplInitInput) (*CGenTplInitOutput, error) {
	if in.TplPath == "" {
		in.TplPath = defaultTplInitPath
	}
	templates, err := loadBuiltinTemplates()
	if err != nil {
		return nil, err
	}
	for _, template := range templates {
		destPath := filepath.Join(in.TplPath, filepath.FromSlash(template.Path))
		if gfile.Exists(destPath) && !in.Force {
			mlog.Printf("template file already exists, skip: %s", destPath)
			continue
		}
		if err = gfile.PutContents(destPath, template.Content); err != nil {
			return nil, gerror.Wrapf(err, "write template file %s failed", destPath)
		}
		mlog.Printf("generated template file: %s", destPath)
	}
	mlog.Print("template files initialized successfully!")
	return &CGenTplInitOutput{}, nil
}

// loadBuiltinTemplates loads all embedded template files in deterministic walk order.
func loadBuiltinTemplates() ([]builtinTemplateFile, error) {
	var templates []builtinTemplateFile
	err := fs.WalkDir(builtinTemplatesFS, "templates", func(filePath string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		content, readErr := builtinTemplatesFS.ReadFile(filePath)
		if readErr != nil {
			return readErr
		}
		templates = append(templates, builtinTemplateFile{
			Path:    strings.TrimPrefix(filePath, "templates/"),
			Content: string(content),
		})
		return nil
	})
	if err != nil {
		return nil, gerror.Wrapf(err, "load built-in templates failed")
	}
	return templates, nil
}
