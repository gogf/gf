// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gfile_test

import (
	"net"
	"os"
	"runtime"
	"testing"

	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/test/gtest"
	"github.com/gogf/gf/v2/util/guid"
)

func Test_Copy(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			paths  = "/testfile_copyfile1.txt"
			topath = "/testfile_copyfile2.txt"
		)

		createTestFile(paths, "")
		defer delTestFiles(paths)

		t.Assert(gfile.Copy(testpath()+paths, testpath()+topath), nil)
		defer delTestFiles(topath)

		t.Assert(gfile.IsFile(testpath()+topath), true)
		t.AssertNE(gfile.Copy(paths, ""), nil)
		t.AssertNE(gfile.Copy("", topath), nil)
	})
}

func Test_Copy_File_To_Dir(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			src = gtest.DataPath("dir1", "file1")
			dst = gfile.Temp(guid.S(), "dir2")
		)
		err := gfile.Mkdir(dst)
		t.AssertNil(err)
		defer gfile.Remove(dst)

		err = gfile.Copy(src, dst)
		t.AssertNil(err)

		expectPath := gfile.Join(dst, "file1")
		t.Assert(gfile.GetContents(expectPath), gfile.GetContents(src))
	})
}

func Test_Copy_Dir_To_File(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			src = gtest.DataPath("dir1")
			dst = gfile.Temp(guid.S(), "file2")
		)
		f, err := gfile.Create(dst)
		t.AssertNil(err)
		defer f.Close()
		defer gfile.Remove(dst)

		err = gfile.Copy(src, dst)
		t.AssertNE(err, nil)
	})
}

func Test_CopyFile(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			paths  = "/testfile_copyfile1.txt"
			topath = "/testfile_copyfile2.txt"
		)

		createTestFile(paths, "")
		defer delTestFiles(paths)

		t.Assert(gfile.CopyFile(testpath()+paths, testpath()+topath), nil)
		defer delTestFiles(topath)

		t.Assert(gfile.IsFile(testpath()+topath), true)
		t.AssertNE(gfile.CopyFile(paths, ""), nil)
		t.AssertNE(gfile.CopyFile("", topath), nil)
	})
	// Content replacement.
	gtest.C(t, func(t *gtest.T) {
		src := gfile.Temp(gtime.TimestampNanoStr())
		dst := gfile.Temp(gtime.TimestampNanoStr())
		srcContent := "1"
		dstContent := "1"
		t.Assert(gfile.PutContents(src, srcContent), nil)
		t.Assert(gfile.PutContents(dst, dstContent), nil)
		t.Assert(gfile.GetContents(src), srcContent)
		t.Assert(gfile.GetContents(dst), dstContent)

		t.Assert(gfile.CopyFile(src, dst), nil)
		t.Assert(gfile.GetContents(src), srcContent)
		t.Assert(gfile.GetContents(dst), srcContent)
	})
	// Set mode
	gtest.C(t, func(t *gtest.T) {
		var (
			src     = "/testfile_copyfile1.txt"
			dst     = "/testfile_copyfile2.txt"
			dstMode = os.FileMode(0600)
		)
		t.AssertNil(createTestFile(src, ""))
		defer delTestFiles(src)

		t.Assert(gfile.CopyFile(testpath()+src, testpath()+dst, gfile.CopyOption{Mode: dstMode}), nil)
		defer delTestFiles(dst)

		dstStat, err := gfile.Stat(testpath() + dst)
		t.AssertNil(err)
		t.Assert(dstStat.Mode().Perm(), dstMode)
	})
	// Preserve src file's mode
	gtest.C(t, func(t *gtest.T) {
		var (
			src = "/testfile_copyfile1.txt"
			dst = "/testfile_copyfile2.txt"
		)
		t.AssertNil(createTestFile(src, ""))
		defer delTestFiles(src)

		t.Assert(gfile.CopyFile(testpath()+src, testpath()+dst, gfile.CopyOption{PreserveMode: true}), nil)
		defer delTestFiles(dst)

		srcStat, err := gfile.Stat(testpath() + src)
		t.AssertNil(err)
		dstStat, err := gfile.Stat(testpath() + dst)
		t.AssertNil(err)
		t.Assert(srcStat.Mode().Perm(), dstStat.Mode().Perm())
	})
}

func Test_CopyDir(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			dirPath1 = "/test-copy-dir1"
			dirPath2 = "/test-copy-dir2"
		)
		haveList := []string{
			"t1.txt",
			"t2.txt",
		}
		createDir(dirPath1)
		for _, v := range haveList {
			t.Assert(createTestFile(dirPath1+"/"+v, ""), nil)
		}
		defer delTestFiles(dirPath1)

		var (
			yfolder  = testpath() + dirPath1
			tofolder = testpath() + dirPath2
		)

		if gfile.IsDir(tofolder) {
			t.Assert(gfile.Remove(tofolder), nil)
			t.Assert(gfile.Remove(""), nil)
		}

		t.Assert(gfile.CopyDir(yfolder, tofolder), nil)
		defer delTestFiles(tofolder)

		t.Assert(gfile.IsDir(yfolder), true)

		for _, v := range haveList {
			t.Assert(gfile.IsFile(yfolder+"/"+v), true)
		}

		t.Assert(gfile.IsDir(tofolder), true)

		for _, v := range haveList {
			t.Assert(gfile.IsFile(tofolder+"/"+v), true)
		}

		t.Assert(gfile.Remove(tofolder), nil)
		t.Assert(gfile.Remove(""), nil)
	})
	// Content replacement.
	gtest.C(t, func(t *gtest.T) {
		src := gfile.Temp(gtime.TimestampNanoStr(), gtime.TimestampNanoStr())
		dst := gfile.Temp(gtime.TimestampNanoStr(), gtime.TimestampNanoStr())
		defer func() {
			gfile.Remove(src)
			gfile.Remove(dst)
		}()
		srcContent := "1"
		dstContent := "1"
		t.Assert(gfile.PutContents(src, srcContent), nil)
		t.Assert(gfile.PutContents(dst, dstContent), nil)
		t.Assert(gfile.GetContents(src), srcContent)
		t.Assert(gfile.GetContents(dst), dstContent)

		err := gfile.CopyDir(gfile.Dir(src), gfile.Dir(dst))
		t.AssertNil(err)
		t.Assert(gfile.GetContents(src), srcContent)
		t.Assert(gfile.GetContents(dst), srcContent)

		t.AssertNE(gfile.CopyDir(gfile.Dir(src), ""), nil)
		t.AssertNE(gfile.CopyDir("", gfile.Dir(dst)), nil)
	})
}

func Test_CopyDir_Option_SubDir(t *testing.T) {
	// Preserve the mode of files and directories in subdirectories.
	gtest.C(t, func(t *gtest.T) {
		var (
			src     = gfile.Temp(guid.S())
			dst     = gfile.Temp(guid.S())
			subDir  = gfile.Join("sub", "dir")
			subFile = gfile.Join(subDir, "file.txt")
		)
		t.AssertNil(gfile.PutContents(gfile.Join(src, subFile), "content"))
		t.AssertNil(gfile.Chmod(gfile.Join(src, subFile), 0444))
		t.AssertNil(gfile.Chmod(gfile.Join(src, subDir), 0555))
		defer func() {
			// Make them writable again, or else they cannot be removed.
			for _, path := range []string{src, dst} {
				t.AssertNil(gfile.Chmod(gfile.Join(path, subDir), 0755))
				t.AssertNil(gfile.Chmod(gfile.Join(path, subFile), 0644))
				t.AssertNil(gfile.Remove(path))
			}
		}()

		t.AssertNil(gfile.CopyDir(src, dst, gfile.CopyOption{PreserveMode: true}))
		t.Assert(gfile.GetContents(gfile.Join(dst, subFile)), "content")
		for _, path := range []string{subDir, subFile} {
			srcStat, err := gfile.Stat(gfile.Join(src, path))
			t.AssertNil(err)
			dstStat, err := gfile.Stat(gfile.Join(dst, path))
			t.AssertNil(err)
			t.Assert(dstStat.Mode().Perm(), srcStat.Mode().Perm())
		}
	})
	// Use the given mode for files in subdirectories.
	gtest.C(t, func(t *gtest.T) {
		var (
			src     = gfile.Temp(guid.S())
			dst     = gfile.Temp(guid.S())
			subFile = gfile.Join("sub", "file.txt")
			mode    = os.FileMode(0555)
		)
		t.AssertNil(gfile.PutContents(gfile.Join(src, subFile), "content"))
		defer func() {
			t.AssertNil(gfile.Remove(src))
		}()
		defer func() {
			for _, path := range []string{"", "sub", subFile} {
				t.AssertNil(gfile.Chmod(gfile.Join(dst, path), 0755))
			}
			t.AssertNil(gfile.Remove(dst))
		}()

		srcStat, err := gfile.Stat(gfile.Join(src, subFile))
		t.AssertNil(err)
		t.AssertNE(srcStat.Mode().Perm(), mode)

		t.AssertNil(gfile.CopyDir(src, dst, gfile.CopyOption{Mode: mode}))
		dstStat, err := gfile.Stat(gfile.Join(dst, subFile))
		t.AssertNil(err)
		t.Assert(dstStat.Mode().Perm()&0222, os.FileMode(0))
		assertDirMode(t, dst, mode)
		assertDirMode(t, gfile.Join(dst, "sub"), mode)
	})
	// The given mode is not limited by umask, and existing directories keep their mode.
	gtest.C(t, func(t *gtest.T) {
		var (
			src  = gfile.Temp(guid.S())
			dst  = gfile.Temp(guid.S())
			mode = os.FileMode(0777)
		)
		t.AssertNil(gfile.PutContents(gfile.Join(src, "sub", "file.txt"), "content"))
		defer gfile.Remove(src)
		t.AssertNil(os.Mkdir(dst, 0700))
		defer gfile.Remove(dst)

		t.AssertNil(gfile.CopyDir(src, dst, gfile.CopyOption{Mode: mode}))
		assertDirMode(t, dst, 0700)
		assertDirMode(t, gfile.Join(dst, "sub"), mode)
	})
}

// assertDirMode asserts the permission bits of a directory.
// Windows does not store them for directories.
func assertDirMode(t *gtest.T, path string, mode os.FileMode) {
	if runtime.GOOS == "windows" {
		return
	}
	stat, err := gfile.Stat(path)
	t.AssertNil(err)
	t.Assert(stat.Mode().Perm(), mode)
}

func Test_CopyDir_Error(t *testing.T) {
	// The destination directory cannot be created.
	gtest.C(t, func(t *gtest.T) {
		var (
			src  = gfile.Temp(guid.S())
			file = gfile.Temp(guid.S())
		)
		t.AssertNil(gfile.Mkdir(src))
		defer gfile.Remove(src)
		t.AssertNil(gfile.PutContents(file, "content"))
		defer gfile.Remove(file)

		t.AssertNE(gfile.CopyDir(src, gfile.Join(file, "sub")), nil)
	})
	// The mode is also set if copying an entry fails.
	gtest.C(t, func(t *gtest.T) {
		if runtime.GOOS == "windows" {
			return
		}
		var (
			src = gfile.Temp(guid.S())
			dst = gfile.Temp(guid.S())
		)
		t.AssertNil(gfile.Mkdir(src))
		// A socket cannot be opened as a file, not even by root.
		listener, err := net.Listen("unix", gfile.Join(src, "s"))
		t.AssertNil(err)
		t.AssertNil(gfile.Chmod(src, 0555))
		defer func() {
			t.AssertNil(gfile.Chmod(src, 0755))
			t.AssertNil(listener.Close())
			t.AssertNil(gfile.Remove(src))
			t.AssertNil(gfile.Chmod(dst, 0755))
			t.AssertNil(gfile.Remove(dst))
		}()

		t.AssertNE(gfile.CopyDir(src, dst, gfile.CopyOption{PreserveMode: true}), nil)
		assertDirMode(t, dst, 0555)
	})
}
