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

// selectCacheItem is the cache item for SELECT statement result.
type selectCacheItem struct {
	Result            Result // Sql result of SELECT statement.
	FirstResultColumn string // The first column name of result, for Value/Count functions.

	// Binary lists the column names of Result that hold `[]byte` values.
	// Cache adapters that serialize the item, for example the redis adapter, convert
	// `[]byte` values into base64-encoded strings, so these columns are recorded here
	// to be restored when the result is read back from the cache.
	Binary []string `json:"binary,omitempty"`
}

// markBinaryColumns records the columns of Result that hold `[]byte` values.
func (item *selectCacheItem) markBinaryColumns() {
	var columnNames = make(map[string]struct{})
	for _, row := range item.Result {
		for columnName, value := range row {
			if _, ok := value.Val().([]byte); ok {
				columnNames[columnName] = struct{}{}
			}
		}
	}
	if len(columnNames) == 0 {
		return
	}
	item.Binary = make([]string, 0, len(columnNames))
	for columnName := range columnNames {
		item.Binary = append(item.Binary, columnName)
	}
}

// restoreBinaryColumns converts the base64-encoded strings of the columns recorded
// in Binary back to `[]byte` values, which makes the result read from cache the same
// as the one read from database.
//
// Cache adapters that keep the result object in memory do not serialize it, so their
// values are `[]byte` already and are left untouched here.
func (item *selectCacheItem) restoreBinaryColumns(ctx context.Context) {
	if len(item.Binary) == 0 {
		return
	}
	for _, row := range item.Result {
		for _, columnName := range item.Binary {
			encoded, ok := row[columnName].Val().(string)
			if !ok {
				continue
			}
			bytesValue, err := base64.StdEncoding.DecodeString(encoded)
			if err != nil {
				// The value is not a base64 string written by the cache serialization,
				// so it keeps as it is.
				intlog.Printf(
					ctx,
					`restore binary column "%s" failed as its cached value is not in base64: %+v`,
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
		cacheItem.restoreBinaryColumns(ctx)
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
	cacheItem.markBinaryColumns()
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
