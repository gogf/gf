// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gdb

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/gogf/gf/v2/container/garray"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/internal/intlog"
	"github.com/gogf/gf/v2/internal/utils"
	"github.com/gogf/gf/v2/os/gcache"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/text/gstr"
	"github.com/gogf/gf/v2/util/gutil"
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

	// GetDeleteCondition returns the WHERE condition for soft delete of the write statements
	// like update and delete, in which all the conditions of the tables stay in the WHERE clause.
	GetDeleteCondition(ctx context.Context) string

	// GetDeleteConditionForSelect returns the WHERE condition for soft delete of the select
	// statements and the table expression to select from, in which the soft delete condition of
	// each LEFT JOIN table is moved into its ON clause. Both are computed from the tables of the
	// Model without the partition clause, which the caller applies to the returned expression.
	GetDeleteConditionForSelect(ctx context.Context) (whereCondition string, tableExpression string)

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
	// Models of the same table in different schemas must not share the cached field type.
	// The lookup keeps an empty schema for the driver to resolve its default, while the
	// cache key needs the configured name of that default.
	lookupSchema := gutil.GetOrDefaultStr(m.schema, schema)
	cacheKeySchema := lookupSchema
	if cacheKeySchema == "" {
		cacheKeySchema = m.db.GetSchema()
	}
	// The key uses the table name as ClearTableFields receives it, without quotes, alias or
	// schema parts, so that clearing the fields of a table also clears this metadata.
	charL, charR := m.db.GetChars()
	cacheKeyTable := gstr.Trim(m.db.GetTableNameForFields(table), charL+charR)
	cacheKey := genSoftTimeFieldNameTypeCacheKey(cacheKeySchema, cacheKeyTable, candidateFields)

	// Try to get from cache
	cache := m.db.GetCore().GetInnerMemCache()
	result, err := cache.GetOrSetFunc(ctx, cacheKey, func(ctx context.Context) (any, error) {
		// Get table fields
		fieldsMap, err := m.TableFields(table, lookupSchema)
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

// GetDeleteCondition returns the WHERE condition of soft delete for the write statements like
// update and delete: the soft delete conditions of all the tables of the Model, including the
// joined ones, stay in the WHERE clause.
// It supports multiple tables string like:
// "user u, user_detail ud"
// "user u LEFT JOIN user_detail ud ON(ud.uid=u.uid)"
// "user LEFT JOIN user_detail ON(user_detail.uid=user.uid)"
// "user u LEFT JOIN user_detail ud ON(ud.uid=u.uid) LEFT JOIN user_stats us ON(us.uid=u.uid)".
func (m *softTimeMaintainer) GetDeleteCondition(ctx context.Context) string {
	whereCondition, _ := m.getDeleteCondition(ctx, false)
	return whereCondition
}

// GetDeleteConditionForSelect returns the WHERE condition of soft delete for the select statements
// and the table expression to select from, both computed from the tables of the Model without the
// partition clause: the soft delete condition of each LEFT JOIN table is moved from the WHERE
// clause into its ON clause, keeping the rows of the main table that have no matching row in the
// joined table. A raw SQL Model has no table to rewrite, so its table expression is unchanged.
// It changes no attribute of the Model, so the same Model can be reused across statements like
// Count and All.
func (m *softTimeMaintainer) GetDeleteConditionForSelect(
	ctx context.Context,
) (whereCondition string, tableExpression string) {
	return m.getDeleteCondition(ctx, m.rawSql == "")
}

const (
	// softDeletingJoinKeywords matches the optional join type words before the JOIN keyword. The
	// words are upper case like the " JOIN " keyword checked by getDeleteCondition, and a bare
	// JOIN without any type word is accepted.
	softDeletingJoinKeywords = `(?:NATURAL\s+)?(?:(?:LEFT|RIGHT|INNER|CROSS|FULL)(?:\s+OUTER)?\s+)?JOIN\s`
)

var (
	// softDeletingBaseTablePattern matches the base table of a tables string with joins: group 1
	// is the base table with its alias.
	softDeletingBaseTablePattern = regexp.MustCompile(`^(.+?)\s+` + softDeletingJoinKeywords)

	// softDeletingJoinPrefixPattern matches the prefix of a join clause up to the opening
	// parenthesis of its ON condition: group 1 is the join operator with its OUTER keyword (empty
	// for a bare JOIN), group 2 is the joined table with its alias, and group 3 is the opening
	// parenthesis of the ON condition, empty if the condition is not parenthesized. Sub-query
	// joins are excluded as their table contains char '(' or ')'.
	softDeletingJoinPrefixPattern = regexp.MustCompile(
		`\b((?:LEFT|RIGHT|INNER|CROSS|FULL)(?:\s+OUTER)?\s+)?JOIN\s+([^()]+?)\s+ON(\s*\()?`,
	)

	// softDeletingNextJoinPattern matches the start of the next join clause.
	softDeletingNextJoinPattern = regexp.MustCompile(`^\s*` + softDeletingJoinKeywords)
)

// isWrappedOnCondition checks whether the parenthesis at tables[open] wraps the whole ON condition,
// which ends where the tables expression ends or the next join clause starts. A condition like
// "(a=b) OR (c=d)" is not wrapped as a whole.
func isWrappedOnCondition(tables string, open int) bool {
	var (
		depth int
		quote byte
	)
	for i := open; i < len(tables); i++ {
		c := tables[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		// Skip the SQL comments, whose parentheses and keywords are not part of the condition.
		if c == '/' && i+1 < len(tables) && tables[i+1] == '*' {
			end := strings.Index(tables[i+2:], "*/")
			if end == -1 {
				return false
			}
			i += end + 3
			continue
		}
		if c == '-' && i+1 < len(tables) && tables[i+1] == '-' {
			end := strings.IndexByte(tables[i:], '\n')
			if end == -1 {
				return false
			}
			i += end
			continue
		}
		switch c {
		case '\'', '"', '`':
			quote = c
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				rest := tables[i+1:]
				return strings.TrimSpace(rest) == "" || softDeletingNextJoinPattern.MatchString(rest)
			}
		}
	}
	return false
}

// maskNestedTables returns a copy of the tables string of the same length in which the content of
// every parenthesis group, quote and comment is blanked out, so that only the joins of the outer
// query are found in it and their positions are valid for the original string.
func maskNestedTables(tables string) string {
	var (
		masked = []byte(tables)
		depth  int
		fill   = func(from, to int, c byte) {
			for i := from; i < to; i++ {
				masked[i] = c
			}
		}
	)
	for i := 0; i < len(tables); i++ {
		var (
			c   = tables[i]
			end = -1
		)
		switch {
		case c == '\'' || c == '"' || c == '`':
			// A quoted name is still a name of the join clause: keep it as one word.
			if end = strings.IndexByte(tables[i+1:], c); end == -1 {
				end = len(tables)
			} else {
				end += i + 2
			}
			fill(i, end, 'x')
			i = end - 1
		case strings.HasPrefix(tables[i:], "/*"):
			if end = strings.Index(tables[i+2:], "*/"); end == -1 {
				end = len(tables)
			} else {
				end += i + 4
			}
			fill(i, end, ' ')
			i = end - 1
		case strings.HasPrefix(tables[i:], "--"):
			if end = strings.IndexByte(tables[i:], '\n'); end == -1 {
				end = len(tables)
			} else {
				end += i
			}
			fill(i, end, ' ')
			i = end - 1
		case c == '(':
			if depth > 0 {
				masked[i] = 'x'
			}
			depth++
		case c == ')' && depth > 0:
			depth--
			if depth > 0 {
				masked[i] = 'x'
			}
		case depth > 0:
			masked[i] = 'x'
		}
	}
	return string(masked)
}

// getDeleteCondition builds the soft delete condition of the tables of the Model. If
// leftJoinConditionInOn is true, the condition of each LEFT JOIN table whose ON condition is
// wrapped by one parenthesis group is appended to the ON condition in the returned table
// expression instead of the returned WHERE condition.
func (m *softTimeMaintainer) getDeleteCondition(
	ctx context.Context, leftJoinConditionInOn bool,
) (whereCondition string, tableExpression string) {
	var tables = m.tables
	tableExpression = tables
	if m.unscoped {
		return "", tableExpression
	}
	conditionArray := garray.NewStrArray()
	if gstr.Contains(tables, " JOIN ") {
		// Only the joins of the outer query are looked up: the tables of a join inside a sub query
		// are out of scope here, and a join inside a comment does not exist.
		masked := maskNestedTables(tables)
		// Base table.
		if loc := softDeletingBaseTablePattern.FindStringSubmatchIndex(masked); loc != nil {
			conditionArray.Append(m.getConditionOfTableStringForSoftDeleting(ctx, tables[loc[2]:loc[3]]))
		}
		// Multiple joined tables, exclude the sub query sql which contains char '(' and ')'.
		var (
			builder strings.Builder
			last    int
			changed bool
		)
		for _, loc := range softDeletingJoinPrefixPattern.FindAllStringSubmatchIndex(masked, -1) {
			var (
				prefix = tables[loc[0]:loc[1]]
				table  = tables[loc[4]:loc[5]]
			)
			condition := m.getConditionOfTableStringForSoftDeleting(ctx, table)
			if condition == "" {
				continue
			}
			// A LEFT JOIN keeps the rows of the main table without a matching joined row, so
			// its condition belongs to the ON clause. Both the soft delete condition and the
			// original condition keep their own parenthesis groups, so an OR branch of the
			// original condition cannot bypass the soft delete condition. Without an ON
			// condition wrapped by one parenthesis group it stays in WHERE.
			if leftJoinConditionInOn && loc[2] != -1 && loc[6] != -1 &&
				strings.HasPrefix(tables[loc[2]:loc[3]], string(joinOperatorLeft)) &&
				isWrappedOnCondition(tables, loc[1]-1) {
				builder.WriteString(tables[last:loc[0]])
				builder.WriteString(prefix + condition + ")" + sqlAnd + "(")
				last = loc[1]
				changed = true
				continue
			}
			conditionArray.Append(condition)
		}
		// Use the builder output only if a JOIN clause is rewritten, otherwise keep the original.
		if changed {
			builder.WriteString(tables[last:])
			tableExpression = builder.String()
		}
		// The tables have joins, so there is no other base table or single table to check.
		conditionArray.FilterEmpty()
		return conditionArray.Join(sqlAnd), tableExpression
	}
	if gstr.Contains(tables, ",") {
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
