// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// MySQL/MariaDB/TiDB SQL DDL parser implementation for gendao SQL file mode.

package gendao

import (
	"fmt"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
)

// MySQLParser implements SQLParser for MySQL/MariaDB/TiDB DDL.
type MySQLParser struct{}

// ParseCreateTable parses a single MySQL CREATE TABLE statement.
func (p *MySQLParser) ParseCreateTable(stmt string) (string, map[string]*gdb.TableField, error) {
	header, body, _, ok := extractCreateTableParts(stmt, true)
	if !ok {
		return "", nil, nil
	}

	tableName := extractTableName(header)
	if tableName == "" {
		return "", nil, fmt.Errorf("cannot extract table name from: %s", header)
	}

	var (
		columnDefs = splitColumnsWithOptions(body, true)
		fields     = make(map[string]*gdb.TableField)
		pkColumns  = findPrimaryKeysFromConstraints(columnDefs)
		fieldIndex = 0
	)
	for _, def := range columnDefs {
		def = strings.TrimSpace(def)
		if def == "" {
			continue
		}
		firstWord := strings.ToUpper(strings.Fields(def)[0])
		if isConstraintKeyword(firstWord) {
			continue
		}

		field, err := p.parseColumnDef(def, fieldIndex)
		if err != nil {
			continue
		}
		if field != nil {
			fields[field.Name] = field
			fieldIndex++
		}
	}

	for _, pkCol := range pkColumns {
		if f, ok := fields[pkCol]; ok {
			f.Key = sqlFieldKeyPrimary
		}
	}

	return tableName, fields, nil
}

// ParseAlterTable parses MySQL ALTER TABLE statements.
func (p *MySQLParser) ParseAlterTable(stmt string, tables map[string]map[string]*gdb.TableField) error {
	return parseAlterTableCommonWithOptions(stmt, tables, p.parseColumnDef, true)
}

// ParseComment handles MySQL-style comments (inline COMMENT keyword is handled in parseColumnDef).
func (*MySQLParser) ParseComment(_ string, _ map[string]map[string]*gdb.TableField) {
	// MySQL uses inline COMMENT 'xxx' in column definitions,
	// which is already handled by parseColumnDef. No separate COMMENT ON statement.
}

// parseColumnDef parses a single MySQL column definition string into a TableField.
// It extracts the column name, data type (including UNSIGNED modifier), and delegates
// attribute parsing (NULL, DEFAULT, PRIMARY KEY, COMMENT, etc.) to parseColumnAttributes.
func (p *MySQLParser) parseColumnDef(def string, index int) (*gdb.TableField, error) {
	tokens := tokenizeColumnDef(def, true)
	if len(tokens) < 2 {
		return nil, fmt.Errorf("invalid column definition: %s", def)
	}

	field := &gdb.TableField{
		Index: index,
		Name:  unquoteIdentifier(tokens[0]),
		Null:  true,
	}

	typeStr := tokens[1]
	rest := ""
	if len(tokens) > 2 {
		rest = strings.Join(tokens[2:], " ")
	}

	// Check if rest starts with '(' meaning the type params are in rest.
	if !strings.Contains(typeStr, "(") && strings.HasPrefix(strings.TrimSpace(rest), "(") {
		endParen := strings.Index(rest, ")")
		if endParen >= 0 {
			typeStr += rest[:endParen+1]
			rest = strings.TrimSpace(rest[endParen+1:])
		}
	}

	field.Type = typeStr

	// Handle UNSIGNED modifier.
	upperRest := strings.ToUpper(rest)
	if strings.HasPrefix(upperRest, "UNSIGNED") {
		field.Type += " unsigned"
		rest = strings.TrimSpace(rest[len("UNSIGNED"):])
	}

	p.parseColumnAttributes(field, rest)

	return field, nil
}

// parseColumnAttributes parses MySQL column constraint keywords from the attribute string
// following the column type. It handles NOT NULL, NULL, PRIMARY KEY, UNIQUE, AUTO_INCREMENT,
// DEFAULT, COMMENT, and ON UPDATE clauses.
func (*MySQLParser) parseColumnAttributes(field *gdb.TableField, attrs string) {
	words := tokenizeColumnDef(attrs, true)
	upperWords := make([]string, len(words))
	for i, w := range words {
		upperWords[i] = strings.ToUpper(w)
	}

	for i := 0; i < len(upperWords); i++ {
		switch upperWords[i] {
		case "NOT":
			if i+1 < len(upperWords) && upperWords[i+1] == "NULL" {
				field.Null = false
				i++
			}
		case "NULL":
			field.Null = true
		case "PRIMARY":
			if i+1 < len(upperWords) && upperWords[i+1] == "KEY" {
				field.Key = sqlFieldKeyPrimary
				i++
			}
		case "UNIQUE":
			if field.Key == "" {
				field.Key = sqlFieldKeyUnique
			}
			if i+1 < len(upperWords) && upperWords[i+1] == "KEY" {
				i++
			}
		case "KEY":
			if field.Key == "" {
				field.Key = sqlFieldKeyMultiple
			}
		case "AUTO_INCREMENT":
			field.Extra = sqlFieldExtraAutoIncrement
		case "DEFAULT":
			if i+1 < len(words) {
				defaultVal, _ := extractDefaultValueWithOptions("DEFAULT "+words[i+1], true)
				field.Default = defaultVal
				i++
			}
		case "COMMENT":
			if i+1 < len(words) {
				if val, _, ok := extractSingleQuotedString(words[i+1], true); ok {
					field.Comment = val
				} else {
					field.Comment = words[i+1]
				}
				i++
			}
		case "ON":
			if i+1 < len(upperWords) && upperWords[i+1] == "UPDATE" {
				if i+2 < len(upperWords) {
					if field.Extra != "" {
						field.Extra += ", "
					}
					field.Extra += "on update " + strings.ToLower(words[i+2])
					i += 2
				}
			}
		}
	}
}
