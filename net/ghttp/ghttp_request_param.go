// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// Request body decoding, parameter binding and validation.

package ghttp

import (
	"bytes"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"reflect"
	"strings"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/encoding/gurl"
	"github.com/gogf/gf/v2/encoding/gxml"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/internal/json"
	"github.com/gogf/gf/v2/internal/utils"
	"github.com/gogf/gf/v2/text/gregex"
	"github.com/gogf/gf/v2/text/gstr"
	"github.com/gogf/gf/v2/util/gconv"
	"github.com/gogf/gf/v2/util/gvalid"
)

const (
	parseTypeRequest = iota
	parseTypeQuery
	parseTypeForm
)

var (
	// xmlHeaderBytes is the most common XML format header.
	xmlHeaderBytes = []byte("<?xml")

	// binaryContentTypePrefixes are the content type prefixes that are treated as binary,
	// which should not be parsed as request parameters.
	binaryContentTypePrefixes = []string{
		"image/",
		"audio/",
		"video/",
	}
)

// parseContentType parses and returns the lowercased media type of the given content type
// header, which drops the parameters like charset. It returns empty if the content type
// cannot be parsed.
func parseContentType(contentType string) string {
	if contentType == "" {
		return ""
	}
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err == nil {
		return strings.ToLower(mediaType)
	}
	// The standard library might still return the media type along with the error, for
	// example `application/json; charset` returns `application/json` with
	// ErrInvalidMediaParameter. Keep it so the declared type is not lost.
	if mediaType != "" {
		return strings.ToLower(mediaType)
	}
	// The header cannot be parsed at all, for example `application/json charset=utf-8`
	// uses a space instead of a semicolon. Take the leading token as the media type,
	// which keeps the declared type for the strict decoding.
	if fields := strings.Fields(contentType); len(fields) > 0 {
		return strings.ToLower(strings.TrimSuffix(fields[0], ";"))
	}
	return ""
}

// isJsonContentType checks and returns whether the given media type declares JSON content,
// which includes `application/json` and the vendor types with `+json` suffix.
func isJsonContentType(mediaType string) bool {
	return mediaType == contentTypeJson || strings.HasSuffix(mediaType, contentTypeJsonSuffix)
}

// isXmlContentType checks and returns whether the given media type declares XML content,
// which includes `application/xml`, `text/xml` and the vendor types with `+xml` suffix.
func isXmlContentType(mediaType string) bool {
	return mediaType == contentTypeApplicationXml ||
		mediaType == contentTypeXml ||
		strings.HasSuffix(mediaType, contentTypeXmlSuffix)
}

// isBinaryMediaType checks and returns whether the given media type is binary, which should
// not be parsed as request parameters.
func isBinaryMediaType(mediaType string) bool {
	// An empty media type is not binary, as the body is parsed by the default parameters
	// decoding, which keeps the compatibility for the clients that do not set the content
	// type, or the content type that cannot be parsed.
	if mediaType == "" {
		return false
	}
	if mediaType == contentTypeOctetStream {
		return true
	}
	for _, prefix := range binaryContentTypePrefixes {
		if strings.HasPrefix(mediaType, prefix) {
			return true
		}
	}
	return false
}

// isJsonBody checks and returns whether the given body content looks like a JSON object.
func isJsonBody(body []byte) bool {
	return len(body) > 0 && body[0] == '{' && body[len(body)-1] == '}'
}

// isXmlBody checks and returns whether the given body content looks like XML, which either
// starts with the xml header or is wrapped by a pair of angle brackets.
func isXmlBody(body []byte) bool {
	if len(body) == 0 {
		return false
	}
	if len(body) >= len(xmlHeaderBytes) && bytes.EqualFold(body[:len(xmlHeaderBytes)], xmlHeaderBytes) {
		return true
	}
	return body[0] == '<' && body[len(body)-1] == '>'
}

// Parse is the most commonly used function, which converts request parameters to struct or struct
// slice. It also automatically validates the struct or every element of the struct slice according
// to the validation tag of the struct.
//
// The parameter `pointer` can be type of: *struct/**struct/*[]struct/*[]*struct.
//
// It supports single and multiple struct converting:
// 1. Single struct, post content like: {"id":1, "name":"john"} or ?id=1&name=john
// 2. Multiple struct, post content like: [{"id":1, "name":"john"}, {"id":, "name":"smith"}]
//
// TODO: Improve the performance by reducing duplicated reflect usage on the same variable across packages.
func (r *Request) Parse(pointer any) error {
	return r.doParse(pointer, parseTypeRequest, true)
}

// ParseQuery performs like function Parse, but only parses the query parameters.
func (r *Request) ParseQuery(pointer any) error {
	return r.doParse(pointer, parseTypeQuery, true)
}

// ParseForm performs like function Parse, but only parses the form parameters or the body content.
func (r *Request) ParseForm(pointer any) error {
	return r.doParse(pointer, parseTypeForm, true)
}

// doParse parses the request data to struct/structs according to request type.
// The parameter `withValidation` specifies whether doing validation for the given pointer.
func (r *Request) doParse(pointer any, requestType int, withValidation bool) error {
	var (
		reflectVal1  = reflect.ValueOf(pointer)
		reflectKind1 = reflectVal1.Kind()
	)
	if reflectKind1 != reflect.Pointer {
		return gerror.NewCodef(
			gcode.CodeInvalidParameter,
			`invalid parameter type "%v", of which kind should be of *struct/**struct/*[]struct/*[]*struct, but got: "%v"`,
			reflectVal1.Type(),
			reflectKind1,
		)
	}
	var (
		reflectVal2  = reflectVal1.Elem()
		reflectKind2 = reflectVal2.Kind()
	)
	switch reflectKind2 {
	// Single struct, post content like:
	// 1. {"id":1, "name":"john"}
	// 2. ?id=1&name=john
	case reflect.Pointer, reflect.Struct:
		var (
			err  error
			data map[string]any
		)
		// Converting.
		switch requestType {
		case parseTypeQuery:
			if data, err = r.doGetQueryStruct(pointer); err != nil {
				return err
			}
		case parseTypeForm:
			if data, err = r.doGetFormStruct(pointer); err != nil {
				return err
			}
		default:
			if data, err = r.doGetRequestStruct(pointer); err != nil {
				return err
			}
		}
		// Validation.
		// The validation rules here are all from struct tag, which are static,
		// so the parsed rule value cache is enabled for performance.
		if withValidation {
			if requestType == parseTypeRequest {
				if err = r.mergeUploadFiles(data, pointer); err != nil {
					return err
				}
			}
			if err = gvalid.New(true).
				Bail().
				Data(pointer).
				Assoc(data).
				Run(r.Context()); err != nil {
				return err
			}
		}

	// Multiple struct, it only supports JSON type post content like:
	// [{"id":1, "name":"john"}, {"id":, "name":"smith"}]
	case reflect.Array, reflect.Slice:
		// If struct slice conversion, it might post JSON/XML/... content,
		// so it uses `gjson` for the conversion.
		j, err := gjson.LoadContent(r.GetBody())
		if err != nil {
			return err
		}
		if err = j.Var().Scan(pointer); err != nil {
			return err
		}
		if withValidation {
			for i := 0; i < reflectVal2.Len(); i++ {
				// The validation rules here are all from struct tag, which are static,
				// so the parsed rule value cache is enabled for performance.
				if err = gvalid.New(true).
					Bail().
					Data(reflectVal2.Index(i)).
					Assoc(j.Get(gconv.String(i)).Map()).
					Run(r.Context()); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// Get is alias of GetRequest, which is one of the most commonly used functions for
// retrieving parameter.
// See r.GetRequest.
func (r *Request) Get(key string, def ...any) *gvar.Var {
	return r.GetRequest(key, def...)
}

// GetBody retrieves and returns request body content as bytes.
// It can be called multiple times retrieving the same body content.
func (r *Request) GetBody() []byte {
	if r.bodyContent == nil {
		r.bodyContent = r.MakeBodyRepeatableRead(true)
	}
	return r.bodyContent
}

// MakeBodyRepeatableRead marks the request body could be repeatedly readable or not.
// It also returns the current content of the request body.
func (r *Request) MakeBodyRepeatableRead(repeatableRead bool) []byte {
	if r.bodyContent == nil {
		var err error
		if r.bodyContent, err = io.ReadAll(r.Body); err != nil {
			errMsg := `Read from request Body failed`
			if gerror.Is(err, io.EOF) {
				errMsg += `, the Body might be closed or read manually from middleware/hook/other package previously`
			}
			panic(gerror.WrapCode(gcode.CodeInternalError, err, errMsg))
		}
	}
	r.Body = utils.NewReadCloser(r.bodyContent, repeatableRead)
	return r.bodyContent
}

// GetBodyString retrieves and returns request body content as string.
// It can be called multiple times retrieving the same body content.
func (r *Request) GetBodyString() string {
	return string(r.GetBody())
}

// GetJson parses current request content as JSON format, and returns the JSON object.
// Note that the request content is read from request BODY, not from any field of FORM.
func (r *Request) GetJson() (*gjson.Json, error) {
	return gjson.LoadWithOptions(r.GetBody(), gjson.Options{
		Type:      gjson.ContentTypeJSON,
		StrNumber: true,
	})
}

// GetMap is an alias and convenient function for GetRequestMap.
// See GetRequestMap.
func (r *Request) GetMap(def ...map[string]any) map[string]any {
	return r.GetRequestMap(def...)
}

// GetMapStrStr is an alias and convenient function for GetRequestMapStrStr.
// See GetRequestMapStrStr.
func (r *Request) GetMapStrStr(def ...map[string]any) map[string]string {
	return r.GetRequestMapStrStr(def...)
}

// GetStruct is an alias and convenient function for GetRequestStruct.
// See GetRequestStruct.
func (r *Request) GetStruct(pointer any, mapping ...map[string]string) error {
	return r.GetRequestStruct(pointer, mapping...)
}

// parseQuery parses query string into r.queryMap.
func (r *Request) parseQuery() {
	if r.parsedQuery {
		return
	}
	r.parsedQuery = true
	// The repeated query parameters are retrieved again from the query string being parsed.
	r.parsedRepeated = false
	if r.URL.RawQuery != "" {
		var err error
		r.queryMap, err = gstr.Parse(r.URL.RawQuery)
		// The custom values set by SetQuery are dropped along with the previous query map.
		r.customQueryKeys = nil
		if err != nil {
			panic(gerror.WrapCode(gcode.CodeInvalidParameter, err, "Parse Query failed"))
		}
	}
}

// parseBody parses the request raw data into r.rawMap.
// Note that it also supports JSON data from client request.
func (r *Request) parseBody() {
	if r.parsedBody {
		return
	}
	r.parsedBody = true
	// The body might be re-parsed after being changed, for example the middleware calling
	// ReloadParam, so the previously parsed results are reset to avoid the stale ones being
	// mixed up between the object and array formats.
	r.bodyMap = nil
	r.bodyArray = nil
	// There's no data posted.
	if r.ContentLength == 0 {
		return
	}
	// If it's a multipart request, it does not parse the body content.
	contentType := r.Header.Get(HeaderContentType)
	if gstr.Contains(contentType, contentTypeMultipartPrefix) {
		return
	}

	// The content type is parsed once here and reused by the checks below.
	mediaType := parseContentType(contentType)
	// Skip binary content types, which should not be parsed.
	if isBinaryMediaType(mediaType) {
		return
	}

	if body := r.GetBody(); len(body) > 0 {
		// Trim space/new line characters.
		body = bytes.TrimSpace(body)
		if len(body) == 0 {
			return
		}
		jsonContentType := isJsonContentType(mediaType)
		// Preserve GET query/form body compatibility while validating JSON-shaped GET bodies.
		strictJsonContentType := jsonContentType && (r.Method != http.MethodGet || body[0] == '{' || body[0] == '[')
		// JSON array format check for the request struct declaring a field tagged with `body:"*"`.
		// Note that the array body is accepted no matter what the content type is, just like the
		// object body is relaxed checked below, so it is also controlled by the automatic decoding.
		if r.isArrayRequestBodyExpected() &&
			(strictJsonContentType || r.isAutoDecodingBodyEnabled()) &&
			body[0] == '[' && body[len(body)-1] == ']' {
			var array []any
			if err := json.UnmarshalUseNumber(body, &array); err == nil {
				r.bodyArray = array
				return
			} else if strictJsonContentType {
				r.SetError(gerror.WrapCode(gcode.CodeInvalidParameter, err, "Parse JSON body failed"))
				return
			}
			// It is not a valid JSON array, falling back to the default parameters decoding below.
		}
		// JSON format checks.
		if strictJsonContentType {
			if err := json.UnmarshalUseNumber(body, &r.bodyMap); err != nil {
				r.SetError(gerror.WrapCode(gcode.CodeInvalidParameter, err, "Parse JSON body failed"))
				return
			}
		} else if r.isAutoDecodingBodyEnabled() && isJsonBody(body) {
			// The body looks like JSON but the content type does not declare it, so the
			// decoding failure falls back to the default parameters decoding below.
			if err := json.UnmarshalUseNumber(body, &r.bodyMap); err == nil {
				return
			}
			r.bodyMap = nil
		}
		// XML format checks.
		if isXmlContentType(mediaType) {
			m, err := gxml.DecodeWithoutRoot(body)
			if err != nil {
				r.SetError(gerror.WrapCode(gcode.CodeInvalidParameter, err, "Parse XML body failed"))
				return
			}
			r.bodyMap = m
		} else if r.isAutoDecodingBodyEnabled() && isXmlBody(body) {
			// The body looks like XML but the content type does not declare it, so the
			// decoding failure falls back to the default parameters decoding below.
			if m, err := gxml.DecodeWithoutRoot(body); err == nil {
				r.bodyMap = m
				return
			}
		}
		// Default parameters decoding.
		if r.bodyMap == nil {
			r.bodyMap, _ = gstr.Parse(r.GetBodyString())
		}
	}
}

// isAutoDecodingBodyEnabled checks and returns whether the server configuration enables
// automatic request body decoding. The configuration is a disable flag, so its zero value
// keeps the automatic decoding enabled, which is compatible with the previous versions.
func (r *Request) isAutoDecodingBodyEnabled() bool {
	return r.Server == nil || !r.Server.config.AutoDecodingBodyDisabled
}

// reqBodyFieldName returns the request struct field name tagged with `body:"*"`, which receives
// the whole request body. It returns empty if there's no such field, or there's no serving
// handler for current request, for example the static file request or the route not matched
// request.
func (r *Request) reqBodyFieldName() string {
	if r.serveHandler == nil || r.serveHandler.Handler == nil {
		return ""
	}
	return r.serveHandler.Handler.Info.ReqBodyFieldName
}

// isArrayRequestBodyExpected checks and returns whether the handler serving current request
// declares a request struct field tagged with `body:"*"`, which receives the whole JSON array
// request body.
func (r *Request) isArrayRequestBodyExpected() bool {
	return r.reqBodyFieldName() != ""
}

// newArrayRequestBodyError creates an error that the request body is not the JSON array the
// request struct field tagged with `body:"*"` expects.
func newArrayRequestBodyError(bodyFieldName string) error {
	return gerror.NewCodef(
		gcode.CodeInvalidParameter,
		`the request body should be a JSON array for the request struct field "%s" tagged with body:"*"`,
		bodyFieldName,
	)
}

// parseForm parses the request form for HTTP method PUT, POST, PATCH.
// The form data is pared into r.formMap.
//
// Note that if the form was parsed firstly, the request body would be cleared and empty.
func (r *Request) parseForm() {
	if r.parsedForm {
		return
	}
	r.parsedForm = true
	// There's no data posted.
	if r.ContentLength == 0 {
		return
	}

	if contentType := r.Header.Get(HeaderContentType); contentType != "" {
		var isMultiPartRequest = gstr.Contains(contentType, contentTypeMultipartPrefix)
		var isFormRequest = gstr.Contains(contentType, contentTypeFormKeyword)
		var err error

		// A field tagged with `body:"*"` only receives the JSON array request body, so the
		// multipart form is rejected before being parsed: the multipart body never becomes the
		// JSON array, while parsing it would write the uploaded files to the temporary directory,
		// or even panic on a malformed multipart body, before being rejected.
		if isMultiPartRequest && r.isArrayRequestBodyExpected() {
			r.SetError(newArrayRequestBodyError(r.reqBodyFieldName()))
			return
		}

		if !isMultiPartRequest {
			// To avoid big memory consuming.
			// The `multipart/` type form always contains binary data, which is not necessary read twice.
			r.MakeBodyRepeatableRead(true)
			// A field tagged with `body:"*"` receives the whole request body, so the JSON array
			// body is detected before the form decoding below, which would otherwise cut the
			// array into bogus form parameters.
			if r.isArrayRequestBodyExpected() {
				r.parseBody()
				if r.bodyArray != nil {
					r.formMap = nil
					return
				}
			}
		}
		if isMultiPartRequest {
			// multipart/form-data, multipart/mixed
			if err = r.ParseMultipartForm(r.Server.config.FormParsingMemory); err != nil {
				panic(gerror.WrapCode(gcode.CodeInvalidRequest, err, "r.ParseMultipartForm failed"))
			}
		} else if isFormRequest {
			// application/x-www-form-urlencoded
			if err = r.Request.ParseForm(); err != nil {
				panic(gerror.WrapCode(gcode.CodeInvalidRequest, err, "r.Request.ParseForm failed"))
			}
		}
		if len(r.PostForm) > 0 {
			// Parse the form data using united parsing way.
			var params strings.Builder
			for name, values := range r.PostForm {
				// Invalid parameter name.
				// Only allow chars of: '\w', '[', ']', '-'.
				// The content type check is only necessary for the single parameter case,
				// which might be JSON/XML content passed as the parameter name.
				if len(r.PostForm) == 1 && !gregex.IsMatchString(`^[\w\-\[\]]+$`, name) {
					// It might be JSON/XML content.
					if s := gstr.Trim(name + strings.Join(values, " ")); len(s) > 0 {
						if s[0] == '{' && s[len(s)-1] == '}' || s[0] == '<' && s[len(s)-1] == '>' {
							r.bodyContent = []byte(s)
							params.Reset()
							break
						}
					}
				}
				if len(values) == 1 {
					if params.Len() > 0 {
						params.WriteByte('&')
					}
					params.WriteString(name)
					params.WriteByte('=')
					params.WriteString(gurl.Encode(values[0]))
				} else {
					if len(name) > 2 && name[len(name)-2:] == "[]" {
						name = name[:len(name)-2]
						for _, v := range values {
							if params.Len() > 0 {
								params.WriteByte('&')
							}
							params.WriteString(name)
							params.WriteString("[]=")
							params.WriteString(gurl.Encode(v))
						}
					} else {
						if params.Len() > 0 {
							params.WriteByte('&')
						}
						params.WriteString(name)
						params.WriteByte('=')
						params.WriteString(gurl.Encode(values[len(values)-1]))
					}
				}
			}
			if params.Len() > 0 {
				if r.formMap, err = gstr.Parse(params.String()); err != nil {
					panic(gerror.WrapCode(gcode.CodeInvalidParameter, err, "Parse request parameters failed"))
				}
			}
		}
	}
	// It parses the request body without checking the Content-Type.
	if r.formMap == nil {
		if r.Method != http.MethodGet {
			r.parseBody()
		}
		if len(r.bodyMap) > 0 {
			r.formMap = r.bodyMap
		}
	}
}

// GetMultipartForm parses and returns the form as multipart forms.
func (r *Request) GetMultipartForm() *multipart.Form {
	r.parseForm()
	return r.MultipartForm
}

// GetMultipartFiles parses and returns the post files array.
// Note that the request form should be type of multipart.
func (r *Request) GetMultipartFiles(name string) []*multipart.FileHeader {
	form := r.GetMultipartForm()
	if form == nil {
		return nil
	}
	if v := form.File[name]; len(v) > 0 {
		return v
	}
	// Support "name[]" as array parameter.
	if v := form.File[name+"[]"]; len(v) > 0 {
		return v
	}
	// Support "name[0]","name[1]","name[2]", etc. as array parameter.
	var (
		key   string
		files = make([]*multipart.FileHeader, 0)
	)
	for i := 0; ; i++ {
		key = fmt.Sprintf(`%s[%d]`, name, i)
		if v := form.File[key]; len(v) > 0 {
			files = append(files, v[0])
		} else {
			break
		}
	}
	if len(files) > 0 {
		return files
	}
	return nil
}
