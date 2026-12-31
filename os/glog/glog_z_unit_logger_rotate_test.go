// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package glog_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/gogf/gf/v2/encoding/gcompress"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/os/glog"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/test/gtest"
	"github.com/gogf/gf/v2/text/gstr"
)

var (
	ctx = context.TODO()
)

func Test_Rotate_Size(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		l := glog.New()
		p := gfile.Temp(gtime.TimestampNanoStr())
		err := l.SetConfigWithMap(g.Map{
			"Path":                 p,
			"File":                 "access.log",
			"StdoutPrint":          false,
			"RotateSize":           10,
			"RotateBackupLimit":    2,
			"RotateBackupExpire":   5 * time.Second,
			"RotateBackupCompress": 9,
			"RotateCheckInterval":  time.Second, // For unit testing only.
		})
		t.AssertNil(err)
		defer gfile.Remove(p)

		s := "1234567890abcdefg"
		for i := 0; i < 8; i++ {
			l.Print(ctx, s)
			time.Sleep(time.Second)
		}

		logFiles, err := gfile.ScanDirFile(p, "access*")
		t.AssertNil(err)

		for _, v := range logFiles {
			content := gfile.GetContents(v)
			t.AssertIN(gstr.Count(content, s), []int{1, 2})
		}

		time.Sleep(time.Second * 3)

		files, err := gfile.ScanDirFile(p, "*.gz")
		t.AssertNil(err)
		t.Assert(len(files), 2)

		time.Sleep(time.Second * 5)
		files, err = gfile.ScanDirFile(p, "*.gz")
		t.AssertNil(err)
		t.Assert(len(files), 0)
	})
}

func Test_Rotate_Expire(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		l := glog.New()
		p := gfile.Temp(gtime.TimestampNanoStr())
		err := l.SetConfigWithMap(g.Map{
			"Path":                 p,
			"File":                 "access.log",
			"StdoutPrint":          false,
			"RotateExpire":         time.Second,
			"RotateBackupLimit":    2,
			"RotateBackupExpire":   5 * time.Second,
			"RotateBackupCompress": 9,
			"RotateCheckInterval":  time.Second, // For unit testing only.
		})
		t.AssertNil(err)
		defer gfile.Remove(p)

		s := "1234567890abcdefg"
		for i := 0; i < 10; i++ {
			l.Print(ctx, s)
		}

		files, err := gfile.ScanDirFile(p, "*.gz")
		t.AssertNil(err)
		t.Assert(len(files), 0)

		t.Assert(gstr.Count(gfile.GetContents(gfile.Join(p, "access.log")), s), 10)

		time.Sleep(time.Second * 3)

		filenames, err := gfile.ScanDirFile(p, "*")
		t.Log(filenames, err)
		files, err = gfile.ScanDirFile(p, "*.gz")
		t.AssertNil(err)
		t.Assert(len(files), 1)

		t.Assert(gstr.Count(gfile.GetContents(gfile.Join(p, "access.log")), s), 0)

		time.Sleep(time.Second * 5)
		files, err = gfile.ScanDirFile(p, "*.gz")
		t.AssertNil(err)
		t.Assert(len(files), 0)
	})
}

// rotateTestBackup creates a rotated file for the logging file `name` under `path`, which is `age` old.
func rotateTestBackup(t *gtest.T, path, name string, age time.Duration) string {
	var (
		mtime = time.Now().Add(-age)
		file  = gfile.Join(path, gfile.Dir(name), gfile.Name(name)+"."+mtime.Format("20060102150405")+"123456.log")
	)
	t.AssertNil(gfile.PutContents(file, "content"))
	t.AssertNil(os.Chtimes(file, mtime, mtime))
	return file
}

// The rotation checks of a logger should not touch the files of other loggers in the same directory.
func Test_Rotate_IgnoreFilesOfOtherLoggers(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		p := gfile.Temp(gtime.TimestampNanoStr())
		defer gfile.Remove(p)

		var (
			own1   = rotateTestBackup(t, p, "2020-01-01.log", 3*time.Hour)
			own2   = rotateTestBackup(t, p, "2020-01-02.log", 2*time.Hour)
			others = []string{
				rotateTestBackup(t, p, "audit.log", 9*time.Hour),
				rotateTestBackup(t, p, "audit-2020-01-01.log", 8*time.Hour),
				rotateTestBackup(t, p, "sql/2020-01-01.log", 7*time.Hour),
				rotateTestBackup(t, p, "2020-01-01.log.log", 6*time.Hour),
			}
			live = gfile.Join(p, "payment.log")
			old  = time.Now().Add(-5 * time.Hour)
		)
		t.AssertNil(gfile.PutContents(live, "content"))
		t.AssertNil(os.Chtimes(live, old, old))

		l := glog.New()
		t.AssertNil(l.SetConfigWithMap(g.Map{
			"Path":                 p,
			"StdoutPrint":          false,
			"RotateExpire":         time.Hour,
			"RotateBackupLimit":    1,
			"RotateBackupCompress": 9,
		}))
		l.Print(ctx, "test")

		t.Assert(gfile.Exists(own1+".gz"), false)
		t.Assert(gfile.Exists(own2+".gz"), true)
		t.Assert(gfile.Exists(own1), false)
		t.Assert(gfile.Exists(own2), false)
		for _, file := range others {
			t.Assert(gfile.Exists(file), true)
		}
		t.Assert(gfile.Exists(live), true)
	})
}

// Test_Rotate_FixedDateWidth keeps shorter numeric names out of expiry and backup cleanup.
func Test_Rotate_FixedDateWidth(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			path   = t.TempDir()
			live   = gfile.Join(path, "app-42.log")
			backup = rotateTestBackup(t, path, "app-42.log", 3*time.Hour)
			own    = gfile.Join(path, "app-19980221.log")
			old    = time.Now().Add(-2 * time.Hour)
		)
		for _, file := range []string{live, own} {
			t.AssertNil(gfile.PutContents(file, "content"))
			t.AssertNil(os.Chtimes(file, old, old))
		}
		l := glog.New()
		t.AssertNil(l.SetConfigWithMap(g.Map{
			"Path":               path,
			"File":               "app-{Ymd}.log",
			"StdoutPrint":        false,
			"RotateExpire":       time.Hour,
			"RotateBackupExpire": time.Hour,
			"RotateBackupLimit":  0,
		}))
		l.Print(ctx, "test")
		t.Assert(gfile.Exists(own), false)
		t.Assert(gfile.GetContents(live), "content")
		t.Assert(gfile.GetContents(backup), "content")
	})
}

// The cloned loggers share the rotation feature, which should check the files of all of them.
func Test_Rotate_ClonedLoggers(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		p := gfile.Temp(gtime.TimestampNanoStr())
		defer gfile.Remove(p)

		l := glog.New()
		t.AssertNil(l.SetConfigWithMap(g.Map{
			"Path":                p,
			"File":                "server.log",
			"StdoutPrint":         false,
			"RotateSize":          "10M",
			"RotateBackupLimit":   1,
			"RotateCheckInterval": time.Second, // For unit testing only.
		}))
		l.Print(ctx, "test")

		access := l.Clone()
		access.SetFile("access-{Ymd}.log")

		// The files are checked when the cloned logger prints for the first time.
		old1 := rotateTestBackup(t, p, "access-20200101.log", 5*time.Hour)
		old2 := rotateTestBackup(t, p, "access-20200102.log", 4*time.Hour)
		access.Print(ctx, "test")
		t.Assert(gfile.Exists(old1), false)
		t.Assert(gfile.Exists(old2), true)

		// The files in sub-folder have their own checks.
		sub1 := rotateTestBackup(t, p, "sub/server.log", 5*time.Hour)
		sub2 := rotateTestBackup(t, p, "sub/server.log", 4*time.Hour)
		l.Cat("sub").Print(ctx, "test")
		t.Assert(gfile.Exists(sub1), false)
		t.Assert(gfile.Exists(sub2), true)

		// The files of all loggers are checked timely, the backups of each one are limited separately,
		// using the configuration of the logger that prints to them.
		debug := l.Clone()
		config := debug.GetConfig()
		config.File = "debug.log"
		config.RotateBackupLimit = 2
		t.AssertNil(debug.SetConfig(config))
		debug.Print(ctx, "test")
		var (
			old3   = rotateTestBackup(t, p, "access-20200103.log", 3*time.Hour)
			sub3   = rotateTestBackup(t, p, "sub/server.log", 3*time.Hour)
			server = rotateTestBackup(t, p, "server.log", 9*time.Hour)
			debug1 = rotateTestBackup(t, p, "debug.log", 8*time.Hour)
			debug2 = rotateTestBackup(t, p, "debug.log", 7*time.Hour)
			debug3 = rotateTestBackup(t, p, "debug.log", 6*time.Hour)
		)
		time.Sleep(3 * time.Second)
		t.Assert(gfile.Exists(old2), false)
		t.Assert(gfile.Exists(old3), true)
		t.Assert(gfile.Exists(sub2), false)
		t.Assert(gfile.Exists(sub3), true)
		t.Assert(gfile.Exists(server), true)
		t.Assert(gfile.Exists(debug1), false)
		t.Assert(gfile.Exists(debug2), true)
		t.Assert(gfile.Exists(debug3), true)
	})
}

// A rotated file that matches the file patterns of several cloned loggers should be compressed only once,
// and the latest configuration should be used.
func Test_Rotate_ClonedLoggers_SameFile(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		p := gfile.Temp(gtime.TimestampNanoStr())
		defer gfile.Remove(p)

		l := glog.New()
		t.AssertNil(l.SetConfigWithMap(g.Map{
			"Path":                 p,
			"File":                 "app-{Ymd}.log",
			"StdoutPrint":          false,
			"RotateSize":           "10M",
			"RotateBackupLimit":    1,
			"RotateBackupCompress": 9,
			"RotateCheckInterval":  time.Second, // For unit testing only.
		}))
		l.Line().Print(ctx, "test")
		l.File("app-20200101.log").Print(ctx, "test")
		l.File("./app-{Ymd}.log").Print(ctx, "test")

		t.AssertNil(l.SetConfigWithMap(g.Map{"RotateBackupLimit": 2}))
		l.Print(ctx, "test")
		l.File("app-20200101.log").Print(ctx, "test")
		l.File("./app-{Ymd}.log").Print(ctx, "test")

		file1 := rotateTestBackup(t, p, "app-20200101.log", 2*time.Hour)
		file2 := rotateTestBackup(t, p, "app-20200101.log", time.Hour)
		time.Sleep(3 * time.Second)
		for _, file := range []string{file1, file2} {
			t.Assert(gfile.Exists(file), false)
			content, err := gcompress.UnGzip(gfile.GetBytes(file + ".gz"))
			t.AssertNil(err)
			t.Assert(content, "content")
		}
	})
}
