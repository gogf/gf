// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gdb

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/text/gregex"
	"github.com/gogf/gf/v2/text/gstr"
)

type (
	HookFuncSelect func(ctx context.Context, in *HookSelectInput) (result Result, err error)
	HookFuncInsert func(ctx context.Context, in *HookInsertInput) (result sql.Result, err error)
	HookFuncUpdate func(ctx context.Context, in *HookUpdateInput) (result sql.Result, err error)
	HookFuncDelete func(ctx context.Context, in *HookDeleteInput) (result sql.Result, err error)
)

// HookHandler manages all supported hook functions for Model.
type HookHandler struct {
	Select HookFuncSelect
	Insert HookFuncInsert
	Update HookFuncUpdate
	Delete HookFuncDelete
}

// internalParamHook manages all internal parameters for hook operations.
// The `internal` obviously means you cannot access these parameters outside this package.
type internalParamHook struct {
	link               Link      // Connection object from third party sql driver.
	handlerCalled      bool      // Simple mark for custom handler called, in case of recursive calling.
	removedWhere       bool      // Removed mark for condition string that was removed `WHERE` prefix.
	originalTableName  *gvar.Var // The original table name.
	originalSchemaName *gvar.Var // The original schema name.
}

type internalParamHookSelect struct {
	internalParamHook
	handler HookFuncSelect
}

type internalParamHookInsert struct {
	internalParamHook
	handler HookFuncInsert
}

type internalParamHookUpdate struct {
	internalParamHook
	handler HookFuncUpdate
}

type internalParamHookDelete struct {
	internalParamHook
	handler HookFuncDelete
}

// HookSelectInput holds the parameters for select hook operation.
// Note that, COUNT statement will also be hooked by this feature,
// which is usually not be interesting for upper business hook handler.
type HookSelectInput struct {
	internalParamHookSelect
	Model      *Model     // Current operation Model.
	Table      string     // The table name that to be used. Update this attribute to change target table name.
	Schema     string     // The schema name that to be used. Update this attribute to change target schema name.
	Sql        string     // The sql string that to be committed.
	Args       []any      // The arguments of sql.
	SelectType SelectType // The type of this SELECT operation.
}

// HookInsertInput holds the parameters for insert hook operation.
type HookInsertInput struct {
	internalParamHookInsert
	Model  *Model         // Current operation Model.
	Table  string         // The table name that to be used. Update this attribute to change target table name.
	Schema string         // The schema name that to be used. Update this attribute to change target schema name.
	Data   List           // The data records list to be inserted/saved into table.
	Option DoInsertOption // The extra option for data inserting.
}

// HookUpdateInput holds the parameters for update hook operation.
type HookUpdateInput struct {
	internalParamHookUpdate
	Model     *Model // Current operation Model.
	Table     string // The table name that to be used. Update this attribute to change target table name.
	Schema    string // The schema name that to be used. Update this attribute to change target schema name.
	Data      any    // Data can be type of: map[string]any/string. You can use type assertion on `Data`.
	Condition string // The where condition string for updating.
	Args      []any  // The arguments for sql place-holders.
}

// HookDeleteInput holds the parameters for delete hook operation.
type HookDeleteInput struct {
	internalParamHookDelete
	Model     *Model // Current operation Model.
	Table     string // The table name that to be used. Update this attribute to change target table name.
	Schema    string // The schema name that to be used. Update this attribute to change target schema name.
	Condition string // The where condition string for deleting.
	Args      []any  // The arguments for sql place-holders.
}

// IsTransaction checks and returns whether current operation is during transaction.
func (h *internalParamHook) IsTransaction() bool {
	return h.link.IsTransaction()
}

// Next calls the next hook handler.
func (h *HookSelectInput) Next(ctx context.Context) (result Result, err error) {
	if h.originalTableName.IsNil() {
		h.originalTableName = gvar.New(h.Table)
	}
	if h.originalSchemaName.IsNil() {
		h.originalSchemaName = gvar.New(h.Schema)
	}

	// Sharding feature.
	h.Schema, err = h.Model.getActualSchema(ctx, h.Schema)
	if err != nil {
		return nil, err
	}
	h.Table, err = h.Model.getActualTable(ctx, h.Table)
	if err != nil {
		return nil, err
	}

	// Custom hook handler call.
	if h.handler != nil && !h.handlerCalled {
		h.handlerCalled = true
		return h.handler(ctx, h)
	}
	var toBeCommittedSql = h.Sql
	// Table change.
	if h.Table != h.originalTableName.String() {
		toBeCommittedSql, err = gregex.ReplaceStringFuncMatch(
			`(?i) FROM ([\S]+)`,
			toBeCommittedSql,
			func(match []string) string {
				charL, charR := h.Model.db.GetChars()
				return fmt.Sprintf(` FROM %s%s%s`, charL, h.Table, charR)
			},
		)
		if err != nil {
			return
		}
	}
	// Schema change.
	if h.Schema != "" && h.Schema != h.originalSchemaName.String() {
		h.link, err = h.Model.db.GetCore().SlaveLink(h.Schema)
		if err != nil {
			return
		}
		h.Model.db.GetCore().schema = h.Schema
		defer func() {
			h.Model.db.GetCore().schema = h.originalSchemaName.String()
		}()
	}
	return h.Model.db.DoSelect(ctx, h.link, toBeCommittedSql, h.Args...)
}

// Next calls the next hook handler.
func (h *HookInsertInput) Next(ctx context.Context) (result sql.Result, err error) {
	if h.originalTableName.IsNil() {
		h.originalTableName = gvar.New(h.Table)
	}
	if h.originalSchemaName.IsNil() {
		h.originalSchemaName = gvar.New(h.Schema)
	}

	// Sharding feature.
	h.Schema, err = h.Model.getActualSchema(ctx, h.Schema)
	if err != nil {
		return nil, err
	}
	h.Table, err = h.Model.getActualTable(ctx, h.Table)
	if err != nil {
		return nil, err
	}

	if h.handler != nil && !h.handlerCalled {
		h.handlerCalled = true
		return h.handler(ctx, h)
	}

	if h.Schema != "" && h.Schema != h.originalSchemaName.String() {
		h.link, err = h.Model.db.GetCore().MasterLink(h.Schema)
		if err != nil {
			return
		}
	}
	db := h.Model.writeDB(ctx, h.Schema, h.originalSchemaName.String())
	return db.DoInsert(ctx, h.link, h.Table, h.Data, h.Option)
}

// Next calls the next hook handler.
func (h *HookUpdateInput) Next(ctx context.Context) (result sql.Result, err error) {
	if h.originalTableName.IsNil() {
		h.originalTableName = gvar.New(h.Table)
	}
	if h.originalSchemaName.IsNil() {
		h.originalSchemaName = gvar.New(h.Schema)
	}

	// Sharding feature.
	h.Schema, err = h.Model.getActualSchema(ctx, h.Schema)
	if err != nil {
		return nil, err
	}
	h.Table, err = h.Model.getActualTable(ctx, h.Table)
	if err != nil {
		return nil, err
	}

	if h.handler != nil && !h.handlerCalled {
		h.handlerCalled = true
		if gstr.HasPrefix(h.Condition, sqlWhere) {
			h.removedWhere = true
			h.Condition = gstr.TrimLeftStr(h.Condition, sqlWhere)
		}
		return h.handler(ctx, h)
	}
	if h.removedWhere {
		h.Condition = sqlWhere + h.Condition
	}

	if h.Schema != "" && h.Schema != h.originalSchemaName.String() {
		h.link, err = h.Model.db.GetCore().MasterLink(h.Schema)
		if err != nil {
			return
		}
	}
	db := h.Model.writeDB(ctx, h.Schema, h.originalSchemaName.String())
	return db.DoUpdate(ctx, h.link, h.Table, h.Data, h.Condition, h.Args...)
}

// writeDB follows schema changes made by hooks or sharding. An explicit Model.Schema
// traditionally changes only the link unless the driver also needs target metadata.
func (m *Model) writeDB(ctx context.Context, schema, originalSchema string) DB {
	if schema == "" || schema == m.db.GetSchema() {
		return m.db
	}
	if schema == originalSchema {
		writeDB := m.db.GetCore().db
		if wrapper, ok := writeDB.(*DriverWrapperDB); ok {
			writeDB = wrapper.DB
		}
		dialect, ok := writeDB.(interface{ UseWriteSchemaForMetadata() bool })
		if !ok || !dialect.UseWriteSchemaForMetadata() {
			return m.db
		}
	}
	db := m.db.Ctx(ctx)
	db.GetCore().schema = schema
	return db
}

// Next calls the next hook handler.
func (h *HookDeleteInput) Next(ctx context.Context) (result sql.Result, err error) {
	if h.originalTableName.IsNil() {
		h.originalTableName = gvar.New(h.Table)
	}
	if h.originalSchemaName.IsNil() {
		h.originalSchemaName = gvar.New(h.Schema)
	}

	// Sharding feature.
	h.Schema, err = h.Model.getActualSchema(ctx, h.Schema)
	if err != nil {
		return nil, err
	}
	h.Table, err = h.Model.getActualTable(ctx, h.Table)
	if err != nil {
		return nil, err
	}

	if h.handler != nil && !h.handlerCalled {
		h.handlerCalled = true
		if gstr.HasPrefix(h.Condition, sqlWhere) {
			h.removedWhere = true
			h.Condition = gstr.TrimLeftStr(h.Condition, sqlWhere)
		}
		return h.handler(ctx, h)
	}
	if h.removedWhere {
		h.Condition = sqlWhere + h.Condition
	}

	// No need to handle table change.

	// Schema change.
	if h.Schema != "" && h.Schema != h.originalSchemaName.String() {
		h.link, err = h.Model.db.GetCore().MasterLink(h.Schema)
		if err != nil {
			return
		}
		h.Model.db.GetCore().schema = h.Schema
		defer func() {
			h.Model.db.GetCore().schema = h.originalSchemaName.String()
		}()
	}
	return h.Model.db.DoDelete(ctx, h.link, h.Table, h.Condition, h.Args...)
}

// Hook sets the hook functions for current model.
func (m *Model) Hook(hook HookHandler) *Model {
	model := m.getModel()
	model.hookHandler = hook
	return model
}
