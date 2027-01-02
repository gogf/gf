// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file tests explicit UploadFile multipart uploading, PostForm protection,
// DisableAutoFileUpload / SetAutoFileUpload(false) hardening, and v2 "@file:" compatibility.

package gclient_test

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/gclient"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/test/gtest"
	"github.com/gogf/gf/v2/util/guid"
)

// failingReader implements io.Reader and always returns an error for testing copy failures.
type failingReader struct{}

// Read always returns an I/O error.
func (failingReader) Read([]byte) (int, error) {
	return 0, errors.New("read failed")
}

// Test_Client_Security_DisableAutoFileUpload verifies that DisableAutoFileUpload and
// SetAutoFileUpload(false) prevent "@file:" string values from reading local files,
// and that PostForm is always protected by default.
func Test_Client_Security_DisableAutoFileUpload(t *testing.T) {
	var (
		secretContent = "TOP_SECRET_LOCAL_FILE_CONTENT"
		secretPath    = filepath.Join(t.TempDir(), "secret.txt")
	)
	gtest.AssertNil(os.WriteFile(secretPath, []byte(secretContent), 0o600))

	s := g.Server(guid.S())
	s.BindHandler("/echo", func(r *ghttp.Request) {
		if r.GetUploadFile("msg") != nil || r.GetUploadFile("file") != nil {
			r.Response.Write("UNEXPECTED_UPLOAD")
			return
		}
		r.Response.Write(r.GetBodyString())
	})
	s.BindHandler("/field", func(r *ghttp.Request) {
		if r.GetUploadFile("msg") != nil || r.GetUploadFile("file") != nil {
			r.Response.Write("UNEXPECTED_UPLOAD")
			return
		}
		r.Response.Write(r.Get("msg"))
	})
	s.SetDumpRouterMap(false)
	gtest.AssertNil(s.Start())
	defer func() {
		gtest.AssertNil(s.Shutdown())
	}()

	time.Sleep(100 * time.Millisecond)
	prefix := fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort())

	// PostForm must never trigger "@file:" file upload even on the default v2 client.
	gtest.C(t, func(t *gtest.T) {
		c := gclient.New().SetPrefix(prefix)
		payload := "&file=@file:" + secretPath + "&x=1"
		resp, err := c.PostForm(ctx, "/field", map[string]string{
			"msg": payload,
		})
		t.AssertNil(err)
		defer func() {
			t.AssertNil(resp.Close())
		}()
		got := resp.ReadAllString()
		t.Assert(got, payload)
		t.Assert(strings.Contains(got, secretContent), false)
	})

	// Map parameter with DisableAutoFileUpload must URL-encode "@file:" and never upload the local file.
	gtest.C(t, func(t *gtest.T) {
		c := gclient.New().SetPrefix(prefix).DisableAutoFileUpload()
		payload := "@file:" + secretPath + "&injected=1"
		content := c.PostContent(ctx, "/field", g.Map{
			"msg": payload,
		})
		t.Assert(content, payload)
		t.Assert(strings.Contains(content, secretContent), false)
	})

	// Struct parameter with SetAutoFileUpload(false) must never upload the local file.
	gtest.C(t, func(t *gtest.T) {
		type reqData struct {
			Msg string `json:"msg"`
		}
		c := gclient.New().SetPrefix(prefix).SetAutoFileUpload(false)
		content := c.PostContent(ctx, "/field", reqData{
			Msg: "@file:" + secretPath,
		})
		t.Assert(content, "@file:"+secretPath)
		t.Assert(strings.Contains(content, secretContent), false)
	})

	// NoUrlEncode with DisableAutoFileUpload must still not trigger file upload.
	gtest.C(t, func(t *gtest.T) {
		c := gclient.New().SetPrefix(prefix).DisableAutoFileUpload().NoUrlEncode()
		body := c.PostContent(ctx, "/echo", g.Map{
			"msg": "@file:" + secretPath,
		})
		t.Assert(body, "msg=@file:"+secretPath)
		t.Assert(strings.Contains(body, secretContent), false)
	})

	// Raw form string parameter with DisableAutoFileUpload must not trigger file upload.
	gtest.C(t, func(t *gtest.T) {
		c := gclient.New().SetPrefix(prefix).DisableAutoFileUpload()
		body := c.PostContent(ctx, "/echo", "file=@file:"+secretPath)
		t.Assert(body, "file=@file:"+secretPath)
		t.Assert(strings.Contains(body, secretContent), false)
	})

	// Explicit application/x-www-form-urlencoded with DisableAutoFileUpload must stay URL-encoded.
	gtest.C(t, func(t *gtest.T) {
		c := gclient.New().SetPrefix(prefix).DisableAutoFileUpload().ContentType("application/x-www-form-urlencoded")
		body := c.PostContent(ctx, "/echo", g.Map{
			"msg": "@file:" + secretPath,
		})
		t.Assert(strings.Contains(body, "msg=%40file%3A"), true)
		t.Assert(strings.Contains(body, secretContent), false)
	})
}

// Test_Client_UploadFile_Explicit verifies explicit typed UploadFile multipart uploading
// for path-backed files, reader-backed files, slices, structs, and error validation,
// including when DisableAutoFileUpload is enabled.
func Test_Client_UploadFile_Explicit(t *testing.T) {
	var (
		dir   = t.TempDir()
		file1 = filepath.Join(dir, "one.txt")
		file2 = filepath.Join(dir, "two.txt")
	)
	gtest.AssertNil(os.WriteFile(file1, []byte("alpha"), 0o600))
	gtest.AssertNil(os.WriteFile(file2, []byte("beta"), 0o600))

	s := g.Server(guid.S())
	s.BindHandler("/single", func(r *ghttp.Request) {
		upload := r.GetUploadFile("file")
		if upload == nil {
			r.Response.Write("no-file")
			return
		}
		f, err := upload.Open()
		if err != nil {
			r.Response.Write("open-err:" + err.Error())
			return
		}
		content, readErr := io.ReadAll(f)
		if closeErr := f.Close(); closeErr != nil {
			r.Response.Write("close-err:" + closeErr.Error())
			return
		}
		if readErr != nil {
			r.Response.Write("read-err:" + readErr.Error())
			return
		}
		r.Response.Writef("%s:%s:%s", upload.Filename, string(content), r.Get("field").String())
	})
	s.BindHandler("/multi", func(r *ghttp.Request) {
		uploads := r.GetUploadFiles("files")
		if len(uploads) == 0 {
			r.Response.Write("no-files")
			return
		}
		var parts []string
		for _, upload := range uploads {
			f, err := upload.Open()
			if err != nil {
				r.Response.Write("open-err:" + err.Error())
				return
			}
			content, readErr := io.ReadAll(f)
			if closeErr := f.Close(); closeErr != nil {
				r.Response.Write("close-err:" + closeErr.Error())
				return
			}
			if readErr != nil {
				r.Response.Write("read-err:" + readErr.Error())
				return
			}
			parts = append(parts, fmt.Sprintf("%s=%s", upload.Filename, string(content)))
		}
		r.Response.Write(strings.Join(parts, ","))
	})
	s.SetDumpRouterMap(false)
	gtest.AssertNil(s.Start())
	defer func() {
		gtest.AssertNil(s.Shutdown())
	}()

	time.Sleep(100 * time.Millisecond)
	prefix := fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort())

	// Pointer UploadFile works with DisableAutoFileUpload and preserves multipart boundary.
	gtest.C(t, func(t *gtest.T) {
		c := gclient.New().SetPrefix(prefix).DisableAutoFileUpload().ContentType("multipart/form-data")
		got := c.PostContent(ctx, "/single", g.Map{
			"file":  gclient.NewUploadFile(file1),
			"field": "@file:" + file2,
		})
		t.Assert(got, "one.txt:alpha:@file:"+file2)
	})

	// Value UploadFile with custom filename inside []any wrapper.
	gtest.C(t, func(t *gtest.T) {
		c := gclient.New().SetPrefix(prefix)
		got := c.PostContent(ctx, "/single", []any{
			g.Map{
				"file":  gclient.UploadFile{Path: file1, Filename: "renamed.txt"},
				"field": "a=1&b=2",
			},
		})
		t.Assert(got, "renamed.txt:alpha:a=1&b=2")
	})

	// Reader-backed UploadFile with explicit filename and Path fallback filename.
	gtest.C(t, func(t *gtest.T) {
		c := gclient.New().SetPrefix(prefix)
		got := c.PostContent(ctx, "/single", g.Map{
			"file":  gclient.NewUploadFileFromReader("mem.txt", strings.NewReader("from-memory")),
			"field": "r1",
		})
		t.Assert(got, "mem.txt:from-memory:r1")

		got2 := c.PostContent(ctx, "/single", g.Map{
			"file":  &gclient.UploadFile{Path: "/virtual/fallback.txt", Reader: strings.NewReader("from-reader")},
			"field": "r2",
		})
		t.Assert(got2, "fallback.txt:from-reader:r2")
	})

	// Struct payload with []*UploadFile and []UploadFile slices.
	gtest.C(t, func(t *gtest.T) {
		type multiPtrReq struct {
			Files []*gclient.UploadFile `json:"files"`
		}
		c := gclient.New().SetPrefix(prefix)
		got := c.PostContent(ctx, "/multi", multiPtrReq{
			Files: []*gclient.UploadFile{
				nil,
				gclient.NewUploadFile(file1),
				gclient.NewUploadFile(file2),
			},
		})
		t.Assert(got, "one.txt=alpha,two.txt=beta")

		gotVal := c.PostContent(ctx, "/multi", g.Map{
			"files": []gclient.UploadFile{
				{Path: file1},
				{Path: file2},
			},
		})
		t.Assert(gotVal, "one.txt=alpha,two.txt=beta")
	})

	// Invalid UploadFile definitions return errors instead of succeeding silently.
	gtest.C(t, func(t *gtest.T) {
		c := gclient.New().SetPrefix(prefix)

		_, err := c.Post(ctx, "/single", g.Map{
			"file": gclient.NewUploadFile(filepath.Join(dir, "missing.txt")),
		})
		t.AssertNE(err, nil)

		_, err = c.Post(ctx, "/single", g.Map{
			"file": &gclient.UploadFile{},
		})
		t.AssertNE(err, nil)

		_, err = c.Post(ctx, "/single", g.Map{
			"file": gclient.NewUploadFileFromReader("", strings.NewReader("data")),
		})
		t.AssertNE(err, nil)

		_, err = c.Post(ctx, "/single", g.Map{
			"file": gclient.NewUploadFileFromReader("bad.txt", failingReader{}),
		})
		t.AssertNE(err, nil)

		// Directory path and path with invalid NUL byte must return errors.
		_, err = c.Post(ctx, "/single", g.Map{
			"file": gclient.NewUploadFile(dir),
		})
		t.AssertNE(err, nil)

		_, err = c.Post(ctx, "/single", g.Map{
			"file": gclient.NewUploadFile("bad\x00path.txt"),
		})
		t.AssertNE(err, nil)

		// Invalid HTTP method with explicit UploadFile triggers http.NewRequest error handling.
		_, err = c.DoRequest(ctx, "INVALID METHOD", "/single", g.Map{
			"file": gclient.NewUploadFileFromReader("ok.txt", strings.NewReader("data")),
		})
		t.AssertNE(err, nil)

		// Empty slices, nil pointer, empty map, and primitive maps do not trigger upload.
		t.Assert(c.PostContent(ctx, "/multi", g.Map{
			"files": []*gclient.UploadFile{nil},
		}), "no-files")
		t.Assert(c.PostContent(ctx, "/multi", g.Map{
			"files": []gclient.UploadFile{},
		}), "no-files")
		var nilUpload *gclient.UploadFile
		t.Assert(c.PostContent(ctx, "/single", g.Map{
			"file": nilUpload,
		}), "no-file")
		t.Assert(c.PostContent(ctx, "/single", g.Map{}), "no-file")
		t.Assert(c.PostContent(ctx, "/single", map[string]string{"field": "plain"}), "no-file")
		t.Assert(c.PostContent(ctx, "/single", []any{}), "no-file")
		t.Assert(c.PostContent(ctx, "/single", []any{"plain"}), "no-file")
	})
}

// Test_Client_AutoFileUpload_LegacyCompatibility verifies that legacy "@file:" uploading
// remains enabled by default in v2 for backward compatibility, and that DisableAutoFileUpload
// does not mutate the base client.
func Test_Client_AutoFileUpload_LegacyCompatibility(t *testing.T) {
	var (
		dir      = t.TempDir()
		filePath = filepath.Join(dir, "legacy.txt")
	)
	gtest.AssertNil(os.WriteFile(filePath, []byte("legacy-data"), 0o600))

	s := g.Server(guid.S())
	s.BindHandler("/upload", func(r *ghttp.Request) {
		upload := r.GetUploadFile("file")
		if upload == nil {
			r.Response.Write("no-file:" + r.Get("file").String())
			return
		}
		f, err := upload.Open()
		if err != nil {
			r.Response.Write("open-err:" + err.Error())
			return
		}
		content, readErr := io.ReadAll(f)
		if closeErr := f.Close(); closeErr != nil {
			r.Response.Write("close-err:" + closeErr.Error())
			return
		}
		if readErr != nil {
			r.Response.Write("read-err:" + readErr.Error())
			return
		}
		r.Response.Writef("%s:%s:%s", upload.Filename, string(content), r.Get("field").String())
	})
	s.SetDumpRouterMap(false)
	gtest.AssertNil(s.Start())
	defer func() {
		gtest.AssertNil(s.Shutdown())
	}()

	time.Sleep(100 * time.Millisecond)
	prefix := fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort())

	gtest.C(t, func(t *gtest.T) {
		baseClient := gclient.New().SetPrefix(prefix)

		// Default v2 client still supports deprecated "@file:" upload in map and raw string.
		gotMap := baseClient.PostContent(ctx, "/upload", g.Map{
			"file":  "@file:" + filePath,
			"field": "a=1&b=2",
		})
		t.Assert(gotMap, "legacy.txt:legacy-data:a=1&b=2")

		gotRaw := baseClient.PostContent(ctx, "/upload", "field=hello&file=@file:"+filePath)
		t.Assert(gotRaw, "legacy.txt:legacy-data:hello")

		// Chained DisableAutoFileUpload blocks "@file:" without mutating baseClient.
		gotSafe := baseClient.DisableAutoFileUpload().PostContent(ctx, "/upload", g.Map{
			"file": "@file:" + filePath,
		})
		t.Assert(gotSafe, "no-file:@file:"+filePath)

		gotBaseAgain := baseClient.PostContent(ctx, "/upload", g.Map{
			"file":  "@file:" + filePath,
			"field": "ok",
		})
		t.Assert(gotBaseAgain, "legacy.txt:legacy-data:ok")
	})
}
