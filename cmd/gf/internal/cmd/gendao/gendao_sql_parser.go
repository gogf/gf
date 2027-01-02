// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// Common SQL DDL parser orchestration, statement splitting, and shared ALTER/DROP/RENAME helpers.

package gendao

import (
	"cmp"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gfile"

	"github.com/gogf/gf/cmd/gf/v2/internal/utility/mlog"
)

// SQLDialect defines supported SQL dialect types.
type SQLDialect string

const (
	SQLDialectMySQL  SQLDialect = "mysql"  // MySQL / MariaDB / TiDB dialect.
	SQLDialectPgSQL  SQLDialect = "pgsql"  // PostgreSQL dialect.
	SQLDialectMSSQL  SQLDialect = "mssql"  // SQL Server (T-SQL) dialect.
	SQLDialectOracle SQLDialect = "oracle" // Oracle / DM dialect.
	SQLDialectSQLite SQLDialect = "sqlite" // SQLite dialect.
)

// SQLStatementType identifies the type of a DDL statement.
type SQLStatementType int

const (
	SQLStatementUnknown     SQLStatementType = iota // Unrecognized or non-DDL statement (e.g., DML).
	SQLStatementCreateTable                         // CREATE TABLE statement.
	SQLStatementAlterTable                          // ALTER TABLE statement.
	SQLStatementDropTable                           // DROP TABLE statement.
	SQLStatementRenameTable                         // RENAME TABLE / ALTER TABLE ... RENAME TO statement.
	SQLStatementComment                             // COMMENT ON COLUMN / sp_addextendedproperty statement.
)

// sqlStatementKeyword defines leading DDL statement keywords used for classification.
type sqlStatementKeyword string

const (
	sqlKeywordCreate  sqlStatementKeyword = "CREATE"
	sqlKeywordAlter   sqlStatementKeyword = "ALTER"
	sqlKeywordDrop    sqlStatementKeyword = "DROP"
	sqlKeywordRename  sqlStatementKeyword = "RENAME"
	sqlKeywordComment sqlStatementKeyword = "COMMENT"
	sqlKeywordExec    sqlStatementKeyword = "EXEC"
	sqlKeywordExecute sqlStatementKeyword = "EXECUTE"
)

// sqlAlterAction defines recognized ALTER TABLE sub-action keywords.
type sqlAlterAction string

const (
	sqlAlterActionAdd    sqlAlterAction = "ADD"
	sqlAlterActionDrop   sqlAlterAction = "DROP"
	sqlAlterActionModify sqlAlterAction = "MODIFY"
	sqlAlterActionChange sqlAlterAction = "CHANGE"
	sqlAlterActionAlter  sqlAlterAction = "ALTER"
	sqlAlterActionRename sqlAlterAction = "RENAME"
)

const (
	// TableField.Key values produced by SQL DDL parsers.
	sqlFieldKeyPrimary  = "PRI"
	sqlFieldKeyUnique   = "UNI"
	sqlFieldKeyMultiple = "MUL"

	// TableField.Extra value for auto-increment/identity/serial columns.
	sqlFieldExtraAutoIncrement = "auto_increment"

	// Common SQL keywords used across DDL parsing helpers.
	sqlKeywordTable  = "TABLE"
	sqlKeywordColumn = "COLUMN"
	sqlKeywordIf     = "IF"
	sqlKeywordNot    = "NOT"
	sqlKeywordExists = "EXISTS"
	sqlKeywordOnly   = "ONLY"
	sqlKeywordTo     = "TO"
	sqlKeywordAs     = "AS"
	sqlKeywordOn     = "ON"
)

// SQLParser is the interface for parsing SQL DDL files into table field definitions.
// Each parser must implement CREATE TABLE parsing. ALTER TABLE, DROP TABLE, and
// comment handling are optional and can be delegated to the common layer.
type SQLParser interface {
	// ParseCreateTable parses a single CREATE TABLE statement and returns table name and fields.
	ParseCreateTable(stmt string) (tableName string, fields map[string]*gdb.TableField, err error)

	// ParseAlterTable parses a single ALTER TABLE statement and applies changes to existing tables.
	ParseAlterTable(stmt string, tables map[string]map[string]*gdb.TableField) error

	// ParseComment parses a comment statement (COMMENT ON COLUMN / sp_addextendedproperty)
	// and applies the comment to the corresponding field.
	ParseComment(stmt string, tables map[string]map[string]*gdb.TableField)
}

// GetSQLParser returns the appropriate SQL parser for the given dialect.
func GetSQLParser(dialect SQLDialect) SQLParser {
	switch dialect {
	case SQLDialectMySQL:
		return &MySQLParser{}
	case SQLDialectPgSQL:
		return &PgSQLParser{}
	case SQLDialectMSSQL:
		return &MSSQLParser{}
	case SQLDialectOracle:
		return &OracleParser{}
	case SQLDialectSQLite:
		return &SQLiteParser{}
	default:
		return nil
	}
}

// ParseSQLFilesFromDir parses all .sql files from the given directory using the specified
// dialect parser. Files are processed in sorted order (by filename) to ensure correct
// incremental migration order: CREATE TABLE first, then ALTER TABLE modifications.
func ParseSQLFilesFromDir(sqlDir string, dialect SQLDialect) (
	tableNames []string,
	tableFieldsMap map[string]map[string]*gdb.TableField,
) {
	parser := GetSQLParser(dialect)
	if parser == nil {
		mlog.Fatalf(`unsupported SQL dialect "%s"`, dialect)
	}

	sqlFiles, err := gfile.ScanDirFile(sqlDir, "*.sql", true)
	if err != nil {
		mlog.Fatalf(`scanning SQL directory "%s" failed: %+v`, sqlDir, err)
	}
	if len(sqlFiles) == 0 {
		mlog.Fatalf(`no .sql files found in directory "%s"`, sqlDir)
	}

	// Sort files by name to ensure deterministic migration order.
	// This supports naming conventions like:
	//   V001_create_tables.sql, V002_add_columns.sql, V003_modify_columns.sql
	//   001_init.sql, 002_alter.sql
	//   2024-01-01_create.sql, 2024-01-15_alter.sql
	slices.Sort(sqlFiles)

	tableFieldsMap = make(map[string]map[string]*gdb.TableField)

	for _, sqlFile := range sqlFiles {
		if err = processSQLFile(parser, sqlFile, tableFieldsMap); err != nil {
			mlog.Fatal(err)
		}
	}

	for tableName := range tableFieldsMap {
		tableNames = append(tableNames, tableName)
	}
	slices.Sort(tableNames)
	return
}

// processSQLFile distinguishes an empty migration from a failed read.
func processSQLFile(parser SQLParser, path string, tables map[string]map[string]*gdb.TableField) error {
	content, err := os.ReadFile(path)
	if err != nil {
		return err // os.PathError includes the migration path.
	}
	if err = processSQL(parser, string(content), tables); err != nil {
		return fmt.Errorf("parsing SQL file %q failed: %w", path, err)
	}
	return nil
}

// processSQL processes all SQL statements in a single file content,
// dispatching each statement to the appropriate handler based on its type.
func processSQL(
	parser SQLParser,
	sql string,
	tables map[string]map[string]*gdb.TableField,
) error {
	_, allowBackslashEscape := parser.(*MySQLParser)
	statements := splitSQLStatementsWithOptions(sql, allowBackslashEscape)
	for _, stmt := range statements {
		stmtType := classifyStatement(stmt)
		switch stmtType {
		case SQLStatementCreateTable:
			tableName, fields, err := parser.ParseCreateTable(stmt)
			if err != nil {
				return err
			}
			if tableName != "" && len(fields) > 0 {
				if _, exists := tables[tableName]; exists {
					if _, guarded := createTableTarget(stmt); guarded {
						continue
					}
				}
				tables[tableName] = fields
			}

		case SQLStatementAlterTable:
			if err := parser.ParseAlterTable(stmt, tables); err != nil {
				return err
			}

		case SQLStatementDropTable:
			applyDropTable(stmt, tables)

		case SQLStatementRenameTable:
			applyRenameTable(stmt, tables)

		case SQLStatementComment:
			parser.ParseComment(stmt, tables)
		}
	}
	return nil
}

// stripLeadingBlockComments trims leading whitespace and SQL block comments (/* ... */).
func stripLeadingBlockComments(s string) string {
	s = strings.TrimSpace(s)
	for strings.HasPrefix(s, "/*") {
		end := strings.Index(s[2:], "*/")
		if end < 0 {
			break
		}
		s = strings.TrimSpace(s[2+end+2:])
	}
	return s
}

// classifyStatement determines the type of a SQL DDL statement.
func classifyStatement(stmt string) SQLStatementType {
	upper := strings.ToUpper(stripLeadingBlockComments(stmt))
	words := strings.Fields(upper)
	if len(words) < 2 {
		return SQLStatementUnknown
	}

	switch sqlStatementKeyword(words[0]) {
	case sqlKeywordCreate:
		// CREATE [TEMPORARY|TEMP|GLOBAL|LOCAL|UNLOGGED] TABLE
		for _, w := range words[1:] {
			if w == sqlKeywordTable {
				return SQLStatementCreateTable
			}
			if w != "TEMPORARY" && w != "TEMP" && w != "GLOBAL" && w != "LOCAL" &&
				w != "UNLOGGED" {
				break
			}
		}

	case sqlKeywordAlter:
		if words[1] == sqlKeywordTable {
			// Check if it's ALTER TABLE ... RENAME TO / RENAME AS
			if strings.Contains(upper, "RENAME TO") || strings.Contains(upper, "RENAME AS") {
				return SQLStatementRenameTable
			}
			return SQLStatementAlterTable
		}

	case sqlKeywordDrop:
		if words[1] == sqlKeywordTable {
			return SQLStatementDropTable
		}

	case sqlKeywordRename:
		// RENAME TABLE old TO new (MySQL syntax)
		if words[1] == sqlKeywordTable {
			return SQLStatementRenameTable
		}

	case sqlKeywordComment:
		// COMMENT ON COLUMN / COMMENT ON TABLE
		if len(words) >= 3 && words[1] == sqlKeywordOn {
			return SQLStatementComment
		}

	case sqlKeywordExec, sqlKeywordExecute:
		// EXEC sp_addextendedproperty (MSSQL comments)
		if strings.Contains(upper, "SP_ADDEXTENDEDPROPERTY") &&
			strings.Contains(upper, "MS_DESCRIPTION") {
			return SQLStatementComment
		}
	}

	return SQLStatementUnknown
}

// applyDropTable removes a table from the tables map.
// Handles: DROP TABLE [IF EXISTS] [schema.]table_name [, ...] [CASCADE|RESTRICT].
func applyDropTable(stmt string, tables map[string]map[string]*gdb.TableField) {
	s := stripLeadingBlockComments(stmt)
	word, rest := splitFirstToken(s)
	if !strings.EqualFold(word, string(sqlKeywordDrop)) {
		return
	}
	word, rest = splitFirstToken(rest)
	if !strings.EqualFold(word, sqlKeywordTable) {
		return
	}
	word, afterWord := splitFirstToken(rest)
	if strings.EqualFold(word, sqlKeywordIf) {
		word2, afterWord2 := splitFirstToken(afterWord)
		if strings.EqualFold(word2, sqlKeywordExists) {
			rest = afterWord2
		}
	}

	// May be comma-separated list: DROP TABLE t1, t2, t3 [CASCADE|RESTRICT]
	for _, name := range strings.Split(rest, ",") {
		tableToken, _ := splitFirstToken(name)
		if tableToken == "" {
			continue
		}
		delete(tables, extractUnqualifiedTableName(tableToken))
	}
}

// applyRenameTable renames a table in the tables map.
// Handles:
//   - RENAME TABLE [schema.]old TO [schema.]new (MySQL)
//   - ALTER TABLE [IF EXISTS] [schema.]old RENAME TO|AS [schema.]new (PostgreSQL, SQLite, Oracle, MySQL)
func applyRenameTable(stmt string, tables map[string]map[string]*gdb.TableField) {
	cleaned := stripLeadingBlockComments(stmt)
	upper := strings.ToUpper(cleaned)
	words := strings.Fields(cleaned)
	upperWords := strings.Fields(upper)

	if len(upperWords) < 5 {
		return
	}

	if sqlStatementKeyword(upperWords[0]) == sqlKeywordRename && upperWords[1] == sqlKeywordTable {
		// Apply pairs from left to right, keeping commas in quoted identifiers.
		_, rest := splitFirstToken(cleaned)
		_, rest = splitFirstToken(rest)
		for _, pair := range splitColumnsWithOptions(rest, true) {
			from, tail := splitFirstToken(pair)
			keyword, to := splitFirstToken(tail)
			if !strings.EqualFold(keyword, sqlKeywordTo) || to == "" {
				continue
			}
			oldName := extractUnqualifiedTableName(from)
			if fields, ok := tables[oldName]; ok {
				tables[extractUnqualifiedTableName(to)] = fields
				delete(tables, oldName)
			}
		}
		return
	}

	if sqlStatementKeyword(upperWords[0]) == sqlKeywordAlter && upperWords[1] == sqlKeywordTable {
		// ALTER TABLE [IF EXISTS] old_name RENAME TO|AS new_name
		tableIdx := 2
		if tableIdx+1 < len(upperWords) && upperWords[tableIdx] == sqlKeywordIf && upperWords[tableIdx+1] == sqlKeywordExists {
			tableIdx += 2
		}
		if tableIdx >= len(words) {
			return
		}
		oldName := extractUnqualifiedTableName(words[tableIdx])
		for i := tableIdx + 1; i+2 < len(upperWords); i++ {
			if upperWords[i] == string(sqlAlterActionRename) &&
				(upperWords[i+1] == sqlKeywordTo || upperWords[i+1] == sqlKeywordAs) {
				newName := extractUnqualifiedTableName(words[i+2])
				if fields, ok := tables[oldName]; ok {
					tables[newName] = fields
					delete(tables, oldName)
				}
				return
			}
		}
	}
}

// parseAlterTableHeader extracts the target table name and raw action list following
// `ALTER TABLE [IF EXISTS] [ONLY] [schema.]table_name`.
func parseAlterTableHeader(stmt string) (tableName, actionsBody string, ok bool) {
	s := stripLeadingBlockComments(stmt)
	word, rest := splitFirstToken(s)
	if !strings.EqualFold(word, string(sqlKeywordAlter)) {
		return "", "", false
	}
	word, rest = splitFirstToken(rest)
	if !strings.EqualFold(word, sqlKeywordTable) {
		return "", "", false
	}
	// Skip optional IF EXISTS and ONLY modifiers (PostgreSQL).
	word, afterWord := splitFirstToken(rest)
	if strings.EqualFold(word, sqlKeywordIf) {
		word2, afterWord2 := splitFirstToken(afterWord)
		if strings.EqualFold(word2, sqlKeywordExists) {
			rest = afterWord2
			word, afterWord = splitFirstToken(rest)
		}
	}
	if strings.EqualFold(word, sqlKeywordOnly) {
		word, afterWord = splitFirstToken(afterWord)
	}
	if word == "" || afterWord == "" {
		return "", "", false
	}
	return extractUnqualifiedTableName(word), afterWord, true
}

// parseAlterTableCommon provides common ALTER TABLE parsing logic for standard SQL dialects
// (without backslash string escaping).
func parseAlterTableCommon(
	stmt string,
	tables map[string]map[string]*gdb.TableField,
	columnParser func(def string, index int) (*gdb.TableField, error),
) error {
	return parseAlterTableCommonWithOptions(stmt, tables, columnParser, false)
}

// parseAlterTableCommonWithOptions parses single- and multi-action ALTER TABLE statements
// by splitting the action list on top-level commas (respecting parentheses and quoted strings)
// and applying each sub-action sequentially.
//
// Supported operations:
//   - ADD [COLUMN] [IF NOT EXISTS] column_name type [constraints]
//   - ADD (column_def1, column_def2, ...)                    (Oracle)
//   - ADD col1 type, col2 type                               (MSSQL)
//   - DROP [COLUMN] [IF EXISTS] column_name [, col2, ...]
//   - MODIFY [COLUMN] column_name type [constraints]         (MySQL, Oracle)
//   - MODIFY (column_def1, column_def2, ...)                 (Oracle)
//   - ALTER [COLUMN] column_name TYPE type / SET / DROP      (PostgreSQL)
//   - CHANGE [COLUMN] old_name new_name type [constraints]   (MySQL)
//   - ADD [CONSTRAINT ...] PRIMARY KEY (col1, col2, ...)
//   - DROP PRIMARY KEY
//   - RENAME [COLUMN] old_name TO new_name
func parseAlterTableCommonWithOptions(
	stmt string,
	tables map[string]map[string]*gdb.TableField,
	columnParser func(def string, index int) (*gdb.TableField, error),
	allowBackslashEscape bool,
) error {
	tableName, actionsBody, ok := parseAlterTableHeader(stmt)
	if !ok {
		return nil
	}
	fields, exists := tables[tableName]
	if !exists {
		// Table not yet created, skip.
		return nil
	}

	var (
		actions              = splitColumnsWithOptions(actionsBody, allowBackslashEscape)
		lastAction           sqlAlterAction
		canContinueShorthand bool
	)
	for _, actionStr := range actions {
		actionStr = strings.TrimSpace(actionStr)
		if actionStr == "" {
			continue
		}
		firstWord, rest := splitFirstToken(actionStr)
		action := sqlAlterAction(strings.ToUpper(firstWord))
		switch action {
		case sqlAlterActionAdd, sqlAlterActionDrop, sqlAlterActionModify,
			sqlAlterActionChange, sqlAlterActionAlter, sqlAlterActionRename:
			var err error
			canContinueShorthand, err = processAlterAction(
				action, rest, fields, columnParser, allowBackslashEscape,
			)
			if err != nil {
				return err
			}
			lastAction = action
		default:
			// Support shorthand multi-column ADD/DROP lists where the keyword is not repeated
			// (e.g., MSSQL `ALTER TABLE t ADD col1 INT, col2 VARCHAR(50)` or `DROP COLUMN c1, c2`),
			// while ignoring trailing table options (e.g., MySQL `ENGINE=InnoDB`, `ALGORITHM=INPLACE`).
			if !canContinueShorthand || isAlterTableOption(actionStr) {
				continue
			}
			switch lastAction {
			case sqlAlterActionAdd:
				if _, err := processAlterAdd(actionStr, fields, columnParser, allowBackslashEscape); err != nil {
					return err
				}
			case sqlAlterActionDrop:
				processAlterDrop(actionStr, fields)
			}
		}
	}
	return nil
}

// isAlterTableOption reports whether an ALTER TABLE clause is a table-level option
// (such as MySQL ENGINE=InnoDB, DEFAULT CHARSET=utf8mb4, ALGORITHM=INPLACE, LOCK=NONE)
// rather than a shorthand continuation column.
func isAlterTableOption(clause string) bool {
	first, rest := splitFirstToken(clause)
	if first == "" || strings.Contains(first, "=") {
		return true
	}
	second, _ := splitFirstToken(rest)
	if strings.HasPrefix(second, "=") {
		return true
	}
	switch strings.ToUpper(first) {
	case "ENGINE", "DEFAULT", "CHARSET", "CHARACTER", "COLLATE", "COMMENT",
		"AUTO_INCREMENT", "ROW_FORMAT", "ALGORITHM", "LOCK", "TABLESPACE",
		"CONVERT", "DISCARD", "IMPORT", "FORCE", "ORDER", "ENABLE", "DISABLE",
		"AVG_ROW_LENGTH", "CHECKSUM", "COMPRESSION", "CONNECTION", "DATA",
		"DELAY_KEY_WRITE", "ENCRYPTION", "INDEX", "INSERT_METHOD", "KEY_BLOCK_SIZE",
		"MAX_ROWS", "MIN_ROWS", "PACK_KEYS", "PASSWORD", "STATS_AUTO_RECALC",
		"STATS_PERSISTENT", "STATS_SAMPLE_PAGES":
		return true
	}
	return false
}

// processAlterAction dispatches a single parsed ALTER TABLE sub-action.
// It returns whether subsequent comma-separated clauses without an explicit action keyword
// may continue this action as shorthand (e.g., MSSQL multi-column ADD or DROP).
func processAlterAction(
	action sqlAlterAction,
	rest string,
	fields map[string]*gdb.TableField,
	columnParser func(def string, index int) (*gdb.TableField, error),
	allowBackslashEscape bool,
) (canContinueShorthand bool, err error) {
	if strings.TrimSpace(rest) == "" {
		return false, nil
	}

	switch action {
	case sqlAlterActionAdd:
		return processAlterAdd(rest, fields, columnParser, allowBackslashEscape)

	case sqlAlterActionDrop:
		return processAlterDrop(rest, fields), nil

	case sqlAlterActionModify:
		// MODIFY [COLUMN] column_name type [constraints] or MODIFY (col1 ..., col2 ...) (MySQL, Oracle)
		return false, processAlterModify(rest, fields, columnParser, allowBackslashEscape)

	case sqlAlterActionChange:
		// CHANGE [COLUMN] old_name new_name type [constraints] (MySQL)
		return false, processAlterChange(rest, fields, columnParser)

	case sqlAlterActionAlter:
		// ALTER [COLUMN] column_name ... (PostgreSQL: TYPE, SET DATA TYPE, SET/DROP NOT NULL, SET/DROP DEFAULT)
		processAlterColumn(rest, fields, allowBackslashEscape)

	case sqlAlterActionRename:
		// RENAME [COLUMN] old_name TO new_name
		processAlterRenameColumn(rest, fields)
	}

	return false, nil
}

// processAlterAdd handles ALTER TABLE ... ADD [COLUMN] [IF NOT EXISTS] ...,
// Oracle parenthesized ADD (col1 ..., col2 ...), and ADD [CONSTRAINT ...] PRIMARY KEY (...).
func processAlterAdd(
	rest string,
	fields map[string]*gdb.TableField,
	columnParser func(def string, index int) (*gdb.TableField, error),
	allowBackslashEscape bool,
) (canContinueShorthand bool, err error) {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return false, nil
	}

	// Oracle parenthesized multi-column ADD: ADD (col1 TYPE, col2 TYPE)
	if inner, ok := unwrapOuterParens(rest, allowBackslashEscape); ok {
		for _, subDef := range splitColumnsWithOptions(inner, allowBackslashEscape) {
			if _, err = processAlterAdd(subDef, fields, columnParser, allowBackslashEscape); err != nil {
				return false, err
			}
		}
		return false, nil
	}

	firstWord, afterFirst := splitFirstToken(rest)
	upperFirst := strings.ToUpper(firstWord)

	// Table-level constraints added via ALTER TABLE ... ADD PRIMARY KEY / CONSTRAINT / UNIQUE / INDEX / KEY / FOREIGN.
	if upperFirst == "PRIMARY" || upperFirst == "UNIQUE" ||
		upperFirst == "INDEX" || upperFirst == "KEY" ||
		upperFirst == "CONSTRAINT" || upperFirst == "FOREIGN" {
		if strings.Contains(strings.ToUpper(rest), "PRIMARY KEY") {
			pkCols := findPrimaryKeysFromConstraints([]string{rest})
			for _, pkCol := range pkCols {
				if f, ok := fields[pkCol]; ok {
					f.Key = sqlFieldKeyPrimary
				}
			}
		}
		return false, nil
	}

	// Skip optional COLUMN keyword.
	def := rest
	if upperFirst == sqlKeywordColumn {
		def = afterFirst
	}
	// Skip optional IF NOT EXISTS (PostgreSQL / MariaDB).
	unguarded := stripOptionalIfNotExists(def)
	if unguarded != def {
		def = unguarded
		column, _ := splitFirstToken(def)
		if _, exists := fields[unquoteIdentifier(column)]; exists {
			return true, nil
		}
	}
	if def == "" {
		return false, nil
	}

	nextIndex := getNextFieldIndex(fields)
	field, parseErr := columnParser(def, nextIndex)
	if parseErr != nil {
		return false, nil // skip unparseable definitions
	}
	if field != nil {
		fields[field.Name] = field
	}
	return true, nil
}

// processAlterDrop handles ALTER TABLE ... DROP [COLUMN] [IF EXISTS] column_name or DROP PRIMARY KEY.
func processAlterDrop(rest string, fields map[string]*gdb.TableField) (canContinueShorthand bool) {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return false
	}

	firstWord, afterFirst := splitFirstToken(rest)
	upperFirst := strings.ToUpper(firstWord)

	// DROP PRIMARY KEY
	if upperFirst == "PRIMARY" {
		for _, f := range fields {
			if f.Key == sqlFieldKeyPrimary {
				f.Key = ""
			}
		}
		return false
	}

	// Skip non-column DROP actions such as DROP CONSTRAINT / INDEX / KEY / FOREIGN KEY.
	if upperFirst == "CONSTRAINT" || upperFirst == "INDEX" || upperFirst == "KEY" || upperFirst == "FOREIGN" {
		return false
	}

	target := rest
	if upperFirst == sqlKeywordColumn {
		target = afterFirst
	}
	// Skip optional IF EXISTS (PostgreSQL / MariaDB).
	word, afterWord := splitFirstToken(target)
	if strings.EqualFold(word, sqlKeywordIf) {
		word2, afterWord2 := splitFirstToken(afterWord)
		if strings.EqualFold(word2, sqlKeywordExists) {
			target = afterWord2
		}
	}

	colToken, _ := splitFirstToken(target)
	if colToken == "" {
		return false
	}
	colName := unquoteIdentifier(colToken)
	delete(fields, colName)

	// Reindex remaining fields to preserve contiguous ordering.
	reindexFields(fields)
	return true
}

// processAlterModify handles ALTER TABLE ... MODIFY [COLUMN] column_name type [constraints]
// and Oracle parenthesized MODIFY (col1 ..., col2 ...).
func processAlterModify(
	rest string,
	fields map[string]*gdb.TableField,
	columnParser func(def string, index int) (*gdb.TableField, error),
	allowBackslashEscape bool,
) error {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return nil
	}

	// Oracle parenthesized multi-column MODIFY: MODIFY (col1 TYPE, col2 TYPE)
	if inner, ok := unwrapOuterParens(rest, allowBackslashEscape); ok {
		for _, subDef := range splitColumnsWithOptions(inner, allowBackslashEscape) {
			if err := processAlterModify(subDef, fields, columnParser, allowBackslashEscape); err != nil {
				return err
			}
		}
		return nil
	}

	firstWord, afterFirst := splitFirstToken(rest)
	def := rest
	if strings.EqualFold(firstWord, sqlKeywordColumn) {
		def = afterFirst
	}
	colToken, _ := splitFirstToken(def)
	if colToken == "" {
		return nil
	}

	colName := unquoteIdentifier(colToken)
	existingIndex := getNextFieldIndex(fields)
	if existing, ok := fields[colName]; ok {
		existingIndex = existing.Index
	}

	field, err := columnParser(def, existingIndex)
	if err != nil {
		return nil
	}
	if field != nil {
		field.Index = existingIndex
		fields[field.Name] = field
	}
	return nil
}

// processAlterChange handles ALTER TABLE ... CHANGE [COLUMN] old_name new_name type [constraints].
func processAlterChange(
	rest string,
	fields map[string]*gdb.TableField,
	columnParser func(def string, index int) (*gdb.TableField, error),
) error {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return nil
	}

	firstWord, afterFirst := splitFirstToken(rest)
	def := rest
	if strings.EqualFold(firstWord, sqlKeywordColumn) {
		def = afterFirst
	}

	oldToken, newDef := splitFirstToken(def)
	if oldToken == "" || newDef == "" {
		return nil
	}

	oldName := unquoteIdentifier(oldToken)
	// Capture the existing column index before removing the old entry so column order is preserved.
	existingIndex := getNextFieldIndex(fields)
	if existing, ok := fields[oldName]; ok {
		existingIndex = existing.Index
	}

	field, err := columnParser(newDef, existingIndex)
	if err != nil {
		return nil
	}
	if field != nil {
		delete(fields, oldName)
		field.Index = existingIndex
		fields[field.Name] = field
	}
	return nil
}

// processAlterColumn handles ALTER TABLE ... ALTER [COLUMN] column_name ...
// PostgreSQL style: SET DEFAULT, DROP DEFAULT, SET NOT NULL, DROP NOT NULL, TYPE, SET DATA TYPE.
func processAlterColumn(rest string, fields map[string]*gdb.TableField, allowBackslashEscape bool) {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return
	}

	firstWord, afterFirst := splitFirstToken(rest)
	target := rest
	if strings.EqualFold(firstWord, sqlKeywordColumn) {
		target = afterFirst
	}
	colToken, actionRest := splitFirstToken(target)
	if colToken == "" || actionRest == "" {
		return
	}

	colName := unquoteIdentifier(colToken)
	field, ok := fields[colName]
	if !ok {
		return
	}

	actionWord, actionArgs := splitFirstToken(actionRest)
	switch strings.ToUpper(actionWord) {
	case "SET":
		subWord, subArgs := splitFirstToken(actionArgs)
		switch strings.ToUpper(subWord) {
		case sqlKeywordNot:
			// SET NOT NULL
			nextWord, _ := splitFirstToken(subArgs)
			if strings.EqualFold(nextWord, "NULL") {
				field.Null = false
			}
		case "DEFAULT":
			// SET DEFAULT value
			if subArgs != "" {
				defaultVal, _ := extractDefaultValueWithOptions("DEFAULT "+subArgs, allowBackslashEscape)
				field.Default = defaultVal
			}
		case "DATA":
			// SET DATA TYPE type_name [USING ...] (PostgreSQL)
			nextWord, typeRest := splitFirstToken(subArgs)
			if strings.EqualFold(nextWord, "TYPE") && typeRest != "" {
				if parsedType := extractAlterColumnType(typeRest); parsedType != "" {
					field.Type = parsedType
				}
			}
		}
	case string(sqlAlterActionDrop):
		subWord, subArgs := splitFirstToken(actionArgs)
		switch strings.ToUpper(subWord) {
		case sqlKeywordNot:
			// DROP NOT NULL
			nextWord, _ := splitFirstToken(subArgs)
			if strings.EqualFold(nextWord, "NULL") {
				field.Null = true
			}
		case "DEFAULT":
			// DROP DEFAULT
			field.Default = nil
		}
	case "TYPE":
		// TYPE new_type [USING ...] (PostgreSQL: ALTER COLUMN col TYPE varchar(200))
		if parsedType := extractAlterColumnType(actionArgs); parsedType != "" {
			field.Type = parsedType
		}
	}
}

// extractAlterColumnType extracts the type expression from a PostgreSQL ALTER COLUMN ... TYPE clause,
// stopping before any trailing USING clause.
func extractAlterColumnType(typeRest string) string {
	words := strings.Fields(typeRest)
	typeParts := make([]string, 0, len(words))
	for _, w := range words {
		if strings.EqualFold(w, "USING") {
			break
		}
		typeParts = append(typeParts, w)
	}
	return strings.Join(typeParts, " ")
}

// processAlterRenameColumn handles ALTER TABLE ... RENAME [COLUMN] old TO new.
func processAlterRenameColumn(rest string, fields map[string]*gdb.TableField) {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return
	}

	firstWord, afterFirst := splitFirstToken(rest)
	target := rest
	if strings.EqualFold(firstWord, sqlKeywordColumn) {
		target = afterFirst
	}
	oldToken, afterOld := splitFirstToken(target)
	toKeyword, afterTo := splitFirstToken(afterOld)
	newToken, _ := splitFirstToken(afterTo)
	if oldToken == "" || !strings.EqualFold(toKeyword, sqlKeywordTo) || newToken == "" {
		return
	}

	oldName := unquoteIdentifier(oldToken)
	newName := unquoteIdentifier(newToken)
	if field, ok := fields[oldName]; ok {
		field.Name = newName
		fields[newName] = field
		delete(fields, oldName)
	}
}

// stripOptionalIfNotExists removes an optional leading `IF NOT EXISTS` prefix from s.
func stripOptionalIfNotExists(s string) string {
	w1, r1 := splitFirstToken(s)
	if !strings.EqualFold(w1, sqlKeywordIf) {
		return s
	}
	w2, r2 := splitFirstToken(r1)
	if !strings.EqualFold(w2, sqlKeywordNot) {
		return s
	}
	w3, r3 := splitFirstToken(r2)
	if !strings.EqualFold(w3, sqlKeywordExists) {
		return s
	}
	return r3
}

// getNextFieldIndex returns the next available field index.
func getNextFieldIndex(fields map[string]*gdb.TableField) int {
	maxIndex := -1
	for _, f := range fields {
		if f.Index > maxIndex {
			maxIndex = f.Index
		}
	}
	return maxIndex + 1
}

// reindexFields re-assigns sequential indices to all fields after a deletion.
func reindexFields(fields map[string]*gdb.TableField) {
	type indexedField struct {
		name  string
		index int
	}
	sorted := make([]indexedField, 0, len(fields))
	for name, f := range fields {
		sorted = append(sorted, indexedField{name: name, index: f.Index})
	}
	slices.SortFunc(sorted, func(a, b indexedField) int {
		return cmp.Compare(a.index, b.index)
	})
	for i, sf := range sorted {
		fields[sf.name].Index = i
	}
}

// splitSQLStatements splits SQL content into individual statements by semicolons,
// handling quoted strings (including SQL-standard doubled quotes), comments, and parentheses.
func splitSQLStatements(sql string) []string {
	return splitSQLStatementsWithOptions(sql, false)
}

// splitSQLStatementsWithOptions splits SQL content into individual statements by semicolons.
// It handles SQL-standard doubled quotes (” and ""), backtick-quoted identifiers, comments,
// parentheses, and optional backslash escapes (for MySQL).
func splitSQLStatementsWithOptions(sql string, allowBackslashEscape bool) []string {
	var (
		statements []string
		current    strings.Builder
		inSingle   bool
		inDouble   bool
		inBacktick bool
		inBlock    bool
		depth      int
	)
	for i := 0; i < len(sql); i++ {
		ch := sql[i]
		switch {
		case inBlock:
			current.WriteByte(ch)
			if ch == '*' && i+1 < len(sql) && sql[i+1] == '/' {
				current.WriteByte(sql[i+1])
				i++
				inBlock = false
			}
		case inSingle:
			current.WriteByte(ch)
			if allowBackslashEscape && ch == '\\' && i+1 < len(sql) {
				current.WriteByte(sql[i+1])
				i++
			} else if ch == '\'' {
				if i+1 < len(sql) && sql[i+1] == '\'' {
					// SQL-standard escaped single quote ('') stays inside the string literal.
					current.WriteByte(sql[i+1])
					i++
				} else {
					inSingle = false
				}
			}
		case inDouble:
			current.WriteByte(ch)
			if allowBackslashEscape && ch == '\\' && i+1 < len(sql) {
				current.WriteByte(sql[i+1])
				i++
			} else if ch == '"' {
				if i+1 < len(sql) && sql[i+1] == '"' {
					// SQL-standard escaped double quote ("") stays inside the quoted literal/identifier.
					current.WriteByte(sql[i+1])
					i++
				} else {
					inDouble = false
				}
			}
		case inBacktick:
			current.WriteByte(ch)
			if ch == '`' {
				if i+1 < len(sql) && sql[i+1] == '`' {
					current.WriteByte(sql[i+1])
					i++
				} else {
					inBacktick = false
				}
			}
		case ch == '/' && i+1 < len(sql) && sql[i+1] == '*':
			inBlock = true
			current.WriteByte(ch)
			current.WriteByte(sql[i+1])
			i++
		case ch == '-' && i+1 < len(sql) && sql[i+1] == '-':
			// Line comment: skip to end of line and preserve newline as a token separator.
			for i < len(sql) && sql[i] != '\n' {
				i++
			}
			if i < len(sql) {
				current.WriteByte('\n')
			}
		case ch == '\'':
			inSingle = true
			current.WriteByte(ch)
		case ch == '"':
			inDouble = true
			current.WriteByte(ch)
		case ch == '`':
			inBacktick = true
			current.WriteByte(ch)
		case ch == '(':
			depth++
			current.WriteByte(ch)
		case ch == ')':
			if depth > 0 {
				depth--
			}
			current.WriteByte(ch)
		case ch == ';' && depth == 0:
			if stmt := strings.TrimSpace(current.String()); stmt != "" {
				statements = append(statements, stmt)
			}
			current.Reset()
		default:
			current.WriteByte(ch)
		}
	}
	// Last statement without trailing semicolon.
	if stmt := strings.TrimSpace(current.String()); stmt != "" {
		statements = append(statements, stmt)
	}
	return statements
}

// unquoteIdentifier removes surrounding quotes from SQL identifiers.
// Handles: `name`, "name", [name].
func unquoteIdentifier(name string) string {
	name = strings.TrimSpace(name)
	if len(name) < 2 {
		return name
	}
	switch {
	case name[0] == '`' && name[len(name)-1] == '`':
		return strings.ReplaceAll(name[1:len(name)-1], "``", "`")
	case name[0] == '"' && name[len(name)-1] == '"':
		return strings.ReplaceAll(name[1:len(name)-1], `""`, `"`)
	case name[0] == '[' && name[len(name)-1] == ']':
		return name[1 : len(name)-1]
	}
	return name
}

// extractUnqualifiedTableName extracts the unquoted table name from a possibly
// schema-qualified identifier such as `mydb`.`users`, [dbo].[users], or public.users.
func extractUnqualifiedTableName(ident string) string {
	ident = strings.TrimSpace(ident)
	parts := strings.Split(ident, ".")
	return unquoteIdentifier(parts[len(parts)-1])
}

// splitFirstToken splits the first whitespace-delimited token from s, keeping
// quoted identifiers and string literals intact even if they contain spaces.
func splitFirstToken(s string) (token, rest string) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", ""
	}
	var inQuote byte
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if inQuote != 0 {
			if inQuote == '[' {
				if ch == ']' {
					inQuote = 0
				}
			} else if ch == inQuote {
				if i+1 < len(s) && s[i+1] == inQuote {
					i++
				} else {
					inQuote = 0
				}
			}
			continue
		}
		switch ch {
		case '\'', '"', '`', '[':
			inQuote = ch
		case ' ', '\t', '\n', '\r':
			return s[:i], strings.TrimSpace(s[i+1:])
		}
	}
	return s, ""
}

// unwrapOuterParens returns the inner substring if s is completely enclosed by a single
// matching pair of outer parentheses, respecting quoted strings and nested parentheses.
func unwrapOuterParens(s string, allowBackslashEscape bool) (string, bool) {
	s = strings.TrimSpace(s)
	if len(s) < 2 || s[0] != '(' || s[len(s)-1] != ')' {
		return "", false
	}
	var (
		depth int
		inStr bool
		quote byte
	)
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if inStr {
			if allowBackslashEscape && quote != '`' && ch == '\\' && i+1 < len(s) {
				i++
				continue
			}
			if ch == quote {
				if i+1 < len(s) && s[i+1] == quote {
					i++
				} else {
					inStr = false
				}
			}
			continue
		}
		switch ch {
		case '\'', '"', '`':
			inStr = true
			quote = ch
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return s[1 : len(s)-1], i == len(s)-1
			}
		}
	}
	return "", false
}

// extractTableName extracts the table name from a CREATE TABLE statement header.
// It handles: CREATE TABLE name, CREATE TABLE IF NOT EXISTS name,
// CREATE TABLE schema.name, CREATE TEMPORARY TABLE name, etc.
func extractTableName(header string) string {
	target, _ := createTableTarget(header)
	return extractUnqualifiedTableName(target)
}

// createTableTarget skips CREATE modifiers and recognizes IF NOT EXISTS across whitespace.
func createTableTarget(header string) (target string, guarded bool) {
	rest := stripLeadingBlockComments(header)
	for rest != "" {
		word, tail := splitFirstToken(rest)
		if strings.EqualFold(word, sqlKeywordTable) {
			target = stripOptionalIfNotExists(tail)
			return target, target != tail
		}
		rest = tail
	}
	return "", false
}

// splitColumns splits the column definitions part of a CREATE TABLE statement (or ALTER TABLE
// action list) into individual items, properly handling nested parentheses and quoted strings.
func splitColumns(body string) []string {
	return splitColumnsWithOptions(body, false)
}

// splitColumnsWithOptions splits a comma-separated SQL definition/action list at top-level commas,
// respecting nested parentheses, quoted strings (including doubled quotes), and optional backslash escapes.
func splitColumnsWithOptions(body string, allowBackslashEscape bool) []string {
	var (
		result  []string
		current strings.Builder
		depth   int
		inStr   bool
		quote   byte
	)
	for i := 0; i < len(body); i++ {
		ch := body[i]
		switch {
		case inStr:
			current.WriteByte(ch)
			if allowBackslashEscape && quote != '`' && ch == '\\' && i+1 < len(body) {
				current.WriteByte(body[i+1])
				i++
			} else if ch == quote {
				if i+1 < len(body) && body[i+1] == quote {
					current.WriteByte(body[i+1])
					i++
				} else {
					inStr = false
				}
			}
		case ch == '\'' || ch == '"' || ch == '`':
			inStr = true
			quote = ch
			current.WriteByte(ch)
		case ch == '(':
			depth++
			current.WriteByte(ch)
		case ch == ')':
			if depth > 0 {
				depth--
			}
			current.WriteByte(ch)
		case ch == ',' && depth == 0:
			if s := strings.TrimSpace(current.String()); s != "" {
				result = append(result, s)
			}
			current.Reset()
		default:
			current.WriteByte(ch)
		}
	}
	if s := strings.TrimSpace(current.String()); s != "" {
		result = append(result, s)
	}
	return result
}

// isConstraintKeyword checks if the given word starts a table-level constraint
// (not a column definition).
func isConstraintKeyword(word string) bool {
	upper := strings.ToUpper(word)
	switch upper {
	case "PRIMARY", "UNIQUE", "INDEX", "KEY", "CHECK", "FOREIGN", "CONSTRAINT",
		"CLUSTERED", "NONCLUSTERED", "SPATIAL", "FULLTEXT":
		return true
	}
	return false
}

// findPrimaryKeysFromConstraints scans constraint definitions for PRIMARY KEY
// and returns the column names that form the primary key.
func findPrimaryKeysFromConstraints(columnDefs []string) []string {
	var pkColumns []string
	for _, def := range columnDefs {
		upper := strings.ToUpper(strings.TrimSpace(def))
		if !strings.Contains(upper, "PRIMARY KEY") {
			continue
		}
		// Extract column names from PRIMARY KEY (col1, col2, ...)
		idx := strings.Index(upper, "PRIMARY KEY")
		rest := def[idx+len("PRIMARY KEY"):]
		rest = strings.TrimSpace(rest)
		// Skip optional CLUSTERED/NONCLUSTERED keyword (MSSQL).
		upperRest := strings.ToUpper(rest)
		if strings.HasPrefix(upperRest, "CLUSTERED") {
			rest = strings.TrimSpace(rest[len("CLUSTERED"):])
		} else if strings.HasPrefix(upperRest, "NONCLUSTERED") {
			rest = strings.TrimSpace(rest[len("NONCLUSTERED"):])
		}
		if len(rest) > 0 && rest[0] == '(' {
			end := strings.Index(rest, ")")
			if end > 0 {
				cols := rest[1:end]
				for _, col := range strings.Split(cols, ",") {
					col = strings.TrimSpace(col)
					// Remove ASC/DESC
					parts := strings.Fields(col)
					if len(parts) > 0 {
						pkColumns = append(pkColumns, unquoteIdentifier(parts[0]))
					}
				}
			}
		}
	}
	return pkColumns
}

// extractCreateTableParts splits a CREATE TABLE statement into its header (before the first '('),
// body (inside the outermost parentheses), and trailing table options.
func extractCreateTableParts(sql string, allowBackslashEscape bool) (header, body, trailing string, ok bool) {
	cleaned := stripLeadingBlockComments(sql)
	var (
		depth    int
		startIdx = -1
		endIdx   = -1
		inStr    bool
		quote    byte
	)
	for i := 0; i < len(cleaned); i++ {
		ch := cleaned[i]
		if inStr {
			if allowBackslashEscape && quote != '`' && ch == '\\' && i+1 < len(cleaned) {
				i++
				continue
			}
			if ch == quote {
				if i+1 < len(cleaned) && cleaned[i+1] == quote {
					i++
				} else {
					inStr = false
				}
			}
			continue
		}
		if ch == '\'' || ch == '"' || ch == '`' {
			inStr = true
			quote = ch
			continue
		}
		if ch == '(' {
			if depth == 0 {
				startIdx = i
			}
			depth++
		} else if ch == ')' {
			depth--
			if depth == 0 {
				endIdx = i
				break
			}
		}
	}
	if startIdx < 0 || endIdx < 0 {
		return "", "", "", false
	}
	header = strings.TrimSpace(cleaned[:startIdx])
	body = cleaned[startIdx+1 : endIdx]
	trailing = strings.TrimSpace(cleaned[endIdx+1:])
	return header, body, trailing, true
}

// extractSingleQuotedString parses a leading single-quoted SQL string literal from s,
// returning its unescaped value, the remaining substring after the closing quote, and
// whether a single-quoted string was present.
func extractSingleQuotedString(s string, allowBackslashEscape bool) (val, rest string, ok bool) {
	s = strings.TrimSpace(s)
	if len(s) == 0 || s[0] != '\'' {
		return "", s, false
	}
	var buf strings.Builder
	for i := 1; i < len(s); i++ {
		ch := s[i]
		if allowBackslashEscape && ch == '\\' && i+1 < len(s) {
			next := s[i+1]
			switch next {
			case '\'', '"', '\\':
				buf.WriteByte(next)
			default:
				buf.WriteByte(ch)
				buf.WriteByte(next)
			}
			i++
			continue
		}
		if ch == '\'' {
			if i+1 < len(s) && s[i+1] == '\'' {
				buf.WriteByte('\'')
				i++
				continue
			}
			return buf.String(), strings.TrimSpace(s[i+1:]), true
		}
		buf.WriteByte(ch)
	}
	return buf.String(), "", true
}

// extractDefaultValue extracts the default value string from a column definition fragment
// using SQL-standard quote escaping.
func extractDefaultValue(s string) (defaultVal any, rest string) {
	return extractDefaultValueWithOptions(s, false)
}

// extractDefaultValueWithOptions extracts the default value string from a column definition fragment.
// Returns the default value and the remaining string after the default clause.
func extractDefaultValueWithOptions(s string, allowBackslashEscape bool) (defaultVal any, rest string) {
	trimmed := strings.TrimSpace(s)
	upper := strings.ToUpper(trimmed)
	if !strings.HasPrefix(upper, "DEFAULT") {
		return nil, s
	}
	trimmed = strings.TrimSpace(trimmed[len("DEFAULT"):])
	if len(trimmed) == 0 {
		return nil, ""
	}

	// NULL
	if strings.HasPrefix(strings.ToUpper(trimmed), "NULL") {
		if len(trimmed) == 4 || trimmed[4] == ' ' || trimmed[4] == '\t' || trimmed[4] == ',' {
			return nil, strings.TrimSpace(trimmed[4:])
		}
	}

	// Quoted string
	if val, remainder, ok := extractSingleQuotedString(trimmed, allowBackslashEscape); ok {
		return val, remainder
	}

	// Parenthesized expression like (getdate()), ((0))
	if trimmed[0] == '(' {
		depth := 0
		for i := 0; i < len(trimmed); i++ {
			if trimmed[i] == '(' {
				depth++
			} else if trimmed[i] == ')' {
				depth--
				if depth == 0 {
					return trimmed[:i+1], strings.TrimSpace(trimmed[i+1:])
				}
			}
		}
		return trimmed, ""
	}

	// Unquoted value (number, keyword like CURRENT_TIMESTAMP, etc.)
	parts := strings.Fields(trimmed)
	if len(parts) > 0 {
		val := strings.TrimRight(parts[0], ",")
		rest = strings.TrimSpace(trimmed[len(parts[0]):])
		return val, rest
	}
	return nil, ""
}

// tokenizeColumnDef performs tokenization of a column definition or attribute string,
// respecting quoted identifiers/strings (including doubled quotes), optional backslash escapes,
// and parenthesized expressions/type parameters.
func tokenizeColumnDef(def string, allowBackslashEscape bool) []string {
	var (
		tokens  []string
		current strings.Builder
		inStr   bool
		quote   byte
		depth   int
	)
	for i := 0; i < len(def); i++ {
		ch := def[i]
		switch {
		case inStr:
			current.WriteByte(ch)
			if allowBackslashEscape && quote != '`' && ch == '\\' && i+1 < len(def) {
				current.WriteByte(def[i+1])
				i++
			} else if ch == quote {
				if i+1 < len(def) && def[i+1] == quote {
					current.WriteByte(def[i+1])
					i++
				} else {
					inStr = false
				}
			}
		case ch == '\'' || ch == '"' || ch == '`':
			if current.Len() == 0 || depth > 0 {
				inStr = true
				quote = ch
			} else if ch == '\'' && current.Len() == 1 {
				prefix := current.String()
				if prefix == "N" || prefix == "n" || prefix == "E" || prefix == "e" {
					inStr = true
					quote = ch
				}
			}
			current.WriteByte(ch)
		case ch == '(':
			depth++
			current.WriteByte(ch)
		case ch == ')':
			if depth > 0 {
				depth--
			}
			current.WriteByte(ch)
		case (ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r') && depth == 0:
			if current.Len() > 0 {
				tokens = append(tokens, current.String())
				current.Reset()
			}
		default:
			current.WriteByte(ch)
		}
	}
	if current.Len() > 0 {
		tokens = append(tokens, current.String())
	}
	return tokens
}
