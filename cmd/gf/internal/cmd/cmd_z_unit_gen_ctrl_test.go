// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package cmd

import (
	"path/filepath"
	"testing"

	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/test/gtest"
	"github.com/gogf/gf/v2/text/gstr"
	"github.com/gogf/gf/v2/util/guid"
	"github.com/gogf/gf/v2/util/gutil"

	"github.com/gogf/gf/cmd/gf/v2/internal/cmd/genctrl"
	"github.com/gogf/gf/cmd/gf/v2/internal/utility/pathguard"
)

func Test_Gen_Ctrl_Default(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			path      = gfile.Temp(guid.S())
			apiFolder = gtest.DataPath("genctrl", "default", "api")
			in        = genctrl.CGenCtrlInput{
				SrcFolder:     apiFolder,
				DstFolder:     path,
				WatchFile:     "",
				SdkPath:       "",
				SdkStdVersion: false,
				SdkNoV1:       false,
				Clear:         false,
				Merge:         false,
			}
		)
		err := gutil.FillStructWithDefault(&in)
		t.AssertNil(err)

		err = gfile.Mkdir(path)
		t.AssertNil(err)
		defer gfile.RemoveAll(path)

		_, err = genctrl.CGenCtrl{}.Ctrl(ctx, in)
		t.AssertNil(err)

		// apiInterface file
		var (
			genApi       = apiFolder + filepath.FromSlash("/article/article.go")
			genApiExpect = apiFolder + filepath.FromSlash("/article/article_expect.go")
		)
		defer gfile.RemoveAll(genApi)
		t.Assert(gfile.GetContents(genApi), gfile.GetContents(genApiExpect))

		// files
		files, err := gfile.ScanDir(path, "*.go", true)
		t.AssertNil(err)
		t.Assert(files, []string{
			path + filepath.FromSlash("/article/article.go"),
			path + filepath.FromSlash("/article/article_new.go"),
			path + filepath.FromSlash("/article/article_v1_create.go"),
			path + filepath.FromSlash("/article/article_v1_get_list.go"),
			path + filepath.FromSlash("/article/article_v1_get_one.go"),
			path + filepath.FromSlash("/article/article_v1_update.go"),
			path + filepath.FromSlash("/article/article_v2_create.go"),
			path + filepath.FromSlash("/article/article_v2_update.go"),
		})

		// content
		testPath := gtest.DataPath("genctrl", "default", "controller")
		expectFiles := []string{
			testPath + filepath.FromSlash("/article/article.go"),
			testPath + filepath.FromSlash("/article/article_new.go"),
			testPath + filepath.FromSlash("/article/article_v1_create.go"),
			testPath + filepath.FromSlash("/article/article_v1_get_list.go"),
			testPath + filepath.FromSlash("/article/article_v1_get_one.go"),
			testPath + filepath.FromSlash("/article/article_v1_update.go"),
			testPath + filepath.FromSlash("/article/article_v2_create.go"),
			testPath + filepath.FromSlash("/article/article_v2_update.go"),
		}
		for i := range files {
			t.Assert(gfile.GetContents(files[i]), gfile.GetContents(expectFiles[i]))
		}
	})
}

func Test_Gen_Ctrl_Default_Multi(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			path      = gfile.Temp(guid.S())
			apiFolder = gtest.DataPath("genctrl", "multi", "api")
			in        = genctrl.CGenCtrlInput{
				SrcFolder:     apiFolder,
				DstFolder:     path,
				WatchFile:     "",
				SdkPath:       "",
				SdkStdVersion: false,
				SdkNoV1:       false,
				Clear:         false,
				Merge:         false,
			}
		)

		err := gutil.FillStructWithDefault(&in)
		t.AssertNil(err)

		err = gfile.Mkdir(path)
		t.AssertNil(err)
		defer gfile.RemoveAll(path)

		_, err = genctrl.CGenCtrl{}.Ctrl(ctx, in)
		t.AssertNil(err)

		// apiInterface file
		var (
			genApiSlice = []string{
				apiFolder + filepath.FromSlash("/admin/article/article.go"),
				apiFolder + filepath.FromSlash("/admin/user/user.go"),
				apiFolder + filepath.FromSlash("/app/user/user.go"),
				apiFolder + filepath.FromSlash("/app/user/user_ext/user_ext.go"),
			}
			genApiSliceExpect = []string{
				apiFolder + filepath.FromSlash("/admin/article/article_expect.go"),
				apiFolder + filepath.FromSlash("/admin/user/user_expect.go"),
				apiFolder + filepath.FromSlash("/app/user/user_expect.go"),
				apiFolder + filepath.FromSlash("/app/user/user_ext/user_ext_expect.go"),
			}
		)

		for i := range genApiSlice {
			t.Assert(gfile.GetContents(genApiSlice[i]), gfile.GetContents(genApiSliceExpect[i]))
			gfile.RemoveAll(genApiSlice[i])
		}

		// files
		files, err := gfile.ScanDir(path, "*.go", true)
		t.AssertNil(err)
		t.Assert(files, []string{
			path + filepath.FromSlash("/admin/article/article.go"),
			path + filepath.FromSlash("/admin/article/article_new.go"),
			path + filepath.FromSlash("/admin/article/article_v1_create.go"),

			path + filepath.FromSlash("/admin/user/user.go"),
			path + filepath.FromSlash("/admin/user/user_new.go"),
			path + filepath.FromSlash("/admin/user/user_v1_create.go"),

			path + filepath.FromSlash("/app/user/user.go"),
			path + filepath.FromSlash("/app/user/user_ext/user_ext.go"),
			path + filepath.FromSlash("/app/user/user_ext/user_ext_new.go"),
			path + filepath.FromSlash("/app/user/user_ext/user_ext_v1_create.go"),
			path + filepath.FromSlash("/app/user/user_ext/user_ext_v1_update.go"),

			path + filepath.FromSlash("/app/user/user_new.go"),
			path + filepath.FromSlash("/app/user/user_v1_create.go"),
			path + filepath.FromSlash("/app/user/user_v1_update.go"),
		})

		// content
		testPath := gtest.DataPath("genctrl", "multi", "controller")
		expectFiles := []string{
			testPath + filepath.FromSlash("/admin/article/article.go"),
			testPath + filepath.FromSlash("/admin/article/article_new.go"),
			testPath + filepath.FromSlash("/admin/article/article_v1_create.go"),

			testPath + filepath.FromSlash("/admin/user/user.go"),
			testPath + filepath.FromSlash("/admin/user/user_new.go"),
			testPath + filepath.FromSlash("/admin/user/user_v1_create.go"),

			testPath + filepath.FromSlash("/app/user/user.go"),
			testPath + filepath.FromSlash("/app/user/user_ext/user_ext.go"),
			testPath + filepath.FromSlash("/app/user/user_ext/user_ext_new.go"),
			testPath + filepath.FromSlash("/app/user/user_ext/user_ext_v1_create.go"),
			testPath + filepath.FromSlash("/app/user/user_ext/user_ext_v1_update.go"),

			testPath + filepath.FromSlash("/app/user/user_new.go"),
			testPath + filepath.FromSlash("/app/user/user_v1_create.go"),
			testPath + filepath.FromSlash("/app/user/user_v1_update.go"),
		}
		for i := range files {
			t.Assert(gfile.GetContents(files[i]), gfile.GetContents(expectFiles[i]))
		}
	})
}

func expectFilesContent(t *gtest.T, paths []string, expectPaths []string) {
	for i, expectFile := range expectPaths {
		val := gfile.GetContents(paths[i])
		expect := gfile.GetContents(expectFile)
		t.Assert(val, expect)
	}
}

// gf gen ctrl -m
// In the same module, different API files are added
func Test_Gen_Ctrl_UseMerge_AddNewFile(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			ctrlPath = gfile.Temp(guid.S())
			// ctrlPath  = gtest.DataPath("issue", "3460", "controller")
			apiFolder = gtest.DataPath("genctrl", "merge", "add_new_file", "api")
			in        = genctrl.CGenCtrlInput{
				SrcFolder: apiFolder,
				DstFolder: ctrlPath,
				Merge:     true,
			}
		)
		const testNewApiFile = `
package v1
import "github.com/gogf/gf/v2/frame/g"
type DictTypeAddReq struct {
	g.Meta
}
type DictTypeAddRes struct {
}
`

		err := gfile.Mkdir(ctrlPath)
		t.AssertNil(err)
		defer gfile.RemoveAll(ctrlPath)

		_, err = genctrl.CGenCtrl{}.Ctrl(ctx, in)
		t.AssertNil(err)

		var (
			genApi       = filepath.Join(apiFolder, "/dict/dict.go")
			genApiExpect = filepath.Join(apiFolder, "/dict/dict_expect.go")
		)
		defer gfile.RemoveAll(genApi)
		t.Assert(gfile.GetContents(genApi), gfile.GetContents(genApiExpect))

		genCtrlFiles, err := gfile.ScanDir(ctrlPath, "*.go", true)
		t.AssertNil(err)
		t.Assert(genCtrlFiles, []string{
			filepath.Join(ctrlPath, "/dict/dict.go"),
			filepath.Join(ctrlPath, "/dict/dict_new.go"),
			filepath.Join(ctrlPath, "/dict/dict_v1_dict_type.go"),
		})

		expectCtrlPath := gtest.DataPath("genctrl", "merge", "add_new_file", "controller")
		expectFiles := []string{
			filepath.Join(expectCtrlPath, "/dict/dict.go"),
			filepath.Join(expectCtrlPath, "/dict/dict_new.go"),
			filepath.Join(expectCtrlPath, "/dict/dict_v1_dict_type.go"),
		}

		// Line Feed maybe \r\n or \n
		expectFilesContent(t, genCtrlFiles, expectFiles)

		// Add a new API file
		newApiFilePath := filepath.Join(apiFolder, "/dict/v1/test_new.go")
		err = gfile.PutContents(newApiFilePath, testNewApiFile)
		t.AssertNil(err)
		defer gfile.RemoveAll(newApiFilePath)

		// Then execute the command
		_, err = genctrl.CGenCtrl{}.Ctrl(ctx, in)
		t.AssertNil(err)

		genApi = filepath.Join(apiFolder, "/dict.go")
		genApiExpect = filepath.Join(apiFolder, "/dict_add_new_ctrl_expect.gotest")

		t.Assert(gfile.GetContents(genApi), gfile.GetContents(genApiExpect))

		genCtrlFiles = append(genCtrlFiles, filepath.Join(ctrlPath, "/dict/dict_v1_test_new.go"))
		// Use the gotest suffix, otherwise the IDE will delete the import
		expectFiles = append(expectFiles, filepath.Join(expectCtrlPath, "/dict/dict_v1_test_new.gotest"))
		// Line Feed maybe \r\n or \n
		expectFilesContent(t, genCtrlFiles, expectFiles)

	})

}

// gf gen ctrl -m
// In the same module, Add the same file to the API
func Test_Gen_Ctrl_UseMerge_AddNewCtrl(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			ctrlPath = gfile.Temp(guid.S())
			// ctrlPath  = gtest.DataPath("issue", "3460", "controller")
			apiFolder = gtest.DataPath("genctrl", "merge", "add_new_ctrl", "api")
			in        = genctrl.CGenCtrlInput{
				SrcFolder: apiFolder,
				DstFolder: ctrlPath,
				Merge:     true,
			}
		)

		err := gfile.Mkdir(ctrlPath)
		t.AssertNil(err)
		defer gfile.RemoveAll(ctrlPath)

		_, err = genctrl.CGenCtrl{}.Ctrl(ctx, in)
		t.AssertNil(err)

		var (
			genApi       = filepath.Join(apiFolder, "/dict/dict.go")
			genApiExpect = filepath.Join(apiFolder, "/dict/dict_expect.go")
		)
		defer gfile.RemoveAll(genApi)
		t.Assert(gfile.GetContents(genApi), gfile.GetContents(genApiExpect))

		genCtrlFiles, err := gfile.ScanDir(ctrlPath, "*.go", true)
		t.AssertNil(err)
		t.Assert(genCtrlFiles, []string{
			filepath.Join(ctrlPath, "/dict/dict.go"),
			filepath.Join(ctrlPath, "/dict/dict_new.go"),
			filepath.Join(ctrlPath, "/dict/dict_v1_dict_type.go"),
		})

		expectCtrlPath := gtest.DataPath("genctrl", "merge", "add_new_ctrl", "controller")
		expectFiles := []string{
			filepath.Join(expectCtrlPath, "/dict/dict.go"),
			filepath.Join(expectCtrlPath, "/dict/dict_new.go"),
			filepath.Join(expectCtrlPath, "/dict/dict_v1_dict_type.go"),
		}

		// Line Feed maybe \r\n or \n
		expectFilesContent(t, genCtrlFiles, expectFiles)

		const testNewApiFile = `

type DictTypeAddReq struct {
	g.Meta
}
type DictTypeAddRes struct {
}
`
		dictModuleFileName := filepath.Join(apiFolder, "/dict/v1/dict_type.go")
		// Save the contents of the file before the changes
		apiFileContents := gfile.GetContents(dictModuleFileName)

		// Add a new API file
		err = gfile.PutContentsAppend(dictModuleFileName, testNewApiFile)
		t.AssertNil(err)

		// ==================================
		// Then execute the command
		_, err = genctrl.CGenCtrl{}.Ctrl(ctx, in)
		t.AssertNil(err)

		genApi = filepath.Join(apiFolder, "/dict.go")
		genApiExpect = filepath.Join(apiFolder, "/dict_add_new_ctrl_expect.gotest")
		t.Assert(gfile.GetContents(genApi), gfile.GetContents(genApiExpect))

		// Use the gotest suffix, otherwise the IDE will delete the import
		expectFiles[2] = filepath.Join(expectCtrlPath, "/dict/dict_v1_test_new.gotest")
		// Line Feed maybe \r\n or \n
		expectFilesContent(t, genCtrlFiles, expectFiles)

		// Restore the contents of the original API file
		err = gfile.PutContents(dictModuleFileName, apiFileContents)
		t.AssertNil(err)
	})

}

// https://github.com/gogf/gf/issues/3460
func Test_Gen_Ctrl_UseMerge_Issue3460(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			ctrlPath = gfile.Temp(guid.S())
			// ctrlPath  = gtest.DataPath("issue", "3460", "controller")
			apiFolder = gtest.DataPath("issue", "3460", "api")
			in        = genctrl.CGenCtrlInput{
				SrcFolder:     apiFolder,
				DstFolder:     ctrlPath,
				WatchFile:     "",
				SdkPath:       "",
				SdkStdVersion: false,
				SdkNoV1:       false,
				Clear:         false,
				Merge:         true,
			}
		)

		err := gfile.Mkdir(ctrlPath)
		t.AssertNil(err)
		defer gfile.RemoveAll(ctrlPath)

		_, err = genctrl.CGenCtrl{}.Ctrl(ctx, in)
		t.AssertNil(err)

		files, err := gfile.ScanDir(ctrlPath, "*.go", true)
		t.AssertNil(err)
		t.Assert(files, []string{
			filepath.Join(ctrlPath, "/hello/hello.go"),
			filepath.Join(ctrlPath, "/hello/hello_new.go"),
			filepath.Join(ctrlPath, "/hello/hello_v1_req.go"),
			filepath.Join(ctrlPath, "/hello/hello_v2_req.go"),
		})

		expectCtrlPath := gtest.DataPath("issue", "3460", "controller")
		expectFiles := []string{
			filepath.Join(expectCtrlPath, "/hello/hello.go"),
			filepath.Join(expectCtrlPath, "/hello/hello_new.go"),
			filepath.Join(expectCtrlPath, "/hello/hello_v1_req.go"),
			filepath.Join(expectCtrlPath, "/hello/hello_v2_req.go"),
		}

		// Line Feed maybe \r\n or \n
		for i, expectFile := range expectFiles {
			val := gfile.GetContents(files[i])
			expect := gfile.GetContents(expectFile)
			t.Assert(val, expect)
		}
	})
}

// https://github.com/gogf/gf/issues/4289
func Test_Gen_Ctrl_UseMerge_Issue4289(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			ctrlPath  = gfile.Temp(guid.S())
			apiFolder = gtest.DataPath("genctrl", "merge", "add_new_ctrl", "api")
			in        = genctrl.CGenCtrlInput{
				SrcFolder: apiFolder,
				DstFolder: ctrlPath,
				Merge:     true,
			}
		)

		err := gfile.Mkdir(ctrlPath)
		t.AssertNil(err)
		defer gfile.RemoveAll(ctrlPath)
		defer gfile.RemoveAll(filepath.Join(apiFolder, "/dict/dict.go"))

		_, err = genctrl.CGenCtrl{}.Ctrl(ctx, in)
		t.AssertNil(err)

		// Add an aliased third-party import whose base name equals the api version.
		ctrlFile := filepath.Join(ctrlPath, "/dict/dict_v1_dict_type.go")
		err = gfile.PutContents(ctrlFile, gstr.Replace(
			gfile.GetContents(ctrlFile),
			"import (",
			"import (\n\tthirdparty \"github.com/example/thirdparty/v1\"\n",
			1,
		))
		t.AssertNil(err)

		// Add a new api, then execute the command again.
		var (
			dictModuleFileName = filepath.Join(apiFolder, "/dict/v1/dict_type.go")
			apiFileContents    = gfile.GetContents(dictModuleFileName)
		)
		defer func() {
			t.AssertNil(gfile.PutContents(dictModuleFileName, apiFileContents))
		}()
		err = gfile.PutContentsAppend(dictModuleFileName, `

type DictTypeAddReq struct {
	g.Meta
}
type DictTypeAddRes struct {
}
`)
		t.AssertNil(err)

		_, err = genctrl.CGenCtrl{}.Ctrl(ctx, in)
		t.AssertNil(err)

		content := gfile.GetContents(ctrlFile)
		t.Assert(gstr.Count(content, ") DictTypeAdd("), 1)
		t.Assert(gstr.Count(content, ") DictTypeAddPage("), 1)
	})
}

// https://github.com/gogf/gf/issues/4954
func Test_Gen_Ctrl_UseMerge_Issue4954(t *testing.T) {
	for _, useClear := range []bool{false, true} {
		gtest.C(t, func(t *gtest.T) {
			var (
				ctrlPath  = gfile.Temp(guid.S())
				apiFolder = gtest.DataPath("genctrl", "merge", "add_new_ctrl", "api")
				in        = genctrl.CGenCtrlInput{
					SrcFolder: apiFolder,
					DstFolder: ctrlPath,
					Merge:     true,
					Clear:     useClear,
				}
			)

			err := gfile.Mkdir(ctrlPath)
			t.AssertNil(err)
			defer func() {
				t.AssertNil(gfile.RemoveAll(ctrlPath))
			}()
			defer func() {
				t.AssertNil(gfile.RemoveAll(filepath.Join(apiFolder, "/dict/dict.go")))
			}()

			_, err = genctrl.CGenCtrl{}.Ctrl(ctx, in)
			t.AssertNil(err)

			// Add an unaliased third-party import whose base name equals the api version, before the api import.
			ctrlFile := filepath.Join(ctrlPath, "/dict/dict_v1_dict_type.go")
			err = gfile.PutContents(ctrlFile, gstr.Replace(
				gfile.GetContents(ctrlFile),
				"import (",
				"import (\n\t\"github.com/example/thirdparty/v1\"\n",
				1,
			))
			t.AssertNil(err)

			// Add a new api, then execute the command again.
			var (
				dictModuleFileName = filepath.Join(apiFolder, "/dict/v1/dict_type.go")
				apiFileContents    = gfile.GetContents(dictModuleFileName)
			)
			defer func() {
				t.AssertNil(gfile.PutContents(dictModuleFileName, apiFileContents))
			}()
			err = gfile.PutContentsAppend(dictModuleFileName, `

type DictTypeAddReq struct {
	g.Meta
}
type DictTypeAddRes struct {
}
`)
			t.AssertNil(err)

			_, err = genctrl.CGenCtrl{}.Ctrl(ctx, in)
			t.AssertNil(err)

			content := gfile.GetContents(ctrlFile)
			t.Assert(gstr.Count(content, ") DictTypeAdd("), 1)
			t.Assert(gstr.Count(content, ") DictTypeAddPage("), 1)
		})
	}
}

// https://github.com/gogf/gf/issues/4979
func Test_Gen_Ctrl_UseMerge_Issue4979(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			ctrlPath  = gfile.Temp(guid.S())
			apiFolder = gtest.DataPath("genctrl", "merge", "add_new_ctrl", "api")
			in        = genctrl.CGenCtrlInput{
				SrcFolder: apiFolder,
				DstFolder: ctrlPath,
				Merge:     true,
			}
		)

		err := gfile.Mkdir(ctrlPath)
		t.AssertNil(err)
		defer func() {
			t.AssertNil(gfile.RemoveAll(ctrlPath))
		}()

		// First run: generate the controller files.
		_, err = genctrl.CGenCtrl{}.Ctrl(ctx, in)
		t.AssertNil(err)

		// The run also generates the api interface file; remove it afterwards.
		defer func() {
			t.AssertNil(gfile.RemoveAll(filepath.Join(apiFolder, "/dict/dict.go")))
		}()

		// Rewrite the generated *_new.go to use a parameterized constructor,
		// as in the issue: the existing NewV1 takes parameters.
		// The fixture intentionally declares only the constructor (no
		// ControllerV1 type), so the second run must detect it through the
		// function-name check rather than the type check.
		newFilePath := filepath.Join(ctrlPath, "/dict/dict_new.go")
		parameterized := `// =================================================================================
// This is auto-generated by GoFrame CLI tool only once. Fill this file as you wish.
// =================================================================================

package dict

import (
	"github.com/gogf/gf/cmd/gf/v2/internal/cmd/testdata/genctrl/merge/add_new_ctrl/api/dict"
)

func NewV1(greeting string) dict.IDictV1 {
	return &ControllerV1{greeting: greeting}
}
`
		err = gfile.PutContents(newFilePath, parameterized)
		t.AssertNil(err)

		// Add a new API item so the second run has something to generate.
		dictModuleFileName := filepath.Join(apiFolder, "/dict/v1/dict_type.go")
		apiFileContents := gfile.GetContents(dictModuleFileName)
		defer func() {
			t.AssertNil(gfile.PutContents(dictModuleFileName, apiFileContents))
		}()
		err = gfile.PutContentsAppend(dictModuleFileName, `

type DictTypeAddReq struct {
	g.Meta
}
type DictTypeAddRes struct {
}
`)
		t.AssertNil(err)

		// Second run: the parameterized constructor must not be duplicated.
		_, err = genctrl.CGenCtrl{}.Ctrl(ctx, in)
		t.AssertNil(err)

		content := gfile.GetContents(newFilePath)
		t.Assert(gstr.Count(content, "func NewV1("), 1)
		t.Assert(gstr.Contains(content, "func NewV1(greeting string)"), true)
		// The split check appends only the missing piece: the constructor
		// already exists, so only the type is appended, exactly once.
		t.Assert(gstr.Count(content, "type ControllerV1 struct{}"), 1)
	})
}

// https://github.com/gogf/gf/issues/4979
// The controller type exists but the constructor is missing: the second run
// must append only the constructor function, without duplicating the type.
func Test_Gen_Ctrl_UseMerge_Issue4979_TypeOnly(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			ctrlPath  = gfile.Temp(guid.S())
			apiFolder = gtest.DataPath("genctrl", "merge", "add_new_ctrl", "api")
			in        = genctrl.CGenCtrlInput{
				SrcFolder: apiFolder,
				DstFolder: ctrlPath,
				Merge:     true,
			}
		)

		err := gfile.Mkdir(ctrlPath)
		t.AssertNil(err)
		defer func() {
			t.AssertNil(gfile.RemoveAll(ctrlPath))
		}()

		// First run: generate the controller files.
		_, err = genctrl.CGenCtrl{}.Ctrl(ctx, in)
		t.AssertNil(err)

		// The run also generates the api interface file; remove it afterwards.
		defer func() {
			t.AssertNil(gfile.RemoveAll(filepath.Join(apiFolder, "/dict/dict.go")))
		}()

		// Rewrite the generated *_new.go to declare only the controller
		// type, with no constructor function.
		newFilePath := filepath.Join(ctrlPath, "/dict/dict_new.go")
		typeOnly := `// =================================================================================
// This is auto-generated by GoFrame CLI tool only once. Fill this file as you wish.
// =================================================================================

package dict

import (
	"github.com/gogf/gf/cmd/gf/v2/internal/cmd/testdata/genctrl/merge/add_new_ctrl/api/dict"
)

type ControllerV1 struct{}
`
		err = gfile.PutContents(newFilePath, typeOnly)
		t.AssertNil(err)

		// Add a new API item so the second run has something to generate.
		dictModuleFileName := filepath.Join(apiFolder, "/dict/v1/dict_type.go")
		apiFileContents := gfile.GetContents(dictModuleFileName)
		defer func() {
			t.AssertNil(gfile.PutContents(dictModuleFileName, apiFileContents))
		}()
		err = gfile.PutContentsAppend(dictModuleFileName, `

type DictTypeAddReq struct {
	g.Meta
}
type DictTypeAddRes struct {
}
`)
		t.AssertNil(err)

		// Second run: the missing constructor must be appended, and the
		// type must not be duplicated.
		_, err = genctrl.CGenCtrl{}.Ctrl(ctx, in)
		t.AssertNil(err)

		content := gfile.GetContents(newFilePath)
		t.Assert(gstr.Count(content, "type ControllerV1 struct{}"), 1)
		t.Assert(gstr.Count(content, "func NewV1("), 1)
		t.Assert(gstr.Contains(content, "func NewV1() dict.IDictV1"), true)
	})
}

// Test_Gen_Ctrl_DryRunMissingDst verifies dry-run generation records the planned
// controller files without failing when the destination module folder is absent.
func Test_Gen_Ctrl_DryRunMissingDst(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			path      = gfile.Temp(guid.S())
			apiFolder = gtest.DataPath("genctrl", "default", "api")
			planFile  = gfile.Temp(guid.S() + ".plan")
			dstFolder = filepath.Join(path, "internal", "controller")
			in        = genctrl.CGenCtrlInput{
				SrcFolder: apiFolder,
				DstFolder: dstFolder,
			}
		)
		defer func() {
			t.AssertNil(gfile.RemoveAll(path))
			t.AssertNil(gfile.Remove(planFile))
		}()
		t.AssertNil(gutil.FillStructWithDefault(&in))
		t.Setenv(pathguard.EnvDryRun, "1")
		t.Setenv(pathguard.EnvPlanFile, planFile)

		_, err := genctrl.CGenCtrl{}.Ctrl(ctx, in)
		t.AssertNil(err)

		entries, err := pathguard.ReadPlanFile(planFile)
		t.AssertNil(err)
		t.Assert(gfile.Exists(filepath.Join(dstFolder, "article")), false)
		expectedPath := filepath.ToSlash(filepath.Join(dstFolder, "article", "article.go"))
		plannedCreate := false
		for _, entry := range entries {
			if entry.Path == expectedPath && entry.Action == pathguard.ActionCreate {
				plannedCreate = true
			}
		}
		t.Assert(plannedCreate, true)
	})
}
