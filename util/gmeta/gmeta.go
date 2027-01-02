// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// Package gmeta provides embedded meta data feature for struct.
package gmeta

import (
	"maps"
	"reflect"
	"strings"
	"sync"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/os/gstructs"
)

// Meta is used as an embedded attribute for struct to enabled metadata feature.
type Meta struct{}

// metaAttributeName is the attribute name of metadata in struct.
const metaAttributeName = "Meta"

// metaType holds the reflection. Type of Meta, used for efficient type comparison.
var metaType = reflect.TypeOf(Meta{})

// cachedData caches the parsed metadata by type, as metadata is defined by struct tags
// and does not change at runtime.
var cachedData sync.Map // map[reflect.Type]map[string]string

// Data retrieves and returns all metadata from `object`.
func Data(object any) map[string]string {
	return maps.Clone(data(object))
}

// Get retrieves and returns specified metadata by `key` from `object`.
func Get(object any, key string) *gvar.Var {
	v, ok := data(object)[key]
	if !ok {
		return nil
	}
	return gvar.New(v)
}

// data returns the metadata of `object` from cache, parsing and caching it on first use.
// The returned map is shared, so it must not be modified.
func data(object any) map[string]string {
	cacheKey := dataCacheKey(object)
	if cacheKey != nil {
		if v, ok := cachedData.Load(cacheKey); ok {
			return v.(map[string]string)
		}
	}
	metadata, cacheable := parseData(object)
	if cacheKey != nil && cacheable {
		cachedData.Store(cacheKey, metadata)
	}
	return metadata
}

// dataCacheKey returns the type that determines the metadata of `object`,
// or nil if the result should not be cached.
func dataCacheKey(object any) reflect.Type {
	switch v := object.(type) {
	case reflect.Type:
		for v.Kind() == reflect.Pointer {
			v = v.Elem()
		}
		if v.Kind() == reflect.Struct {
			return v
		}
		return nil
	case reflect.Value:
		if v.IsValid() {
			return v.Type()
		}
		return nil
	default:
		return reflect.TypeOf(object)
	}
}

// parseData reports whether the metadata is independent of startup tag overrides.
func parseData(object any) (map[string]string, bool) {
	reflectType, err := gstructs.StructType(object)
	if err != nil {
		return nil, false
	}
	if field, ok := reflectType.FieldByName(metaAttributeName); ok {
		if field.Type == metaType {
			// ParseTag unquotes values before expanding gtag placeholders. An opening
			// brace can also be represented by an escape sequence in the raw tag.
			tag := string(field.Tag)
			return gstructs.ParseTag(tag), !strings.ContainsAny(tag, `{\`)
		}
	}
	return map[string]string{}, true
}
