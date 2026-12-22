// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file tests the metadata caches of gdb: the schema isolation of the soft time field
// metadata and its cleanup with ClearTableFields.

package gdb

import (
	"context"
	"database/sql"
	"strings"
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

// Open is not used, as no statement is executed.
func (d *metadataFakeDB) Open(_ *ConfigNode) (*sql.DB, error) {
	return nil, nil
}

// GetChars returns the quote characters of the fake, or none without them.
func (d *metadataFakeDB) GetChars() (string, string) {
	return d.chars[0], d.chars[1]
}

// TableFields returns the fields `id` and `deleted_at`, the latter typed by the schema.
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

// Tables returns the table names of the schema.
func (d *metadataFakeDB) Tables(_ context.Context, schema ...string) ([]string, error) {
	usedSchema := "default"
	if len(schema) > 0 && schema[0] != "" {
		usedSchema = schema[0]
	}
	return d.tables[usedSchema], nil
}

// newMetadataFakeDB returns a metadataFakeDB behind the driver wrapper, so that its fields are
// cached as in a real query.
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
	core.db = &DriverWrapperDB{DB: db}
	return db
}

// metadataCacheKeys returns the cached keys with the given prefix.
func metadataCacheKeys(t *gtest.T, db *metadataFakeDB, prefix string) (keys []string) {
	allKeys, err := db.GetCore().GetInnerMemCache().KeyStrings(context.Background())
	t.AssertNil(err)
	for _, key := range allKeys {
		if gstr.HasPrefix(key, prefix) {
			keys = append(keys, key)
		}
	}
	return
}

// Test_SoftTimeFieldInfo_SchemaIsolation asserts that the soft time metadata of the same table
// name is cached separately for each schema.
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

// Test_Core_ClearTableFields_RemovesSoftTimeMetadata asserts that ClearTableFields removes the
// cached fields and soft time metadata of the table without touching those of other tables.
func Test_Core_ClearTableFields_RemovesSoftTimeMetadata(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		ctx := context.Background()
		db := newMetadataFakeDB(map[string]string{"default": "datetime"})
		db.Model("user").softTimeMaintainer().GetFieldInfo(ctx, "", "user", SoftTimeFieldDelete)
		db.Model("order").softTimeMaintainer().GetFieldInfo(ctx, "", "order", SoftTimeFieldDelete)

		err := db.GetCore().ClearTableFields(ctx, "user")
		t.AssertNil(err)

		t.Assert(len(metadataCacheKeys(t, db, genSoftTimeFieldNameTypeCacheKeyPrefix("user"))), 0)
		t.Assert(len(metadataCacheKeys(t, db, genSoftTimeFieldNameTypeCacheKeyPrefix("order"))), 1)
		t.Assert(len(metadataCacheKeys(t, db, genTableFieldsCacheKey("test", "default", "user"))), 0)
	})
}

// Test_Core_ClearTableFieldsAll_RemovesSoftTimeMetadata asserts that ClearTableFieldsAll removes
// the table fields, soft time metadata and table names caches.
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

		t.Assert(len(metadataCacheKeys(t, db, cachePrefixSoftTimeField)), 0)
		t.Assert(len(metadataCacheKeys(t, db, cachePrefixTableFields)), 0)
		t.Assert(len(metadataCacheKeys(t, db, cachePrefixTableNames)), 0)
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
		t.Assert(len(metadataCacheKeys(t, db, genSoftTimeFieldNameTypeCacheKeyPrefix("user"))), 1)

		err := db.GetCore().ClearTableFields(ctx, "user")
		t.AssertNil(err)
		t.Assert(len(metadataCacheKeys(t, db, genSoftTimeFieldNameTypeCacheKeyPrefix("user"))), 0)
	})
}

// Test_Core_ClearTableFields_ClearsTableFieldsOfEverySchema asserts that the cached fields of the
// table are cleared in every schema with its soft time metadata, so that the field types changed
// by an ALTER are reloaded.
func Test_Core_ClearTableFields_ClearsTableFieldsOfEverySchema(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		ctx := context.Background()
		db := newMetadataFakeDB(map[string]string{
			"default": "datetime",
			"s2":      "int(11)",
		})
		// Fill the wrapper field cache and the soft time metadata of both schemas.
		db.Model("user").softTimeMaintainer().GetFieldInfo(ctx, "", "user", SoftTimeFieldDelete)
		db.Model("user").Schema("s2").softTimeMaintainer().GetFieldInfo(ctx, "", "user", SoftTimeFieldDelete)
		db.fieldTypes["default"] = "int(11)"
		db.fieldTypes["s2"] = "datetime"

		err := db.GetCore().ClearTableFields(ctx, "user")
		t.AssertNil(err)
		t.Assert(len(metadataCacheKeys(t, db, genTableFieldsCacheKey("test", "default", "user"))), 0)
		t.Assert(len(metadataCacheKeys(t, db, genTableFieldsCacheKey("test", "s2", "user"))), 0)

		_, defaultType := db.Model("user").softTimeMaintainer().GetFieldInfo(ctx, "", "user", SoftTimeFieldDelete)
		_, s2Type := db.Model("user").Schema("s2").softTimeMaintainer().GetFieldInfo(ctx, "", "user", SoftTimeFieldDelete)
		t.Assert(defaultType, LocalTypeInt)
		t.Assert(s2Type, LocalTypeDatetime)
	})
}

// normalizedMetadataFakeDB models a dialect that stores catalog names in lowercase.
type normalizedMetadataFakeDB struct {
	*metadataFakeDB
}

func (d *normalizedMetadataFakeDB) TableFieldsCacheName(_ context.Context, table, _ string) (string, error) {
	return strings.ToLower(strings.Trim(table, "`")), nil
}

// Test_Core_ClearTableFields_NormalizedName checks that alternate spellings share cache invalidation.
func Test_Core_ClearTableFields_NormalizedName(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		ctx := context.Background()
		db := newMetadataFakeDB(map[string]string{"default": "datetime", "s2": "int(11)"})
		db.chars = [2]string{"`", "`"}
		db.Core.db = &DriverWrapperDB{DB: &normalizedMetadataFakeDB{metadataFakeDB: db}}

		_, defaultType := db.Model("USER").softTimeMaintainer().GetFieldInfo(ctx, "", "`USER`", SoftTimeFieldDelete)
		_, s2Type := db.Model("user").Schema("s2").softTimeMaintainer().GetFieldInfo(ctx, "", "user", SoftTimeFieldDelete)
		t.Assert(defaultType, LocalTypeDatetime)
		t.Assert(s2Type, LocalTypeInt)
		t.Assert(len(metadataCacheKeys(t, db, cachePrefixTableFields)), 2)
		t.Assert(len(metadataCacheKeys(t, db, cachePrefixSoftTimeField)), 2)

		t.AssertNil(db.ClearTableFields(ctx, "`User`", "s2"))
		t.Assert(len(metadataCacheKeys(t, db, cachePrefixTableFields)), 0)
		t.Assert(len(metadataCacheKeys(t, db, cachePrefixSoftTimeField)), 0)
	})
}

// Test_Core_ClearTableFields_LogicalShardName checks that logical names evict each shard's soft time entry.
func Test_Core_ClearTableFields_LogicalShardName(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		ctx := context.Background()
		db := newMetadataFakeDB(nil)
		model := db.Model("user").Sharding(ShardingConfig{
			Table: ShardingTableConfig{Enable: true, Prefix: "user_", Rule: &DefaultShardingRule{TableCount: 2}},
		})
		t.AssertNil(db.SetTableFields(ctx, "user_0", map[string]*TableField{
			"deleted_at": {Name: "deleted_at", Type: "datetime"},
		}))
		t.AssertNil(db.SetTableFields(ctx, "user_1", map[string]*TableField{
			"deleted_at": {Name: "deleted_at", Type: "int(11)"},
		}))

		_, firstType := model.ShardingValue(0).softTimeMaintainer().GetFieldInfo(ctx, "", "user", SoftTimeFieldDelete)
		_, secondType := model.ShardingValue(1).softTimeMaintainer().GetFieldInfo(ctx, "", "user", SoftTimeFieldDelete)
		t.Assert(firstType, LocalTypeDatetime)
		t.Assert(secondType, LocalTypeInt)
		t.Assert(len(metadataCacheKeys(t, db, cachePrefixSoftTimeField)), 2)

		t.AssertNil(db.ClearTableFields(ctx, "user"))
		t.Assert(len(metadataCacheKeys(t, db, cachePrefixSoftTimeField)), 0)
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
