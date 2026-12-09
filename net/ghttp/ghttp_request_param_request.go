// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// Request parameter retrieval and struct binding.

package ghttp

import (
	"reflect"
	"strings"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/net/goai"
	"github.com/gogf/gf/v2/os/gstructs"
	"github.com/gogf/gf/v2/util/gconv"
	"github.com/gogf/gf/v2/util/gutil"
)

// GetRequest retrieves and returns the parameter named `key` passed from the client and
// custom params as any, no matter what HTTP method the client is using. The
// parameter `def` specifies the default value if the `key` does not exist.
//
// GetRequest is one of the most commonly used functions for retrieving parameters.
//
// Note that if there are multiple parameters with the same name, the parameters are
// retrieved and overwrote in order of priority: router < query < body < form < custom.
func (r *Request) GetRequest(key string, def ...any) *gvar.Var {
	value := r.GetParam(key)
	if value.IsNil() {
		value = r.GetForm(key)
	}
	if value.IsNil() {
		r.parseBody()
		if len(r.bodyMap) > 0 {
			if v := r.bodyMap[key]; v != nil {
				value = gvar.New(v)
			}
		}
	}
	if value.IsNil() {
		value = r.GetQuery(key)
	}
	if value.IsNil() {
		value = r.GetRouter(key)
	}
	if !value.IsNil() {
		return value
	}
	if len(def) > 0 {
		return gvar.New(def[0])
	}
	return nil
}

// GetRequestMap retrieves and returns all parameters passed from the client and custom params
// as the map, no matter what HTTP method the client is using. The parameter `kvMap` specifies
// the keys retrieving from client parameters, the associated values are the default values
// if the client does not pass the according keys.
//
// GetRequestMap is one of the most commonly used functions for retrieving parameters.
//
// Note that if there are multiple parameters with the same name, the parameters are retrieved
// and overwrote in order of priority: router < query < body < form < custom.
func (r *Request) GetRequestMap(kvMap ...map[string]any) map[string]any {
	r.parseQuery()
	r.parseForm()
	r.parseBody()
	var (
		ok, filter bool
	)
	if len(kvMap) > 0 && kvMap[0] != nil {
		filter = true
	}
	m := make(map[string]any)
	for k, v := range r.routerMap {
		if filter {
			if _, ok = kvMap[0][k]; !ok {
				continue
			}
		}
		m[k] = v
	}
	for k, v := range r.queryMap {
		if filter {
			if _, ok = kvMap[0][k]; !ok {
				continue
			}
		}
		m[k] = v
	}
	for k, v := range r.formMap {
		if filter {
			if _, ok = kvMap[0][k]; !ok {
				continue
			}
		}
		m[k] = v
	}
	// The form map might be the body map itself, which has been merged above.
	if !sameMap(r.formMap, r.bodyMap) {
		for k, v := range r.bodyMap {
			if filter {
				if _, ok = kvMap[0][k]; !ok {
					continue
				}
			}
			m[k] = v
		}
	}
	for k, v := range r.paramsMap {
		if filter {
			if _, ok = kvMap[0][k]; !ok {
				continue
			}
		}
		m[k] = v
	}
	// File uploading.
	if r.MultipartForm != nil {
		for name := range r.MultipartForm.File {
			if uploadFiles := r.GetUploadFiles(name); len(uploadFiles) == 1 {
				m[name] = uploadFiles[0]
			} else {
				m[name] = uploadFiles
			}
		}
	}
	// Check none exist parameters and assign it with default value.
	if filter {
		for k, v := range kvMap[0] {
			if _, ok = m[k]; !ok {
				m[k] = v
			}
		}
	}
	return m
}

// GetRequestMapStrStr retrieve and returns all parameters passed from the client and custom
// params as map[string]string, no matter what HTTP method the client is using. The parameter
// `kvMap` specifies the keys retrieving from client parameters, the associated values are the
// default values if the client does not pass.
func (r *Request) GetRequestMapStrStr(kvMap ...map[string]any) map[string]string {
	requestMap := r.GetRequestMap(kvMap...)
	if len(requestMap) > 0 {
		m := make(map[string]string, len(requestMap))
		for k, v := range requestMap {
			m[k] = gconv.String(v)
		}
		return m
	}
	return nil
}

// GetRequestMapStrVar retrieve and returns all parameters passed from the client and custom
// params as map[string]*gvar.Var, no matter what HTTP method the client is using. The parameter
// `kvMap` specifies the keys retrieving from client parameters, the associated values are the
// default values if the client does not pass.
func (r *Request) GetRequestMapStrVar(kvMap ...map[string]any) map[string]*gvar.Var {
	requestMap := r.GetRequestMap(kvMap...)
	if len(requestMap) > 0 {
		m := make(map[string]*gvar.Var, len(requestMap))
		for k, v := range requestMap {
			m[k] = gvar.New(v)
		}
		return m
	}
	return nil
}

// GetRequestStruct retrieves all parameters passed from the client and custom params no matter
// what HTTP method the client is using, and converts them to give the struct object. Note that
// the parameter `pointer` is a pointer to the struct object.
// The optional parameter `mapping` is used to specify the key to attribute mapping.
func (r *Request) GetRequestStruct(pointer any, mapping ...map[string]string) error {
	_, err := r.doGetRequestStruct(pointer, mapping...)
	return err
}

func (r *Request) doGetRequestStruct(pointer any, mapping ...map[string]string) (data map[string]any, err error) {
	data = r.GetRequestMap()
	if err = r.GetError(); err != nil {
		return nil, err
	}
	if data == nil {
		data = map[string]any{}
	}
	// All values of the repeated query parameters for the slice fields.
	r.mergeRepeatedQueryValues(data, pointer, parseTypeRequest)

	// A field tagged with `body:"*"` represents the complete request body. Before converting,
	// remove the request parameter that is named exactly after the field tag name, as the tag
	// name is matched with a higher priority than the field name by the struct converting,
	// which would otherwise overwrite the body array. Both names are resolved at router
	// registering time, see checkAndCreateReqBodyField.
	// reqBodyFieldName is empty when current request has no serving handler, for example a
	// request matching no route, so the tag name below is read only for a matched handler.
	if r.reqBodyFieldName() != "" {
		delete(data, r.serveHandler.Handler.Info.ReqBodyFieldTagName)
	}

	// `in` Tag Struct values.
	if err = r.mergeInTagStructValue(data); err != nil {
		return data, nil
	}

	// Default struct values.
	if err = r.mergeDefaultStructValue(data, pointer); err != nil {
		return data, nil
	}

	// The request struct field tagged with `body:"*"` receives the whole request body, which
	// is a JSON array instead of being split into the request parameters.
	// The field name comes from reqBodyFieldName, which is empty when there is no serving handler.
	if bodyFieldName := r.reqBodyFieldName(); bodyFieldName != "" {
		if r.bodyArray != nil {
			data[bodyFieldName] = r.bodyArray
		} else if r.bodyMap != nil || r.MultipartForm != nil {
			// The JSON object, the form parameters and the multipart forms are not acceptable
			// for such field, which are reported as an invalid parameter instead of being
			// silently ignored with the field left as a nil slice.
			return nil, newArrayRequestBodyError(bodyFieldName)
		} else {
			// There's no body at all. The nil value occupies the field name, so that the field
			// is bound to its zero value before the request parameters of similar names (case
			// or symbol variants) could be fuzzy matched to it.
			data[bodyFieldName] = nil
		}
	}

	r.removeNonFileValues(data, pointer)
	return data, gconv.Struct(data, pointer, mapping...)
}

// mergeUploadFiles normalizes uploaded files to request field types before validation.
func (r *Request) mergeUploadFiles(data map[string]any, pointer any) error {
	if r.MultipartForm == nil || len(r.MultipartForm.File) == 0 {
		return nil
	}
	fields, err := gstructs.Fields(gstructs.FieldsInput{
		Pointer:         pointer,
		RecursiveOption: gstructs.RecursiveOptionEmbedded,
	})
	if err != nil {
		return err
	}
	for _, field := range fields {
		fieldType := field.Field.Type
		if fieldType.Kind() != reflect.Slice || fieldType.Elem() != reflect.TypeOf((*UploadFile)(nil)) {
			continue
		}
		// Match exact tag and field names before the field-name fallback used by binding.
		key := strings.TrimSpace(field.TagPriorityName())
		value, ok := data[key]
		if !ok {
			key = field.Name()
			value, ok = data[key]
		}
		if !ok {
			key, value = gutil.MapPossibleItemByKey(data, field.Name())
		}
		var files UploadFiles
		switch value := value.(type) {
		case *UploadFile:
			files = UploadFiles{value}
		case UploadFiles:
			files = value
		default:
			continue
		}
		data[key] = reflect.ValueOf(files).Convert(fieldType).Interface()
	}
	return nil
}

// removeNonFileValues removes the request parameters that cannot be converted to the struct
// fields of file type, for example an empty string posted with the same name of a file field.
// Such values are not uploading files, so the fields are kept empty for the following
// validation, instead of failing the struct converting with a panic, see issue #4193.
func (r *Request) removeNonFileValues(data map[string]any, pointer any) {
	var fields []gstructs.Field
	if r.isServeHandlerReqStruct(pointer) {
		// The registered fields are precomputed at handler registering, which avoids
		// the reflection of the struct fields for most requests.
		fields = r.reqStructFields()
	} else {
		var err error
		fields, err = gstructs.Fields(gstructs.FieldsInput{
			Pointer:         pointer,
			RecursiveOption: gstructs.RecursiveOptionEmbedded,
		})
		if err != nil {
			// The `pointer` is not a struct, which has no file field to handle.
			return
		}
	}
	for _, field := range fields {
		if !isFileType(field.Field.Type) {
			continue
		}
		foundKey, foundValue := gutil.MapPossibleItemByKey(data, field.TagPriorityName())
		if foundKey == "" {
			continue
		}
		switch foundValue.(type) {
		case *UploadFile, UploadFiles:
		default:
			delete(data, foundKey)
		}
	}
}

// isServeHandlerReqStruct checks whether the given pointer is the request struct of the
// serving handler, whose fields are precomputed at handler registering.
func (r *Request) isServeHandlerReqStruct(pointer any) bool {
	if r.serveHandler == nil || r.serveHandler.Handler == nil {
		return false
	}
	funcType := r.serveHandler.Handler.Info.Type
	return funcType != nil &&
		funcType.NumIn() == 2 &&
		reflect.TypeOf(pointer) == funcType.In(1)
}

// mergeDefaultStructValue merges the request parameters with default values from struct tag definition.
//
// The default tag usage is prechecked at handler registration, and that precheck only covers the
// registered request struct fields. The pointer scan below still runs when those fields are empty,
// which is the case of a plain handler function and of a request matching no route.
func (r *Request) mergeDefaultStructValue(data map[string]any, pointer any) error {
	// A serving handler with registered fields can skip the pointer scan. The precheck is false
	// when none of those fields uses the default tag. A handler without registered fields, or a
	// request without a serving handler, keeps the scan below.
	fields := r.reqStructFields()
	if len(fields) > 0 {
		if tags, ok := r.reqStructTags(); ok && !tags.HasDefault {
			return nil
		}
		for _, field := range fields {
			if tagValue := field.TagDefault(); tagValue != "" {
				mergeTagValueWithFoundKey(data, false, field.Name(), field.Name(), tagValue)
			}
		}
		return nil
	}

	// provide non strict routing
	tagFields, err := gstructs.TagFields(pointer, defaultValueTags)
	if err != nil {
		return err
	}
	if len(tagFields) > 0 {
		for _, field := range tagFields {
			mergeTagValueWithFoundKey(data, false, field.Name(), field.Name(), field.TagValue)
		}
	}

	return nil
}

// mergeInTagStructValue merges the request parameters with header or cookie values from struct `in` tag definition.
func (r *Request) mergeInTagStructValue(data map[string]any) error {
	// Nothing to do as no field uses the `in` tag, which is prechecked at handler registration.
	// A request without a serving handler has no registered fields either.
	tags, ok := r.reqStructTags()
	if !ok || !tags.HasIn {
		return nil
	}
	fields := r.reqStructFields()
	var (
		headerMap = make(map[string]any)
		cookieMap = make(map[string]any)
	)

	for k, v := range r.Header {
		if len(v) > 0 {
			headerMap[k] = v[0]
		}
	}

	for _, cookie := range r.Cookies() {
		cookieMap[cookie.Name] = cookie.Value
	}

	for _, field := range fields {
		var (
			foundKey   string
			foundValue any
		)
		if tagValue := field.TagIn(); tagValue != "" {
			findKey := field.TagPriorityName()
			switch tagValue {
			case goai.ParameterInHeader:
				foundKey, foundValue = gutil.MapPossibleItemByKey(headerMap, findKey)
			case goai.ParameterInCookie:
				foundKey, foundValue = gutil.MapPossibleItemByKey(cookieMap, findKey)
			}
			if foundKey != "" {
				mergeTagValueWithFoundKey(data, true, foundKey, field.Name(), foundValue)
			}
		}
	}
	return nil
}

// sameMap checks whether the two maps are the same map object.
// Note that maps are not comparable in Go, it here compares the underlying map pointers.
func sameMap(m1, m2 map[string]any) bool {
	if m1 == nil || m2 == nil {
		return false
	}
	return reflect.ValueOf(m1).Pointer() == reflect.ValueOf(m2).Pointer()
}

// mergeTagValueWithFoundKey merges the request parameters when the key does not exist in the map or overwritten is true or the value is nil.
func mergeTagValueWithFoundKey(data map[string]any, overwritten bool, findKey string, fieldName string, tagValue any) {
	if foundKey, foundValue := gutil.MapPossibleItemByKey(data, findKey); foundKey == "" {
		data[fieldName] = tagValue
	} else {
		if overwritten || foundValue == nil {
			data[foundKey] = tagValue
		}
	}
}
