// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file implements the `gf gen tpl init` command, which writes the
// embedded builtin templates to the `<hack>/template` directory.

package gentpl

import (
	"context"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcmd"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/util/gtag"

	"github.com/gogf/gf/cmd/gf/v2/internal/utility/allyes"
	"github.com/gogf/gf/cmd/gf/v2/internal/utility/mlog"
)

type (
	// CGenTplInitInput is the input for `gf gen tpl init`.
	CGenTplInitInput struct {
		g.Meta `name:"init" brief:"{CGenTplInitBrief}" eg:"{CGenTplInitEg}"`
	}
	// CGenTplInitOutput is the output for `gf gen tpl init`.
	CGenTplInitOutput struct{}
)

const (
	CGenTplInitBrief = `write the builtin templates to the hack/template directory`
	CGenTplInitEg    = `
gf gen tpl init
`
)

func init() {
	gtag.Sets(g.MapStrStr{
		`CGenTplInitBrief`: CGenTplInitBrief,
		`CGenTplInitEg`:    CGenTplInitEg,
	})
}

// Init writes the builtin templates to the `<hack>/template` directory,
// template files that already exist are skipped.
func (c CGenTpl) Init(_ context.Context, in CGenTplInitInput) (out *CGenTplInitOutput, err error) {
	userTemplateDir, _ := tplUserTemplateDir()
	if err = writeBuiltinTplTemplates(userTemplateDir); err != nil {
		return nil, err
	}
	mlog.Print("done!")
	return &CGenTplInitOutput{}, nil
}

// promptInitTplTemplates asks to write the builtin templates to the user template
// directory when there is no template file there. Any answer other than "y" keeps
// the builtin templates only, which also covers the non-interactive input case.
func promptInitTplTemplates() error {
	userTemplateDir, _ := tplUserTemplateDir()
	if gfile.IsDir(userTemplateDir) {
		templateFiles, err := gfile.ScanDirFile(userTemplateDir, "*"+tplFileExt, true)
		if err != nil {
			return err
		}
		if len(templateFiles) > 0 {
			return nil
		}
	}
	if !allyes.Check() {
		answer := gcmd.Scanf(
			`no templates found under "hack/template", generate the builtin templates there for customization? [y/n]: `,
		)
		if !strings.EqualFold(answer, "y") {
			mlog.Print(`using the builtin templates, run "gf gen tpl init" if you want to customize them`)
			return nil
		}
	}
	return writeBuiltinTplTemplates(userTemplateDir)
}

// writeBuiltinTplTemplates writes the embedded builtin templates to the given directory,
// template files that already exist are skipped.
func writeBuiltinTplTemplates(userTemplateDir string) error {
	templates, err := loadBuiltinTemplates()
	if err != nil {
		return err
	}
	relativePaths := make([]string, 0, len(templates))
	for relativePath := range templates {
		relativePaths = append(relativePaths, relativePath)
	}
	slices.Sort(relativePaths)
	for _, relativePath := range relativePaths {
		destPath := filepath.Join(userTemplateDir, filepath.FromSlash(relativePath))
		if gfile.Exists(destPath) {
			mlog.Printf(`skipped, already exists: %s`, gfile.RealPath(destPath))
			continue
		}
		if err = gfile.PutContents(destPath, templates[relativePath]); err != nil {
			return err
		}
		mlog.Printf(`generated: %s`, gfile.RealPath(destPath))
	}
	return nil
}
