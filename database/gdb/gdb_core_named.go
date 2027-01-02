// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file binds sqlx-style named parameters to positional arguments and dispatches raw SQL.

package gdb

import (
	"context"
	"database/sql"
	"reflect"
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/text/gstr"
)

const (
	// sqlxParamTag is the struct field tag used by sqlx-style column mappings.
	sqlxParamTag = "db"
)

// sqlScanState describes lexical sections skipped when extracting named parameters.
type sqlScanState uint8

const (
	// sqlScanNormal is ordinary SQL outside quotes, identifiers and comments.
	sqlScanNormal sqlScanState = iota
	// sqlScanSingleQuote is inside a single-quoted string literal.
	sqlScanSingleQuote
	// sqlScanDoubleQuote is inside a double-quoted string or identifier.
	sqlScanDoubleQuote
	// sqlScanBacktick is inside a backtick-quoted identifier.
	sqlScanBacktick
	// sqlScanLineComment is inside a `--` line comment.
	sqlScanLineComment
	// sqlScanBlockComment is inside a slash-star block comment.
	sqlScanBlockComment
)

// NamedQuery executes a SQL query using named parameters bound from params.
// Supported params types are maps with string keys and structs (utilizing db, orm,
// snake_case and field name keys in that priority). Repeated placeholders reuse the
// same parameter value each time it appears.
func (c *Core) NamedQuery(ctx context.Context, sql string, params any) (Result, error) {
	boundSQL, args, err := bindNamedSQL(sql, params)
	if err != nil {
		return nil, err
	}
	return c.db.DoQuery(ctx, nil, boundSQL, args...)
}

// NamedExec executes a non-row-returning SQL statement (such as INSERT, UPDATE or DELETE)
// using named parameters bound from params, returning sql.Result from the underlying driver.
func (c *Core) NamedExec(ctx context.Context, sql string, params any) (sql.Result, error) {
	boundSQL, args, err := bindNamedSQL(sql, params)
	if err != nil {
		return nil, err
	}
	return c.db.DoExec(ctx, nil, boundSQL, args...)
}

// NamedQuery executes a SQL query within this transaction using named parameters bound from params.
func (tx *TXCore) NamedQuery(sql string, params any) (Result, error) {
	boundSQL, args, err := bindNamedSQL(sql, params)
	if err != nil {
		return nil, err
	}
	return tx.Query(boundSQL, args...)
}

// NamedExec executes a non-row-returning SQL statement within this transaction
// using named parameters bound from params.
func (tx *TXCore) NamedExec(sql string, params any) (sql.Result, error) {
	boundSQL, args, err := bindNamedSQL(sql, params)
	if err != nil {
		return nil, err
	}
	return tx.Exec(boundSQL, args...)
}

// bindNamedSQL converts :name placeholders (outside SQL strings, quoted identifiers
// and comments, preserving PostgreSQL :: casts) to ? placeholders and collects the
// parameter values in placeholder order.
func bindNamedSQL(rawSQL string, params any) (string, []any, error) {
	positionalSQL, names := parseNamedParamsSQL(rawSQL)
	if len(names) == 0 {
		return rawSQL, nil, nil
	}
	values, err := namedParameterValues(params)
	if err != nil {
		return "", nil, err
	}
	args := make([]any, 0, len(names))
	for _, name := range names {
		value, ok := values[name]
		if !ok {
			return "", nil, gerror.NewCodef(
				gcode.CodeMissingParameter,
				"missing value for named parameter %q",
				name,
			)
		}
		args = append(args, value)
	}
	return positionalSQL, args, nil
}

// parseNamedParamsSQL scans rawSQL and returns SQL with named placeholders replaced
// by ? and the ordered list of referenced parameter names.
func parseNamedParamsSQL(rawSQL string) (string, []string) {
	var (
		builder strings.Builder
		state   = sqlScanNormal
		names   []string
	)
	for i := 0; i < len(rawSQL); i++ {
		selector := rawSQL[i]
		switch state {
		case sqlScanSingleQuote:
			builder.WriteByte(selector)
			if selector == '\'' && isSQLEscapedByte(rawSQL, i) {
				continue
			}
			if escapedSQLQuote(rawSQL, i, selector) {
				i++
				builder.WriteByte(rawSQL[i])
				continue
			}
			if selector == '\'' {
				state = sqlScanNormal
			}

		case sqlScanDoubleQuote:
			builder.WriteByte(selector)
			if escapedSQLQuote(rawSQL, i, selector) {
				i++
				builder.WriteByte(rawSQL[i])
				continue
			}
			if selector == '"' {
				state = sqlScanNormal
			}

		case sqlScanBacktick:
			builder.WriteByte(selector)
			if escapedSQLQuote(rawSQL, i, selector) {
				i++
				builder.WriteByte(rawSQL[i])
				continue
			}
			if selector == '`' {
				state = sqlScanNormal
			}

		case sqlScanLineComment:
			builder.WriteByte(selector)
			if selector == '\n' {
				state = sqlScanNormal
			}

		case sqlScanBlockComment:
			builder.WriteByte(selector)
			if selector == '*' && i+1 < len(rawSQL) && rawSQL[i+1] == '/' {
				i++
				builder.WriteByte(rawSQL[i])
				state = sqlScanNormal
			}

		default:
			switch selector {
			case '\'':
				builder.WriteByte(selector)
				state = sqlScanSingleQuote
			case '"':
				builder.WriteByte(selector)
				state = sqlScanDoubleQuote
			case '`':
				builder.WriteByte(selector)
				state = sqlScanBacktick
			case '-':
				if i+1 < len(rawSQL) && rawSQL[i+1] == '-' {
					builder.WriteString(rawSQL[i : i+2])
					i++
					state = sqlScanLineComment
					continue
				}
				builder.WriteByte(selector)
			case '/':
				if i+1 < len(rawSQL) && rawSQL[i+1] == '*' {
					builder.WriteString(rawSQL[i : i+2])
					i++
					state = sqlScanBlockComment
					continue
				}
				builder.WriteByte(selector)
			case ':':
				if i+1 < len(rawSQL) && rawSQL[i+1] == ':' {
					builder.WriteString("::")
					i++
					continue
				}
				if i+1 < len(rawSQL) && isNamedPlaceholderStart(rawSQL[i+1]) {
					end := i + 2
					for end < len(rawSQL) && isNamedPlaceholderPart(rawSQL[end]) {
						end++
					}
					names = append(names, rawSQL[i+1:end])
					builder.WriteByte('?')
					i = end - 1
					continue
				}
				builder.WriteByte(selector)
			default:
				builder.WriteByte(selector)
			}
		}
	}
	return builder.String(), names
}

// escapedSQLQuote reports whether rawSQL[i] is the first character of a doubled
// quote escape used inside the given delimited state.
func escapedSQLQuote(rawSQL string, i int, delimiter byte) bool {
	return (delimiter == '\'' || delimiter == '"' || delimiter == '`') &&
		rawSQL[i] == delimiter && i+1 < len(rawSQL) && rawSQL[i+1] == delimiter
}

// isSQLEscapedByte reports whether the byte at index i is preceded by an odd number
// of backslashes (e.g. MySQL text encoding \' sequences).
func isSQLEscapedByte(rawSQL string, i int) bool {
	backslashes := 0
	for j := i - 1; j >= 0 && rawSQL[j] == '\\'; j-- {
		backslashes++
	}
	return backslashes%2 != 0
}

// isNamedPlaceholderStart reports whether ch can begin a named placeholder name.
func isNamedPlaceholderStart(ch byte) bool {
	return ch == '_' || (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z')
}

// isNamedPlaceholderPart reports whether ch is valid inside a named placeholder name.
func isNamedPlaceholderPart(ch byte) bool {
	return isNamedPlaceholderStart(ch) || (ch >= '0' && ch <= '9')
}

// namedParameterValues extracts parameter key-value pairs from a struct or string-keyed map.
func namedParameterValues(params any) (map[string]any, error) {
	if params == nil {
		return nil, gerror.NewCode(gcode.CodeInvalidParameter, "named parameters must be a map or struct, got nil")
	}
	value := reflect.ValueOf(params)
	for value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return nil, gerror.NewCode(gcode.CodeInvalidParameter, "named parameters must not be a nil pointer")
		}
		value = value.Elem()
	}
	result := make(map[string]any)
	switch value.Kind() {
	case reflect.Map:
		iter := value.MapRange()
		for iter.Next() {
			key := iter.Key()
			if key.Kind() != reflect.String {
				return nil, gerror.NewCodef(
					gcode.CodeInvalidParameter,
					"named parameters map key type must be string, got %s",
					key.Kind(),
				)
			}
			result[key.String()] = iter.Value().Interface()
		}
		return result, nil
	case reflect.Struct:
		collectNamedStructFields(value, result)
		return result, nil
	default:
		return nil, gerror.NewCodef(
			gcode.CodeInvalidParameter,
			"named parameters must be a map or struct, got %s",
			value.Kind(),
		)
	}
}

// collectNamedStructFields collects struct fields in breadth-first embedded order
// so fields closer to the outer struct take precedence over fields from nested
// anonymous embeddings. First written key aliases win deterministically.
func collectNamedStructFields(value reflect.Value, fields map[string]any) {
	queue := []reflect.Value{value}
	for head := 0; head < len(queue); head++ {
		current := queue[head]
		typ := current.Type()

		// Pass 1: direct non-anonymous fields on this embedded level.
		for i := 0; i < typ.NumField(); i++ {
			field := typ.Field(i)
			if field.Anonymous || !field.IsExported() {
				continue
			}
			rawDBTag := field.Tag.Get(sqlxParamTag)
			rawOrmTag := field.Tag.Get(OrmTagForStruct)
			if isIgnoredStructFieldTag(rawDBTag, rawOrmTag) {
				continue
			}
			addNamedStructFieldAliases(fields, field, current.Field(i))
		}

		// Pass 2: anonymous fields (either tag overrides or embedded structs queued for next levels).
		for i := 0; i < typ.NumField(); i++ {
			field := typ.Field(i)
			if !field.Anonymous {
				continue
			}
			rawDBTag := field.Tag.Get(sqlxParamTag)
			rawOrmTag := field.Tag.Get(OrmTagForStruct)
			if isIgnoredStructFieldTag(rawDBTag, rawOrmTag) {
				continue
			}
			dbAlias := cleanNamedParamTag(rawDBTag)
			ormAlias := cleanNamedParamTag(rawOrmTag)
			fieldValue := current.Field(i)
			if dbAlias != "" || ormAlias != "" {
				if field.IsExported() {
					addNamedFieldValue(fields, dbAlias, fieldValue)
					addNamedFieldValue(fields, ormAlias, fieldValue)
				}
				continue
			}
			embedded := fieldValue
			for embedded.Kind() == reflect.Pointer {
				if embedded.IsNil() {
					embedded = reflect.Value{}
					break
				}
				embedded = embedded.Elem()
			}
			if !embedded.IsValid() {
				continue
			}
			if embedded.Kind() == reflect.Struct {
				queue = append(queue, embedded)
				continue
			}
			if field.IsExported() {
				addNamedStructFieldAliases(fields, field, fieldValue)
			}
		}
	}
}

// addNamedStructFieldAliases writes standard tag, snake_case and field name aliases
// for an exported struct field value.
func addNamedStructFieldAliases(fields map[string]any, field reflect.StructField, value reflect.Value) {
	addNamedFieldValue(fields, cleanNamedParamTag(field.Tag.Get(sqlxParamTag)), value)
	addNamedFieldValue(fields, cleanNamedParamTag(field.Tag.Get(OrmTagForStruct)), value)
	addNamedFieldValue(fields, gstr.CaseSnakeFirstUpper(field.Name), value)
	addNamedFieldValue(fields, field.Name, value)
}

// isIgnoredStructFieldTag reports whether db/orm tags mark the field to be ignored:
// a dash in the db tag always ignores, or a dash in the orm tag when db tag is absent.
func isIgnoredStructFieldTag(rawDBTag, rawOrmTag string) bool {
	return isDashStructTag(rawDBTag) || (rawDBTag == "" && isDashStructTag(rawOrmTag))
}

// isDashStructTag reports whether the first comma-separated tag part equals "-".
func isDashStructTag(tag string) bool {
	head, _, _ := strings.Cut(tag, ",")
	return strings.TrimSpace(head) == "-"
}

// cleanNamedParamTag strips comma options from struct tag values and discards
// ignored ("-") or metadata ("key:value") tag values.
func cleanNamedParamTag(tag string) string {
	name, _, _ := strings.Cut(tag, ",")
	name = strings.TrimSpace(name)
	if isDashStructTag(tag) || strings.Contains(name, ":") {
		return ""
	}
	return name
}

// addNamedFieldValue adds field value to fields if the alias is non-empty and not
// already populated by a higher-priority mapping.
func addNamedFieldValue(fields map[string]any, alias string, value reflect.Value) {
	if alias == "" {
		return
	}
	if _, exists := fields[alias]; !exists {
		fields[alias] = value.Interface()
	}
}
