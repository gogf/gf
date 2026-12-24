// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file defines the template discovery, template file naming and
// generation logic of `gf gen tpl`.

package gentpl

import (
	"context"
	"embed"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/os/gview"

	"github.com/gogf/gf/cmd/gf/v2/internal/utility/mlog"
)

//go:embed templates
var builtinTemplatesFS embed.FS

const (
	tplHackDirName      = "hack"
	tplTemplateDirName  = "template"
	tplFileExt          = ".tpl"
	builtinTplDir       = "templates"
	tplSourceBuiltin    = "builtin"
	tplCustomFileSuffix = ".custom.go"
)

// TemplateFile describes the template file metadata available in template data as `tpl`.
type TemplateFile struct {
	// Name is the template file name without extension, e.g. "{{.table.Name}}.gen".
	Name string
	// FileName is the template file base name with extension.
	FileName string
	// RelativePath is the template directory relative to the template root, slash-separated.
	RelativePath string
	// ImportPath is the import path of the output package of this template.
	ImportPath string
	// source is "builtin" or the file path of the user template.
	source string
	// content is the template content.
	content string
}

// tplUserTemplateDir returns the user template directory `<hack>/template`,
// and whether a `hack` directory has been found.
func tplUserTemplateDir() (templateDir string, hackDirFound bool) {
	if hackDir, err := gfile.Search(tplHackDirName); err == nil && gfile.IsDir(hackDir) {
		return gfile.Join(hackDir, tplTemplateDirName), true
	}
	return gfile.Join(gfile.Pwd(), tplHackDirName, tplTemplateDirName), false
}

// loadBuiltinTemplates loads all embedded builtin templates,
// keyed by the relative file path to the template root.
func loadBuiltinTemplates() (map[string]string, error) {
	var (
		contents = make(map[string]string)
	)
	err := fs.WalkDir(builtinTemplatesFS, builtinTplDir, func(filePath string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := builtinTemplatesFS.ReadFile(filePath)
		if err != nil {
			return err
		}
		contents[strings.TrimPrefix(filePath, builtinTplDir+"/")] = string(data)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return contents, nil
}

// loadTplTemplates loads the effective templates. The template file under
// `<hack>/template` with the same relative path overrides the builtin template,
// and extra template files under `<hack>/template` are added to the template set.
func loadTplTemplates() ([]*TemplateFile, error) {
	contents, err := loadBuiltinTemplates()
	if err != nil {
		return nil, err
	}
	var (
		sources = make(map[string]string)
	)
	if userTemplateDir, hackDirFound := tplUserTemplateDir(); hackDirFound && gfile.IsDir(userTemplateDir) {
		files, err := gfile.ScanDirFile(userTemplateDir, "*"+tplFileExt, true)
		if err != nil {
			return nil, err
		}
		for _, file := range files {
			relativePath, err := filepath.Rel(userTemplateDir, file)
			if err != nil {
				return nil, err
			}
			relativePath = filepath.ToSlash(relativePath)
			content, err := os.ReadFile(file)
			if err != nil {
				return nil, err
			}
			contents[relativePath] = string(content)
			sources[relativePath] = file
		}
	}
	var (
		relativePaths = make([]string, 0, len(contents))
		templates     = make([]*TemplateFile, 0, len(contents))
	)
	for relativePath := range contents {
		relativePaths = append(relativePaths, relativePath)
	}
	slices.Sort(relativePaths)
	for _, relativePath := range relativePaths {
		source := sources[relativePath]
		if source == "" {
			source = tplSourceBuiltin
		}
		templates = append(templates, newTplTemplateFile(relativePath, contents[relativePath], source))
	}
	return templates, nil
}

// newTplTemplateFile creates and returns a TemplateFile by the relative template file path.
func newTplTemplateFile(relativePath, content, source string) *TemplateFile {
	var (
		relativeDir = path.Dir(relativePath)
		fileName    = path.Base(relativePath)
	)
	if relativeDir == "." {
		relativeDir = ""
	}
	return &TemplateFile{
		Name:         strings.TrimSuffix(fileName, tplFileExt),
		FileName:     fileName,
		RelativePath: relativeDir,
		source:       source,
		content:      content,
	}
}

// generateTplFiles renders all templates for all tables, writes the generated go files
// and returns the written file paths.
func generateTplFiles(
	ctx context.Context, outputPath, importPrefix string, tables Tables, templates []*TemplateFile,
) ([]string, error) {
	var (
		view           = gview.New()
		generatedFiles = make(map[string]string)
		outputFiles    = make([]string, 0)
	)
	for _, tpl := range templates {
		if tpl.RelativePath == "" {
			tpl.ImportPath = importPrefix
		} else {
			tpl.ImportPath = importPrefix + "/" + tpl.RelativePath
		}
		templatePath := tpl.FileName
		if tpl.RelativePath != "" {
			templatePath = tpl.RelativePath + "/" + tpl.FileName
		}
		mlog.Printf(`template: %s (%s)`, templatePath, tpl.source)
	}
	for _, table := range tables {
		for _, tpl := range templates {
			var (
				data = g.Map{
					"table":  table,
					"tables": tables,
					"tpl":    tpl,
				}
			)
			fileName, err := renderTplFileName(ctx, view, tpl, data)
			if err != nil {
				return nil, err
			}
			outputFile := filepath.Join(outputPath, filepath.FromSlash(tpl.RelativePath), fileName)
			outputKey := filepath.ToSlash(filepath.Clean(outputFile))
			generatedBy := table.Name + "/" + tpl.FileName
			if existingSource, ok := generatedFiles[outputKey]; ok {
				return nil, gerror.Newf(
					`duplicate output file "%s" generated by "%s" and "%s"`, outputKey, existingSource, generatedBy,
				)
			}
			generatedFiles[outputKey] = generatedBy
			isCustomFile := strings.HasSuffix(fileName, tplCustomFileSuffix)
			if isCustomFile && gfile.Exists(outputFile) {
				mlog.Printf(`skipped, already exists: %s`, gfile.RealPath(outputFile))
				continue
			}
			content, err := view.ParseContent(ctx, tpl.content, data)
			if err != nil {
				return nil, gerror.Wrapf(err, `parsing template "%s" failed for table "%s"`, tpl.FileName, table.Name)
			}
			if isCustomFile && strings.TrimSpace(content) == "" {
				continue
			}
			if err = gfile.PutContents(outputFile, content); err != nil {
				return nil, gerror.Wrapf(err, `writing file "%s" failed`, outputFile)
			}
			outputFiles = append(outputFiles, outputFile)
			mlog.Printf(`generated: %s`, gfile.RealPath(outputFile))
		}
	}
	return outputFiles, nil
}

// renderTplFileName renders the output go file name from the template file name.
func renderTplFileName(ctx context.Context, view *gview.View, tpl *TemplateFile, data g.Map) (string, error) {
	rendered, err := view.ParseContent(ctx, tpl.Name, data)
	if err != nil {
		return "", gerror.Wrapf(err, `parsing file name of template "%s" failed`, tpl.FileName)
	}
	fileName := strings.TrimSpace(rendered)
	if fileName == "" || strings.ContainsAny(fileName, `/\`) || fileName == "." || fileName == ".." {
		return "", gerror.Newf(`invalid generated file name "%s" from template "%s"`, fileName, tpl.FileName)
	}
	if !strings.HasSuffix(fileName, ".go") {
		fileName += ".go"
	}
	return fileName, nil
}
