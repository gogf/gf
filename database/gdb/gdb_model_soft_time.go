// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gdb

import (
	"context"
	"fmt"
	"strings"

	"github.com/gogf/gf/v2/container/garray"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/internal/intlog"
	"github.com/gogf/gf/v2/internal/utils"
	"github.com/gogf/gf/v2/os/gcache"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/text/gregex"
	"github.com/gogf/gf/v2/text/gstr"
)

// SoftTimeType custom defines the soft time field type.
type SoftTimeType int

const (
	SoftTimeTypeAuto           SoftTimeType = 0 // (Default)Auto detect the field type by table field type.
	SoftTimeTypeTime           SoftTimeType = 1 // Using datetime as the field value.
	SoftTimeTypeTimestamp      SoftTimeType = 2 // In unix seconds.
	SoftTimeTypeTimestampMilli SoftTimeType = 3 // In unix milliseconds.
	SoftTimeTypeTimestampMicro SoftTimeType = 4 // In unix microseconds.
	SoftTimeTypeTimestampNano  SoftTimeType = 5 // In unix nanoseconds.
)

// SoftTimeOption is the option to customize soft time feature for Model.
type SoftTimeOption struct {
	SoftTimeType SoftTimeType // The value type for soft time field.
}

type softTimeMaintainer struct {
	*Model
}

// SoftTimeFieldType represents different soft time field purposes.
type SoftTimeFieldType int

const (
	SoftTimeFieldCreate SoftTimeFieldType = iota
	SoftTimeFieldUpdate
	SoftTimeFieldDelete
)

type iSoftTimeMaintainer interface {
	// GetFieldInfo returns field name and type for specified field purpose.
	GetFieldInfo(ctx context.Context, schema, table string, fieldPurpose SoftTimeFieldType) (fieldName string, localType LocalType)

	// GetFieldValue generates value for create/update/delete operations.
	GetFieldValue(ctx context.Context, localType LocalType, isDeleted bool) any

	// GetDeleteCondition returns WHERE condition for soft delete query.
	GetDeleteCondition(ctx context.Context) string

	// GetDeleteConditionForSelect returns the WHERE condition for soft delete query of a select
	// statement and the table expression to select from, in which the soft delete condition of
	// each LEFT JOIN table is moved into its ON clause.
	GetDeleteConditionForSelect(ctx context.Context, tables string) (whereCondition string, tableExpression string)

	// GetDeleteData returns UPDATE statement data for soft delete.
	GetDeleteData(ctx context.Context, prefix, fieldName string, localType LocalType) (holder string, value any)
}

// getSoftFieldNameAndTypeCacheItem is the internal struct for storing create/update/delete fields.
type getSoftFieldNameAndTypeCacheItem struct {
	FieldName string
	FieldType LocalType
}

var (
	// Default field names of table for automatic-filled for record creating.
	createdFieldNames = []string{"created_at", "create_at"}
	// Default field names of table for automatic-filled for record updating.
	updatedFieldNames = []string{"updated_at", "update_at"}
	// Default field names of table for automatic-filled for record deleting.
	deletedFieldNames = []string{"deleted_at", "delete_at"}
)

// SoftTime sets the SoftTimeOption to customize soft time feature for Model.
func (m *Model) SoftTime(option SoftTimeOption) *Model {
	model := m.getModel()
	model.softTimeOption = option
	return model
}

// Unscoped disables the soft time feature for insert, update and delete operations.
func (m *Model) Unscoped() *Model {
	model := m.getModel()
	model.unscoped = true
	return model
}

func (m *Model) softTimeMaintainer() iSoftTimeMaintainer {
	return &softTimeMaintainer{
		m,
	}
}

// GetFieldInfo returns field name and type for specified field purpose.
// It checks the key with or without cases or chars '-'/'_'/'.'/' '.
func (m *softTimeMaintainer) GetFieldInfo(
	ctx context.Context, schema, table string, fieldPurpose SoftTimeFieldType,
) (fieldName string, localType LocalType) {
	// Check if feature is disabled
	if m.db.GetConfig().TimeMaintainDisabled {
		return "", LocalTypeUndefined
	}

	// Determine table name
	tableName := table
	if tableName == "" {
		tableName = m.tablesInit
	}

	// Get config and field candidates
	config := m.db.GetConfig()
	var (
		configField   string
		defaultFields []string
	)

	switch fieldPurpose {
	case SoftTimeFieldCreate:
		configField = config.CreatedAt
		defaultFields = createdFieldNames
	case SoftTimeFieldUpdate:
		configField = config.UpdatedAt
		defaultFields = updatedFieldNames
	case SoftTimeFieldDelete:
		configField = config.DeletedAt
		defaultFields = deletedFieldNames
	}

	// Use config field if specified, otherwise use defaults
	if configField != "" {
		return m.getSoftFieldNameAndType(ctx, schema, tableName, []string{configField})
	}
	return m.getSoftFieldNameAndType(ctx, schema, tableName, defaultFields)
}

// getSoftFieldNameAndType retrieves and returns the field name of the table for possible key.
func (m *softTimeMaintainer) getSoftFieldNameAndType(
	ctx context.Context, schema, table string, candidateFields []string,
) (fieldName string, fieldType LocalType) {
	// Build cache key
	cacheKey := genSoftTimeFieldNameTypeCacheKey(schema, table, candidateFields)

	// Try to get from cache
	cache := m.db.GetCore().GetInnerMemCache()
	result, err := cache.GetOrSetFunc(ctx, cacheKey, func(ctx context.Context) (any, error) {
		// Get table fields
		fieldsMap, err := m.TableFields(table, schema)
		if err != nil || len(fieldsMap) == 0 {
			return nil, err
		}

		// Search for matching field
		for _, field := range candidateFields {
			if name := searchFieldNameFromMap(fieldsMap, field); name != "" {
				fType, _ := m.db.CheckLocalTypeForField(ctx, fieldsMap[name].Type, nil)
				return getSoftFieldNameAndTypeCacheItem{
					FieldName: name,
					FieldType: fType,
				}, nil
			}
		}
		return nil, nil
	}, gcache.DurationNoExpire)

	if err != nil || result == nil {
		return "", LocalTypeUndefined
	}

	item := result.Val().(getSoftFieldNameAndTypeCacheItem)
	return item.FieldName, item.FieldType
}

func searchFieldNameFromMap(fieldsMap map[string]*TableField, key string) string {
	if len(fieldsMap) == 0 {
		return ""
	}
	_, ok := fieldsMap[key]
	if ok {
		return key
	}
	key = utils.RemoveSymbols(key)
	for k := range fieldsMap {
		if strings.EqualFold(utils.RemoveSymbols(k), key) {
			return k
		}
	}
	return ""
}

// GetDeleteCondition returns WHERE condition for soft delete query.
// It supports multiple tables string like:
// "user u, user_detail ud"
// "user u LEFT JOIN user_detail ud ON(ud.uid=u.uid)"
// "user LEFT JOIN user_detail ON(user_detail.uid=user.uid)"
// "user u LEFT JOIN user_detail ud ON(ud.uid=u.uid) LEFT JOIN user_stats us ON(us.uid=u.uid)".
func (m *softTimeMaintainer) GetDeleteCondition(ctx context.Context) string {
	whereCondition, _ := m.getDeleteCondition(ctx, m.tables, false)
	return whereCondition
}

// GetDeleteConditionForSelect returns the WHERE condition for soft delete query of a select
// statement and the table expression to select from: the soft delete condition of each LEFT JOIN
// table is moved from the WHERE clause into its ON clause, keeping the rows of the main table
// that have no matching row in the joined table. It changes no attribute of the Model, so the
// same Model can be reused across statements like Count and All.
func (m *softTimeMaintainer) GetDeleteConditionForSelect(
	ctx context.Context, tables string,
) (whereCondition string, tableExpression string) {
	return m.getDeleteCondition(ctx, tables, true)
}

// softDeletingJoinPrefixPattern matches the prefix of a join clause up to the opening parenthesis
// of its ON condition: group 1 is the join operator with its OUTER keyword (empty for a bare
// JOIN), group 2 is the joined table with its alias, and group 3 is the opening parenthesis of
// the ON condition, empty if the condition is not parenthesized. Sub-query joins are excluded as
// their table contains char '(' or ')'.
const softDeletingJoinPrefixPattern = `\b((?:LEFT|RIGHT|INNER|CROSS|FULL)(?:\s+OUTER)?\s+)?JOIN\s+([^()]+?)\s+ON(\s*\()?`

// getDeleteCondition builds the soft delete condition of the tables expression. If
// leftJoinConditionInOn is true, the condition of each LEFT JOIN table is appended to its ON
// condition in the returned table expression instead of the returned WHERE condition.
func (m *softTimeMaintainer) getDeleteCondition(
	ctx context.Context, tables string, leftJoinConditionInOn bool,
) (whereCondition string, tableExpression string) {
	tableExpression = tables
	if m.unscoped {
		return "", tableExpression
	}
	conditionArray := garray.NewStrArray()
	if gstr.Contains(tables, " JOIN ") {
		// Base table. The join type word is generic and case-sensitive as before, so a type
		// like NATURAL is not mistaken for the alias of the base table.
		tableMatch, _ := gregex.MatchString(
			`^(.+?)\s+[A-Z]+(?:\s+OUTER)?\s+JOIN\s`, tables,
		)
		if len(tableMatch) > 1 {
			conditionArray.Append(m.getConditionOfTableStringForSoftDeleting(ctx, tableMatch[1]))
		}
		// Multiple joined tables, exclude the sub query sql which contains char '(' and ')'.
		tableExpression, _ = gregex.ReplaceStringFuncMatch(
			softDeletingJoinPrefixPattern, tables, func(match []string) string {
				condition := m.getConditionOfTableStringForSoftDeleting(ctx, match[2])
				if condition == "" {
					return match[0]
				}
				// A LEFT JOIN keeps the rows of the main table without a matching joined row, so
				// its condition belongs to the ON clause. Both the soft delete condition and the
				// original condition keep their own parenthesis groups, so an OR branch of the
				// original condition cannot bypass the soft delete condition. Without a
				// parenthesized ON condition it stays in WHERE.
				if leftJoinConditionInOn && match[3] != "" && match[1] != "" &&
					gstr.SplitAndTrim(match[1], " ")[0] == string(joinOperatorLeft) {
					return match[0] + condition + ")" + sqlAnd + "("
				}
				conditionArray.Append(condition)
				return match[0]
			},
		)
	}
	if conditionArray.Len() == 0 && gstr.Contains(tables, ",") {
		// Multiple base tables.
		for _, s := range gstr.SplitAndTrim(tables, ",") {
			conditionArray.Append(m.getConditionOfTableStringForSoftDeleting(ctx, s))
		}
	}
	conditionArray.FilterEmpty()
	if conditionArray.Len() > 0 {
		return conditionArray.Join(sqlAnd), tableExpression
	}
	// Only one table.
	fieldName, fieldType := m.GetFieldInfo(ctx, "", m.tablesInit, SoftTimeFieldDelete)
	if fieldName != "" {
		return m.buildDeleteCondition(ctx, "", fieldName, fieldType), tableExpression
	}
	return "", tableExpression
}

// getConditionOfTableStringForSoftDeleting does something as its name describes.
// Examples for `s`:
// - `test`.`demo` as b
// - `test`.`demo` b
// - `demo`
// - demo
func (m *softTimeMaintainer) getConditionOfTableStringForSoftDeleting(ctx context.Context, s string) string {
	var (
		table  string
		schema string
		array1 = gstr.SplitAndTrim(s, " ")
		array2 = gstr.SplitAndTrim(array1[0], ".")
	)
	if len(array2) >= 2 {
		table = array2[len(array2)-1]
		schema = array2[0]
	} else {
		table = array2[0]
	}
	fieldName, fieldType := m.GetFieldInfo(ctx, schema, table, SoftTimeFieldDelete)
	if fieldName == "" {
		return ""
	}
	if len(array1) >= 3 {
		return m.buildDeleteCondition(ctx, array1[2], fieldName, fieldType)
	}
	if len(array1) >= 2 {
		return m.buildDeleteCondition(ctx, array1[1], fieldName, fieldType)
	}
	return m.buildDeleteCondition(ctx, table, fieldName, fieldType)
}

// GetDeleteData returns UPDATE statement data for soft delete.
func (m *softTimeMaintainer) GetDeleteData(
	ctx context.Context, prefix, fieldName string, fieldType LocalType,
) (holder string, value any) {
	core := m.db.GetCore()
	quotedName := core.QuoteWord(fieldName)

	if prefix != "" {
		quotedName = fmt.Sprintf(`%s.%s`, core.QuoteWord(prefix), quotedName)
	}

	holder = fmt.Sprintf(`%s=?`, quotedName)
	value = m.GetFieldValue(ctx, fieldType, false)
	return
}

// buildDeleteCondition builds WHERE condition for soft delete filtering.
func (m *softTimeMaintainer) buildDeleteCondition(
	ctx context.Context, prefix, fieldName string, fieldType LocalType,
) string {
	core := m.db.GetCore()
	quotedName := core.QuoteWord(fieldName)

	if prefix != "" {
		quotedName = fmt.Sprintf(`%s.%s`, core.QuoteWord(prefix), quotedName)
	}
	switch m.softTimeOption.SoftTimeType {
	case SoftTimeTypeAuto:
		switch fieldType {
		case LocalTypeDate, LocalTypeTime, LocalTypeDatetime:
			return fmt.Sprintf(`%s IS NULL`, quotedName)
		case LocalTypeInt, LocalTypeUint, LocalTypeInt64, LocalTypeUint64:
			return fmt.Sprintf(`%s=0`, quotedName)
		case LocalTypeBool:
			// WHERE cannot parameterize this predicate; emit a dialect literal
			// via GetBoolLiteral (pgsql "false", mysql "0"), not a bound value.
			return fmt.Sprintf(`%s=%s`, quotedName, m.db.GetBoolLiteral(false))
		default:
			intlog.Errorf(ctx, `invalid field type "%s" for soft delete condition: prefix=%s, field=%s`, fieldType, prefix, fieldName)
			return ""
		}

	case SoftTimeTypeTime:
		return fmt.Sprintf(`%s IS NULL`, quotedName)

	default:
		if fieldType == LocalTypeBool {
			// Same as SoftTimeTypeAuto bool branch: dialect literal for WHERE.
			return fmt.Sprintf(`%s=%s`, quotedName, m.db.GetBoolLiteral(false))
		}
		return fmt.Sprintf(`%s=0`, quotedName)
	}
}

// GetFieldValue generates value for create/update/delete operations.
func (m *softTimeMaintainer) GetFieldValue(
	ctx context.Context, fieldType LocalType, isDeleted bool,
) any {
	// For deleted field, return "empty" value
	if isDeleted {
		return m.getEmptyValue(fieldType)
	}

	// For create/update/delete, return current time value
	switch m.softTimeOption.SoftTimeType {
	case SoftTimeTypeAuto:
		return m.getAutoValue(ctx, fieldType)
	default:
		switch fieldType {
		case LocalTypeBool:
			// Bound param (INSERT/UPDATE SET), not a SQL literal. Go bool is
			// accepted by supported drivers (pgsql/mysql bit(1)/mssql/dm/go-ora);
			// WHERE soft-delete predicates use GetBoolLiteral instead.
			return true
		default:
			return m.getTimestampValue()
		}
	}
}

// getTimestampValue returns timestamp value for soft time.
func (m *softTimeMaintainer) getTimestampValue() any {
	switch m.softTimeOption.SoftTimeType {
	case SoftTimeTypeTime:
		return gtime.Now()
	case SoftTimeTypeTimestamp:
		return gtime.Timestamp()
	case SoftTimeTypeTimestampMilli:
		return gtime.TimestampMilli()
	case SoftTimeTypeTimestampMicro:
		return gtime.TimestampMicro()
	case SoftTimeTypeTimestampNano:
		return gtime.TimestampNano()
	default:
		panic(gerror.NewCodef(
			gcode.CodeInternalPanic,
			`unrecognized SoftTimeType "%d"`, m.softTimeOption.SoftTimeType,
		))
	}
}

// getEmptyValue returns "empty" value for deleted field.
func (m *softTimeMaintainer) getEmptyValue(fieldType LocalType) any {
	switch fieldType {
	case LocalTypeDate, LocalTypeTime, LocalTypeDatetime:
		return nil
	case LocalTypeBool:
		// Bound "not deleted" value for bool soft-delete columns; see GetFieldValue.
		return false
	default:
		return 0
	}
}

// getAutoValue returns auto-detected value based on field type.
func (m *softTimeMaintainer) getAutoValue(ctx context.Context, fieldType LocalType) any {
	switch fieldType {
	case LocalTypeDate, LocalTypeTime, LocalTypeDatetime:
		return gtime.Now()
	case LocalTypeInt, LocalTypeUint, LocalTypeInt64, LocalTypeUint64:
		return gtime.Timestamp()
	case LocalTypeBool:
		// Bound "deleted" value for bool soft-delete columns; see GetFieldValue.
		return true
	default:
		intlog.Errorf(ctx, `invalid field type "%s" for soft time auto value`, fieldType)
		return nil
	}
}
