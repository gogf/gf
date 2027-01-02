// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file tests metadata schema selection for direct and rerouted model writes.

package gdb

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

// writeSchemaFakeDB uses Core's write methods and records their metadata lookups.
type writeSchemaFakeDB struct {
	*Core
	onLookup                  func(string)
	useWriteSchemaForMetadata bool
}

// writeSchemaDBDecorator wraps a DB to model Model.DB extensions.
type writeSchemaDBDecorator struct {
	DB
}

// UseWriteSchemaForMetadata reports whether direct schema writes need target metadata.
func (d *writeSchemaFakeDB) UseWriteSchemaForMetadata() bool {
	return d.useWriteSchemaForMetadata
}

// Ctx clones the fake and its Core without registering a driver globally.
func (d *writeSchemaFakeDB) Ctx(ctx context.Context) DB {
	core := *d.Core
	clone := &writeSchemaFakeDB{
		Core:                      &core,
		onLookup:                  d.onLookup,
		useWriteSchemaForMetadata: d.useWriteSchemaForMetadata,
	}
	core.db = clone
	core.ctx = ctx
	return clone
}

// Open rejects any attempt to open a real connection in these tests.
func (d *writeSchemaFakeDB) Open(*ConfigNode) (*sql.DB, error) {
	return nil, errors.New("unexpected connection open")
}

// Master supplies a placeholder connection for reroutes; DoExec never uses it.
func (d *writeSchemaFakeDB) Master(...string) (*sql.DB, error) {
	return nil, nil
}

// TableFields records the effective schema, including the driver's default.
func (d *writeSchemaFakeDB) TableFields(_ context.Context, _ string, schema ...string) (map[string]*TableField, error) {
	name := d.GetSchema()
	if len(schema) > 0 && schema[0] != "" {
		name = schema[0]
	}
	d.onLookup(name)
	return map[string]*TableField{"name": {Name: "name", Type: "varchar"}}, nil
}

// DoExec returns a successful write without opening a database connection.
func (d *writeSchemaFakeDB) DoExec(context.Context, Link, string, ...any) (sql.Result, error) {
	return driver.RowsAffected(1), nil
}

// Test_Model_WriteSchemaMetadata protects default driver behavior and reroute isolation.
func Test_Model_WriteSchemaMetadata(t *testing.T) {
	for _, route := range []struct {
		name, hookSchema, wantMetadata string
		sharding                       bool
	}{
		{name: "direct", wantMetadata: "configured"},
		{name: "driver-capability", wantMetadata: "other"},
		{name: "hook", hookSchema: "hook_target", wantMetadata: "hook_target"},
		{name: "sharding", sharding: true, wantMetadata: "shard_1"},
	} {
		for _, operation := range []string{"insert", "update"} {
			t.Run(route.name+"/"+operation, func(t *testing.T) {
				gtest.C(t, func(t *gtest.T) {
					var lookups, originalSchemas []string
					db := &writeSchemaFakeDB{
						Core:                      &Core{config: &ConfigNode{Name: "configured"}},
						useWriteSchemaForMetadata: route.name == "driver-capability",
					}
					db.Core.db = db
					db.onLookup = func(schema string) {
						lookups = append(lookups, schema)
						originalSchemas = append(originalSchemas, db.GetSchema())
					}
					m := db.Model("users").Schema("other")
					if route.name == "driver-capability" {
						m = m.DB(&writeSchemaDBDecorator{DB: db})
					}
					if route.sharding {
						m = m.Sharding(ShardingConfig{
							Schema: ShardingSchemaConfig{Enable: true, Prefix: "shard_", Rule: &DefaultShardingRule{SchemaCount: 2}},
						}).ShardingValue(1)
					}

					err := runWriteSchemaHook(context.Background(), m, operation, route.hookSchema)

					t.AssertNil(err)
					t.AssertNE(len(lookups), 0)
					for i, schema := range lookups {
						t.Assert(schema, route.wantMetadata)
						t.Assert(originalSchemas[i], "configured")
					}
					t.Assert(db.GetSchema(), "configured")
					t.Assert(m.schema, "other")
				})
			})
		}
	}
}

// runWriteSchemaHook starts at the write hook boundary, after model data preparation.
func runWriteSchemaHook(ctx context.Context, m *Model, operation, hookSchema string) error {
	var (
		data = Map{"name": "alice"}
		link = &dbLink{}
	)
	if operation == "insert" {
		in := &HookInsertInput{Model: m, Table: "users", Schema: m.schema, Data: List{data}}
		in.link = link
		if hookSchema != "" {
			in.handler = func(ctx context.Context, in *HookInsertInput) (sql.Result, error) {
				in.Schema = hookSchema
				return in.Next(ctx)
			}
		}
		_, err := in.Next(ctx)
		return err
	}

	in := &HookUpdateInput{Model: m, Table: "users", Schema: m.schema, Data: data, Condition: " WHERE id=1"}
	in.link = link
	if hookSchema != "" {
		in.handler = func(ctx context.Context, in *HookUpdateInput) (sql.Result, error) {
			in.Schema = hookSchema
			return in.Next(ctx)
		}
	}
	_, err := in.Next(ctx)
	return err
}
