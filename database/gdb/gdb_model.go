// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gdb

import (
	"context"
	"fmt"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/text/gregex"
	"github.com/gogf/gf/v2/text/gstr"
	"github.com/gogf/gf/v2/util/gconv"
)

// Model is core struct implementing the DAO for ORM.
type Model struct {
	db              DB                // Underlying DB interface.
	tx              TX                // Underlying TX interface.
	rawSql          string            // rawSql is the raw SQL string which marks a raw SQL based Model not a table based Model.
	schema          string            // Custom database schema.
	linkType        int               // Mark for operation on master or slave.
	tablesInit      string            // Table names when model initialization.
	tables          string            // Operation table names, which can be more than one table names and aliases, like: "user", "user u", "user u, user_detail ud".
	baseTables      string            // Base table expression without joined tables, used by structured join rendering.
	fields          []any             // Operation fields, multiple fields joined using char ','.
	fieldsEx        []any             // Excluded operation fields, it here uses slice instead of string type for quick filtering.
	withArray       []any             // Arguments for With feature.
	withAll         bool              // Enable model association operations on all objects that have "with" tag in the struct.
	extraArgs       []any             // Extra custom arguments for sql, which are prepended to the arguments before sql committed to underlying driver.
	whereBuilder    *WhereBuilder     // Condition builder for where operation.
	groupBy         string            // Used for "group by" statement.
	orderBy         string            // Used for "order by" statement.
	having          []any             // Used for "having..." statement.
	start           int               // Used for "select ... start, limit ..." statement.
	limit           int               // Used for "select ... start, limit ..." statement.
	option          int               // Option for extra operation features.
	offset          int               // Offset statement for some databases grammar.
	partition       []string          // Partition table partition names.
	data            any               // Data for operation, which can be type of map/[]map/struct/*struct/string, etc.
	batch           int               // Batch number for batch Insert/Replace/Save operations.
	filter          bool              // Filter data and where key-value pairs according to the fields of the table.
	distinct        string            // Force the query to only return distinct results.
	lockInfo        string            // Lock for update or in shared lock.
	cacheEnabled    bool              // Enable sql result cache feature, which is mainly for indicating cache duration(especially 0) usage.
	cacheOption     CacheOption       // Cache option for query statement.
	pageCacheOption []CacheOption     // Cache option for paging query statement.
	hookHandler     HookHandler       // Hook functions for model hook feature.
	unscoped        bool              // Disables soft deleting features when select/delete operations.
	safe            bool              // If true, it clones and returns a new model object whenever operation done; or else it changes the attribute of current model.
	onDuplicate     any               // onDuplicate is used for on Upsert clause.
	onDuplicateEx   any               // onDuplicateEx is used for excluding some columns on Upsert clause.
	onConflict      any               // onConflict is used for conflict keys on Upsert clause.
	tableAliasMap   map[string]string // Table alias to true table name, usually used in join statements.
	tableRefs       []tableRef        // Tables and their column prefixes in join statements, used by FieldsEx.
	joins           []joinClause      // Joined tables in structured form, used by SQL rendering and soft delete scoping.
	softTimeOption  SoftTimeOption    // SoftTimeOption is the option to customize soft time feature for Model.
	shardingConfig  ShardingConfig    // ShardingConfig for database/table sharding feature.
	shardingValue   any               // Sharding value for sharding feature.
}

// ModelHandler is a function that handles given Model and returns a new Model that is custom modified.
type ModelHandler func(m *Model) *Model

// ChunkHandler is a function that is used in function Chunk, which handles given Result and error.
// It returns true if it wants to continue chunking, or else it returns false to stop chunking.
type ChunkHandler func(result Result, err error) bool

const (
	linkTypeMaster           = 1
	linkTypeSlave            = 2
	defaultField             = "*"
	whereHolderOperatorWhere = 1
	whereHolderOperatorAnd   = 2
	whereHolderOperatorOr    = 3
	whereHolderTypeDefault   = "Default"
	whereHolderTypeNoArgs    = "NoArgs"
	whereHolderTypeIn        = "In"
)

// Model creates and returns a new ORM model from given schema.
// The parameter `tableNameQueryOrStruct` can be more than one table names, and also alias name, like:
//  1. Model names:
//     db.Model("user")
//     db.Model("user u")
//     db.Model("user, user_detail")
//     db.Model("user u, user_detail ud")
//  2. Model name with alias:
//     db.Model("user", "u")
//  3. Model name with sub-query:
//     db.Model("? AS a, ? AS b", subQuery1, subQuery2)
func (c *Core) Model(tableNameQueryOrStruct ...any) *Model {
	var (
		ctx       = c.db.GetCtx()
		tableStr  string
		tableName string
		extraArgs []any
	)
	// Model creation with sub-query.
	if len(tableNameQueryOrStruct) > 1 {
		conditionStr := gconv.String(tableNameQueryOrStruct[0])
		if gstr.Contains(conditionStr, "?") {
			whereHolder := WhereHolder{
				Where: conditionStr,
				Args:  tableNameQueryOrStruct[1:],
			}
			tableStr, extraArgs = formatWhereHolder(ctx, c.db, formatWhereHolderInput{
				WhereHolder: whereHolder,
				OmitNil:     false,
				OmitEmpty:   false,
				Schema:      "",
				Table:       "",
			})
		}
	}
	// Normal model creation.
	if tableStr == "" {
		tableNames := make([]string, len(tableNameQueryOrStruct))
		for k, v := range tableNameQueryOrStruct {
			if s, ok := v.(string); ok {
				tableNames[k] = s
			} else if tableName = getTableNameFromOrmTag(v); tableName != "" {
				tableNames[k] = tableName
			}
		}
		if len(tableNames) > 1 {
			tableStr = fmt.Sprintf(
				`%s AS %s`, c.QuotePrefixTableName(tableNames[0]), c.QuoteWord(tableNames[1]),
			)
		} else if len(tableNames) == 1 {
			tableStr = c.QuotePrefixTableName(tableNames[0])
		}
	}
	m := &Model{
		db:            c.db,
		schema:        c.schema,
		tablesInit:    tableStr,
		tables:        tableStr,
		baseTables:    tableStr,
		start:         -1,
		offset:        -1,
		filter:        true,
		extraArgs:     extraArgs,
		tableAliasMap: make(map[string]string),
	}
	m.whereBuilder = m.Builder()
	if defaultModelSafe {
		m.safe = true
	}
	return m
}

// Raw creates and returns a model based on a raw sql not a table.
// Example:
//
//	db.Raw("SELECT * FROM `user` WHERE `name` = ?", "john").Scan(&result)
func (c *Core) Raw(rawSql string, args ...any) *Model {
	model := c.Model()
	model.rawSql = rawSql
	model.extraArgs = args
	return model
}

// Raw sets current model as a raw sql model.
// Example:
//
//	db.Raw("SELECT * FROM `user` WHERE `name` = ?", "john").Scan(&result)
//
// See Core.Raw.
func (m *Model) Raw(rawSql string, args ...any) *Model {
	model := m.db.Raw(rawSql, args...)
	model.db = m.db
	model.tx = m.tx
	return model
}

func (tx *TXCore) Raw(rawSql string, args ...any) *Model {
	return tx.Model().Raw(rawSql, args...)
}

// With creates and returns an ORM model based on metadata of given object.
func (c *Core) With(objects ...any) *Model {
	return c.db.Model().With(objects...)
}

// Partition sets Partition name.
// Example:
// dao.User.Ctx(ctx).Partition（"p1","p2","p3").All()
func (m *Model) Partition(partitions ...string) *Model {
	model := m.getModel()
	model.partition = partitions
	return model
}

// checkPartitionForWrite returns an error if the model carries partition names and is
// about to execute a statement of the given operation.
//
// A write statement that cannot be restricted to the named partitions is refused rather
// than executed without the restriction: a query that over-returns is visible to the
// caller, a delete or update that over-matches silently changes rows in partitions the
// caller did not name.
//
// A driver without partition selection syntax leaves the names unused for SELECT as well,
// so Partition() is inert there and a write is not refused: the names never had an effect.
func (m *Model) checkPartitionForWrite(operation string) error {
	if len(m.partition) == 0 {
		return nil
	}
	if m.db.FormatPartitionClause(m.partition) == "" {
		return nil
	}
	return gerror.NewCode(
		gcode.CodeNotSupported,
		fmt.Sprintf(
			"Model.Partition() names the partitions of a SELECT statement only, "+
				"%s is emitted without the clause and would affect every partition",
			operation,
		),
	)
}

// partitionOperationOfInsert returns the name of the statement that an insert option emits,
// for the message of checkPartitionForWrite.
func partitionOperationOfInsert(option InsertOption) string {
	switch option {
	case InsertOptionReplace:
		return "REPLACE"

	case InsertOptionSave:
		return "SAVE"

	case InsertOptionIgnore:
		return "INSERT IGNORE"

	default:
		return "INSERT"
	}
}

// Model acts like Core.Model except it operates on transaction.
// See Core.Model.
func (tx *TXCore) Model(tableNameQueryOrStruct ...any) *Model {
	model := tx.db.Model(tableNameQueryOrStruct...)
	model.db = tx.db
	model.tx = tx
	return model
}

// With acts like Core.With except it operates on transaction.
// See Core.With.
func (tx *TXCore) With(object any) *Model {
	return tx.Model().With(object)
}

// Ctx sets the context for current operation.
func (m *Model) Ctx(ctx context.Context) *Model {
	if ctx == nil {
		return m
	}
	model := m.getModel()
	model.db = model.db.Ctx(ctx)
	if m.tx != nil {
		model.tx = model.tx.Ctx(ctx)
	}
	return model
}

// GetCtx returns the context for current Model.
// It returns `context.Background()` is there's no context previously set.
func (m *Model) GetCtx() context.Context {
	if m.tx != nil && m.tx.GetCtx() != nil {
		return m.tx.GetCtx()
	}
	return m.db.GetCtx()
}

// As sets an alias name for current table.
func (m *Model) As(as string) *Model {
	if m.tables != "" {
		model := m.getModel()
		split := sqlJoin
		if gstr.ContainsI(model.tables, split) {
			// For join table.
			array := gstr.Split(model.tables, split)
			last := array[len(array)-1]
			array[len(array)-1], _ = gregex.ReplaceString(`(.+) ON`, fmt.Sprintf(`$1 AS %s ON`, as), last)
			model.tables = gstr.Join(array, split)
			// Only update the prefix if the alias is actually added to the join statement.
			aliasAdded := array[len(array)-1] != last
			if n := len(model.tableRefs); n > 0 && aliasAdded {
				model.tableRefs[n-1].prefix = as
				model.tableRefs[n-1].alias = true
			}
			if n := len(model.joins); n > 0 && aliasAdded {
				model.joins[n-1].alias = as
				model.joins[n-1].aliasRaw = as
			}
		} else {
			// For base table.
			model.tables = gstr.TrimRight(model.tables) + " AS " + as
			model.baseTables = model.tables
		}
		return model
	}
	return m
}

// DB sets/changes the db object for current operation.
func (m *Model) DB(db DB) *Model {
	model := m.getModel()
	model.db = db
	return model
}

// TX sets/changes the transaction for current operation.
func (m *Model) TX(tx TX) *Model {
	model := m.getModel()
	model.db = tx.GetDB()
	model.tx = tx
	return model
}

// Schema sets the schema for current operation.
func (m *Model) Schema(schema string) *Model {
	model := m.getModel()
	model.schema = schema
	return model
}

// Clone creates and returns a new model which is a Clone of current model.
// Note that it uses deep-copy for the Clone.
func (m *Model) Clone() *Model {
	newModel := (*Model)(nil)
	if m.tx != nil {
		newModel = m.tx.Model(m.tablesInit)
	} else {
		newModel = m.db.Model(m.tablesInit)
	}
	// Basic attributes copy.
	*newModel = *m
	// WhereBuilder copy, note the attribute pointer.
	newModel.whereBuilder = m.whereBuilder.Clone()
	newModel.whereBuilder.model = newModel
	// Shallow copy slice attributes.
	if n := len(m.fields); n > 0 {
		newModel.fields = make([]any, n)
		copy(newModel.fields, m.fields)
	}
	if n := len(m.partition); n > 0 {
		newModel.partition = make([]string, n)
		copy(newModel.partition, m.partition)
	}
	if n := len(m.fieldsEx); n > 0 {
		newModel.fieldsEx = make([]any, n)
		copy(newModel.fieldsEx, m.fieldsEx)
	}
	if n := len(m.extraArgs); n > 0 {
		newModel.extraArgs = make([]any, n)
		copy(newModel.extraArgs, m.extraArgs)
	}
	if n := len(m.withArray); n > 0 {
		newModel.withArray = make([]any, n)
		copy(newModel.withArray, m.withArray)
	}
	if n := len(m.having); n > 0 {
		newModel.having = make([]any, n)
		copy(newModel.having, m.having)
	}
	if n := len(m.tableRefs); n > 0 {
		newModel.tableRefs = make([]tableRef, n)
		copy(newModel.tableRefs, m.tableRefs)
	}
	if n := len(m.joins); n > 0 {
		newModel.joins = make([]joinClause, n)
		copy(newModel.joins, m.joins)
	}
	return newModel
}

// Master marks the following operation on master node.
func (m *Model) Master() *Model {
	model := m.getModel()
	model.linkType = linkTypeMaster
	return model
}

// Slave marks the following operation on slave node.
// Note that it makes sense only if there's any slave node configured.
func (m *Model) Slave() *Model {
	model := m.getModel()
	model.linkType = linkTypeSlave
	return model
}

// Safe marks this model safe or unsafe. If safe is true, it clones and returns a new model object
// whenever the operation done, or else it changes the attribute of current model.
func (m *Model) Safe(safe ...bool) *Model {
	if len(safe) > 0 {
		m.safe = safe[0]
	} else {
		m.safe = true
	}
	return m
}

// Args sets custom arguments for model operation.
func (m *Model) Args(args ...any) *Model {
	model := m.getModel()
	model.extraArgs = append(model.extraArgs, args)
	return model
}

// Handler calls each of `handlers` on current Model and returns a new Model.
// ModelHandler is a function that handles given Model and returns a new Model that is custom modified.
func (m *Model) Handler(handlers ...ModelHandler) *Model {
	model := m.getModel()
	for _, handler := range handlers {
		model = handler(model)
	}
	return model
}
