// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file implements explicit typed multipart file uploading for HTTP client requests.

package gclient

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"slices"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/internal/empty"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/util/gconv"
)

// UploadFile represents an explicit file item for multipart/form-data uploading.
// Prefer UploadFile over the deprecated "@file:" string prefix so untrusted string parameters
// can never trigger unintended local file reads. Explicit UploadFile values always work even
// when Client.DisableAutoFileUpload / Client.SetAutoFileUpload(false) is configured.
type UploadFile struct {
	Path     string    // Local file path to open and upload when Reader is nil.
	Filename string    // Optional multipart form filename; defaults to gfile.Basename(Path) when Path is set.
	Reader   io.Reader // Optional content reader; takes precedence over Path when non-nil.
}

// NewUploadFile creates and returns an UploadFile referencing a local file path.
func NewUploadFile(path string) *UploadFile {
	return &UploadFile{
		Path: path,
	}
}

// NewUploadFileFromReader creates and returns an UploadFile backed by an io.Reader.
func NewUploadFileFromReader(filename string, reader io.Reader) *UploadFile {
	return &UploadFile{
		Filename: filename,
		Reader:   reader,
	}
}

// isMultipartUploadMediaType reports whether the request media type allows automatic
// multipart/form-data encoding for file uploads.
func isMultipartUploadMediaType(mediaType string) bool {
	return mediaType == "" || mediaType == httpHeaderContentTypeMultipart
}

// extractMultipartParams inspects structured request parameters (map or struct) and separates
// form fields from explicit UploadFile items.
func extractMultipartParams(
	data any,
) (fields map[string]any, files map[string][]*UploadFile, hasFiles bool) {
	switch v := data.(type) {
	case nil, string, []byte, io.Reader:
		return nil, nil, false
	case []any:
		if len(v) == 0 {
			return nil, nil, false
		}
		data = v[0]
		switch data.(type) {
		case nil, string, []byte, io.Reader:
			return nil, nil, false
		}
	}
	m := gconv.Map(data, gconv.MapOption{
		OmitEmpty: true,
	})
	if len(m) == 0 {
		return nil, nil, false
	}
	for k, v := range m {
		if empty.IsNil(v) {
			continue
		}
		if uploadFiles, ok := extractUploadFilesFromValue(v); ok {
			if files == nil {
				files = make(map[string][]*UploadFile)
			}
			files[k] = append(files[k], uploadFiles...)
			hasFiles = true
			continue
		}
		if fields == nil {
			fields = make(map[string]any)
		}
		fields[k] = v
	}
	if !hasFiles {
		return nil, nil, false
	}
	return fields, files, true
}

// extractUploadFilesFromValue extracts explicit UploadFile items from a parameter value.
// It returns true when the value represents one or more explicit file uploads.
func extractUploadFilesFromValue(v any) ([]*UploadFile, bool) {
	switch item := v.(type) {
	case *UploadFile:
		if item == nil {
			return nil, false
		}
		return []*UploadFile{item}, true
	case UploadFile:
		f := item
		return []*UploadFile{&f}, true
	case []*UploadFile:
		var result []*UploadFile
		for _, f := range item {
			if f != nil {
				result = append(result, f)
			}
		}
		if len(result) == 0 {
			return nil, false
		}
		return result, true
	case []UploadFile:
		if len(item) == 0 {
			return nil, false
		}
		result := make([]*UploadFile, 0, len(item))
		for i := range item {
			f := item[i]
			result = append(result, &f)
		}
		return result, true
	default:
		return nil, false
	}
}

// newMultipartUploadRequest builds a multipart/form-data HTTP request directly from form
// fields and explicit UploadFile items without URL-encoding roundtrips.
func (c *Client) newMultipartUploadRequest(
	method, url string, fields map[string]any, files map[string][]*UploadFile,
) (req *http.Request, contentType string, err error) {
	var (
		buffer = bytes.NewBuffer(nil)
		writer = multipart.NewWriter(buffer)
	)
	if len(fields) > 0 {
		fieldKeys := make([]string, 0, len(fields))
		for k := range fields {
			fieldKeys = append(fieldKeys, k)
		}
		slices.Sort(fieldKeys)
		for _, k := range fieldKeys {
			fieldValue := gconv.String(fields[k])
			if err = writer.WriteField(k, fieldValue); err != nil {
				return nil, "", gerror.Wrapf(
					err, `write form field failed with "%s", "%s"`, k, fieldValue,
				)
			}
		}
	}
	if len(files) > 0 {
		fileKeys := make([]string, 0, len(files))
		for k := range files {
			fileKeys = append(fileKeys, k)
		}
		slices.Sort(fileKeys)
		for _, k := range fileKeys {
			for _, uploadFile := range files[k] {
				if err = writeUploadFile(writer, k, uploadFile); err != nil {
					return nil, "", err
				}
			}
		}
	}
	if err = writer.Close(); err != nil {
		return nil, "", gerror.Wrapf(err, `form writer close failed`)
	}
	if req, err = http.NewRequest(method, url, buffer); err != nil {
		return nil, "", gerror.Wrapf(
			err, `http.NewRequest failed for method "%s" and URL "%s"`, method, url,
		)
	}
	contentType = writer.FormDataContentType()
	req.Header.Set(httpHeaderContentType, contentType)
	return req, contentType, nil
}

// writeUploadFile writes one UploadFile item into the multipart writer.
func writeUploadFile(writer *multipart.Writer, fieldName string, uploadFile *UploadFile) (err error) {
	if uploadFile == nil {
		return gerror.NewCode(gcode.CodeInvalidParameter, `upload file cannot be nil`)
	}
	if uploadFile.Reader != nil {
		formFileName := uploadFile.Filename
		if formFileName == "" && uploadFile.Path != "" {
			formFileName = gfile.Basename(uploadFile.Path)
		}
		if formFileName == "" {
			return gerror.NewCode(gcode.CodeInvalidParameter, `upload file filename cannot be empty`)
		}
		var file io.Writer
		if file, err = writer.CreateFormFile(fieldName, formFileName); err != nil {
			return gerror.Wrapf(
				err, `CreateFormFile failed with "%s", "%s"`, fieldName, formFileName,
			)
		}
		if _, err = io.Copy(file, uploadFile.Reader); err != nil {
			return gerror.Wrapf(
				err, `io.Copy failed from reader to form "%s"`, fieldName,
			)
		}
		return nil
	}
	path := uploadFile.Path
	if path == "" {
		return gerror.NewCode(gcode.CodeInvalidParameter, `upload file path cannot be empty`)
	}
	if !gfile.Exists(path) {
		return gerror.NewCodef(gcode.CodeInvalidParameter, `"%s" does not exist`, path)
	}
	formFileName := uploadFile.Filename
	if formFileName == "" {
		formFileName = gfile.Basename(path)
	}
	var (
		file io.Writer
		f    *os.File
	)
	// CreateFormFile sets the part content type to "application/octet-stream".
	if file, err = writer.CreateFormFile(fieldName, formFileName); err != nil {
		return gerror.Wrapf(
			err, `CreateFormFile failed with "%s", "%s"`, fieldName, formFileName,
		)
	}
	if f, err = gfile.Open(path); err != nil {
		return err
	}
	if _, err = io.Copy(file, f); err != nil {
		if closeErr := f.Close(); closeErr != nil {
			return gerror.Wrapf(
				err, `io.Copy failed from "%s" to form "%s" (close failed: %v)`, path, fieldName, closeErr,
			)
		}
		return gerror.Wrapf(
			err, `io.Copy failed from "%s" to form "%s"`, path, fieldName,
		)
	}
	if err = f.Close(); err != nil {
		return gerror.Wrapf(err, `close file descriptor failed for "%s"`, path)
	}
	return nil
}
