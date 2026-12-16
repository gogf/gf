package gbase8s

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
)

const (
	tablesQuery = `SELECT tabname AS table_name FROM systables
WHERE tabid >= 1000 AND owner = USER AND tabtype IN ('T', 'V') ORDER BY tabname`
	catalogIndexParts = `ABS(i.part1), ABS(i.part2), ABS(i.part3), ABS(i.part4),
 ABS(i.part5), ABS(i.part6), ABS(i.part7), ABS(i.part8), ABS(i.part9), ABS(i.part10),
 ABS(i.part11), ABS(i.part12), ABS(i.part13), ABS(i.part14), ABS(i.part15), ABS(i.part16)`
	fieldsQuery = `SELECT c.colname AS column_name, c.coltypename2 AS column_type,
CASE WHEN MOD(c.coltype, 512) >= 256 THEN 'NO' ELSE 'YES' END AS is_nullable,
d.default AS column_default,
CASE WHEN c.colno IN (` + catalogIndexParts + `)
 THEN 'PRI' ELSE '' END AS column_key,
CASE WHEN MOD(c.coltype, 256) IN (6, 18, 53) THEN 'auto_increment' ELSE '' END AS extra,
m.comments AS column_comment
FROM systables t JOIN syscolumnsext c ON c.tabid = t.tabid
LEFT JOIN sysdefaults d ON d.tabid = c.tabid AND d.colno = c.colno AND d.class = 'T'
LEFT JOIN sysconstraints k ON k.tabid = t.tabid AND k.constrtype = 'P'
LEFT JOIN sysindexes i ON i.tabid = k.tabid AND i.idxname = k.idxname
LEFT JOIN syscolcomments m ON m.tabname = t.tabname AND m.colname = c.colname
 AND NOT EXISTS (SELECT 1 FROM systables other WHERE other.tabname = t.tabname AND other.tabid <> t.tabid)
WHERE t.owner = USER AND t.tabname = :1 AND t.tabtype IN ('T', 'V') ORDER BY c.colno`
	mergePrimaryKeyQuery = `SELECT TRIM(t.owner) AS table_owner, c.colname AS column_name
FROM systables t JOIN sysconstraints k ON k.tabid = t.tabid AND k.constrtype = 'P'
JOIN sysindexes i ON i.tabid = k.tabid AND i.idxname = k.idxname
JOIN sysobjstate s ON s.tabid = t.tabid AND s.objtype = 'C' AND s.name = k.constrname AND s.owner = k.owner
JOIN syscolumnsext c ON c.tabid = t.tabid AND c.colno IN (` + catalogIndexParts + `)
WHERE t.owner = USER AND t.tabname = :1 AND t.tabtype = 'T' AND s.state = 'E'`
	generatedKeyFieldsQuery = `SELECT TRIM(t.owner) AS table_owner, c.colname AS column_name,
CASE WHEN c.colno IN (` + catalogIndexParts + `) THEN 1 ELSE 0 END AS is_primary
FROM systables t JOIN syscolumnsext c ON c.tabid = t.tabid
LEFT JOIN sysconstraints k ON k.tabid = t.tabid AND k.constrtype = 'P'
LEFT JOIN sysindexes i ON i.tabid = k.tabid AND i.idxname = k.idxname
WHERE t.owner = USER AND t.tabname = :1 AND t.tabtype = 'T' AND MOD(c.coltype, 256) IN (6,18,53)
AND NOT EXISTS (SELECT 1 FROM systriggers tr WHERE tr.tabid = t.tabid)`
	catalogNullable = "YES"
)

// Tables lists tables and views in the selected database.
func (d *Driver) Tables(ctx context.Context, schema ...string) ([]string, error) {
	name := d.catalogDatabase(schema)
	rows, err := d.queryCatalog(ctx, name, tablesQuery)
	if err != nil {
		return nil, err
	}
	tables := make([]string, 0, len(rows))
	for _, row := range rows {
		tables = append(tables, catalogValue(row, "table_name").String())
	}
	return tables, nil
}

// TableFieldsCacheName validates the database even for cache hits and normalizes equivalent table names.
func (d *Driver) TableFieldsCacheName(ctx context.Context, table, database string) (string, error) {
	if err := d.validateCatalogDatabase(ctx, database); err != nil {
		return "", err
	}
	return catalogFieldTableName(table, database)
}

// catalogFieldTableName gives the canonical name bound in the selected database's catalog.
func catalogFieldTableName(table, database string) (string, error) {
	qualifier, name, err := catalogTableName(table)
	if err != nil {
		return "", err
	}
	if qualifier != "" && qualifier != database {
		return "", gerror.NewCode(gcode.CodeNotSupported, "gbase8s metadata only supports qualification by the selected database, not by owner")
	}
	return strings.ToLower(name), nil
}

// TableFields returns the columns of one table in the selected database.
func (d *Driver) TableFields(ctx context.Context, table string, schema ...string) (map[string]*gdb.TableField, error) {
	database := d.catalogDatabase(schema)
	name, err := catalogFieldTableName(table, database)
	if err != nil {
		return nil, err
	}
	rows, err := d.queryCatalog(ctx, database, fieldsQuery, name)
	if err != nil {
		return nil, err
	}
	fields := make(map[string]*gdb.TableField, len(rows))
	for index, row := range rows {
		field, err := catalogField(row, index)
		if err != nil {
			return nil, err
		}
		if _, exists := fields[field.Name]; exists {
			return nil, gerror.NewCode(gcode.CodeDbOperationError, "gbase8s catalog returned ambiguous column metadata")
		}
		fields[field.Name] = field
	}
	return fields, nil
}

// catalogDatabase selects the database connection for the catalog query.
func (d *Driver) catalogDatabase(schema []string) string {
	if len(schema) > 0 && schema[0] != "" {
		return schema[0]
	}
	return d.GetSchema()
}

// validateCatalogDatabase compares against the database that actually started the transaction.
func (d *Driver) validateCatalogDatabase(ctx context.Context, database string) error {
	if tx := gdb.TXFromCtx(ctx, d.GetGroup()); tx != nil && database != tx.GetDB().GetSchema() {
		return gerror.NewCode(gcode.CodeNotSupported, "gbase8s cannot use a different database inside a transaction")
	}
	return nil
}

// queryCatalog follows GoFrame's transaction routing and selects the requested database otherwise.
func (d *Driver) queryCatalog(ctx context.Context, database, query string, args ...any) (gdb.Result, error) {
	if err := d.validateCatalogDatabase(ctx, database); err != nil {
		return nil, err
	}
	link, err := d.GetLink(ctx, false, database)
	if err != nil {
		return nil, err
	}
	return d.DoQuery(ctx, link, query, args...)
}

// catalogValue tolerates ASCII alias case folding by the native client.
func catalogValue(row gdb.Record, key string) gdb.Value {
	if value, ok := row[key]; ok {
		return value
	}
	return row[strings.ToUpper(key)]
}

// catalogField maps a catalog row to the dense index expected by GoFrame inserts.
func catalogField(row gdb.Record, index int) (*gdb.TableField, error) {
	name := catalogValue(row, "column_name").String()
	typ := catalogValue(row, "column_type").String()
	if name == "" || typ == "" {
		return nil, gerror.NewCode(gcode.CodeDbOperationError, "gbase8s column catalog returned incomplete metadata")
	}
	return &gdb.TableField{
		Index: index, Name: name, Type: typ,
		Null:    strings.EqualFold(catalogValue(row, "is_nullable").String(), catalogNullable),
		Key:     catalogValue(row, "column_key").String(),
		Extra:   catalogValue(row, "extra").String(),
		Default: catalogValue(row, "column_default").Val(),
		Comment: catalogValue(row, "column_comment").String(),
	}, nil
}

// catalogTableName parses [database.]table; a quoted dot is not a qualifier.
func catalogTableName(table string) (qualifier, name string, err error) {
	first, rest, ok := catalogIdentifier(table)
	if ok && rest == "" {
		return "", first, nil
	}
	if ok && strings.HasPrefix(rest, ".") {
		second, trailing, ok := catalogIdentifier(rest[1:])
		if ok && trailing == "" {
			return first, second, nil
		}
	}
	return "", "", gerror.NewCode(gcode.CodeInvalidParameter, "gbase8s metadata requires a table name or a database-qualified table name")
}

// catalogIdentifier consumes one identifier component and returns the unconsumed suffix.
func catalogIdentifier(text string) (name, rest string, ok bool) {
	if text == "" {
		return "", "", false
	}
	if text[0] == '`' || text[0] == '"' {
		end, err := quotedOrCommentEnd(text, 0)
		if err != nil || end <= 2 {
			return "", "", false
		}
		quote := text[:1]
		return strings.ReplaceAll(text[1:end-1], quote+quote, quote), text[end:], true
	}
	var end int
	for end < len(text) && bindWord(text[end]) {
		end++
	}
	return text[:end], text[end:], end > 0
}

// GetTableNameForFields preserves qualification and identifier delimiters for metadata lookup.
func (d *Driver) GetTableNameForFields(table string) string {
	table = strings.TrimSpace(table)
	_, rest, ok := catalogIdentifier(table)
	if !ok {
		return d.Core.GetTableNameForFields(table)
	}
	if strings.HasPrefix(rest, ".") {
		if _, suffix, ok := catalogIdentifier(rest[1:]); ok {
			rest = suffix
		}
	}
	return table[:len(table)-len(rest)]
}
