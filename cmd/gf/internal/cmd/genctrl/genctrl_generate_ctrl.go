// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package genctrl

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"

	"github.com/gogf/gf/v2/container/gset"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/text/gstr"

	"github.com/gogf/gf/cmd/gf/v2/internal/consts"
	"github.com/gogf/gf/cmd/gf/v2/internal/utility/mlog"
	"github.com/gogf/gf/cmd/gf/v2/internal/utility/pathguard"
)

type controllerGenerator struct{}

func newControllerGenerator() *controllerGenerator {
	return &controllerGenerator{}
}

func (c *controllerGenerator) Generate(dstModuleFolderPath string, apiModuleApiItems []apiItem, merge bool) (err error) {
	var (
		doneApiItemSet = gset.NewStrSet()
	)
	for _, item := range apiModuleApiItems {
		if doneApiItemSet.Contains(item.String()) {
			continue
		}
		// retrieve all api items of the same module.
		var (
			subItems   = c.getSubItemsByModuleAndVersion(apiModuleApiItems, item.Module, item.Version)
			importPath = gstr.Replace(gfile.Dir(item.Import), "\\", "/", -1)
		)
		if err = c.doGenerateCtrlNewByModuleAndVersion(
			dstModuleFolderPath, item.Module, item.Version, importPath,
		); err != nil {
			return
		}

		// use -merge
		if merge {
			err = c.doGenerateCtrlMergeItem(dstModuleFolderPath, subItems, doneApiItemSet)
			continue
		}

		for _, subItem := range subItems {
			err = c.doGenerateCtrlItem(dstModuleFolderPath, subItem)
			if err != nil {
				return
			}
			doneApiItemSet.Add(subItem.String())
		}
	}
	return
}

func (c *controllerGenerator) getSubItemsByModuleAndVersion(items []apiItem, module, version string) (subItems []apiItem) {
	for _, item := range items {
		if item.Module == module && item.Version == version {
			subItems = append(subItems, item)
		}
	}
	return
}

func (c *controllerGenerator) doGenerateCtrlNewByModuleAndVersion(
	dstModuleFolderPath, module, version, importPath string,
) (err error) {
	var (
		moduleFilePath    = filepath.FromSlash(gfile.Join(dstModuleFolderPath, module+".go"))
		moduleFilePathNew = filepath.FromSlash(gfile.Join(dstModuleFolderPath, module+"_new.go"))
		ctrlName          = fmt.Sprintf(`Controller%s`, gstr.UcFirst(version))
		interfaceName     = fmt.Sprintf(`%s.I%s%s`, module, gstr.CaseCamel(module), gstr.UcFirst(version))
		newFuncName       = fmt.Sprintf(`New%s`, gstr.UcFirst(version))
		ctrlTypeExists    bool
		ctrlFuncExists    bool
	)
	if !gfile.Exists(moduleFilePath) {
		content := gstr.ReplaceByMap(consts.TemplateGenCtrlControllerEmpty, g.MapStrStr{
			"{Module}": module,
		})
		if err = pathguard.WriteFile(moduleFilePath, gstr.TrimLeft(content)); err != nil {
			return err
		}
		mlog.Printf(`generated: %s`, gfile.RealPath(moduleFilePath))
	}
	if !gfile.Exists(moduleFilePathNew) {
		content := gstr.ReplaceByMap(consts.TemplateGenCtrlControllerNewEmpty, g.MapStrStr{
			"{Module}":     module,
			"{ImportPath}": fmt.Sprintf(`"%s"`, importPath),
		})
		if err = pathguard.WriteFile(moduleFilePathNew, gstr.TrimLeft(content)); err != nil {
			return err
		}
		mlog.Printf(`generated: %s`, gfile.RealPath(moduleFilePathNew))
	}
	// In dry-run mode no files are actually written, so a missing target folder
	// has no existing controller files to scan and must not fail generation.
	var filePaths []string
	if !pathguard.DryRunActive() || gfile.Exists(dstModuleFolderPath) {
		filePaths, err = gfile.ScanDir(dstModuleFolderPath, "*.go", false)
		if err != nil {
			return err
		}
	}
	for _, filePath := range filePaths {
		typeExists, funcExists := ctrlConstructorStatus(filePath, ctrlName, newFuncName)
		ctrlTypeExists = ctrlTypeExists || typeExists
		ctrlFuncExists = ctrlFuncExists || funcExists
		if ctrlTypeExists && ctrlFuncExists {
			break
		}
	}
	// Append only the missing piece: the controller type and the constructor
	// function are checked separately, so a file that declares only one of
	// them no longer ends up with a duplicate of it or a missing constructor.
	var template string
	switch {
	case ctrlTypeExists && ctrlFuncExists:
		// Both already exist, nothing to append.
		return
	case ctrlTypeExists:
		template = consts.TemplateGenCtrlControllerNewFuncOnly
	case ctrlFuncExists:
		template = consts.TemplateGenCtrlControllerNewType
	default:
		template = consts.TemplateGenCtrlControllerNewFunc
	}
	content := gstr.ReplaceByMap(template, g.MapStrStr{
		"{CtrlName}":      ctrlName,
		"{NewFuncName}":   newFuncName,
		"{InterfaceName}": interfaceName,
	})
	err = pathguard.WriteFileAppend(moduleFilePathNew, content)
	if err != nil {
		return err
	}
	return
}

func (c *controllerGenerator) doGenerateCtrlItem(dstModuleFolderPath string, item apiItem) (err error) {
	var (
		methodNameSnake = gstr.CaseSnake(item.MethodName)
		ctrlName        = fmt.Sprintf(`Controller%s`, gstr.UcFirst(item.Version))
		methodFilePath  = filepath.FromSlash(gfile.Join(dstModuleFolderPath, fmt.Sprintf(
			`%s_%s_%s.go`, item.Module, item.Version, methodNameSnake,
		)))
	)
	var content string

	if gfile.Exists(methodFilePath) {
		content = gstr.ReplaceByMap(consts.TemplateGenCtrlControllerMethodFuncMerge, g.MapStrStr{
			"{Module}":        item.Module,
			"{CtrlName}":      ctrlName,
			"{Version}":       item.Version,
			"{MethodName}":    item.MethodName,
			"{MethodComment}": item.GetComment(),
		})
		// Use AST-based checking for more accurate method detection
		if methodExists(methodFilePath, ctrlName, item.MethodName) {
			return
		}
		if err = pathguard.WriteFileAppend(methodFilePath, gstr.TrimLeft(content)); err != nil {
			return err
		}
	} else {
		content = gstr.ReplaceByMap(consts.TemplateGenCtrlControllerMethodFunc, g.MapStrStr{
			"{Module}":        item.Module,
			"{ImportPath}":    item.Import,
			"{CtrlName}":      ctrlName,
			"{Version}":       item.Version,
			"{MethodName}":    item.MethodName,
			"{MethodComment}": item.GetComment(),
		})
		if err = pathguard.WriteFile(methodFilePath, gstr.TrimLeft(content)); err != nil {
			return err
		}
	}
	mlog.Printf(`generated: %s`, gfile.RealPath(methodFilePath))
	return
}

// use -merge
func (c *controllerGenerator) doGenerateCtrlMergeItem(dstModuleFolderPath string, apiItems []apiItem, doneApiSet *gset.StrSet) (err error) {
	type controllerFileItem struct {
		module     string
		version    string
		importPath string
		// Each ctrlFileItem has multiple CTRLs
		controllers strings.Builder
	}
	// It is possible that there are multiple files under one module
	ctrlFileItemMap := make(map[string]*controllerFileItem)

	for _, api := range apiItems {
		ctrlFileItem, found := ctrlFileItemMap[api.FileName]
		if !found {
			ctrlFileItem = &controllerFileItem{
				module:      api.Module,
				version:     api.Version,
				controllers: strings.Builder{},
				importPath:  api.Import,
			}
			ctrlFileItemMap[api.FileName] = ctrlFileItem
		}

		ctrlName := fmt.Sprintf(`Controller%s`, gstr.UcFirst(api.Version))
		ctrl := gstr.TrimLeft(gstr.ReplaceByMap(consts.TemplateGenCtrlControllerMethodFuncMerge, g.MapStrStr{
			"{Module}":        api.Module,
			"{CtrlName}":      ctrlName,
			"{Version}":       api.Version,
			"{MethodName}":    api.MethodName,
			"{MethodComment}": api.GetComment(),
		}))

		ctrlFilePath := gfile.Join(dstModuleFolderPath, fmt.Sprintf(
			`%s_%s_%s.go`, ctrlFileItem.module, ctrlFileItem.version, api.FileName,
		))
		// Use AST-based checking for more accurate method detection
		if methodExists(ctrlFilePath, ctrlName, api.MethodName) {
			return
		}

		ctrlFileItem.controllers.WriteString(ctrl)
		doneApiSet.Add(api.String())
	}

	for ctrlFileName, ctrlFileItem := range ctrlFileItemMap {
		ctrlFilePath := gfile.Join(dstModuleFolderPath, fmt.Sprintf(
			`%s_%s_%s.go`, ctrlFileItem.module, ctrlFileItem.version, ctrlFileName,
		))

		// This logic is only followed when a new ctrlFileItem is generated
		// Most of the rest of the time, the following logic is followed
		if !gfile.Exists(ctrlFilePath) {
			ctrlFileHeader := gstr.TrimLeft(gstr.ReplaceByMap(consts.TemplateGenCtrlControllerHeader, g.MapStrStr{
				"{Module}":     ctrlFileItem.module,
				"{ImportPath}": ctrlFileItem.importPath,
			}))
			err = pathguard.WriteFile(ctrlFilePath, ctrlFileHeader)
			if err != nil {
				return err
			}
		}

		if err = pathguard.WriteFileAppend(ctrlFilePath, ctrlFileItem.controllers.String()); err != nil {
			return err
		}
		mlog.Printf(`generated: %s`, gfile.RealPath(ctrlFilePath))
	}
	return
}

// methodExists checks if a method with the given receiver type and name exists in the file.
// It uses AST parsing to accurately detect method definitions regardless of formatting.
// This handles various code formatting styles including multi-line method signatures.
func methodExists(filePath, ctrlName, methodName string) bool {
	fset := token.NewFileSet()
	node, err := parser.ParseFile(fset, filePath, nil, parser.ParseComments)
	if err != nil {
		// If parsing fails (e.g., file doesn't exist or invalid syntax), return false
		return false
	}
	for _, decl := range node.Decls {
		funcDecl, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		// Check if it's a method (has receiver)
		if funcDecl.Recv != nil && len(funcDecl.Recv.List) > 0 {
			// Extract receiver type name
			// Handle both *T and T patterns
			recvType := ""
			switch t := funcDecl.Recv.List[0].Type.(type) {
			case *ast.StarExpr:
				if ident, ok := t.X.(*ast.Ident); ok {
					recvType = ident.Name
				}
			case *ast.Ident:
				recvType = t.Name
			}

			// Check if both receiver type and method name match
			if recvType == ctrlName && funcDecl.Name.Name == methodName {
				return true
			}
		}
	}
	return false
}

// ctrlConstructorStatus checks separately whether the controller type (named
// ctrlName) and the constructor function (a top-level function named
// newFuncName) already exist in the file. It uses AST parsing so a
// constructor with parameters, such as `func NewV1(greeting string)`, is
// detected as already created instead of being treated as missing and
// appended again as a parameterless duplicate.
func ctrlConstructorStatus(filePath, ctrlName, newFuncName string) (typeExists, funcExists bool) {
	fset := token.NewFileSet()
	node, err := parser.ParseFile(fset, filePath, nil, parser.ParseComments)
	if err != nil {
		// If parsing fails (e.g., file doesn't exist or invalid syntax), return false
		return false, false
	}
	for _, decl := range node.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			// A top-level function (no receiver) with the constructor name,
			// whatever its parameters are.
			if d.Recv == nil && d.Name.Name == newFuncName {
				funcExists = true
			}
		case *ast.GenDecl:
			// A type declaration with the controller name.
			if d.Tok == token.TYPE {
				for _, spec := range d.Specs {
					if ts, ok := spec.(*ast.TypeSpec); ok && ts.Name.Name == ctrlName {
						typeExists = true
					}
				}
			}
		}
	}
	return typeExists, funcExists
}
