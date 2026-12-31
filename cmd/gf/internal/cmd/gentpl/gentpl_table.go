// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file defines the table and field metadata exposed to templates,
// including table name filtering and local go type mapping.

package gentpl

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/text/gstr"
)

// TableField is the field metadata used in templates.
type TableField struct {
	gdb.TableField
	// LocalType is the mapped go type name of the field.
	LocalType string
	// Tag is the complete struct tag literal of the field, e.g. `json:"id" orm:"id"`.
	Tag string
}

// TableFields is the slice type of TableField.
type TableFields []*TableField

// NameCaseCamel returns the field name in upper camel case.
func (f *TableField) NameCaseCamel() string {
	return formatTplName(f.Name, false)
}

// IsPrimaryKey checks and returns whether the field is a primary key field.
func (f *TableField) IsPrimaryKey() bool {
	return strings.EqualFold(f.Key, "PRI")
}

// Table is the table metadata used in templates.
type Table struct {
	// Name is the raw table name in database.
	Name string
	// Group is the database configuration group name.
	Group string
	// ImportPrefix is the import path of the output directory.
	ImportPrefix string
	// Fields are the table fields sorted by their column index in ascending order.
	Fields TableFields
	// Imports are the additional go imports required by the mapped field types.
	Imports []string
	// Sharding reports whether the table is generated from a sharding table group.
	Sharding bool
	// ShardingPrefix is the table name prefix of the sharding table group.
	ShardingPrefix string
}

// Tables is the slice type of Table.
type Tables []*Table

// NameCaseCamel returns the table name in upper camel case.
func (t *Table) NameCaseCamel() string {
	return formatTplName(t.Name, false)
}

// NameCaseCamelLower returns the table name in lower camel case.
func (t *Table) NameCaseCamelLower() string {
	return formatTplName(t.Name, true)
}

// PrimaryKeyFields returns the primary key fields of the table.
func (t *Table) PrimaryKeyFields() TableFields {
	fields := make(TableFields, 0, len(t.Fields))
	for _, field := range t.Fields {
		if field.IsPrimaryKey() {
			fields = append(fields, field)
		}
	}
	return fields
}

// loadTplTables loads table metadata of all matched tables.
func loadTplTables(ctx context.Context, db gdb.DB, in CGenTplInput, importPrefix string) (Tables, error) {
	tableNames, err := db.Tables(ctx)
	if err != nil {
		return nil, err
	}
	tableNames = filterTplTableNames(tableNames, in.Tables, in.TablesEx)
	if len(tableNames) == 0 {
		return nil, gerror.New(`no tables matched`)
	}
	tableGroups, err := groupTplShardingTables(tableNames, in.ShardingPattern)
	if err != nil {
		return nil, err
	}
	tables := make(Tables, 0, len(tableGroups))
	for _, group := range tableGroups {
		table, err := newTplTable(ctx, db, group.tableName, in.Group, importPrefix)
		if err != nil {
			return nil, err
		}
		table.Name = group.name
		table.Sharding = group.sharding
		table.ShardingPrefix = group.shardingPrefix
		tables = append(tables, table)
	}
	return tables, nil
}

// tplTableGroup is the logical table generation unit, sharding tables with the
// same logical name are merged into a single group.
type tplTableGroup struct {
	tableName      string
	name           string
	sharding       bool
	shardingPrefix string
}

// tplShardingPattern is a compiled sharding pattern.
type tplShardingPattern struct {
	pattern string
	name    string
	regex   *regexp.Regexp
}

// groupTplShardingTables groups tables matched by the sharding patterns into
// logical tables, matching patterns with longer length in priority.
func groupTplShardingTables(tableNames, shardingPatterns []string) ([]tplTableGroup, error) {
	patterns, err := parseTplShardingPatterns(shardingPatterns)
	if err != nil {
		return nil, err
	}
	var (
		groups = make([]tplTableGroup, 0, len(tableNames))
		seen   = make(map[string]struct{})
	)
	for _, tableName := range tableNames {
		var (
			group = tplTableGroup{tableName: tableName, name: tableName}
			skip  bool
		)
		for _, pattern := range patterns {
			if !pattern.regex.MatchString(tableName) {
				continue
			}
			if _, ok := seen[pattern.name]; ok {
				skip = true
				break
			}
			seen[pattern.name] = struct{}{}
			group.name = pattern.name
			group.sharding = true
			group.shardingPrefix = pattern.name + "_"
			break
		}
		if skip {
			continue
		}
		groups = append(groups, group)
	}
	return groups, nil
}

// parseTplShardingPatterns compiles sharding patterns, in which '?' matches
// any non-empty table name suffix or segment.
func parseTplShardingPatterns(shardingPatterns []string) ([]tplShardingPattern, error) {
	patterns := make([]tplShardingPattern, 0, len(shardingPatterns))
	for _, pattern := range shardingPatterns {
		pattern = strings.TrimSpace(pattern)
		if pattern == "" {
			continue
		}
		name := strings.Trim(strings.ReplaceAll(pattern, "?", ""), "_.-")
		if name == "" {
			return nil, gerror.Newf(`invalid sharding pattern "%s": empty table name`, pattern)
		}
		regPattern := strings.ReplaceAll(regexp.QuoteMeta(pattern), `\?`, `.+`)
		reg, err := regexp.Compile(`^` + regPattern + `$`)
		if err != nil {
			return nil, gerror.Wrapf(err, `invalid sharding pattern "%s"`, pattern)
		}
		patterns = append(patterns, tplShardingPattern{
			pattern: pattern,
			name:    name,
			regex:   reg,
		})
	}
	slices.SortFunc(patterns, func(a, b tplShardingPattern) int {
		return cmp.Compare(len(b.pattern), len(a.pattern))
	})
	return patterns, nil
}

// newTplTable loads and returns the metadata of given table.
func newTplTable(ctx context.Context, db gdb.DB, tableName, group, importPrefix string) (*Table, error) {
	fieldMap, err := db.TableFields(ctx, tableName)
	if err != nil {
		return nil, gerror.Wrapf(err, `fetching fields of table "%s" failed`, tableName)
	}
	var (
		imports = make(map[string]struct{})
		fields  = make(TableFields, 0, len(fieldMap))
		columns = make(map[string]string, len(fieldMap))
	)
	for _, v := range fieldMap {
		localType, importPath, err := tplFieldLocalType(ctx, db, v.Type)
		if err != nil {
			return nil, gerror.Wrapf(err, `checking local type of field "%s.%s" failed`, tableName, v.Name)
		}
		if importPath != "" {
			imports[importPath] = struct{}{}
		}
		field := &TableField{
			TableField: *v,
			LocalType:  localType,
			Tag:        fmt.Sprintf("`json:\"%s\" orm:\"%s\"`", formatTplName(v.Name, true), v.Name),
		}
		// Distinct SQL columns can collapse into one Go identifier.
		name := field.NameCaseCamel()
		if other, exists := columns[name]; exists {
			return nil, gerror.Newf("table %q columns %q and %q both generate field %q", tableName, other, v.Name, name)
		}
		columns[name] = v.Name
		field.Comment = formatTplComment(v.Comment)
		fields = append(fields, field)
	}
	slices.SortFunc(fields, func(a, b *TableField) int {
		return cmp.Compare(a.Index, b.Index)
	})
	table := &Table{
		Name:         tableName,
		Group:        group,
		ImportPrefix: importPrefix,
		Fields:       fields,
		Imports:      make([]string, 0, len(imports)),
	}
	for importPath := range imports {
		table.Imports = append(table.Imports, importPath)
	}
	slices.Sort(table.Imports)
	return table, nil
}

// tplFieldLocalType maps the database field type to the go type name
// and returns the import path required by the mapped type.
func tplFieldLocalType(ctx context.Context, db gdb.DB, fieldType string) (localTypeName, importPath string, err error) {
	localType, err := db.CheckLocalTypeForField(ctx, fieldType, nil)
	if err != nil {
		return "", "", err
	}
	localTypeName = string(localType)
	switch localType {
	case gdb.LocalTypeDate, gdb.LocalTypeTime, gdb.LocalTypeDatetime:
		localTypeName = "*gtime.Time"
		importPath = "github.com/gogf/gf/v2/os/gtime"

	case gdb.LocalTypeInt64Bytes:
		localTypeName = "int64"

	case gdb.LocalTypeUint64Bytes:
		localTypeName = "uint64"

	case gdb.LocalTypeJson, gdb.LocalTypeJsonb:
		localTypeName = "string"

	case gdb.LocalTypeBigInt:
		// gdb converts big integer values to string.
		localTypeName = "string"

	case gdb.LocalTypeUUID:
		localTypeName = "uuid.UUID"
		importPath = "github.com/google/uuid"

	case gdb.LocalTypeUUIDSlice:
		localTypeName = "[]uuid.UUID"
		importPath = "github.com/google/uuid"
	}
	return localTypeName, importPath, nil
}

// filterTplTableNames filters table names by the include and exclude patterns.
func filterTplTableNames(tableNames []string, tables, tablesEx string) []string {
	if tables != "" {
		var (
			patterns = gstr.SplitAndTrim(tables, ",")
			filtered = make([]string, 0, len(tableNames))
		)
		for _, tableName := range tableNames {
			for _, pattern := range patterns {
				if matchTplTablePattern(tableName, pattern) {
					filtered = append(filtered, tableName)
					break
				}
			}
		}
		tableNames = filtered
	}
	if tablesEx != "" {
		var (
			patterns = gstr.SplitAndTrim(tablesEx, ",")
			filtered = make([]string, 0, len(tableNames))
		)
		for _, tableName := range tableNames {
			excluded := false
			for _, pattern := range patterns {
				if matchTplTablePattern(tableName, pattern) {
					excluded = true
					break
				}
			}
			if !excluded {
				filtered = append(filtered, tableName)
			}
		}
		tableNames = filtered
	}
	return tableNames
}

// matchTplTablePattern checks whether the table name matches given pattern,
// in which '*' matches any characters and '?' matches a single character.
func matchTplTablePattern(tableName, pattern string) bool {
	if !strings.ContainsAny(pattern, `*?`) {
		return tableName == pattern
	}
	regPattern := regexp.QuoteMeta(pattern)
	regPattern = strings.ReplaceAll(regPattern, `\*`, `.*`)
	regPattern = strings.ReplaceAll(regPattern, `\?`, `.`)
	matched, err := regexp.MatchString(`^`+regPattern+`$`, tableName)
	return err == nil && matched
}

// formatTplName formats the table or field name to go identifier naming.
func formatTplName(name string, lowerCamel bool) string {
	// Names in databases like oracle and dm are all in upper case.
	if isAllUpperTplName(name) {
		name = strings.ToLower(name)
	}
	if lowerCamel {
		return gstr.CaseCamelLower(name)
	}
	return gstr.CaseCamel(name)
}

// isAllUpperTplName checks whether all letters of the name are upper case.
func isAllUpperTplName(name string) bool {
	for _, b := range name {
		if b >= 'a' && b <= 'z' {
			return false
		}
	}
	return true
}

// formatTplComment formats the comment to one line for go code generation.
func formatTplComment(comment string) string {
	comment = gstr.ReplaceByArray(comment, []string{
		"\n", " ",
		"\r", " ",
	})
	comment = gstr.Replace(comment, `\n`, " ")
	return gstr.Trim(comment)
}
