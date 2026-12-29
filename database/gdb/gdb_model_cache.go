// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gdb

import (
	"context"
	"encoding/base64"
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

// cacheBinaryValueKey marks a base64-encoded []byte wrapper, e.g. {"__gfBytes":"AAAA"}.
const cacheBinaryValueKey = "__gfBytes"

// selectCacheItem is the cache item for SELECT statement result.
type selectCacheItem struct {
	Result            Result // Sql result of SELECT statement.
	FirstResultColumn string // The first column name of result, for Value/Count functions.
}

// MarshalJSON wraps []byte values with the binary marker for JSON-based cache adapters.
// The memory adapter stores the item directly and never calls this method.
func (item selectCacheItem) MarshalJSON() ([]byte, error) {
	// The alias avoids recursive marshaling.
	type selectCacheItemAlias selectCacheItem
	encodedItem := selectCacheItemAlias(item)
	encodedItem.Result = encodeBinaryValues(item.Result)
	return json.Marshal(&encodedItem)
}

// UnmarshalJSON restores binary markers to []byte; UnmarshalUseNumber keeps json.Number
// for numbers. It decodes into a fresh object, so shared cached maps are never mutated.
func (item *selectCacheItem) UnmarshalJSON(data []byte) error {
	type selectCacheItemAlias selectCacheItem
	var decodedItem selectCacheItemAlias
	if err := json.UnmarshalUseNumber(data, &decodedItem); err != nil {
		return err
	}
	restoreBinaryValues(context.Background(), decodedItem.Result)
	*item = selectCacheItem(decodedItem)
	return nil
}

// encodeBinaryValues returns a copy with []byte values wrapped as JSON markers.
func encodeBinaryValues(result Result) Result {
	var hasBinary bool
	for _, row := range result {
		for _, value := range row {
			if _, ok := value.Val().([]byte); ok {
				hasBinary = true
				break
			}
		}
		if hasBinary {
			break
		}
	}
	if !hasBinary {
		return result
	}
	var encoded = make(Result, len(result))
	for i, row := range result {
		var newRow = make(Record, len(row))
		for columnName, value := range row {
			if bytesValue, ok := value.Val().([]byte); ok {
				newRow[columnName] = gvar.New(map[string]any{
					cacheBinaryValueKey: base64.StdEncoding.EncodeToString(bytesValue),
				})
			} else {
				newRow[columnName] = value
			}
		}
		encoded[i] = newRow
	}
	return encoded
}

// restoreBinaryValues restores binary markers in result to []byte in place.
func restoreBinaryValues(ctx context.Context, result Result) {
	for _, row := range result {
		for columnName, value := range row {
			marker, ok := value.Val().(map[string]any)
			if !ok || len(marker) != 1 {
				continue
			}
			encoded, ok := marker[cacheBinaryValueKey].(string)
			if !ok {
				continue
			}
			bytesValue, err := base64.StdEncoding.DecodeString(encoded)
			if err != nil {
				intlog.Printf(
					ctx,
					`restore binary value of column "%s" failed: %+v`,
					columnName, err,
				)
				continue
			}
			row[columnName] = gvar.New(bytesValue)
		}
	}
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
