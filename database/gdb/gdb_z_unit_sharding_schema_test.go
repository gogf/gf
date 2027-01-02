// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file tests schema isolation, concurrency safety, struct Where/Having, HasField,
// and select cache keys when sharding routes away from a default schema lacking sharded tables.

package gdb

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"sync"
	"testing"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/test/gtest"
)

const shardingMockDriverType = "sharding_mock"

func init() {
	if err := Register(shardingMockDriverType, &shardingMockDriver{}); err != nil {
		panic(err)
	}
}

// shardingMockDriver creates isolated shardingMockDB instances bound to each shallow-copied Core.
type shardingMockDriver struct {
	*Core
}

// New returns a new shardingMockDB wrapping `core`.
func (d *shardingMockDriver) New(core *Core, _ *ConfigNode) (DB, error) {
	return &shardingMockDriver{Core: core}, nil
}

// Open is unused because DoSelect/DoInsert/DoUpdate/DoDelete are intercepted in memory.
func (d *shardingMockDriver) Open(_ *ConfigNode) (*sql.DB, error) {
	return nil, nil
}

// Master returns a nil *sql.DB without opening a real network connection.
func (d *shardingMockDriver) Master(_ ...string) (*sql.DB, error) {
	return nil, nil
}

// Slave returns a nil *sql.DB without opening a real network connection.
func (d *shardingMockDriver) Slave(_ ...string) (*sql.DB, error) {
	return nil, nil
}

// TableFields returns fields only for sharded tables db_0.order_0 and db_1.order_1;
// querying the default schema `gf` returns an error simulating missing tables.
func (d *shardingMockDriver) TableFields(
	_ context.Context, table string, schema ...string,
) (map[string]*TableField, error) {
	usedSchema := d.GetSchema()
	if len(schema) > 0 && schema[0] != "" {
		usedSchema = schema[0]
	}
	table = d.GetTableNameForFields(table)
	if (usedSchema == "db_0" && table == "order_0") || (usedSchema == "db_1" && table == "order_1") {
		return map[string]*TableField{
			"id":      {Index: 0, Name: "id", Type: "bigint", Key: "PRI"},
			"user_id": {Index: 1, Name: "user_id", Type: "bigint"},
			"status":  {Index: 2, Name: "status", Type: "varchar(32)"},
		}, nil
	}
	return nil, gerror.Newf("Table '%s.%s' doesn't exist", usedSchema, table)
}

// DoSelect verifies the active schema on Core and returns an empty result.
func (d *shardingMockDriver) DoSelect(
	ctx context.Context, _ Link, _ string, _ ...any,
) (Result, error) {
	schema := d.GetSchema()
	if schema != "db_0" && schema != "db_1" {
		return nil, gerror.Newf("unexpected select schema: %s", schema)
	}
	if _, err := d.TableFields(ctx, fmt.Sprintf("order_%s", schema[len(schema)-1:])); err != nil {
		return nil, err
	}
	return Result{}, nil
}

// DoInsert verifies the active schema on Core by looking up TableFields without explicit schema.
func (d *shardingMockDriver) DoInsert(
	ctx context.Context, _ Link, table string, _ List, _ DoInsertOption,
) (sql.Result, error) {
	if _, err := d.TableFields(ctx, table); err != nil {
		return nil, err
	}
	return driver.RowsAffected(1), nil
}

// DoUpdate verifies the active schema on Core by looking up TableFields without explicit schema.
func (d *shardingMockDriver) DoUpdate(
	ctx context.Context, _ Link, table string, _ any, _ string, _ ...any,
) (sql.Result, error) {
	if _, err := d.TableFields(ctx, table); err != nil {
		return nil, err
	}
	return driver.RowsAffected(1), nil
}

// DoDelete verifies the active schema on Core by looking up TableFields without explicit schema.
func (d *shardingMockDriver) DoDelete(
	ctx context.Context, _ Link, table string, _ string, _ ...any,
) (sql.Result, error) {
	if _, err := d.TableFields(ctx, table); err != nil {
		return nil, err
	}
	return driver.RowsAffected(1), nil
}

// shardingOrderCondition is a struct condition used to test Where/Having mapping on sharded models.
type shardingOrderCondition struct {
	UserId int64  `orm:"user_id"`
	Status string `orm:"status"`
}

// newShardingMockDB creates a shardingMockDriver DB configured with default schema "gf".
func newShardingMockDB(t *gtest.T) DB {
	node := ConfigNode{
		Type: shardingMockDriverType,
		Name: "gf",
	}
	db, err := New(node)
	t.AssertNil(err)
	return db
}

// newShardingTestConfig returns a 2-schema, 2-table sharding configuration matching issue #4270.
func newShardingTestConfig() ShardingConfig {
	rule := &DefaultShardingRule{
		SchemaCount: 2,
		TableCount:  2,
	}
	return ShardingConfig{
		Schema: ShardingSchemaConfig{
			Enable: true,
			Prefix: "db_",
			Rule:   rule,
		},
		Table: ShardingTableConfig{
			Enable: true,
			Prefix: "order_",
			Rule:   rule,
		},
	}
}

// Test_Model_Sharding_Schema_Concurrent verifies that concurrent operations on a shared Safe
// sharded model do not race on Core.schema or leak sharded schemas back to the base DB.
func Test_Model_Sharding_Schema_Concurrent(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			db      = newShardingMockDB(t)
			base    = db.Model("order").Safe().Sharding(newShardingTestConfig())
			wg      sync.WaitGroup
			errCh   = make(chan error, 64)
			workers = 8
		)
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func(id int) {
				defer wg.Done()
				for i := 0; i < 10; i++ {
					shardVal := id + i
					if _, err := base.ShardingValue(shardVal).Data(map[string]any{
						"id":      shardVal,
						"user_id": shardVal,
						"status":  "paid",
					}).Insert(); err != nil {
						errCh <- err
						return
					}
					if _, err := base.ShardingValue(shardVal).Where("user_id", shardVal).All(); err != nil {
						errCh <- err
						return
					}
					if _, err := base.ShardingValue(shardVal).Data(map[string]any{
						"status": "done",
					}).Where("user_id", shardVal).Update(); err != nil {
						errCh <- err
						return
					}
					if _, err := base.ShardingValue(shardVal).Where("user_id", shardVal).Delete(); err != nil {
						errCh <- err
						return
					}
				}
			}(w)
		}
		wg.Wait()
		close(errCh)
		for err := range errCh {
			t.AssertNil(err)
		}
		t.Assert(db.GetSchema(), "gf")
	})
}

// Test_Model_Sharding_Schema_StructWhereAndHaving verifies that struct conditions in Where and
// Having resolve TableFields against the sharded schema and table instead of the default schema.
func Test_Model_Sharding_Schema_StructWhereAndHaving(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			db   = newShardingMockDB(t)
			cond = shardingOrderCondition{UserId: 1, Status: "paid"}
			m    = db.Model("order").Sharding(newShardingTestConfig()).ShardingValue(1).
				Where(cond).
				Group("user_id,status").
				Having(cond)
		)
		whereStr, whereArgs := m.whereBuilder.Build()
		t.Assert(whereStr, `user_id=? AND status=?`)
		t.Assert(whereArgs, []any{int64(1), "paid"})

		sqlStr, args := m.getFormattedSqlAndArgs(context.Background(), SelectTypeDefault, false)
		t.Assert(sqlStr != "", true)
		t.Assert(len(args), 4)
		t.Assert(args, []any{int64(1), "paid", int64(1), "paid"})
	})
}

// Test_Model_Sharding_Schema_HasFieldAndCacheKey verifies that HasField and makeSelectCacheKey
// apply sharding schema and table resolution.
func Test_Model_Sharding_Schema_HasFieldAndCacheKey(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			db   = newShardingMockDB(t)
			base = db.Model("order").Safe().Sharding(newShardingTestConfig())
		)
		hasUserId, err := base.ShardingValue(1).HasField("user_id")
		t.AssertNil(err)
		t.Assert(hasUserId, true)

		hasUnknown, err := base.ShardingValue(1).HasField("nonexistent")
		t.AssertNil(err)
		t.Assert(hasUnknown, false)

		key0, err := base.ShardingValue(0).makeSelectCacheKey(t.Context(), "SELECT * FROM order", 0)
		t.AssertNil(err)
		key1, err := base.ShardingValue(1).makeSelectCacheKey(t.Context(), "SELECT * FROM order", 0)
		t.AssertNil(err)
		t.AssertNE(key0, key1)
	})
}

// Test_Model_Sharding_CacheRouting ensures an invalid route cannot return or
// overwrite a warm default entry, even if the caller supplied the key.
func Test_Model_Sharding_CacheRouting(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		const query = "SELECT id FROM orders"
		for _, name := range []string{"", "named-orders"} {
			var (
				ctx  = context.Background()
				base = newShardingMockDB(t).Model("order").Safe().Cache(CacheOption{Name: name})
				rows = Result{{"id": gvar.New(42)}}
			)
			t.AssertNil(base.saveSelectResultToCache(ctx, SelectTypeDefault, rows, query))
			for _, schema := range []bool{true, false} {
				config := newShardingTestConfig()
				config.Schema.Enable = schema
				missing := base.Sharding(config)
				got, err := missing.doGetAllBySql(ctx, SelectTypeDefault, query)
				t.Assert(gerror.Code(err), gcode.CodeInvalidParameter)
				t.AssertNil(got)
				err = missing.saveSelectResultToCache(ctx, SelectTypeDefault, Result{{"id": gvar.New(99)}}, query)
				t.Assert(gerror.Code(err), gcode.CodeInvalidParameter)
			}
			got, err := base.getSelectResultFromCache(ctx, query)
			t.AssertNil(err)
			t.Assert(got[0]["id"].Int(), 42)
		}
	})
}

// Test_Model_Sharding_NamedCache checks that a name selects the same entry
// for reads and invalidation, independently of automatic shard key generation.
func Test_Model_Sharding_NamedCache(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		const query = "SELECT id FROM orders"
		var (
			ctx    = context.Background()
			base   = newShardingMockDB(t).Model("order").Safe().Sharding(newShardingTestConfig())
			first  = base.ShardingValue(0).Cache(CacheOption{Name: "orders-0"})
			second = base.ShardingValue(1).Cache(CacheOption{Name: "orders-1"})
		)
		t.AssertNil(first.saveSelectResultToCache(ctx, SelectTypeDefault, Result{{"id": gvar.New(10)}}, query))
		t.AssertNil(second.saveSelectResultToCache(ctx, SelectTypeDefault, Result{{"id": gvar.New(11)}}, query))
		shared, err := second.Cache(CacheOption{Name: "orders-0"}).getSelectResultFromCache(ctx, query)
		t.AssertNil(err)
		t.Assert(shared[0]["id"].Int(), 10)
		first.Cache(CacheOption{Name: "orders-0", Duration: -1}).checkAndRemoveSelectCache(ctx)
		got, err := first.getSelectResultFromCache(ctx, query)
		t.AssertNil(err)
		t.AssertNil(got)
		got, err = second.getSelectResultFromCache(ctx, query)
		t.AssertNil(err)
		t.Assert(got[0]["id"].Int(), 11)
	})
}
