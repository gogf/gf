// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file provides query parameter getters and struct binding.

package ghttp

import (
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/internal/utils"
	"github.com/gogf/gf/v2/os/gstructs"
	"github.com/gogf/gf/v2/text/gstr"
	"github.com/gogf/gf/v2/util/gconv"
	"github.com/gogf/gf/v2/util/gutil"
)

// SetQuery sets custom query value with key-value pairs.
func (r *Request) SetQuery(key string, value any) {
	r.parseQuery()
	if r.queryMap == nil {
		r.queryMap = make(map[string]any)
	}
	r.queryMap[key] = value
	if r.customQueryKeys == nil {
		r.customQueryKeys = make(map[string]struct{})
	}
	r.customQueryKeys[key] = struct{}{}
}

// GetQuery retrieves and return parameter with the given name `key` from query string
// and request body. It returns `def` if `key` does not exist in the query and `def` is given,
// or else it returns nil.
//
// Note that if there are multiple parameters with the same name, the parameters are retrieved
// and overwrote in order of priority: query > body.
func (r *Request) GetQuery(key string, def ...any) *gvar.Var {
	r.parseQuery()
	if len(r.queryMap) > 0 {
		if value, ok := r.queryMap[key]; ok {
			return gvar.New(value)
		}
	}
	if r.Method == http.MethodGet {
		r.parseBody()
	}
	if len(r.bodyMap) > 0 {
		if v, ok := r.bodyMap[key]; ok {
			return gvar.New(v)
		}
	}
	if len(def) > 0 {
		return gvar.New(def[0])
	}
	return nil
}

// GetQueryMap retrieves and returns all parameters passed from the client using HTTP GET method
// as the map. The parameter `kvMap` specifies the keys retrieving from client parameters,
// the associated values are the default values if the client does not pass.
//
// Note that if there are multiple parameters with the same name, the parameters are retrieved and overwrote
// in order of priority: query > body.
func (r *Request) GetQueryMap(kvMap ...map[string]any) map[string]any {
	r.parseQuery()
	if r.Method == http.MethodGet {
		r.parseBody()
	}
	var m map[string]any
	if len(kvMap) > 0 && kvMap[0] != nil {
		if len(r.queryMap) == 0 && len(r.bodyMap) == 0 {
			return kvMap[0]
		}
		m = make(map[string]any, len(kvMap[0]))
		if len(r.bodyMap) > 0 {
			for k, v := range kvMap[0] {
				if postValue, ok := r.bodyMap[k]; ok {
					m[k] = postValue
				} else {
					m[k] = v
				}
			}
		}
		if len(r.queryMap) > 0 {
			for k, v := range kvMap[0] {
				if postValue, ok := r.queryMap[k]; ok {
					m[k] = postValue
				} else if _, ok := m[k]; !ok {
					// Keep values already supplied by the body pass.
					m[k] = v
				}
			}
		}
	} else {
		m = make(map[string]any, len(r.queryMap)+len(r.bodyMap))
		for k, v := range r.bodyMap {
			m[k] = v
		}
		for k, v := range r.queryMap {
			m[k] = v
		}
	}
	return m
}

// GetQueryMapStrStr retrieves and returns all parameters passed from the client using the HTTP GET method as a
//
//	map[string]string. The parameter `kvMap` specifies the keys
//
// retrieving from client parameters, the associated values are the default values if the client
// does not pass.
func (r *Request) GetQueryMapStrStr(kvMap ...map[string]any) map[string]string {
	queryMap := r.GetQueryMap(kvMap...)
	if len(queryMap) > 0 {
		m := make(map[string]string, len(queryMap))
		for k, v := range queryMap {
			m[k] = gconv.String(v)
		}
		return m
	}
	return nil
}

// GetQueryMapStrVar retrieves and returns all parameters passed from the client using the HTTP GET method
// as map[string]*gvar.Var. The parameter `kvMap` specifies the keys
// retrieving from client parameters, the associated values are the default values if the client
// does not pass.
func (r *Request) GetQueryMapStrVar(kvMap ...map[string]any) map[string]*gvar.Var {
	queryMap := r.GetQueryMap(kvMap...)
	if len(queryMap) > 0 {
		m := make(map[string]*gvar.Var, len(queryMap))
		for k, v := range queryMap {
			m[k] = gvar.New(v)
		}
		return m
	}
	return nil
}

// GetQueryStruct retrieves all parameters passed from the client using the HTTP GET method
// and converts them to a given struct object. Note that the parameter `pointer` is a pointer
// to the struct object. The optional parameter `mapping` is used to specify the key to
// attribute mapping.
func (r *Request) GetQueryStruct(pointer any, mapping ...map[string]string) error {
	_, err := r.doGetQueryStruct(pointer, mapping...)
	return err
}

func (r *Request) doGetQueryStruct(pointer any, mapping ...map[string]string) (data map[string]any, err error) {
	r.parseQuery()
	data = r.GetQueryMap()
	if err = r.GetError(); err != nil {
		return nil, err
	}
	if data == nil {
		data = map[string]any{}
	}
	r.mergeRepeatedQueryValues(data, pointer, parseTypeQuery)
	if err = r.mergeDefaultStructValue(data, pointer); err != nil {
		return data, nil
	}
	return data, gconv.Struct(data, pointer, mapping...)
}

// mergeRepeatedQueryValues merges all the values of the repeated query parameters into `data`,
// like `names=a&names=b`, for the struct fields of slice type in `pointer`.
//
// The query string is parsed by gstr.Parse, which keeps only the last value of a repeated plain
// key, so the slice field would receive only that last value without this merging. The value in
// `data` is replaced only if it is still the one from the query string, as it might be overridden
// by the other parameters according to `requestType`, see isQueryValueOverridden.
func (r *Request) mergeRepeatedQueryValues(data map[string]any, pointer any, requestType int) {
	repeatedValues := r.getRepeatedQueryValues()
	if len(repeatedValues) == 0 {
		return
	}
	var fields []gstructs.Field
	if r.isServeHandlerReqStruct(pointer) {
		// The registered fields are precomputed at handler registering, which avoids the
		// reflection of the struct fields for most requests.
		fields = r.reqStructFields()
	} else {
		var err error
		fields, err = gstructs.Fields(gstructs.FieldsInput{
			Pointer:         pointer,
			RecursiveOption: gstructs.RecursiveOptionEmbedded,
		})
		if err != nil {
			// The `pointer` is not a struct, which has no field to merge and is left to the struct
			// converting as it is.
			return
		}
	}
	for _, field := range fields {
		fieldType := field.Field.Type
		for fieldType.Kind() == reflect.Pointer {
			fieldType = fieldType.Elem()
		}
		// The []byte field receives the value as a whole like the string field.
		if fieldType.Kind() != reflect.Slice || fieldType.Elem().Kind() == reflect.Uint8 {
			continue
		}
		foundKey, _ := gutil.MapPossibleItemByKey(data, field.TagPriorityName())
		values, ok := repeatedValues[foundKey]
		if !ok || r.isQueryValueOverridden(foundKey, requestType) {
			continue
		}
		data[foundKey] = values
	}
}

// getRepeatedQueryValues returns all the values of the repeated plain query parameters, like
// `names=a&names=b`, by the same keys as the ones stored in r.queryMap.
//
// The result is cached until the query string is parsed again. Most query strings have no
// repeated plain key, which is checked by hasRepeatedQueryKey before parsing all the values.
func (r *Request) getRepeatedQueryValues() map[string][]string {
	if r.parsedRepeated {
		return r.repeatedQuery
	}
	r.parsedRepeated = true
	r.repeatedQuery = nil
	if hasRepeatedQueryKey(r.URL.RawQuery) {
		r.repeatedQuery = parseRepeatedQueryValues(r.URL.RawQuery)
	}
	return r.repeatedQuery
}

// hasRepeatedQueryKey checks whether any plain key is repeated in the query string `rawQuery`,
// comparing the keys as they are stored by gstr.Parse.
//
// Only the keys that gstr.Parse changes are parsed for the checking, so a query string like
// `page=1&size=10` is checked without allocating for each parameter. Narrow query strings are
// checked by sorting the keys collected on the stack, while wide ones are checked by a map,
// which stops at the first repeated key.
func hasRepeatedQueryKey(rawQuery string) bool {
	// Most query strings have fewer than 32 parameters; wider ones are checked by the map.
	var (
		storage [32]string
		keys    = storage[:0]
		seen    map[string]struct{}
	)
	for part := range strings.SplitSeq(rawQuery, "&") {
		p, ok := repeatedQueryPart(part)
		if !ok {
			continue
		}
		if seen != nil {
			if _, exists := seen[p.key]; exists {
				return true
			}
			seen[p.key] = struct{}{}
			continue
		}
		keys = append(keys, p.key)
		if len(keys) == len(storage) {
			seen = make(map[string]struct{}, len(keys))
			for _, key := range keys {
				if _, exists := seen[key]; exists {
					return true
				}
				seen[key] = struct{}{}
			}
			keys = nil
		}
	}
	if seen != nil {
		return false
	}
	slices.Sort(keys)
	for i := 1; i < len(keys); i++ {
		if keys[i] == keys[i-1] {
			return true
		}
	}
	return false
}

// repeatedQueryPartResult is a flat query parameter as gstr.Parse stores it.
// When needsUnescape is true, value is raw and still needs unescaping;
// otherwise value is already decoded.
type repeatedQueryPartResult struct {
	key           string
	value         string
	needsUnescape bool
}

// repeatedQueryPart returns the key and value of the flat parameter `part` as gstr.Parse stores
// them.
func repeatedQueryPart(part string) (result repeatedQueryPartResult, ok bool) {
	rawKey, rawValue, found := strings.Cut(part, "=")
	// The part without a key is ignored by gstr.Parse.
	if !found || rawKey == "" {
		return result, false
	}
	// The keys like `names[]` or `user[name]` are not plain ones.
	if i := strings.IndexByte(rawKey, '['); i >= 0 && strings.IndexByte(rawKey[i+1:], ']') >= 0 {
		return result, false
	}
	// The key that gstr.Parse changes, like `file.names` into `file_names`, or the one with
	// escaped or invalid UTF-8 characters, is parsed alone to be compared in the same way as
	// the one stored in r.queryMap.
	if !utils.IsPlainQueryKey(rawKey) {
		m, err := gstr.Parse(part)
		if err != nil {
			return result, false
		}
		for k, v := range m {
			if s, isString := v.(string); isString {
				return repeatedQueryPartResult{key: k, value: s}, true
			}
		}
		return result, false
	}
	return repeatedQueryPartResult{key: rawKey, value: rawValue, needsUnescape: true}, true
}

// parseRepeatedQueryValues parses all the values of the repeated plain query parameters from the
// query string `rawQuery`, by the same keys as the ones stored in r.queryMap.
func parseRepeatedQueryValues(rawQuery string) map[string][]string {
	// Count the plain keys first, so values of non-repeated keys are never decoded.
	counts := make(map[string]int)
	for part := range strings.SplitSeq(rawQuery, "&") {
		if p, ok := repeatedQueryPart(part); ok {
			counts[p.key]++
		}
	}
	allValues := make(map[string][]string)
	for part := range strings.SplitSeq(rawQuery, "&") {
		p, ok := repeatedQueryPart(part)
		if !ok || counts[p.key] < 2 {
			continue
		}
		value := p.value
		if p.needsUnescape {
			decoded, err := url.QueryUnescape(value)
			if err != nil {
				continue
			}
			value = decoded
		}
		allValues[p.key] = append(allValues[p.key], value)
	}
	for key, values := range allValues {
		if len(values) < 2 {
			delete(allValues, key)
		}
	}
	return allValues
}

// isQueryValueOverridden checks whether the value of the query parameter `key` is overridden by
// the other parameters, following the merging order of the parameters map for `requestType`.
func (r *Request) isQueryValueOverridden(key string, requestType int) bool {
	// The custom value set by SetQuery replaces all the values from the query string.
	if _, ok := r.customQueryKeys[key]; ok {
		return true
	}
	// The query parameters are merged after the body ones by GetQueryMap.
	if requestType == parseTypeQuery {
		return false
	}
	// The query parameters are overridden by the form, body, custom parameters and the uploaded
	// files by GetRequestMap.
	for _, m := range []map[string]any{r.formMap, r.bodyMap, r.paramsMap} {
		if _, ok := m[key]; ok {
			return true
		}
	}
	if r.MultipartForm != nil {
		if _, ok := r.MultipartForm.File[key]; ok {
			return true
		}
	}
	return false
}
