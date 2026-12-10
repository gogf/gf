// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gdb

import (
	"context"
	"database/sql"
	"testing"

	"github.com/gogf/gf/v2/container/gtype"
	"github.com/gogf/gf/v2/os/gcache"
	"github.com/gogf/gf/v2/os/glog"
	"github.com/gogf/gf/v2/test/gtest"
	"github.com/gogf/gf/v2/text/gstr"
)

// metadataFakeDB returns a `deleted_at` field whose type depends on the schema.
type metadataFakeDB struct {
	*Core
	fieldTypes map[string]string
	tables     map[string][]string
	chars      [2]string
}

func (d *metadataFakeDB) Open(_ *ConfigNode) (*sql.DB, error) {
	return nil, nil
}

// GetChars returns the quote characters of the fake, or none without them.
func (d *metadataFakeDB) GetChars() (string, string) {
	return d.chars[0], d.chars[1]
}

func (d *metadataFakeDB) TableFields(
	_ context.Context, _ string, schema ...string,
) (map[string]*TableField, error) {
	usedSchema := "default"
	if len(schema) > 0 && schema[0] != "" {
		usedSchema = schema[0]
	}
	return map[string]*TableField{
		"id":         {Index: 0, Name: "id", Type: "int(11)"},
		"deleted_at": {Index: 1, Name: "deleted_at", Type: d.fieldTypes[usedSchema]},
	}, nil
}

func (d *metadataFakeDB) Tables(_ context.Context, schema ...string) ([]string, error) {
	usedSchema := "default"
	if len(schema) > 0 && schema[0] != "" {
		usedSchema = schema[0]
	}
	return d.tables[usedSchema], nil
}

func newMetadataFakeDB(fieldTypes map[string]string) *metadataFakeDB {
	db := &metadataFakeDB{fieldTypes: fieldTypes}
	core := &Core{
		group:         "test",
		debug:         gtype.NewBool(),
		cache:         gcache.New(),
		logger:        glog.New(),
		config:        &ConfigNode{Name: "default"},
		innerMemCache: gcache.New(),
	}
	db.Core = core
	core.db = db
	return db
}

func metadataCacheKeys(db *metadataFakeDB, prefix string) (keys []string) {
	allKeys, _ := db.GetCore().GetInnerMemCache().KeyStrings(context.Background())
	for _, key := range allKeys {
		if gstr.HasPrefix(key, prefix) {
			keys = append(keys, key)
		}
	}
	return
}

func Test_SoftTimeFieldInfo_SchemaIsolation(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		ctx := context.Background()
		db := newMetadataFakeDB(map[string]string{
			"default": "datetime",
			"s2":      "int(11)",
		})
		_, defaultType := db.Model("user").softTimeMaintainer().GetFieldInfo(
			ctx, "", "user", SoftTimeFieldDelete,
		)
		s2Name, s2Type := db.Model("user").Schema("s2").softTimeMaintainer().GetFieldInfo(
			ctx, "", "user", SoftTimeFieldDelete,
		)
		t.Assert(s2Name, "deleted_at")
		t.Assert(defaultType, LocalTypeDatetime)
		t.Assert(s2Type, LocalTypeInt)
	})
}

func Test_Core_ClearTableFields_RemovesSoftTimeMetadata(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		ctx := context.Background()
		db := newMetadataFakeDB(map[string]string{"default": "datetime"})
		db.Model("user").softTimeMaintainer().GetFieldInfo(ctx, "", "user", SoftTimeFieldDelete)
		db.Model("order").softTimeMaintainer().GetFieldInfo(ctx, "", "order", SoftTimeFieldDelete)

		err := db.GetCore().ClearTableFields(ctx, "user")
		t.AssertNil(err)

		t.Assert(len(metadataCacheKeys(db, genSoftTimeFieldNameTypeCacheKeyPrefix("user"))), 0)
		t.Assert(len(metadataCacheKeys(db, genSoftTimeFieldNameTypeCacheKeyPrefix("order"))), 1)
		t.Assert(len(metadataCacheKeys(db, genTableFieldsCacheKey("test", "default", "user"))), 0)
	})
}

func Test_Core_ClearTableFieldsAll_RemovesSoftTimeMetadata(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		ctx := context.Background()
		db := newMetadataFakeDB(map[string]string{"default": "datetime"})
		db.tables = map[string][]string{"default": {"user"}}
		db.Model("user").softTimeMaintainer().GetFieldInfo(ctx, "", "user", SoftTimeFieldDelete)
		db.Model("order").softTimeMaintainer().GetFieldInfo(ctx, "", "order", SoftTimeFieldDelete)
		_, err := db.GetCore().GetTablesWithCache()
		t.AssertNil(err)

		err = db.GetCore().ClearTableFieldsAll(ctx)
		t.AssertNil(err)

		t.Assert(len(metadataCacheKeys(db, cachePrefixSoftTimeField)), 0)
		t.Assert(len(metadataCacheKeys(db, cachePrefixTableFields)), 0)
		t.Assert(len(metadataCacheKeys(db, cachePrefixTableNames)), 0)
	})
}

// Test_Core_ClearTableFields_RemovesQuotedSoftTimeMetadata asserts that the soft time metadata of
// a table whose name is quoted, as a model table expression is, is cleared by its plain name too.
func Test_Core_ClearTableFields_RemovesQuotedSoftTimeMetadata(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		ctx := context.Background()
		db := newMetadataFakeDB(map[string]string{"default": "datetime"})
		db.chars = [2]string{"`", "`"}
		db.Model("user").softTimeMaintainer().GetFieldInfo(ctx, "", "`user`", SoftTimeFieldDelete)
		t.Assert(len(metadataCacheKeys(db, genSoftTimeFieldNameTypeCacheKeyPrefix("user"))), 1)

		err := db.GetCore().ClearTableFields(ctx, "user")
		t.AssertNil(err)
		t.Assert(len(metadataCacheKeys(db, genSoftTimeFieldNameTypeCacheKeyPrefix("user"))), 0)
	})
}

// Test_Core_GetTablesWithCache_ReturnsCopy asserts that changing the returned table
// names does not change the cached list.
func Test_Core_GetTablesWithCache_ReturnsCopy(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		db := newMetadataFakeDB(nil)
		db.tables = map[string][]string{"default": {"user"}}
		names, err := db.GetCore().GetTablesWithCache()
		t.AssertNil(err)
		names[0] = "changed"

		names, err = db.GetCore().GetTablesWithCache()
		t.AssertNil(err)
		t.Assert(names, []string{"user"})
	})
}
