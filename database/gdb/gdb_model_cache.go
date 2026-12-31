// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gdb

import (
	"context"
	"encoding/base64"
	"fmt"
	"maps"
	"reflect"
	"time"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/internal/intlog"
	"github.com/gogf/gf/v2/internal/json"
)

// CacheOption is options for model cache control in query.
type CacheOption struct {
	// Duration is the TTL for the cache.
	// If the parameter `Duration` < 0, which means it clear the cache with given `Name`.
	// If the parameter `Duration` = 0, which means it never expires.
	// If the parameter `Duration` > 0, which means it expires after `Duration`.
	Duration time.Duration

	// Name is an optional unique name for the cache.
	// The Name is used to bind a name to the cache, which means you can later control the cache
	// like changing the `duration` or clearing the cache with specified Name.
	Name string

	// Force caches the query result whatever the result is nil or not.
	// It is used to avoid Cache Penetration.
	Force bool
}

// Markers for JSON-based cache adapters. All markers are single-key maps so that
// escaping and restoring share the exact same shape set.
const (
	// cacheBinaryVersion identifies cache entries whose object-shaped cells use markers.
	cacheBinaryVersion = 1

	// cacheBinaryValueKey marks a base64-encoded []byte wrapper, e.g. {"__gfBytes":"AAAA"}.
	cacheBinaryValueKey = "__gfBytes"

	// cacheNilBytesKey marks a nil []byte value, e.g. {"__gfNilBytes":true}.
	cacheNilBytesKey = "__gfNilBytes"

	// cacheEscapedValueKey wraps user data that happens to match a marker shape.
	cacheEscapedValueKey = "__gfEscaped"
)

// selectCacheItem is the cache item for SELECT statement result.
type selectCacheItem struct {
	Result            Result // Sql result of SELECT statement.
	FirstResultColumn string // The first column name of result, for Value/Count functions.
}

// selectCacheJSON keeps the version on the wire only. Old writers stored user
// objects without escaping, so unversioned entries must bypass marker decoding.
type selectCacheJSON struct {
	Result            Result
	FirstResultColumn string
	BinaryVersion     int `json:",omitempty"`
}

// MarshalJSON wraps []byte values with binary markers and escapes user values that
// match a marker shape for JSON-based cache adapters.
// The memory adapter stores the item directly and never calls this method.
func (item selectCacheItem) MarshalJSON() ([]byte, error) {
	encodedItem := selectCacheJSON{FirstResultColumn: item.FirstResultColumn}
	encodedItem.Result, encodedItem.BinaryVersion = encodeBinaryValues(item.Result)
	return json.Marshal(&encodedItem)
}

// UnmarshalJSON restores binary markers to []byte and unwraps escaped user values;
// UnmarshalUseNumber keeps json.Number for numbers. It decodes into a fresh object,
// so shared cached maps are never mutated.
func (item *selectCacheItem) UnmarshalJSON(data []byte) error {
	var decodedItem selectCacheJSON
	if err := json.UnmarshalUseNumber(data, &decodedItem); err != nil {
		return err
	}
	switch decodedItem.BinaryVersion {
	case 0:
		// Unversioned JSON has no marker semantics.
	case cacheBinaryVersion:
		if err := restoreBinaryValues(decodedItem.Result); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unsupported select cache binary version %d", decodedItem.BinaryVersion)
	}
	item.Result = decodedItem.Result
	item.FirstResultColumn = decodedItem.FirstResultColumn
	return nil
}

// matchesMarkerShape reports whether serialized JSON content has the shape that
// restoreBinaryValues interprets for the given marker key. Checking the serialized
// form keeps escaping symmetric with restoring for arbitrary Go types, including
// structs and custom json.Marshaler implementations.
func matchesMarkerShape(key string, content []byte) bool {
	if len(content) == 0 {
		return false
	}
	switch key {
	case cacheBinaryValueKey:
		return content[0] == '"'
	case cacheNilBytesKey:
		return string(content) == "true"
	case cacheEscapedValueKey:
		return content[0] == '{'
	}
	return false
}

// needsEscape reports whether value serializes to a single-key JSON object that
// restoreBinaryValues would interpret as a cache marker. Checking the serialized
// shape of the whole value keeps escaping symmetric with restoring even when the
// cell itself is a struct or a custom json.Marshaler rather than a Go map.
func needsEscape(value any) bool {
	if m, ok := value.(map[string]any); ok {
		if len(m) != 1 {
			return false
		}
		for key, v := range m {
			switch key {
			case cacheBinaryValueKey:
				if _, ok := v.(string); ok {
					return true
				}
			case cacheNilBytesKey:
				if b, ok := v.(bool); ok && b {
					return true
				}
			case cacheEscapedValueKey:
				if inner, ok := v.(map[string]any); ok && inner != nil {
					return true
				}
			default:
				return false
			}
		}
	}
	rv := reflect.ValueOf(value)
	if !rv.IsValid() {
		return false
	}
	// Fast path: built-in scalars cannot serialize to a JSON object unless they
	// implement MarshalJSON themselves.
	switch rv.Kind() {
	case reflect.Map, reflect.Struct, reflect.Pointer, reflect.Slice, reflect.Array:
	default:
		if _, ok := value.(interface{ MarshalJSON() ([]byte, error) }); !ok {
			return false
		}
	}
	content, err := json.Marshal(value)
	if err != nil || len(content) == 0 || content[0] != '{' {
		return false
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(content, &object); err != nil || len(object) != 1 {
		return false
	}
	for key, raw := range object {
		if matchesMarkerShape(key, raw) {
			return true
		}
	}
	return false
}

// encodeBinaryValues returns a copy with []byte values wrapped as JSON markers and
// user values matching a marker shape escaped. It scans the result once and copies
// rows lazily, so results that need no encoding stay unchanged and the original
// result is never mutated. Plain results keep the unversioned wire format.
func encodeBinaryValues(result Result) (encodedResult Result, version int) {
	for i, row := range result {
		var encodedRow Record
		if encodedResult != nil {
			encodedRow = make(Record, len(row))
			encodedResult[i] = encodedRow
		}
		for columnName, value := range row {
			var (
				v            = value.Val()
				encodedValue = value
				changed      bool
			)
			switch typed := v.(type) {
			case []byte:
				changed = true
				if typed == nil {
					encodedValue = gvar.New(map[string]any{cacheNilBytesKey: true})
				} else {
					encodedValue = gvar.New(map[string]any{
						cacheBinaryValueKey: base64.StdEncoding.EncodeToString(typed),
					})
				}
			default:
				if needsEscape(v) {
					changed = true
					encodedValue = gvar.New(map[string]any{cacheEscapedValueKey: v})
				}
			}
			if encodedResult == nil {
				if !changed {
					continue
				}
				encodedResult = make(Result, len(result))
				for j := range i {
					encodedResult[j] = make(Record, len(result[j]))
					maps.Copy(encodedResult[j], result[j])
				}
				encodedRow = make(Record, len(row))
				maps.Copy(encodedRow, row)
				encodedResult[i] = encodedRow
			}
			encodedRow[columnName] = encodedValue
		}
	}
	if encodedResult == nil {
		return result, 0
	}
	return encodedResult, cacheBinaryVersion
}

// restoreBinaryValues restores binary markers in result to []byte in place.
// Escaped values are unwrapped once without recursion so user data is never
// re-interpreted as a marker. A corrupted binary marker returns an error so the
// cached item is rejected instead of exposing the internal marker to business code.
func restoreBinaryValues(result Result) error {
	for _, row := range result {
		for columnName, value := range row {
			marker, ok := value.Val().(map[string]any)
			if !ok || len(marker) != 1 {
				continue
			}
			for key, raw := range marker {
				switch key {
				case cacheBinaryValueKey:
					encoded, ok := raw.(string)
					if !ok {
						continue
					}
					bytesValue, err := base64.StdEncoding.DecodeString(encoded)
					if err != nil {
						return fmt.Errorf(
							`restore binary value of column "%s" failed: %+v`,
							columnName, err,
						)
					}
					row[columnName] = gvar.New(bytesValue)

				case cacheNilBytesKey:
					if isNil, ok := raw.(bool); ok && isNil {
						row[columnName] = gvar.New([]byte(nil))
					}

				case cacheEscapedValueKey:
					if original, ok := raw.(map[string]any); ok {
						row[columnName] = gvar.New(original)
					}
				}
			}
		}
	}
	return nil
}

// Cache sets the cache feature for the model. It caches the result of the sql, which means
// if there's another same sql request, it just reads and returns the result from cache, it
// but not committed and executed into the database.
//
// Note that, the cache feature is disabled if the model is performing select statement
// on a transaction.
func (m *Model) Cache(option CacheOption) *Model {
	model := m.getModel()
	model.cacheOption = option
	model.cacheEnabled = true
	return model
}

// PageCache sets the cache feature for pagination queries. It allows to configure
// separate cache options for count query and data query in pagination.
//
// Note that, the cache feature is disabled if the model is performing select statement
// on a transaction.
func (m *Model) PageCache(countOption CacheOption, dataOption CacheOption) *Model {
	model := m.getModel()
	model.pageCacheOption = []CacheOption{countOption, dataOption}
	model.cacheEnabled = true
	return model
}

// checkAndRemoveSelectCache checks and removes the cache in insert/update/delete statement if
// cache feature is enabled.
func (m *Model) checkAndRemoveSelectCache(ctx context.Context) {
	if m.cacheEnabled && m.cacheOption.Duration < 0 && len(m.cacheOption.Name) > 0 {
		var cacheKey = m.makeSelectCacheKey("")
		if _, err := m.db.GetCache().Remove(ctx, cacheKey); err != nil {
			intlog.Errorf(ctx, `%+v`, err)
		}
	}
}

func (m *Model) getSelectResultFromCache(ctx context.Context, sql string, args ...any) (result Result, err error) {
	if !m.cacheEnabled || m.tx != nil || TXFromCtx(ctx, m.db.GetGroup()) != nil {
		return
	}
	var (
		cacheItem *selectCacheItem
		cacheKey  = m.makeSelectCacheKey(sql, args...)
		cacheObj  = m.db.GetCache()
		core      = m.db.GetCore()
	)
	defer func() {
		if cacheItem != nil {
			if internalData := core.getInternalColumnFromCtx(ctx); internalData != nil {
				if cacheItem.FirstResultColumn != "" {
					internalData.FirstResultColumn = cacheItem.FirstResultColumn
				}
			}
		}
	}()
	if v, _ := cacheObj.Get(ctx, cacheKey); !v.IsNil() {
		if err = v.Scan(&cacheItem); err != nil {
			return nil, err
		}
		return cacheItem.Result, nil
	}
	return
}

func (m *Model) saveSelectResultToCache(
	ctx context.Context, selectType SelectType, result Result, sql string, args ...any,
) (err error) {
	if !m.cacheEnabled || m.tx != nil || TXFromCtx(ctx, m.db.GetGroup()) != nil {
		return
	}
	var (
		cacheKey = m.makeSelectCacheKey(sql, args...)
		cacheObj = m.db.GetCache()
	)
	if m.cacheOption.Duration < 0 {
		if _, errCache := cacheObj.Remove(ctx, cacheKey); errCache != nil {
			intlog.Errorf(ctx, `%+v`, errCache)
		}
		return
	}
	// Special handler for Value/Count operations result.
	if !m.cacheOption.Force && len(result) > 0 {
		var core = m.db.GetCore()
		switch selectType {
		case SelectTypeValue, SelectTypeArray, SelectTypeCount:
			if internalData := core.getInternalColumnFromCtx(ctx); internalData != nil {
				if result[0][internalData.FirstResultColumn].IsEmpty() {
					result = nil
				}
			}
		default:
		}
	}

	// In case of Cache Penetration.
	if result == nil {
		if m.cacheOption.Force {
			result = Result{}
		}
	} else if result.IsEmpty() {
		if !m.cacheOption.Force {
			result = nil
		}
	}
	var (
		core      = m.db.GetCore()
		cacheItem = &selectCacheItem{
			Result: result,
		}
	)
	if internalData := core.getInternalColumnFromCtx(ctx); internalData != nil {
		cacheItem.FirstResultColumn = internalData.FirstResultColumn
	}
	if errCache := cacheObj.Set(ctx, cacheKey, cacheItem, m.cacheOption.Duration); errCache != nil {
		intlog.Errorf(ctx, `%+v`, errCache)
	}
	return
}

func (m *Model) makeSelectCacheKey(sql string, args ...any) string {
	var (
		table      = m.db.GetCore().guessPrimaryTableName(m.tables)
		group      = m.db.GetGroup()
		schema     = m.db.GetSchema()
		customName = m.cacheOption.Name
	)
	return genSelectCacheKey(
		table,
		group,
		schema,
		customName,
		sql,
		args...,
	)
}
