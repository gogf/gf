// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// Oracle/DM SQL DDL parser implementation for gendao SQL file mode.

package gendao

import (
	"fmt"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
)

// OracleParser implements SQLParser for Oracle/DM DDL.
type OracleParser struct{}

// ParseCreateTable parses a single Oracle CREATE TABLE statement.
func (p *OracleParser) ParseCreateTable(stmt string) (string, map[string]*gdb.TableField, error) {
	header, body, _, ok := extractCreateTableParts(stmt, false)
	if !ok {
		return "", nil, nil
	}

	tableName := extractTableName(header)
	if tableName == "" {
		return "", nil, fmt.Errorf("cannot extract table name from: %s", header)
	}

	var (
		columnDefs = splitColumns(body)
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
		upperPk := strings.ToUpper(pkCol)
		if f, ok := fields[upperPk]; ok {
			f.Key = sqlFieldKeyPrimary
		}
	}

	return tableName, fields, nil
}

// ParseAlterTable parses Oracle ALTER TABLE statements.
func (p *OracleParser) ParseAlterTable(stmt string, tables map[string]map[string]*gdb.TableField) error {
	return parseAlterTableCommon(stmt, tables, p.parseColumnDef)
}

// ParseComment parses COMMENT ON COLUMN [schema.]table.column IS 'comment'.
func (*OracleParser) ParseComment(stmt string, tables map[string]map[string]*gdb.TableField) {
	cleaned := stripLeadingBlockComments(stmt)
	upper := strings.ToUpper(cleaned)
	if !strings.HasPrefix(upper, "COMMENT ON COLUMN") {
		return
	}

	rest := strings.TrimSpace(cleaned[len("COMMENT ON COLUMN"):])
	isIdx := strings.Index(strings.ToUpper(rest), " IS ")
	if isIdx < 0 {
		return
	}
	ref := strings.TrimSpace(rest[:isIdx])
	commentRaw := strings.TrimSpace(rest[isIdx+4:])

	comment := commentRaw
	if val, _, ok := extractSingleQuotedString(commentRaw, false); ok {
		comment = val
	}

	parts := strings.Split(ref, ".")
	var tableName, columnName string
	switch len(parts) {
	case 2:
		tableName = unquoteIdentifier(parts[0])
		columnName = unquoteIdentifier(parts[1])
	case 3:
		tableName = unquoteIdentifier(parts[1])
		columnName = unquoteIdentifier(parts[2])
	default:
		return
	}

	if fields, ok := tables[tableName]; ok {
		if field, ok := fields[columnName]; ok {
			field.Comment = comment
		}
	}
}

// parseColumnDef parses a single Oracle column definition string into a TableField.
// It handles Oracle-specific types including TIMESTAMP WITH TIME ZONE and
// TIMESTAMP WITH LOCAL TIME ZONE.
func (p *OracleParser) parseColumnDef(def string, index int) (*gdb.TableField, error) {
	tokens := tokenizeColumnDef(def, false)
	if len(tokens) < 2 {
		return nil, fmt.Errorf("invalid column definition: %s", def)
	}

	field := &gdb.TableField{
		Index: index,
		Name:  unquoteIdentifier(tokens[0]),
		Null:  true,
	}

	field.Type = tokens[1]

	rest := ""
	if len(tokens) > 2 {
		rest = strings.Join(tokens[2:], " ")
	}

	if !strings.Contains(field.Type, "(") && strings.HasPrefix(strings.TrimSpace(rest), "(") {
		end := strings.Index(rest, ")")
		if end >= 0 {
			field.Type += rest[:end+1]
			rest = strings.TrimSpace(rest[end+1:])
		}
	}

	// Handle TIMESTAMP WITH TIME ZONE / WITH LOCAL TIME ZONE.
	upperType := strings.ToUpper(field.Type)
	upperRest := strings.ToUpper(rest)
	if upperType == "TIMESTAMP" {
		if strings.HasPrefix(upperRest, "WITH LOCAL TIME ZONE") {
			field.Type = "timestamp with local time zone"
			rest = strings.TrimSpace(rest[len("WITH LOCAL TIME ZONE"):])
		} else if strings.HasPrefix(upperRest, "WITH TIME ZONE") {
			field.Type = "timestamp with time zone"
			rest = strings.TrimSpace(rest[len("WITH TIME ZONE"):])
		}
	}

	p.parseColumnAttributes(field, rest)

	return field, nil
}

// parseColumnAttributes parses Oracle column constraint keywords including
// NOT NULL, NULL, PRIMARY KEY, UNIQUE, DEFAULT, and GENERATED ... AS IDENTITY.
func (*OracleParser) parseColumnAttributes(field *gdb.TableField, attrs string) {
	words := tokenizeColumnDef(attrs, false)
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
		case "DEFAULT":
			if i+1 < len(words) {
				defaultVal, _ := extractDefaultValue("DEFAULT " + words[i+1])
				field.Default = defaultVal
				i++
			}
		case "GENERATED":
			rest := strings.Join(upperWords[i:], " ")
			if strings.Contains(rest, "AS IDENTITY") {
				field.Extra = sqlFieldExtraAutoIncrement
				for j := i + 1; j < len(upperWords); j++ {
					if upperWords[j] == "IDENTITY" {
						i = j
						break
					}
				}
			}
		}
	}
}
