// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package ghttp

import (
	"bytes"
	"context"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/gsession"
	"github.com/gogf/gf/v2/os/gstructs"
	"github.com/gogf/gf/v2/test/gtest"
	"github.com/gogf/gf/v2/text/gstr"
	"github.com/gogf/gf/v2/util/gtag"
	"github.com/gogf/gf/v2/util/guid"
	"github.com/gogf/gf/v2/util/gvalid"
)

type testRequestTagsRes struct {
	Name string
}

type testRequestTagsNoTag struct {
	Name string
	Age  int
}

type testRequestTagsSub struct {
	X string `v:"required"`
}

type testRequestTagsNested struct {
	Sub testRequestTagsSub
}

type testRequestTagsNestedPointer struct {
	Sub *testRequestTagsSub
}

type testRequestTagsSlice struct {
	Items []testRequestTagsSub
}

// TestRequestTagsEmbeddedSub is an exported embedded struct type for tests.
type TestRequestTagsEmbeddedSub struct {
	X string `v:"required"`
}

type testRequestTagsEmbeddedExported struct {
	TestRequestTagsEmbeddedSub
}

// The attributes of an unexported embedded struct are not validated,
// please see Test_RequestTags_EmbeddedUnexported.
type testRequestTagsEmbeddedUnexported struct {
	testRequestTagsSub
}

type testRequestTagsIn struct {
	Name string `in:"header" p:"name"`
}

type testRequestTagsDefault struct {
	Id int `d:"100"`
}

type testRequestTagsSelfRef struct {
	Name string
	Next *testRequestTagsSelfRef
}

// testRequestTagsCyclicPointer is a cyclic pointer type whose element type is itself.
type testRequestTagsCyclicPointer *testRequestTagsCyclicPointer

type testRequestTagsCyclicPointerReq struct {
	Name string
	Data testRequestTagsCyclicPointer
	Next *testRequestTagsCyclicPointerReq
}

// The default value comes from a tag variable, please see Test_RequestTags_TagVariable.
type testRequestTagsTagVariable struct {
	Page int `d:"{testRequestTagsPageSize}"`
}

// The source of the `in` tag comes from a tag variable, please see Test_RequestTags_TagVariableIn.
type testRequestTagsTagVariableIn struct {
	Name string `in:"{testRequestTagsInSource}" p:"name"`
}

type testRequestTagsMap struct {
	Items map[string]testRequestTagsSub
}

// The nested named struct is not a request struct field that the parameter
// merging handles, so its `in` tag does not disable the optimization.
type testRequestTagsNestedIn struct {
	Sub testRequestTagsNestedInSub
}

type testRequestTagsNestedInSub struct {
	Name string `in:"header" p:"name"`
}

// The empty tag values take no effect, please see Test_RequestTags_EmptyValues.
type testRequestTagsEmptyValues struct {
	EmptyDefault string `d:""`
	EmptyIn      string `in:"" p:"empty_in"`
	EmptyValid   string `v:""`
}

// The space tag value takes effect as it is not empty.
type testRequestTagsSpaceValue struct {
	Name string `d:" "`
}

// The unexported attributes share their names with the exported ones,
// for which the parameter merging of the `in` and `default` tags still
// takes effect as the converted values are matched by the exported ones.
type testRequestTagsUnexportedIn struct {
	Name string
	name string `in:"header"`
}

type testRequestTagsUnexportedDefault struct {
	Id int
	id int `d:"100"`
}

type testRequestTagsSelfRefTagged struct {
	Sub *testRequestTagsSelfRefTagged `v:"required"`
}

// newTestHandler registers given standard handler on `/test` and returns the
// server and the handler information, as the registration procedure does.
func newTestHandler(t testing.TB, handler any) (*Server, handlerFuncInfo) {
	var s = GetServer("test-request-tags-" + guid.S())
	s.sessionManager = gsession.New(time.Hour, gsession.NewStorageMemory())
	funcInfo, err := s.checkAndCreateFuncInfo(handler, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	s.doBindHandler(context.Background(), doBindHandlerInput{
		Pattern:  "ALL:/test",
		FuncInfo: funcInfo,
	})
	return s, funcInfo
}

// serveTestRequest serves one JSON request for the handler of given server.
func serveTestRequest(t testing.TB, s *Server, funcInfo handlerFuncInfo, body string, headers ...map[string]string) *Request {
	var req = httptest.NewRequest(http.MethodPost, "/test", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if len(headers) > 0 {
		for k, v := range headers[0] {
			req.Header.Set(k, v)
		}
	}
	var r = newRequest(s, req, httptest.NewRecorder())
	r.handlers, r.serveHandler, r.hasHookHandler, r.hasServeHandler = s.getHandlersWithCache(r)
	funcInfo.Func(r)
	return r
}

// newTestServingRequest registers given standard handler on `/test` and serves
// one JSON request for it, as the real serving procedure does.
func newTestServingRequest(t testing.TB, handler any, body string, headers ...map[string]string) *Request {
	var s, funcInfo = newTestHandler(t, handler)
	return serveTestRequest(t, s, funcInfo, body, headers...)
}

// Test_RequestTags_Scan tests the prechecking of the struct tag usages at
// handler registration.
func Test_RequestTags_Scan(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var cases = []struct {
			pointer    any
			hasValid   bool
			hasIn      bool
			hasDefault bool
		}{
			{&testRequestTagsNoTag{}, false, false, false},
			{&testRequestTagsSub{}, true, false, false},
			{&testRequestTagsNested{}, true, false, false},
			{&testRequestTagsNestedPointer{}, true, false, false},
			{&testRequestTagsSlice{}, true, false, false},
			{&testRequestTagsMap{}, true, false, false},
			{&testRequestTagsEmbeddedExported{}, true, false, false},
			// The attributes of the unexported embedded struct are included in the
			// request struct fields which the parameter merging handles.
			{&testRequestTagsEmbeddedUnexported{}, true, false, false},
			{&testRequestTagsIn{}, false, true, false},
			{&testRequestTagsNestedIn{}, false, false, false},
			{&testRequestTagsDefault{}, false, false, true},
			{&testRequestTagsUnexportedIn{}, false, true, false},
			{&testRequestTagsUnexportedDefault{}, false, false, true},
			// The self reference types should not cause infinite recursion.
			{&testRequestTagsSelfRef{}, false, false, false},
			{&testRequestTagsSelfRefTagged{}, true, false, false},
			// The cyclic pointer type should not cause infinite dereference.
			{&testRequestTagsCyclicPointerReq{}, false, false, false},
		}
		for _, c := range cases {
			fields, err := gstructs.Fields(gstructs.FieldsInput{
				Pointer:         c.pointer,
				RecursiveOption: gstructs.RecursiveOptionEmbedded,
			})
			t.AssertNil(err)
			var tags = scanRequestStructTags(reflect.TypeOf(c.pointer), fields)
			t.Assert(tags.HasValid, c.hasValid)
			t.Assert(tags.HasIn, c.hasIn)
			t.Assert(tags.HasDefault, c.hasDefault)
		}
	})
}

// Test_RequestTags_NoValidTag tests the serving procedure for a request struct
// that has no validation tag, for which the validation is skipped while the
// parameter converting still works.
func Test_RequestTags_NoValidTag(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var captured *testRequestTagsNoTag
		var r = newTestServingRequest(t, func(ctx context.Context, req *testRequestTagsNoTag) (*testRequestTagsRes, error) {
			captured = req
			return nil, nil
		}, `{"name":"john","age":18}`)
		t.AssertNil(r.error)
		t.Assert(captured.Name, "john")
		t.Assert(captured.Age, 18)
		// The validation is prechecked unnecessary at registration.
		t.Assert(r.serveHandler.Handler.Info.ReqStructTags.HasValid, false)
	})
}

// Test_RequestTags_NestedValidTag tests that the validation tags inside nested
// attribute types are detected at registration, so the validation is still
// performed for them.
func Test_RequestTags_NestedValidTag(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var r = newTestServingRequest(t, func(ctx context.Context, req *testRequestTagsNested) (*testRequestTagsRes, error) {
			return nil, nil
		}, `{}`)
		t.AssertNE(r.error, nil)
		t.Assert(gerror.Code(r.error), gcode.CodeValidationFailed)
		// The validation is prechecked necessary at registration.
		t.Assert(r.serveHandler.Handler.Info.ReqStructTags.HasValid, true)
	})
}

// Test_RequestTags_InTag tests that the `in` tag still works for the serving procedure.
func Test_RequestTags_InTag(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var captured *testRequestTagsIn
		var r = newTestServingRequest(t, func(ctx context.Context, req *testRequestTagsIn) (*testRequestTagsRes, error) {
			captured = req
			return nil, nil
		}, `{}`, map[string]string{"name": "john"})
		t.AssertNil(r.error)
		t.Assert(captured.Name, "john")
	})
}

// Test_RequestTags_DefaultTag tests that the `default` tag still works for the serving procedure.
func Test_RequestTags_DefaultTag(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var captured *testRequestTagsDefault
		var r = newTestServingRequest(t, func(ctx context.Context, req *testRequestTagsDefault) (*testRequestTagsRes, error) {
			captured = req
			return nil, nil
		}, `{}`)
		t.AssertNil(r.error)
		t.Assert(captured.Id, 100)
	})
}

// Test_RequestTags_DefaultFallback tests that a default tag on the parsed pointer is still
// applied when the serving handler has no registered request struct fields. A plain handler
// function is matched and serving, while its registered fields and tag precheck stay empty.
// A request matching no route has no serving handler, and the pointer scan still applies.
// A handler that does register fields without a default tag keeps the precheck skip.
func Test_RequestTags_DefaultFallback(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var captured testRequestTagsDefault
		var r = newTestServingRequest(t, func(r *Request) {
			if err := r.Parse(&captured); err != nil {
				r.SetError(err)
			}
		}, `{}`)
		t.AssertNil(r.error)
		t.Assert(captured.Id, 100)
		t.Assert(len(r.reqStructFields()), 0)
		t.Assert(r.serveHandler.Handler.Info.ReqStructTags.HasDefault, false)

		var (
			unmatched = newRequest(
				r.Server,
				httptest.NewRequest(http.MethodPost, "/missing", strings.NewReader(`{}`)),
				httptest.NewRecorder(),
			)
			data = map[string]any{}
		)
		err := unmatched.mergeDefaultStructValue(data, &testRequestTagsDefault{})
		t.AssertNil(err)
		t.Assert(data["Id"], "100")

		var s, funcInfo = newTestHandler(t, func(ctx context.Context, req *testRequestTagsNoTag) (*testRequestTagsRes, error) {
			return nil, nil
		})
		t.Assert(funcInfo.ReqStructTags.HasDefault, false)
		t.AssertNE(len(funcInfo.ReqStructFields), 0)
		var strict = newRequest(
			s,
			httptest.NewRequest(http.MethodPost, "/test", strings.NewReader(`{}`)),
			httptest.NewRecorder(),
		)
		strict.handlers, strict.serveHandler, strict.hasHookHandler, strict.hasServeHandler = s.getHandlersWithCache(strict)
		t.AssertNE(strict.serveHandler, nil)
		t.Assert(strict.serveHandler.Handler.Info.ReqStructTags.HasDefault, false)
		t.AssertNE(len(strict.reqStructFields()), 0)
		data = map[string]any{}
		err = strict.mergeDefaultStructValue(data, &testRequestTagsDefault{})
		t.AssertNil(err)
		t.Assert(len(data), 0)
	})
}

// Test_RequestTags_UnexportedTag tests that the tags of unexported attributes
// are also prechecked, as the parameter merging handles all the request struct
// fields, not only the exported ones.
func Test_RequestTags_UnexportedTag(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var capturedIn *testRequestTagsUnexportedIn
		var r = newTestServingRequest(t, func(ctx context.Context, req *testRequestTagsUnexportedIn) (*testRequestTagsRes, error) {
			capturedIn = req
			return nil, nil
		}, `{}`, map[string]string{"name": "john"})
		t.AssertNil(r.error)
		t.Assert(capturedIn.Name, "john")
		t.Assert(r.serveHandler.Handler.Info.ReqStructTags.HasIn, true)

		var capturedDefault *testRequestTagsUnexportedDefault
		r = newTestServingRequest(t, func(ctx context.Context, req *testRequestTagsUnexportedDefault) (*testRequestTagsRes, error) {
			capturedDefault = req
			return nil, nil
		}, `{}`)
		t.AssertNil(r.error)
		t.Assert(capturedDefault.Id, 100)
		t.Assert(r.serveHandler.Handler.Info.ReqStructTags.HasDefault, true)
	})
}

// Test_RequestTags_CyclicPointer tests the handler registration for a request
// struct whose attribute is a cyclic pointer type, whose element type is itself.
//
// Note that the registration should not hang for such types. Note that the
// serving of such a request struct hangs in package gconv, which dereferences
// the attribute type in loop as well (see genFieldConvertFunc of package
// structcache), and it is not related to this prechecking.
func Test_RequestTags_CyclicPointer(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		_, funcInfo := newTestHandler(t, func(ctx context.Context, req *testRequestTagsCyclicPointerReq) (*testRequestTagsRes, error) {
			return nil, nil
		})
		var tags = funcInfo.ReqStructTags
		t.Assert(tags.HasValid, false)
		t.Assert(tags.HasIn, false)
		t.Assert(tags.HasDefault, false)
	})
}

// Test_RequestTags_TagVariable tests the tag usage prechecking for a tag value
// that comes from a tag variable, which might be registered or updated after
// the handler registration, see package gtag.
func Test_RequestTags_TagVariable(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		// The tag variable is registered as empty, and is filled with the real
		// value after the handler registration but before the serving.
		gtag.SetOver("testRequestTagsPageSize", "")
		defer gtag.SetOver("testRequestTagsPageSize", "")

		var captured *testRequestTagsTagVariable
		var s, funcInfo = newTestHandler(t, func(ctx context.Context, req *testRequestTagsTagVariable) (*testRequestTagsRes, error) {
			captured = req
			return nil, nil
		})
		gtag.SetOver("testRequestTagsPageSize", "100")

		var r = serveTestRequest(t, s, funcInfo, `{}`)
		t.AssertNil(r.error)
		t.Assert(captured.Page, 100)
		t.Assert(r.serveHandler.Handler.Info.ReqStructTags.HasDefault, true)
	})
}

// Test_RequestTags_TagVariableIn tests the tag usage prechecking for an `in`
// tag whose value comes from a tag variable, which might be registered or
// updated after the handler registration, see package gtag.
func Test_RequestTags_TagVariableIn(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		// The tag variable is registered as empty, and is filled with the real
		// value after the handler registration but before the serving.
		gtag.SetOver("testRequestTagsInSource", "")
		defer gtag.SetOver("testRequestTagsInSource", "")

		var captured *testRequestTagsTagVariableIn
		var s, funcInfo = newTestHandler(t, func(ctx context.Context, req *testRequestTagsTagVariableIn) (*testRequestTagsRes, error) {
			captured = req
			return nil, nil
		})
		gtag.SetOver("testRequestTagsInSource", "header")

		var r = serveTestRequest(t, s, funcInfo, `{}`, map[string]string{"name": "john"})
		t.AssertNil(r.error)
		t.Assert(captured.Name, "john")
		t.Assert(r.serveHandler.Handler.Info.ReqStructTags.HasIn, true)
	})
}

// Test_RequestTags_EmptyValues tests the tag prechecking for the empty tag
// values, which take no effect for the parameter merging and the validation,
// so they are prechecked as unused.
func Test_RequestTags_EmptyValues(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var captured *testRequestTagsEmptyValues
		var r = newTestServingRequest(t, func(ctx context.Context, req *testRequestTagsEmptyValues) (*testRequestTagsRes, error) {
			captured = req
			return nil, nil
		}, `{}`, map[string]string{"empty_in": "from-header"})
		t.AssertNil(r.error)
		t.Assert(captured.EmptyDefault, "")
		t.Assert(captured.EmptyIn, "")
		t.Assert(captured.EmptyValid, "")
		var tags = r.serveHandler.Handler.Info.ReqStructTags
		t.Assert(tags.HasValid, false)
		t.Assert(tags.HasIn, false)
		t.Assert(tags.HasDefault, false)

		// The space tag value is not empty, so it takes effect.
		var capturedSpace *testRequestTagsSpaceValue
		r = newTestServingRequest(t, func(ctx context.Context, req *testRequestTagsSpaceValue) (*testRequestTagsRes, error) {
			capturedSpace = req
			return nil, nil
		}, `{}`)
		t.AssertNil(r.error)
		t.Assert(capturedSpace.Name, " ")
		t.Assert(r.serveHandler.Handler.Info.ReqStructTags.HasDefault, true)
	})
}

// Test_RequestTags_SameMap tests the same map object checking, which is used by
// the request parameter merging to avoid the duplicated merging of the form map
// and the body map, as they are the same map for JSON content requests.
func Test_RequestTags_SameMap(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var m1 = map[string]any{"name": "john"}
		var m2 = map[string]any{"name": "john"}
		t.Assert(sameMap(m1, m1), true)
		t.Assert(sameMap(m1, m2), false)
		t.Assert(sameMap(m1, nil), false)
		t.Assert(sameMap(nil, nil), false)
	})
}

// Test_RequestTags_SelfRef tests the serving procedure for a self reference
// request struct that has no validation tag.
func Test_RequestTags_SelfRef(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var r = newTestServingRequest(t, func(ctx context.Context, req *testRequestTagsSelfRef) (*testRequestTagsRes, error) {
			return nil, nil
		}, `{"name":"john"}`)
		t.AssertNil(r.error)
	})
}

// Test_RequestTags_EmbeddedUnexported tests the serving procedure for a request
// struct that embeds an unexported struct which has validation tags.
//
// Note that the attributes of an unexported embedded struct are not validated
// by package gvalid, but they are included in the request struct fields which
// the parameter merging handles, so the tag is prechecked as used.
func Test_RequestTags_EmbeddedUnexported(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var r = newTestServingRequest(t, func(ctx context.Context, req *testRequestTagsEmbeddedUnexported) (*testRequestTagsRes, error) {
			return nil, nil
		}, `{}`)
		t.AssertNil(r.error)
		t.Assert(r.serveHandler.Handler.Info.ReqStructTags.HasValid, true)
	})
}

// reqBodyValidReq declares the JSON array request body by one slice field.
type reqBodyValidReq struct {
	Items []int `json:"items" body:"*"`
}

// reqBodyPointerReq declares the JSON array request body by one pointer to slice field.
type reqBodyPointerReq struct {
	Items *[]int `json:"items" body:"*"`
}

// reqBodyNoTagNameReq declares the `body:"*"` tag without any priority tag name, of which the
// field name itself is used as the tag name.
type reqBodyNoTagNameReq struct {
	Items []int `body:"*"`
}

// reqBodyNotSliceReq declares the `body:"*"` tag on a field of non slice type.
type reqBodyNotSliceReq struct {
	Item int `json:"item" body:"*"`
}

// reqBodyFixedArrayReq declares the `body:"*"` tag on a fixed-size array field, which should
// use a slice with a length validation rule instead.
type reqBodyFixedArrayReq struct {
	Items [2]int `json:"items" body:"*"`
}

// reqBodyStructData is the attribute type of reqBodyStructReq.
type reqBodyStructData struct {
	Name string `json:"name"`
}

// reqBodyStructReq declares the `body:"*"` tag on a struct field, which does not need the tag
// as an object request body is received by the ordinary request struct fields.
type reqBodyStructReq struct {
	Data reqBodyStructData `json:"data" body:"*"`
}

// reqBodyUploadFileReq declares the `body:"*"` tag on a single uploading file field, which is
// not able to receive the request body.
type reqBodyUploadFileReq struct {
	File *UploadFile `json:"file" body:"*"`
}

// reqBodyUploadFilesReq declares the `body:"*"` tag on an uploading file slice field, of which
// the type is a slice as well but not a bodyable one.
type reqBodyUploadFilesReq struct {
	Files []*UploadFile `json:"files" body:"*"`
}

// reqBodyUploadFilesAliasReq declares the `body:"*"` tag on the UploadFiles type, which is
// another form of the uploading file slice field.
type reqBodyUploadFilesAliasReq struct {
	Files UploadFiles `json:"files" body:"*"`
}

// reqBodyDuplicatedInTagReq declares the `in` tag more than once with different values on one
// field, of which the parameter location is ambiguous.
type reqBodyDuplicatedInTagReq struct {
	Item string `json:"item" in:"query" in:"header"`
}

// reqBodySameInTagReq declares the `in` tag more than once with the same value, which is
// unambiguous for the parameter location.
type reqBodySameInTagReq struct {
	Item string `json:"item" in:"query" in:"query"`
}

// reqBodyDuplicatedReq declares the `body:"*"` tag on multiple fields.
type reqBodyDuplicatedReq struct {
	Items []int `json:"items" body:"*"`
	More  []int `json:"more" body:"*"`
}

// reqBodyAbsentReq declares no `body:"*"` tag at all.
type reqBodyAbsentReq struct {
	Items []int `json:"items"`
}

// reqBodyInvalidValueReq declares the `body` tag with a value other than "*".
type reqBodyInvalidValueReq struct {
	Items []int `json:"items" body:"messages"`
}

// reqBodyEmptyValueReq declares the `body` tag with an empty value.
type reqBodyEmptyValueReq struct {
	Items []int `json:"items" body:""`
}

// reqBodyWithInTagReq declares the `body:"*"` tag together with the `in` tag, which makes the
// parameter source ambiguous.
type reqBodyWithInTagReq struct {
	Items []int `json:"items" body:"*" in:"query"`
}

func newReqBodyFuncInfo(t *gtest.T, pointer any) handlerFuncInfo {
	fields, err := gstructs.Fields(gstructs.FieldsInput{
		Pointer:         pointer,
		RecursiveOption: gstructs.RecursiveOptionEmbedded,
	})
	t.AssertNil(err)
	return handlerFuncInfo{ReqStructFields: fields}
}

func Test_HandlerFuncInfo_CheckAndCreateReqBodyField(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		assertBodyError := func(pointer any, contains string) {
			info := newReqBodyFuncInfo(t, pointer)
			err := info.checkAndCreateReqBodyField()
			t.AssertNE(err, nil)
			t.Assert(gerror.Code(err), gcode.CodeInvalidParameter)
			t.Assert(gstr.Contains(err.Error(), contains), true)
		}

		// No field tagged with `body:"*"`.
		var info = newReqBodyFuncInfo(t, &reqBodyAbsentReq{})
		t.AssertNil(info.checkAndCreateReqBodyField())
		t.Assert(info.ReqBodyFieldName, "")

		// The body tag value should be "*".
		assertBodyError(&reqBodyInvalidValueReq{}, `invalid body tag value`)
		assertBodyError(&reqBodyEmptyValueReq{}, `invalid body tag value`)

		// The body tag can not be used together with the in tag.
		assertBodyError(&reqBodyWithInTagReq{}, `body:"*" and in:"query"`)

		// One slice field tagged with `body:"*"`.
		info = newReqBodyFuncInfo(t, &reqBodyValidReq{})
		t.AssertNil(info.checkAndCreateReqBodyField())
		t.Assert(info.ReqBodyFieldName, "Items")
		t.Assert(info.ReqBodyFieldTagName, "items")

		// One pointer to slice field tagged with `body:"*"`.
		info = newReqBodyFuncInfo(t, &reqBodyPointerReq{})
		t.AssertNil(info.checkAndCreateReqBodyField())
		t.Assert(info.ReqBodyFieldName, "Items")
		t.Assert(info.ReqBodyFieldTagName, "items")

		// The `body:"*"` field has no priority tag name, which then uses its field name.
		info = newReqBodyFuncInfo(t, &reqBodyNoTagNameReq{})
		t.AssertNil(info.checkAndCreateReqBodyField())
		t.Assert(info.ReqBodyFieldName, "Items")
		t.Assert(info.ReqBodyFieldTagName, "Items")

		// The field tagged with `body:"*"` is not of slice type.
		info = newReqBodyFuncInfo(t, &reqBodyNotSliceReq{})
		err := info.checkAndCreateReqBodyField()
		t.AssertNE(err, nil)
		t.Assert(gerror.Code(err), gcode.CodeInvalidParameter)

		// The field tagged with `body:"*"` is a fixed-size array.
		info = newReqBodyFuncInfo(t, &reqBodyFixedArrayReq{})
		err = info.checkAndCreateReqBodyField()
		t.AssertNE(err, nil)
		t.Assert(gerror.Code(err), gcode.CodeInvalidParameter)
		t.Assert(gstr.Contains(err.Error(), "fixed-size array"), true)

		// The field tagged with `body:"*"` is a struct.
		info = newReqBodyFuncInfo(t, &reqBodyStructReq{})
		err = info.checkAndCreateReqBodyField()
		t.AssertNE(err, nil)
		t.Assert(gerror.Code(err), gcode.CodeInvalidParameter)
		t.Assert(gstr.Contains(err.Error(), "ordinary fields of the request struct"), true)

		// The field tagged with `body:"*"` is of a single uploading file type.
		info = newReqBodyFuncInfo(t, &reqBodyUploadFileReq{})
		err = info.checkAndCreateReqBodyField()
		t.AssertNE(err, nil)
		t.Assert(gerror.Code(err), gcode.CodeInvalidParameter)
		t.Assert(gstr.Contains(err.Error(), "file type"), true)

		// The fields tagged with `body:"*"` are of uploading file slice types, which are also
		// slices but are not able to receive the JSON array request body.
		for _, req := range []any{&reqBodyUploadFilesReq{}, &reqBodyUploadFilesAliasReq{}} {
			info = newReqBodyFuncInfo(t, req)
			err = info.checkAndCreateReqBodyField()
			t.AssertNE(err, nil)
			t.Assert(gerror.Code(err), gcode.CodeInvalidParameter)
			t.Assert(gstr.Contains(err.Error(), "file type"), true)
			t.Assert(gstr.Contains(err.Error(), "multipart/form-data"), true)
		}

		// Multiple fields tagged with `body:"*"`.
		info = newReqBodyFuncInfo(t, &reqBodyDuplicatedReq{})
		err = info.checkAndCreateReqBodyField()
		t.AssertNE(err, nil)
		t.Assert(gerror.Code(err), gcode.CodeInvalidParameter)
	})
}

func Test_HandlerFuncInfo_CheckDuplicatedInTag(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		// No `in` tag at all.
		var info = newReqBodyFuncInfo(t, &reqBodyAbsentReq{})
		t.AssertNil(info.checkDuplicatedInTag())

		// No `in` tag on the body field.
		info = newReqBodyFuncInfo(t, &reqBodyValidReq{})
		t.AssertNil(info.checkDuplicatedInTag())

		// The same `in` value declared more than once is not ambiguous.
		info = newReqBodyFuncInfo(t, &reqBodySameInTagReq{})
		t.AssertNil(info.checkDuplicatedInTag())

		// More than one `in` tag with different values on one field.
		info = newReqBodyFuncInfo(t, &reqBodyDuplicatedInTagReq{})
		err := info.checkDuplicatedInTag()
		t.AssertNE(err, nil)
		t.Assert(gerror.Code(err), gcode.CodeInvalidParameter)
		t.Assert(gstr.Contains(err.Error(), `conflicting values "query" and "header"`), true)
	})
}

func Test_HasRepeatedQueryKey(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		// The keys are compared as the ones stored by gstr.Parse, which agrees with the values
		// parsed by parseRepeatedQueryValues.
		for _, query := range []string{
			"names=a&names=b",
			"page=1&names=a&size=10&names=",
			"file.names=a&file_names=b",
			"file+names=a&file%20names=b",
			"%6Eames=a&names=b",
			"+names=a&names=b",
			"'names'=a&names=b",
			"names[=a&names_=b",
			"names]=a&names]=b",
			"\xff=a&\xfe=b",
		} {
			t.Assert(hasRepeatedQueryKey(query), true)
			t.Assert(len(parseRepeatedQueryValues(query)) > 0, true)
		}
		// The keys which are not plain ones or are ignored by gstr.Parse.
		for _, query := range []string{
			"",
			"page=1&size=10",
			"names=a&Names=b",
			"names[]=a&names[]=b",
			"names%5B%5D=a&names%5B%5D=b",
			"user[name]=a&user[name]=b",
			"names&names&=a&=b",
		} {
			t.Assert(hasRepeatedQueryKey(query), false)
			t.Assert(len(parseRepeatedQueryValues(query)) > 0, false)
		}
	})
}

func Test_HasRepeatedQueryKey_ManyKeys(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var query strings.Builder
		for i := range 33 {
			if i > 0 {
				query.WriteByte('&')
			}
			query.WriteString("k")
			query.WriteString(strconv.Itoa(i))
			query.WriteString("=v")
		}
		t.Assert(hasRepeatedQueryKey(query.String()), false)

		query.WriteString("&k31=v2")
		raw := query.String()
		t.Assert(hasRepeatedQueryKey(raw), true)
		values := parseRepeatedQueryValues(raw)
		t.Assert(len(values), 1)
		t.Assert(len(values["k31"]), 2)
		t.Assert(values["k31"][0], "v")
		t.Assert(values["k31"][1], "v2")

		// A value that cannot be unescaped is ignored, same as gstr.Parse.
		raw = "names=a&names=%Q"
		t.Assert(hasRepeatedQueryKey(raw), true)
		t.Assert(len(parseRepeatedQueryValues(raw)), 0)

		// A part that gstr.Parse fails on, for its key or its value, is ignored.
		raw = "%Q=a&%Q=b"
		t.Assert(hasRepeatedQueryKey(raw), false)
		t.Assert(len(parseRepeatedQueryValues(raw)), 0)
		raw = "file.names=a&file.names=%Q"
		t.Assert(hasRepeatedQueryKey(raw), false)
		t.Assert(len(parseRepeatedQueryValues(raw)), 0)

		// A repeated key within the first 32 parameters is found when the map takes over.
		query.Reset()
		for i := range 40 {
			if i > 0 {
				query.WriteByte('&')
			}
			if i == 1 {
				query.WriteString("k0=v2")
				continue
			}
			query.WriteString("k")
			query.WriteString(strconv.Itoa(i))
			query.WriteString("=v")
		}
		t.Assert(hasRepeatedQueryKey(query.String()), true)
	})
}

// hasRepeatedQueryKeyByParse is the reference implementation based on gstr.Parse.
func hasRepeatedQueryKeyByParse(rawQuery string) bool {
	var (
		part string
		keys = make(map[string]struct{})
	)
	for rawQuery != "" {
		part, rawQuery, _ = strings.Cut(rawQuery, "&")
		key, _, found := strings.Cut(part, "=")
		if !found || key == "" {
			continue
		}
		if i := strings.IndexByte(key, '['); i >= 0 && strings.IndexByte(key[i+1:], ']') >= 0 {
			continue
		}
		if strings.ContainsAny(key, "%+ .['\"") || !utf8.ValidString(key) {
			var isPlain bool
			m, err := gstr.Parse(part)
			if err != nil {
				continue
			}
			for k, v := range m {
				key = k
				_, isPlain = v.(string)
			}
			if !isPlain {
				continue
			}
		}
		if _, ok := keys[key]; ok {
			return true
		}
		keys[key] = struct{}{}
	}
	return false
}

// parseRepeatedQueryValuesByParse is the reference implementation based on gstr.Parse.
func parseRepeatedQueryValuesByParse(rawQuery string) map[string][]string {
	allValues := make(map[string][]string)
	for part := range strings.SplitSeq(rawQuery, "&") {
		m, err := gstr.Parse(part)
		if err != nil {
			continue
		}
		for key, value := range m {
			if s, ok := value.(string); ok {
				allValues[key] = append(allValues[key], s)
			}
		}
	}
	for key, values := range allValues {
		if len(values) < 2 {
			delete(allValues, key)
		}
	}
	return allValues
}

func Test_RepeatedQueryValues_Contract(t *testing.T) {
	queries := []string{
		"",
		"page=1&size=10",
		"names=a&names=b",
		"names=a&names=b&other=c",
		"page=1&names=a&size=10&names=",
		"file.names=a&file_names=b",
		"file+names=a&file%20names=b",
		"%6Eames=a&names=b",
		"+names=a&names=b",
		"'names'=a&names=b",
		"names[=a&names_=b",
		"names]=a&names]=b",
		"\xff=a&\xfe=b",
		"names[]=a&names[]=b&names=a&names=b",
		"names=a&names=%Q",
		"%Q=a&%Q=b",
		"file.names=a&file.names=%Q",
		"user[name]=a&user[name]=b&names=a&names=b",
		"a=1=2&a=3",
	}
	gtest.C(t, func(t *gtest.T) {
		for _, query := range queries {
			t.Assert(hasRepeatedQueryKey(query), hasRepeatedQueryKeyByParse(query))
			t.Assert(
				reflect.DeepEqual(parseRepeatedQueryValues(query), parseRepeatedQueryValuesByParse(query)),
				true,
			)
		}
	})
}

// Test_Request_ParseBody_AutoDecodingBody checks the relaxed JSON/XML body decoding
// controlled by the AutoDecodingBodyDisabled configuration.
func Test_Request_ParseBody_AutoDecodingBody(t *testing.T) {
	newRequest := func(body string) *Request {
		return &Request{
			Request: httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)),
			Server:  &Server{config: NewConfig()},
		}
	}
	gtest.C(t, func(t *gtest.T) {
		// The JSON body is decoded even if the content type does not declare it.
		r := newRequest(`{"id":1,"name":"john"}`)
		r.parseBody()
		t.AssertNil(r.GetError())
		t.Assert(r.bodyMap, map[string]any{"id": 1, "name": "john"})
	})
	gtest.C(t, func(t *gtest.T) {
		// The XML body is decoded even if the content type does not declare it.
		r := newRequest(`<doc><id>1</id><name>john</name></doc>`)
		r.parseBody()
		t.AssertNil(r.GetError())
		t.Assert(r.bodyMap, map[string]any{"id": "1", "name": "john"})
	})
	gtest.C(t, func(t *gtest.T) {
		// The XML body with the xml header is decoded only once, and the result is not
		// overridden by the default parameters decoding.
		r := newRequest(`<?xml version="1.0" encoding="UTF-8"?><doc><id>1</id></doc>`)
		r.parseBody()
		t.AssertNil(r.GetError())
		t.Assert(r.bodyMap, map[string]any{"id": "1"})
	})
	gtest.C(t, func(t *gtest.T) {
		// A JSON-shaped body that is not valid JSON falls back to the default parameters
		// decoding instead of being dropped.
		r := newRequest(`{invalid json}`)
		r.parseBody()
		t.AssertNil(r.GetError())
		t.Assert(r.bodyMap, map[string]any{})
	})
	gtest.C(t, func(t *gtest.T) {
		// An XML-shaped body that is not valid XML falls back to the default parameters
		// decoding instead of being dropped.
		r := newRequest(`<not xml at all>`)
		r.parseBody()
		t.AssertNil(r.GetError())
		t.Assert(r.bodyMap, map[string]any{})
	})
	gtest.C(t, func(t *gtest.T) {
		// The relaxed decoding is disabled by the AutoDecodingBodyDisabled configuration.
		r := newRequest(`{"id":1,"name":"john"}`)
		r.Server.config.AutoDecodingBodyDisabled = true
		r.parseBody()
		t.AssertNil(r.GetError())
		t.Assert(r.bodyMap, map[string]any{})
	})
	gtest.C(t, func(t *gtest.T) {
		// The zero-value server keeps the relaxed decoding enabled, which is compatible
		// with the previous versions.
		r := &Request{
			Request: httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"id":1}`)),
			Server:  &Server{},
		}
		r.parseBody()
		t.AssertNil(r.GetError())
		t.Assert(r.bodyMap, map[string]any{"id": 1})
	})
	gtest.C(t, func(t *gtest.T) {
		// The request without server bound keeps the relaxed decoding enabled.
		r := &Request{
			Request: httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"id":1}`)),
		}
		r.parseBody()
		t.AssertNil(r.GetError())
		t.Assert(r.bodyMap, map[string]any{"id": 1})
	})
}

// Test_Request_ParseBody_ContentType checks the body decoding for the declared content types.
func Test_Request_ParseBody_ContentType(t *testing.T) {
	newRequest := func(contentType, body string) *Request {
		r := &Request{
			Request: httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)),
			Server:  &Server{config: NewConfig()},
		}
		r.Header.Set(HeaderContentType, contentType)
		return r
	}
	gtest.C(t, func(t *gtest.T) {
		// The JSON content type with a space instead of a semicolon is still parsed as JSON.
		r := newRequest(`application/json charset=utf-8`, `{"id":1}`)
		r.parseBody()
		t.AssertNil(r.GetError())
		t.Assert(r.bodyMap, map[string]any{"id": 1})
	})
	gtest.C(t, func(t *gtest.T) {
		// A non-JSON content type with a JSON body is still decoded by the relaxed decoding.
		r := newRequest(`application/graphql`, `{"query":"{ id }"}`)
		r.parseBody()
		t.AssertNil(r.GetError())
		t.Assert(r.bodyMap, map[string]any{"query": "{ id }"})
	})
	gtest.C(t, func(t *gtest.T) {
		// The vendor XML content type is decoded as XML.
		r := newRequest(`application/atom+xml`, `<doc><id>1</id></doc>`)
		r.parseBody()
		t.AssertNil(r.GetError())
		t.Assert(r.bodyMap, map[string]any{"id": "1"})
	})
	gtest.C(t, func(t *gtest.T) {
		// The vendor JSON content types are decoded as JSON.
		for _, contentType := range []string{
			`application/problem+json`,
			`application/vnd.api+json`,
		} {
			r := newRequest(contentType, `{"id":1}`)
			r.parseBody()
			t.AssertNil(r.GetError())
			t.Assert(r.bodyMap, map[string]any{"id": 1})
		}
	})
	gtest.C(t, func(t *gtest.T) {
		// The vendor JSON content types are decoded as JSON even if the automatic decoding
		// is disabled, as the content type declares the JSON content explicitly.
		r := newRequest(`application/problem+json`, `{"id":1}`)
		r.Server.config.AutoDecodingBodyDisabled = true
		r.parseBody()
		t.AssertNil(r.GetError())
		t.Assert(r.bodyMap, map[string]any{"id": 1})
	})
	gtest.C(t, func(t *gtest.T) {
		// The vendor XML content type is decoded as XML even if the automatic decoding is
		// disabled, as the content type declares the XML content explicitly.
		r := newRequest(`application/atom+xml`, `<doc><id>1</id></doc>`)
		r.Server.config.AutoDecodingBodyDisabled = true
		r.parseBody()
		t.AssertNil(r.GetError())
		t.Assert(r.bodyMap, map[string]any{"id": "1"})
	})
	gtest.C(t, func(t *gtest.T) {
		// The JSON content type carrying an xml-like parameter is not treated as XML, so the
		// decoded JSON object is not overridden.
		r := newRequest(`application/json; profile="https://example.com/xml"`, `{"id":1}`)
		r.parseBody()
		t.AssertNil(r.GetError())
		t.Assert(r.bodyMap, map[string]any{"id": 1})
	})
	gtest.C(t, func(t *gtest.T) {
		// An invalid XML body with the declared XML content type returns an error.
		r := newRequest(`application/xml`, `<not xml at all>`)
		r.parseBody()
		t.AssertNE(r.GetError(), nil)
		t.Assert(gerror.Code(r.GetError()), gcode.CodeInvalidParameter)
	})
	gtest.C(t, func(t *gtest.T) {
		// The binary content types are not parsed.
		for _, contentType := range []string{
			`image/png`,
			`audio/mpeg`,
			`video/mp4`,
			`application/octet-stream`,
		} {
			r := newRequest(contentType, `{"id":1}`)
			r.parseBody()
			t.AssertNil(r.GetError())
			t.AssertNil(r.bodyMap)
		}
	})
	gtest.C(t, func(t *gtest.T) {
		// The declared JSON content type is still recognized when the header carries a
		// malformed parameter, so the strict JSON decoding runs even if the automatic
		// decoding is disabled.
		for _, contentType := range []string{
			`application/json; charset`,
			`application/json charset=utf-8`,
		} {
			r := newRequest(contentType, `{"id":1}`)
			r.Server.config.AutoDecodingBodyDisabled = true
			r.parseBody()
			t.AssertNil(r.GetError())
			t.Assert(r.bodyMap, map[string]any{"id": 1})
		}
	})
	gtest.C(t, func(t *gtest.T) {
		// A JSON array with a malformed JSON content type is rejected by the strict JSON
		// decoding, which keeps the behavior of the previous versions.
		r := newRequest(`application/json; charset`, `[1,2]`)
		r.Server.config.AutoDecodingBodyDisabled = true
		r.parseBody()
		t.AssertNE(r.GetError(), nil)
		t.Assert(gerror.Code(r.GetError()), gcode.CodeInvalidParameter)
		t.AssertNil(r.bodyArray)
	})
}

// Test_Request_ParseBody_ArrayBody checks the JSON array body decoding for the request struct
// declaring a field tagged with `body:"*"`.
func Test_Request_ParseBody_ArrayBody(t *testing.T) {
	// The request is bound to the handler without being served, as the serving procedure
	// parses the request body and rejects the request when the array body is not decoded.
	newRequest := func(contentType, body string, autoDecodingBodyDisabled bool) *Request {
		s, _ := newTestHandler(t, func(ctx context.Context, req *reqBodyValidReq) (*testRequestTagsRes, error) {
			return nil, nil
		})
		s.config.AutoDecodingBodyDisabled = autoDecodingBodyDisabled
		req := httptest.NewRequest(http.MethodPost, "/test", strings.NewReader(body))
		req.Header.Set(HeaderContentType, contentType)
		r := newRequest(s, req, httptest.NewRecorder())
		r.handlers, r.serveHandler, r.hasHookHandler, r.hasServeHandler = s.getHandlersWithCache(r)
		return r
	}
	gtest.C(t, func(t *gtest.T) {
		// The array body is decoded when the content type declares JSON.
		r := newRequest(`application/json`, `[1,2]`, false)
		r.parseBody()
		t.AssertNil(r.GetError())
		t.Assert(r.bodyArray, []any{1, 2})
	})
	gtest.C(t, func(t *gtest.T) {
		// The array body is decoded by the relaxed decoding when the content type does not
		// declare JSON.
		r := newRequest(`text/plain`, `[1,2]`, false)
		r.parseBody()
		t.AssertNil(r.GetError())
		t.Assert(r.bodyArray, []any{1, 2})
	})
	gtest.C(t, func(t *gtest.T) {
		// The array body is not decoded by the relaxed decoding when the automatic decoding
		// is disabled.
		r := newRequest(`text/plain`, `[1,2]`, true)
		r.parseBody()
		t.AssertNil(r.GetError())
		t.AssertNil(r.bodyArray)
	})
	gtest.C(t, func(t *gtest.T) {
		// The array body is not decoded when the automatic decoding is disabled and the
		// content type is not set.
		r := newRequest(``, `[1,2]`, true)
		r.parseBody()
		t.AssertNil(r.GetError())
		t.AssertNil(r.bodyArray)
	})
	gtest.C(t, func(t *gtest.T) {
		// The array body is still decoded when the automatic decoding is disabled but the
		// content type declares JSON.
		r := newRequest(`application/json`, `[1,2]`, true)
		r.parseBody()
		t.AssertNil(r.GetError())
		t.Assert(r.bodyArray, []any{1, 2})
	})
}

// Test_IsBinaryContentType checks the binary content type detection.
// Test_IsBinaryMediaType checks the binary media type detection.
func Test_IsBinaryMediaType(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		for _, mediaType := range []string{
			`image/png`,
			`image/svg+xml`,
			`audio/mpeg`,
			`video/mp4`,
			`application/octet-stream`,
		} {
			t.Assert(isBinaryMediaType(mediaType), true)
		}
		for _, mediaType := range []string{
			``,
			`application/json`,
			`application/xml`,
			`text/xml`,
			`application/atom+xml`,
			`application/graphql`,
			`text/plain`,
			`application/x-www-form-urlencoded`,
		} {
			t.Assert(isBinaryMediaType(mediaType), false)
		}
	})
}

// Test_ParseContentType checks the media type parsing, especially the headers that the
// standard library cannot parse cleanly.
func Test_ParseContentType(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		for contentType, expected := range map[string]string{
			``:                                  ``,
			`application/json`:                  `application/json`,
			`application/json; charset=utf-8`:   `application/json`,
			`Application/JSON; charset=utf-8`:   `application/json`,
			`application/json; charset`:         `application/json`,
			`application/json charset=utf-8`:    `application/json`,
			`application/problem+json`:          `application/problem+json`,
			`application/atom+xml`:              `application/atom+xml`,
			`text/plain; charset=iso-8859-1`:    `text/plain`,
			`application/x-www-form-urlencoded`: `application/x-www-form-urlencoded`,
		} {
			t.Assert(parseContentType(contentType), expected)
		}
	})
}

// Test_IsJsonBody checks the JSON body shape detection.
func Test_IsJsonBody(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		for _, body := range []string{`{}`, `{"id":1}`, `{"a":{"b":1}}`} {
			t.Assert(isJsonBody([]byte(body)), true)
		}
		for _, body := range []string{``, `{`, `}`, `[]`, `[1,2]`, `{"id":1`, `id:1}`} {
			t.Assert(isJsonBody([]byte(body)), false)
		}
	})
}

// Test_IsXmlBody checks the XML body shape detection.
func Test_IsXmlBody(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		for _, body := range []string{
			`<doc><id>1</id></doc>`,
			`<?xml version="1.0"?><doc/>`,
			`<?XML version="1.0"?><doc/>`,
			`<a>`,
		} {
			t.Assert(isXmlBody([]byte(body)), true)
		}
		for _, body := range []string{
			``,
			`<`,
			`>`,
			`<?xm`,
			`{"id":1}`,
			`plain text`,
		} {
			t.Assert(isXmlBody([]byte(body)), false)
		}
	})
}

// Test_normalizeServePath checks that serve paths are normalized to match
// normal request routing while keeping empty strings empty to clear overrides.
func Test_normalizeServePath(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		cases := []struct {
			input string
			want  string
		}{
			{input: "", want: ""},
			{input: "/", want: "/"},
			{input: "//", want: "/"},
			{input: "///", want: "/"},
			{input: "/admin/secret", want: "/admin/secret"},
			{input: "/admin/secret/", want: "/admin/secret"},
			{input: "/admin/secret///", want: "/admin/secret"},
			{input: "admin/secret", want: "/admin/secret"},
			{input: "admin/secret/", want: "/admin/secret"},
			{input: "admin/secret///", want: "/admin/secret"},
			{input: "a", want: "/a"},
		}
		for _, tc := range cases {
			t.Assert(normalizeServePath(tc.input), tc.want)
		}
	})
}

// Test_RequestWithServePath checks the normalized context value RequestWithServePath stores.
func Test_RequestWithServePath(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.AssertNil(RequestWithServePath(nil, "/admin"))

		base := httptest.NewRequest(http.MethodGet, "http://example.com/public", nil)
		routed := RequestWithServePath(base, "/admin/secret")
		t.Assert(servePathFromContext(base.Context()), "")
		t.Assert(servePathFromContext(routed.Context()), "/admin/secret")
		t.Assert(routed.URL.Path, "/public")

		trailing := RequestWithServePath(base, "/admin/secret/")
		t.Assert(servePathFromContext(trailing.Context()), "/admin/secret")

		relative := RequestWithServePath(base, "admin/secret")
		t.Assert(servePathFromContext(relative.Context()), "/admin/secret")

		slashes := RequestWithServePath(base, "///")
		t.Assert(servePathFromContext(slashes.Context()), "/")

		cleared := RequestWithServePath(routed, "")
		t.Assert(servePathFromContext(cleared.Context()), "")
	})
}

// Test_servePathFromContext checks that missing, empty, and non-string values
// do not yield a routing path.
func Test_servePathFromContext(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(servePathFromContext(nil), "")
		t.Assert(servePathFromContext(context.Background()), "")
		t.Assert(servePathFromContext(context.WithValue(context.Background(), servePathContextKey{}, "")), "")
		t.Assert(servePathFromContext(context.WithValue(context.Background(), servePathContextKey{}, 1)), "")

		ctx := context.WithValue(context.Background(), servePathContextKey{}, "/admin")
		t.Assert(servePathFromContext(ctx), "/admin")
	})
}

// newIssue4252Request creates an in-memory multipart request without saving files.
func newIssue4252Request(t testing.TB, name string, count int) *Request {
	t.Helper()
	var (
		body   bytes.Buffer
		writer = multipart.NewWriter(&body)
	)
	for i := 0; i < count; i++ {
		part, err := writer.CreateFormFile(name, fmt.Sprintf("file%d.txt", i))
		if err != nil {
			t.Fatal(err)
		}
		if _, err = part.Write([]byte("upload")); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	var req = httptest.NewRequest(http.MethodPost, "/", &body)
	req.Header.Set(HeaderContentType, writer.FormDataContentType())
	t.Cleanup(func() {
		if req.MultipartForm != nil {
			if err := req.MultipartForm.RemoveAll(); err != nil {
				t.Error(err)
			}
		}
	})
	return &Request{Request: req, Server: &Server{config: NewConfig()}}
}

// issue4252NamedFiles checks user-defined slice types as well as UploadFiles.
type issue4252NamedFiles []*UploadFile

// Issue4252Embedded supplies an exported embedded upload field.
type Issue4252Embedded struct {
	Files UploadFiles `p:"files" v:"array|issue4252-declared-type"`
}

// Test_Issue4252_FieldTypes covers binding names, slice types and embedded fields.
func Test_Issue4252_FieldTypes(t *testing.T) {
	var expectedType reflect.Type
	gvalid.RegisterRule("issue4252-declared-type", func(_ context.Context, in gvalid.RuleFuncInput) error {
		if reflect.TypeOf(in.Value.Interface()) != expectedType {
			return gerror.Newf("expected %v, got %T", expectedType, in.Value.Interface())
		}
		return nil
	})
	for _, tc := range []struct {
		name  string
		field string
		req   any
	}{
		{"slice", "files", &struct {
			Files []*UploadFile `p:"files" v:"array|issue4252-declared-type"`
		}{}},
		{"named", "files", &struct {
			Files issue4252NamedFiles `p:"files" v:"array|issue4252-declared-type"`
		}{}},
		{"json tag", "uploads", &struct {
			Files UploadFiles `json:"uploads,omitempty" v:"array|issue4252-declared-type"`
		}{}},
		{"field name", "Files", &struct {
			Files UploadFiles `p:"uploads" v:"array|issue4252-declared-type"`
		}{}},
		{"fuzzy field name", "f_i_l_e_s", &struct {
			Files UploadFiles `p:"uploads" v:"array|issue4252-declared-type"`
		}{}},
		{"embedded", "files", &struct{ Issue4252Embedded }{}},
		{"pointer to request", "files", new(*struct {
			Files UploadFiles `p:"files" v:"array|issue4252-declared-type"`
		})},
		{"single file", "files", &struct {
			Files *UploadFile `p:"files" v:"issue4252-declared-type"`
		}{}},
	} {
		reqType := reflect.TypeOf(tc.req)
		for reqType.Kind() == reflect.Pointer {
			reqType = reqType.Elem()
		}
		field, ok := reqType.FieldByName("Files")
		if !ok {
			t.Fatal("missing Files field")
		}
		expectedType = field.Type
		for _, count := range []int{1, 2} {
			if tc.name == "single file" && count > 1 {
				continue
			}
			t.Run(fmt.Sprintf("%s/%d", tc.name, count), func(t *testing.T) {
				gtest.C(t, func(t *gtest.T) {
					var r = newIssue4252Request(t, tc.field, count)
					t.AssertNil(r.Parse(tc.req))
					value := reflect.ValueOf(tc.req).Elem()
					if value.Kind() == reflect.Pointer {
						value = value.Elem()
					}
					field := value.FieldByName("Files")
					if field.Kind() == reflect.Slice {
						t.Assert(field.Len(), count)
					}
				})
			})
		}
	}
}

// Test_Issue4252_RegisteredFields checks both the registered request and a different parse target.
func Test_Issue4252_RegisteredFields(t *testing.T) {
	type uploadRequest struct {
		Files UploadFiles `p:"files" v:"required|array"`
	}
	gtest.C(t, func(t *gtest.T) {
		s, _ := newTestHandler(t, func(context.Context, *uploadRequest) (*testRequestTagsRes, error) {
			return nil, nil
		})
		r := newIssue4252Request(t, "files", 1)
		r.Server = s
		r.URL.Path = "/test"
		r.handlers, r.serveHandler, r.hasHookHandler, r.hasServeHandler = s.getHandlersWithCache(r)
		var req uploadRequest
		fields, err := r.uploadStructFields(&req)
		t.AssertNil(err)
		t.Assert(len(fields), 1)
		t.Assert(&fields[0] == &r.reqStructFields()[0], true)
		t.AssertNil(r.Parse(&req))
		t.Assert(len(req.Files), 1)

		fields, err = r.uploadStructFields(&testRequestTagsNoTag{})
		t.AssertNil(err)
		t.Assert(len(fields), 2)
	})
}

// Test_Issue4252_LengthRules checks missing files and upload count constraints.
func Test_Issue4252_LengthRules(t *testing.T) {
	for _, count := range []int{0, 1, 2, 3} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			gtest.C(t, func(t *gtest.T) {
				var (
					r   = newIssue4252Request(t, "files", count)
					req struct {
						Files UploadFiles `p:"files" v:"required|array|min-length:1|max-length:2"`
						Note  string      `d:"default note"`
					}
				)
				err := r.Parse(&req)
				if count == 0 || count > 2 {
					t.AssertNE(err, nil)
				} else {
					t.AssertNil(err)
				}
				t.Assert(len(req.Files), count)
				t.Assert(req.Note, "default note")
			})
		})
	}
}

// Test_Issue4252_NonUploadValues keeps ordinary parameters outside upload normalization.
func Test_Issue4252_NonUploadValues(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			r    = newIssue4252Request(t, "other", 1)
			req  struct{ Files UploadFiles }
			data = r.GetRequestMap()
		)
		data["Files"] = "unchanged"
		t.AssertNil(r.mergeUploadFiles(data, &req))
		t.AssertEQ(data["Files"], "unchanged")
		t.AssertNE(r.mergeUploadFiles(data, 1), nil)
	})
}

// Test_Issue4252_ExplicitMapping keeps parameter binding independent of validation normalization.
func Test_Issue4252_ExplicitMapping(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			r   = newIssue4252Request(t, "files", 1)
			req struct {
				Files  UploadFiles
				Single *UploadFile
			}
		)
		t.AssertNil(r.GetRequestStruct(&req, map[string]string{"files": "Single"}))
		t.AssertNE(req.Single, nil)
		t.Assert(req.Single.Filename, "file0.txt")
		t.Assert(len(req.Files), 0)
	})
}

// Test_Issue4252 checks that custom validation sees the declared upload slice type.
func Test_Issue4252(t *testing.T) {
	gvalid.RegisterRule("issue4252-upload-files", func(_ context.Context, in gvalid.RuleFuncInput) error {
		if _, ok := in.Value.Interface().(UploadFiles); !ok {
			return gerror.Newf("expected UploadFiles, got %T", in.Value.Interface())
		}
		return nil
	})
	for _, count := range []int{1, 2} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			gtest.C(t, func(t *gtest.T) {
				var (
					r   = newIssue4252Request(t, "files", count)
					req struct {
						Files UploadFiles `p:"files" v:"issue4252-upload-files"`
					}
				)
				t.AssertNil(r.Parse(&req))
				t.Assert(len(req.Files), count)
				// Public parameter retrieval retains its single-file/multiple-file contract.
				if count == 1 {
					_, ok := r.GetRequestMap()["files"].(*UploadFile)
					t.Assert(ok, true)
				} else {
					_, ok := r.GetRequestMap()["files"].(UploadFiles)
					t.Assert(ok, true)
				}
			})
		})
	}
}
