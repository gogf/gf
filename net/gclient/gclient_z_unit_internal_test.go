// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gclient

import (
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/os/gctx"
	"github.com/gogf/gf/v2/test/gtest"
)

func Test_PrepareRequestURL(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			c         = New()
			testCases = []struct {
				prefix string
				url    string
				expect string
			}{
				{"", "myhttpservice.com/api", "http://myhttpservice.com/api"},
				{"", "example.com/a?u=http://b", "http://example.com/a?u=http://b"},
				{"", "example.com/a?u=x://b", "http://example.com/a?u=x://b"},
				{"", "localhost:8000/api", "http://localhost:8000/api"},
				{"", "127.0.0.1:8000/api", "http://127.0.0.1:8000/api"},
				{"", "[::1]:8000/api", "http://[::1]:8000/api"},
				{"", "http://x.com/a", "http://x.com/a"},
				{"", "https://x.com/a", "https://x.com/a"},
				{"", "HTTP://X.com/a", "HTTP://X.com/a"},
				{"", "ftp://x.com/a", "ftp://x.com/a"},
				{"", "", "http://"},
				{"http://127.0.0.1:8199/api/v1", "/user", "http://127.0.0.1:8199/api/v1/user"},
				{"127.0.0.1:8199/api/v1", "/user", "http://127.0.0.1:8199/api/v1/user"},
				{"http://127.0.0.1:8199/api/v1", " /user ", "http://127.0.0.1:8199/api/v1/user"},
			}
		)
		for _, tc := range testCases {
			c.SetPrefix(tc.prefix)
			t.Assert(c.prepareRequestURL(tc.url), tc.expect)
		}
	})
}

func Test_PrepareRequest_SchemeCompleted(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		req, err := New().prepareRequest(gctx.New(), "GET", "myhttpservice.com/api")
		t.AssertNil(err)
		t.Assert(req.URL.Scheme, "http")
		t.Assert(req.URL.Host, "myhttpservice.com")
		t.Assert(req.URL.Path, "/api")
	})
}

// uploadReader provides one short payload and rejects attempts to reuse it.
type uploadReader struct {
	reads int
}

// Read returns the payload and its EOF together.
func (r *uploadReader) Read(p []byte) (int, error) {
	r.reads++
	if r.reads > 1 {
		return 0, errors.New("upload reader reused")
	}
	return copy(p, "payload"), io.EOF
}

// uploadRoundTrip inspects each attempted request without opening a network connection.
type uploadRoundTrip func(*http.Request) (*http.Response, error)

// RoundTrip implements http.RoundTripper.
func (f uploadRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

// Test_UploadReaderRetry verifies that the retry sends the original bytes from a single read.
func Test_UploadReaderRetry(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			reader   uploadReader
			attempts int
			client   = New().SetRetry(1, 0)
		)
		client.SetTransport(uploadRoundTrip(func(r *http.Request) (*http.Response, error) {
			defer func() { t.AssertNil(r.Body.Close()) }()
			body, err := r.MultipartReader()
			t.AssertNil(err)
			part, err := body.NextPart()
			t.AssertNil(err)
			t.Assert(part.FileName(), "test.txt")
			data, err := io.ReadAll(part)
			t.AssertNil(err)
			t.AssertNil(part.Close())
			t.Assert(string(data), "payload")
			attempts++
			if attempts == 1 {
				return nil, errors.New("retry once")
			}
			return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
		}))
		resp, err := client.Post(gctx.New(), "http://example.test/", map[string]any{
			"file": NewUploadFileFromReader("test.txt", &reader),
		})
		t.AssertNil(err)
		t.AssertNil(resp.Close())
		t.Assert(attempts, 2)
		t.Assert(reader.reads, 1)
	})
}

// failAfterWritesWriter succeeds for the first allowedWrites calls and fails thereafter.
type failAfterWritesWriter struct {
	allowedWrites int
}

// Write fails once allowedWrites has been exhausted.
func (w *failAfterWritesWriter) Write(p []byte) (int, error) {
	if w.allowedWrites <= 0 {
		return 0, errors.New("write failed")
	}
	w.allowedWrites--
	return len(p), nil
}

// Test_UploadInternalHelpers covers internal branches in extractMultipartParams,
// extractUploadFilesFromValue, and writeUploadFile.
func Test_UploadInternalHelpers(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			nilUpload *UploadFile
			dir       = t.TempDir()
			filePath  = filepath.Join(dir, "sample.txt")
		)
		t.AssertNil(os.WriteFile(filePath, []byte("hello"), 0o600))

		// Direct extractUploadFilesFromValue nil pointer and non-upload value branches.
		files, ok := extractUploadFilesFromValue(nilUpload)
		t.Assert(ok, false)
		t.AssertNil(files)

		files, ok = extractUploadFilesFromValue("plain")
		t.Assert(ok, false)
		t.AssertNil(files)

		// extractMultipartParams fast-path and empty struct/map branches, plus nil sibling fields.
		fields, fileMap, hasFiles := extractMultipartParams(map[string]string{"a": "1"})
		t.Assert(hasFiles, false)
		t.AssertNil(fields)
		t.AssertNil(fileMap)

		fields, fileMap, hasFiles = extractMultipartParams(struct{}{})
		t.Assert(hasFiles, false)
		t.AssertNil(fields)
		t.AssertNil(fileMap)

		var nilIntPtr *int
		fields, fileMap, hasFiles = extractMultipartParams(map[string]any{
			"file":     NewUploadFile(filePath),
			"text":     "ok",
			"nilField": nilIntPtr,
		})
		t.Assert(hasFiles, true)
		t.Assert(len(fileMap["file"]), 1)
		t.Assert(fields["text"], "ok")
		_, exists := fields["nilField"]
		t.Assert(exists, false)

		// writeUploadFile error branches: nil UploadFile, CreateFormFile errors, and io.Copy error.
		t.AssertNE(writeUploadFile(multipart.NewWriter(&failAfterWritesWriter{}), "file", nil), nil)

		t.AssertNE(writeUploadFile(
			multipart.NewWriter(&failAfterWritesWriter{allowedWrites: 0}),
			"file",
			NewUploadFileFromReader("mem.txt", strings.NewReader("abc")),
		), nil)

		t.AssertNE(writeUploadFile(
			multipart.NewWriter(&failAfterWritesWriter{allowedWrites: 0}),
			"file",
			NewUploadFile(filePath),
		), nil)

		// Allow multipart part header write (1st Write) and fail during io.Copy body write (2nd Write).
		t.AssertNE(writeUploadFile(
			multipart.NewWriter(&failAfterWritesWriter{allowedWrites: 1}),
			"file",
			NewUploadFile(filePath),
		), nil)
	})
}
