// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gview

import (
	"bytes"
	"context"
	"fmt"
	htmltpl "html/template"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	texttpl "text/template"

	"github.com/gogf/gf/v2"
	"github.com/gogf/gf/v2/container/gmap"
	"github.com/gogf/gf/v2/encoding/ghash"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/internal/intlog"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/os/gfsnotify"
	"github.com/gogf/gf/v2/os/glog"
	"github.com/gogf/gf/v2/os/gmlock"
	"github.com/gogf/gf/v2/os/gres"
	"github.com/gogf/gf/v2/os/gspath"
	"github.com/gogf/gf/v2/text/gstr"
	"github.com/gogf/gf/v2/util/gutil"
)

const (
	// Template name for content parsing.
	templateNameForContentParsing = "TemplateContent"
)

// fileCacheItem is the cache item for the template file.
type fileCacheItem struct {
	path     string
	folder   string
	rootPath string
	content  string
}

// searchFileResult holds the resolved template file location and confinement root.
type searchFileResult struct {
	path     string
	folder   string
	rootPath string
	resource *gres.File
}

var (
	// Templates cache map for template folder.
	// Note that there's no expiring logic for this map.
	templates = gmap.NewStrAnyMap(true)

	// Try-folders for resource template file searching.
	resourceTryFolders = []string{
		"template/", "template", "/template", "/template/",
		"resource/template/", "resource/template", "/resource/template", "/resource/template/",
	}

	// Prefix array for trying searching in the local system.
	localSystemTryFolders = []string{"", "template/", "resource/template"}
)

// Parse parses given template file `file` with given template variables `params`
// and returns the parsed template content.
func (view *View) Parse(ctx context.Context, file string, params ...Params) (result string, err error) {
	var usedParams Params
	if len(params) > 0 {
		usedParams = params[0]
	}
	return view.ParseOption(ctx, Option{
		File:    file,
		Content: "",
		Orphan:  false,
		Params:  usedParams,
	})
}

// ParseDefault parses the default template file with params.
func (view *View) ParseDefault(ctx context.Context, params ...Params) (result string, err error) {
	var usedParams Params
	if len(params) > 0 {
		usedParams = params[0]
	}
	return view.ParseOption(ctx, Option{
		File:    view.config.DefaultFile,
		Content: "",
		Orphan:  false,
		Params:  usedParams,
	})
}

// ParseContent parses given template content `content` with template variables `params`
// and returns the parsed content in []byte.
func (view *View) ParseContent(ctx context.Context, content string, params ...Params) (string, error) {
	var usedParams Params
	if len(params) > 0 {
		usedParams = params[0]
	}
	return view.ParseOption(ctx, Option{
		Content: content,
		Orphan:  false,
		Params:  usedParams,
	})
}

// Option for template parsing.
//
// Deprecated: use Options instead.
type Option = Options

// Options for template parsing.
type Options struct {
	// File is the template file path relative to configured searching paths.
	// Note: passing arbitrary absolute paths outside configured searching paths is deprecated
	// due to arbitrary file read risks when template names are user-influenced and is kept only
	// for v2 backward compatibility (disable via Config.DisableAbsolutePath / SetDisableAbsolutePath(true)).
	// It will be removed in a future major version.
	File    string
	Content string // Template content, it ignores `File` if `Content` is given.
	Orphan  bool   // If true, the `File` is considered as a single file parsing without files recursively parsing from its folder.
	Params  Params // Template parameters map.
}

// ParseOption implements template parsing using Option.
//
// Deprecated: use ParseWithOptions instead.
func (view *View) ParseOption(ctx context.Context, option Option) (result string, err error) {
	return view.ParseWithOptions(ctx, option)
}

// ParseWithOptions implements template parsing using Option.
func (view *View) ParseWithOptions(ctx context.Context, opts Options) (result string, err error) {
	if opts.Content != "" {
		return view.doParseContent(ctx, opts.Content, opts.Params)
	}
	if opts.File == "" {
		return "", gerror.New(`template file cannot be empty`)
	}
	// It caches the file, folder, and content to enhance performance.
	r := view.fileCacheMap.GetOrSetFuncLock(opts.File, func() *fileCacheItem {
		var (
			found   *searchFileResult
			content string
		)
		// Searching the absolute file path for `file` strictly within configured search paths.
		found, err = view.searchFile(ctx, opts.File)
		if err != nil {
			return nil
		}
		if found.resource != nil {
			content = string(found.resource.Content())
		} else {
			content, err = readFileUnderRoot(ctx, found.rootPath, found.path)
			if err != nil {
				return nil
			}
		}
		// Monitor template files changes using fsnotify asynchronously.
		if found.resource == nil {
			if _, addErr := gfsnotify.AddOnce(
				"gview.Parse:"+found.folder, found.folder, func(_ *gfsnotify.Event) {
					// CLEAR THEM ALL.
					view.fileCacheMap.Clear()
					templates.Clear()
					gfsnotify.Exit()
				},
			); addErr != nil {
				intlog.Errorf(ctx, `%+v`, addErr)
			}
		}
		return &fileCacheItem{
			path:     found.path,
			folder:   found.folder,
			rootPath: found.rootPath,
			content:  content,
		}
	})
	if r == nil {
		return
	}
	// It's not necessary continuing parsing if template content is empty.
	if r.content == "" {
		return "", nil
	}
	// If it's an Orphan option, it just parses the single file by ParseContent.
	if opts.Orphan {
		return view.doParseContent(ctx, r.content, opts.Params)
	}
	// Get the template object instance for `folder`.
	var tpl any
	tpl, err = view.getTemplate(ctx, r.path, r.folder, r.rootPath, fmt.Sprintf(`*%s`, gfile.Ext(r.path)))
	if err != nil {
		return "", err
	}
	// Using memory lock to ensure concurrent safety for template parsing.
	gmlock.LockFunc("gview.Parse:"+r.path, func() {
		if view.config.AutoEncode {
			tpl, err = tpl.(*htmltpl.Template).Parse(r.content)
		} else {
			tpl, err = tpl.(*texttpl.Template).Parse(r.content)
		}
		if err != nil && r.path != "" {
			err = gerror.Wrap(err, r.path)
		}
	})
	if err != nil {
		return "", err
	}

	return view.doParseContentWithStdTemplate(ctx, tpl, opts.Params)
}

// doParseContent parses given template content `content` with template variables `params`
// and returns the parsed content in []byte.
func (view *View) doParseContent(ctx context.Context, content string, params Params) (string, error) {
	// It's not necessary continuing parsing if template content is empty.
	if content == "" {
		return "", nil
	}
	var (
		err error
		key = fmt.Sprintf("%s_%v_%v", templateNameForContentParsing, view.config.Delimiters, view.config.AutoEncode)
		tpl = templates.GetOrSetFuncLock(key, func() any {
			if view.config.AutoEncode {
				return htmltpl.New(templateNameForContentParsing).Delims(
					view.config.Delimiters[0],
					view.config.Delimiters[1],
				).Funcs(view.funcMap)
			}
			return texttpl.New(templateNameForContentParsing).Delims(
				view.config.Delimiters[0],
				view.config.Delimiters[1],
			).Funcs(view.funcMap)
		})
	)
	// Using memory lock to ensure concurrent safety for content parsing.
	hash := strconv.FormatUint(ghash.DJB64([]byte(content)), 10)
	gmlock.LockFunc("gview.ParseContent:"+hash, func() {
		if view.config.AutoEncode {
			tpl, err = tpl.(*htmltpl.Template).Parse(content)
		} else {
			tpl, err = tpl.(*texttpl.Template).Parse(content)
		}
	})
	if err != nil {
		err = gerror.Wrapf(err, `template parsing failed`)
		return "", err
	}
	return view.doParseContentWithStdTemplate(ctx, tpl, params)
}

func (view *View) doParseContentWithStdTemplate(ctx context.Context, tpl any, params Params) (string, error) {
	// Note that the template variable assignment cannot change the value
	// of the existing `params` or view.data because both variables are pointers.
	// It needs to merge the values of the two maps into a new map.
	variables := gutil.MapMergeCopy(params, view.getBuiltInParams())
	if len(view.data) > 0 {
		gutil.MapMerge(variables, view.data)
	}
	view.setI18nLanguageFromCtx(ctx, variables)

	buffer := bytes.NewBuffer(nil)
	if view.config.AutoEncode {
		var newTpl *htmltpl.Template
		newTpl, err := tpl.(*htmltpl.Template).Clone()
		if err != nil {
			err = gerror.Wrapf(err, `template clone failed`)
			return "", err
		}
		if err = newTpl.Execute(buffer, variables); err != nil {
			err = gerror.Wrapf(err, `template parsing failed`)
			return "", err
		}
	} else {
		if err := tpl.(*texttpl.Template).Execute(buffer, variables); err != nil {
			err = gerror.Wrapf(err, `template parsing failed`)
			return "", err
		}
	}
	// TODO any graceful plan to replace "<no value>"?
	result := gstr.Replace(buffer.String(), "<no value>", "")
	result = view.i18nTranslate(ctx, result, variables)
	return result, nil
}

func (view *View) getBuiltInParams() map[string]any {
	return map[string]any{
		"version": gf.VERSION,
	}
}

// getTemplate returns the template object associated with given template file `path`.
// It uses template cache to enhance performance, that is, it will return the same template object
// with the same given `path`. It will also automatically refresh the template cache
// if the template files under `path` changes (recursively).
func (view *View) getTemplate(ctx context.Context, filePath, folderPath, rootPath, pattern string) (tpl any, err error) {
	var (
		mapKey  = fmt.Sprintf("%s_%v", filePath, view.config.Delimiters)
		mapFunc = func() any {
			tplName := filePath
			if view.config.AutoEncode {
				tpl = htmltpl.New(tplName).Delims(
					view.config.Delimiters[0],
					view.config.Delimiters[1],
				).Funcs(view.funcMap)
			} else {
				tpl = texttpl.New(tplName).Delims(
					view.config.Delimiters[0],
					view.config.Delimiters[1],
				).Funcs(view.funcMap)
			}
			// Firstly, checking the resource manager.
			if !gres.IsEmpty() {
				if files := gres.ScanDirFile(folderPath, pattern, true); len(files) > 0 {
					if view.config.AutoEncode {
						var t = tpl.(*htmltpl.Template)
						for _, v := range files {
							_, err = t.New(v.FileInfo().Name()).Parse(string(v.Content()))
							if err != nil {
								err = view.formatTemplateObjectCreatingError(v.Name(), tplName, err)
								return nil
							}
						}
					} else {
						var t = tpl.(*texttpl.Template)
						for _, v := range files {
							_, err = t.New(v.FileInfo().Name()).Parse(string(v.Content()))
							if err != nil {
								err = view.formatTemplateObjectCreatingError(v.Name(), tplName, err)
								return nil
							}
						}
					}
					return tpl
				}
			}

			// Secondly, checking the file system,
			// and then automatically parsing all its sub-files recursively.
			var files []string
			files, err = gfile.ScanDirFile(folderPath, pattern, true)
			if err != nil {
				return nil
			}
			if view.config.AutoEncode {
				t := tpl.(*htmltpl.Template)
				for _, file := range files {
					var fileContent string
					if fileContent, err = readFileUnderRoot(ctx, rootPath, file); err != nil {
						err = view.formatTemplateObjectCreatingError(file, tplName, err)
						return nil
					}
					if _, err = t.Parse(fileContent); err != nil {
						err = view.formatTemplateObjectCreatingError(file, tplName, err)
						return nil
					}
				}
			} else {
				t := tpl.(*texttpl.Template)
				for _, file := range files {
					var fileContent string
					if fileContent, err = readFileUnderRoot(ctx, rootPath, file); err != nil {
						err = view.formatTemplateObjectCreatingError(file, tplName, err)
						return nil
					}
					if _, err = t.Parse(fileContent); err != nil {
						err = view.formatTemplateObjectCreatingError(file, tplName, err)
						return nil
					}
				}
			}
			return tpl
		}
	)
	result := templates.GetOrSetFuncLock(mapKey, mapFunc)
	if result != nil {
		return result, nil
	}
	return
}

// formatTemplateObjectCreatingError formats the error that created from creating the template object.
func (view *View) formatTemplateObjectCreatingError(filePath, tplName string, err error) error {
	if err != nil {
		return gerror.NewSkip(1, gstr.Replace(err.Error(), tplName, filePath))
	}
	return nil
}

// searchFile resolves the template file location, its template folder path,
// and the configured search root path that confines disk reads.
// The returned `folder` is the template folder path, not necessarily the folder of `path`.
func (view *View) searchFile(
	ctx context.Context, file string,
) (res *searchFileResult, err error) {
	var (
		found       = &searchFileResult{}
		tempPath    string
		trimmedFile = strings.TrimLeft(file, `\/`)
	)
	// Firstly checking the resource manager.
	if !gres.IsEmpty() {
		// Search folders.
		if found.path == "" {
			view.searchPaths.RLockFunc(func(array []string) {
				for _, searchPath := range array {
					tempPath = strings.TrimRight(searchPath, `\/`) + `/` + trimmedFile
					if tmpFile := gres.Get(tempPath); tmpFile != nil {
						found.path = tmpFile.Name()
						found.folder = searchPath
						found.resource = tmpFile
						return
					}

					for _, tryFolder := range resourceTryFolders {
						folderPath := strings.TrimRight(searchPath, `\/`) + `/` + strings.Trim(tryFolder, `\/`)
						tempPath = folderPath + `/` + trimmedFile
						if tmpFile := gres.Get(tempPath); tmpFile != nil {
							found.path = tmpFile.Name()
							found.folder = folderPath
							found.resource = tmpFile
							return
						}
					}
				}
			})
		}
		// Try folders.
		if found.path == "" {
			for _, tryFolder := range resourceTryFolders {
				tempPath = strings.TrimRight(tryFolder, `\/`) + `/` + trimmedFile
				if tmpFile := gres.Get(tempPath); tmpFile != nil {
					found.path = tmpFile.Name()
					found.folder = tryFolder
					found.resource = tmpFile
					return found, nil
				}
			}
		}
	}

	// Secondly, checking the file system within configured search paths.
	if found.path == "" {
		var (
			isAbs      = filepath.IsAbs(file)
			hasVolume  = filepath.VolumeName(file) != ""
			trimmedRel = strings.TrimLeft(file, `\/`)
		)
		view.searchPaths.RLockFunc(func(array []string) {
			for _, searchPath := range array {
				if strings.TrimSpace(searchPath) == "" {
					continue
				}
				searchPath = filepath.Clean(searchPath)
				// Allow an absolute template path when it resolves inside this searchPath.
				if isAbs {
					if relPath, ok := relativePathUnderRoot(searchPath, file); ok {
						if foundPath, isDir := gspath.Search(searchPath, relPath); foundPath != "" && !isDir {
							found.path = foundPath
							found.folder = gfile.Dir(foundPath)
							found.rootPath = searchPath
							return
						}
					}
				}
				// Reject volume-qualified paths and relative traversal before joining with
				// localSystemTryFolders so ".." cannot escape a tryFolder into its parent.
				if hasVolume || trimmedRel == "" || !filepath.IsLocal(trimmedRel) {
					continue
				}
				for _, tryFolder := range localSystemTryFolders {
					relativePath := gstr.TrimRight(
						gfile.Join(tryFolder, trimmedRel),
						`\/`,
					)
					if foundPath, isDir := gspath.Search(searchPath, relativePath); foundPath != "" && !isDir {
						found.path = foundPath
						found.folder = gfile.Join(searchPath, tryFolder)
						found.rootPath = searchPath
						return
					}
				}
			}
		})
		// Deprecated: fallback to arbitrary absolute paths outside configured searchPaths
		// is kept only for v2 backward compatibility and will be removed in a future major
		// version because user-influenced template names can read arbitrary local files.
		// Relative paths (including "../" traversal and CWD-relative files) never use this
		// fallback. Set Config.DisableAbsolutePath = true / SetDisableAbsolutePath(true) to
		// strictly confine all template lookups to view.searchPaths.
		if found.path == "" && isAbs && !view.config.DisableAbsolutePath {
			if foundPath := gfile.RealPath(file); foundPath != "" && !gfile.IsDir(foundPath) {
				found.path = foundPath
				found.folder = gfile.Dir(foundPath)
				found.rootPath = found.folder
			}
		}
	}

	// Error checking.
	if found.path == "" {
		buffer := bytes.NewBuffer(nil)
		if view.searchPaths.Len() > 0 {
			fmt.Fprintf(buffer, "cannot find template file \"%s\" in following paths:", file)
			view.searchPaths.RLockFunc(func(array []string) {
				index := 1
				for _, searchPath := range array {
					searchPath = gstr.TrimRight(searchPath, `\/`)
					for _, tryFolder := range localSystemTryFolders {
						fmt.Fprintf(buffer,
							"\n%d. %s",
							index, gfile.Join(searchPath, tryFolder))
						index++
					}
				}
			})
		} else {
			fmt.Fprintf(buffer, "cannot find template file \"%s\" with no path set/add", file)
		}
		if errorPrint() {
			glog.Error(ctx, buffer.String())
		}
		return nil, gerror.NewCodef(gcode.CodeInvalidParameter, `template file "%s" not found`, file)
	}
	return found, nil
}

// relativePathUnderRoot checks whether `absFile` lies strictly inside `root` (or `root` after
// resolving symbolic links on the root directory or parent path components, such as
// /var -> /private/var on macOS) and returns the relative path within `root`.
func relativePathUnderRoot(root, absFile string) (string, bool) {
	if relPath, err := filepath.Rel(root, absFile); err == nil && filepath.IsLocal(relPath) {
		return relPath, true
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", false
	}
	if realRoot != root {
		if relPath, relErr := filepath.Rel(realRoot, absFile); relErr == nil && filepath.IsLocal(relPath) {
			return relPath, true
		}
	}
	if realFile, fileErr := filepath.EvalSymlinks(absFile); fileErr == nil {
		if relPath, relErr := filepath.Rel(realRoot, realFile); relErr == nil && filepath.IsLocal(relPath) {
			return relPath, true
		}
	}
	return "", false
}

// readFileUnderRoot reads `filePath` strictly through an os.Root anchored at `rootPath`,
// preventing path traversal and symlink escapes outside the configured template root.
func readFileUnderRoot(ctx context.Context, rootPath, filePath string) (string, error) {
	var (
		absRoot = gfile.Abs(rootPath)
		absPath = gfile.Abs(filePath)
	)
	relPath, err := filepath.Rel(absRoot, absPath)
	if err != nil || !filepath.IsLocal(relPath) {
		return "", gerror.NewCodef(
			gcode.CodeInvalidParameter,
			`template path "%s" is outside of root "%s"`,
			filePath, rootPath,
		)
	}
	root, err := os.OpenRoot(absRoot)
	if err != nil {
		return "", gerror.Wrapf(err, `open template root "%s" failed`, rootPath)
	}
	content, readErr := root.ReadFile(relPath)
	closeErr := root.Close()
	if readErr != nil {
		if closeErr != nil {
			intlog.Errorf(ctx, `close template root "%s" failed: %+v`, rootPath, closeErr)
		}
		return "", gerror.Wrapf(readErr, `read template file "%s" failed`, filePath)
	}
	if closeErr != nil {
		intlog.Errorf(ctx, `close template root "%s" failed: %+v`, rootPath, closeErr)
	}
	return string(content), nil
}
