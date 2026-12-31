// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gendao

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/test/gtest"
)

// ===========================
// Common parser utilities tests
// ===========================

func Test_splitSQLStatements(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		stmts := splitSQLStatements("CREATE TABLE t1 (id INT); ALTER TABLE t1 ADD COLUMN name VARCHAR(100);")
		t.Assert(len(stmts), 2)
		t.AssertIN("CREATE TABLE t1 (id INT)", stmts)
	})
}

func Test_splitSQLStatements_WithComments(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		sql := `
-- This is a comment
CREATE TABLE t1 (id INT);
/* Block comment */
ALTER TABLE t1 ADD COLUMN name VARCHAR(100);
`
		stmts := splitSQLStatements(sql)
		t.Assert(len(stmts), 2)
	})
}

func Test_splitSQLStatements_WithQuotedSemicolon(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		sql := `CREATE TABLE t1 (id INT, name VARCHAR(100) DEFAULT 'a;b');`
		stmts := splitSQLStatements(sql)
		t.Assert(len(stmts), 1)
	})
}

func Test_splitSQLStatements_WithEscapedQuotesAndSemicolon(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		// SQL-standard doubled single quotes + semicolon inside literal (inside parens and top-level).
		sql := `
CREATE TABLE t1 (
    id INT,
    name VARCHAR(100) DEFAULT 'a'';b',
    empty_val VARCHAR(10) DEFAULT '',
    single_q VARCHAR(10) DEFAULT ''''
);
COMMENT ON COLUMN t1.name IS 'User''s; display; name';
ALTER TABLE t1 ADD COLUMN note VARCHAR(100) DEFAULT 'x'';y';
`
		stmts := splitSQLStatements(sql)
		t.Assert(len(stmts), 3)
		t.Assert(strings.Contains(stmts[0], `DEFAULT 'a'';b'`), true)
		t.Assert(stmts[1], `COMMENT ON COLUMN t1.name IS 'User''s; display; name'`)
		t.Assert(stmts[2], `ALTER TABLE t1 ADD COLUMN note VARCHAR(100) DEFAULT 'x'';y'`)

		// Double-quoted identifier with doubled quotes and semicolon.
		sqlDouble := `CREATE TABLE "a"";b" (id INT); ALTER TABLE "a"";b" ADD COLUMN c INT;`
		stmtsDouble := splitSQLStatements(sqlDouble)
		t.Assert(len(stmtsDouble), 2)

		// Backtick-quoted identifier with doubled backticks and semicolon.
		sqlBacktick := "CREATE TABLE `a``;b` (id INT); ALTER TABLE `a``;b` ADD COLUMN c INT;"
		stmtsBacktick := splitSQLStatements(sqlBacktick)
		t.Assert(len(stmtsBacktick), 2)

		// MySQL backslash-escaped single quote + semicolon (including at depth 0 in table COMMENT).
		sqlMySQL := `CREATE TABLE t1 (id INT, name VARCHAR(100) DEFAULT 'a\';b') COMMENT='it\'s; a table'; ALTER TABLE t1 ADD COLUMN age INT;`
		stmtsMySQL := splitSQLStatementsWithOptions(sqlMySQL, true)
		t.Assert(len(stmtsMySQL), 2)
		t.Assert(strings.Contains(stmtsMySQL[0], `COMMENT='it\'s; a table'`), true)

		// Standard SQL (non-MySQL) keeps trailing backslash before closing quote literal.
		sqlBackslashLiteral := `CREATE TABLE t1 (id INT, dir VARCHAR(100) DEFAULT 'C:\'); ALTER TABLE t1 ADD COLUMN c INT;`
		stmtsLiteral := splitSQLStatements(sqlBackslashLiteral)
		t.Assert(len(stmtsLiteral), 2)

		// Block comment edge case (/*/) and line comment preserving whitespace separator.
		sqlComments := "/*/*/ CREATE TABLE t1 (id INT); ALTER TABLE t1--inline comment\nADD COLUMN c INT;"
		stmtsComments := splitSQLStatements(sqlComments)
		t.Assert(len(stmtsComments), 2)
		t.Assert(strings.Contains(stmtsComments[1], "t1\nADD"), true)
	})
}

func Test_splitColumns_WithEscapedQuotesAndCommas(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		body := `id INT, name VARCHAR(100) DEFAULT 'a'',b', note VARCHAR(100) DEFAULT 'c'')d', price DECIMAL(10,2)`
		cols := splitColumns(body)
		t.Assert(len(cols), 4)
		t.Assert(cols[1], `name VARCHAR(100) DEFAULT 'a'',b'`)
		t.Assert(cols[2], `note VARCHAR(100) DEFAULT 'c'')d'`)
		t.Assert(cols[3], `price DECIMAL(10,2)`)
	})
}

func Test_ParseSQLFilesFromDir_And_GenDao(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		tmpDir := t.TempDir()
		sqlDir := filepath.Join(tmpDir, "sql")
		outDir := filepath.Join(tmpDir, "internal")
		t.AssertNil(gfile.Mkdir(sqlDir))
		t.AssertNil(gfile.Mkdir(outDir))

		err := gfile.PutContents(filepath.Join(sqlDir, "001_init.sql"), `
CREATE TABLE users (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT 'User ID',
    name VARCHAR(100) NOT NULL DEFAULT 'a'';b' COMMENT 'User''s name',
    PRIMARY KEY (id)
);
`)
		t.AssertNil(err)

		err = gfile.PutContents(filepath.Join(sqlDir, "002_alter.sql"), `
ALTER TABLE users
    ADD COLUMN email VARCHAR(200) NULL COMMENT 'Email address' AFTER name,
    ADD COLUMN status TINYINT(1) NOT NULL DEFAULT 1;
`)
		t.AssertNil(err)

		tableNames, tableFieldsMap := ParseSQLFilesFromDir(sqlDir, SQLDialectMySQL)
		t.Assert(tableNames, []string{"users"})
		t.Assert(len(tableFieldsMap["users"]), 4)
		t.Assert(tableFieldsMap["users"]["name"].Default, "a';b")
		t.Assert(tableFieldsMap["users"]["name"].Comment, "User's name")
		t.Assert(tableFieldsMap["users"]["email"].Comment, "Email address")

		// Run end-to-end offline DAO/DO/Entity/Table generation from the SQL directory.
		in := CGenDaoInput{
			Path:         outDir,
			SqlDir:       sqlDir,
			SqlType:      string(SQLDialectMySQL),
			ImportPrefix: "example.com/demo/internal",
			DaoPath:      "dao",
			TablePath:    "table",
			DoPath:       "model/do",
			EntityPath:   "model/entity",
			JsonCase:     "CamelLower",
			FileNameCase: "Snake",
			Group:        "default",
			GenTable:     true,
			genItems:     newCGenDaoInternalGenItems(),
		}
		doGenDaoFromSQLFiles(context.Background(), in)

		t.Assert(gfile.Exists(filepath.Join(outDir, "dao", "users.go")), true)
		t.Assert(gfile.Exists(filepath.Join(outDir, "dao", "internal", "users.go")), true)
		t.Assert(gfile.Exists(filepath.Join(outDir, "model", "do", "users.go")), true)
		t.Assert(gfile.Exists(filepath.Join(outDir, "model", "entity", "users.go")), true)
		t.Assert(gfile.Exists(filepath.Join(outDir, "table", "users.go")), true)
		entityCode := gfile.GetContents(filepath.Join(outDir, "model", "entity", "users.go"))
		t.Assert(strings.Contains(entityCode, "Email"), true)
		t.Assert(strings.Contains(entityCode, "Status"), true)
	})
}

func Test_classifyStatement(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(classifyStatement("CREATE TABLE users (id INT)"), SQLStatementCreateTable)
		t.Assert(classifyStatement("CREATE TEMPORARY TABLE tmp (id INT)"), SQLStatementCreateTable)
		t.Assert(classifyStatement("ALTER TABLE users ADD COLUMN email VARCHAR(100)"), SQLStatementAlterTable)
		t.Assert(classifyStatement("ALTER TABLE users RENAME TO customers"), SQLStatementRenameTable)
		t.Assert(classifyStatement("DROP TABLE IF EXISTS users"), SQLStatementDropTable)
		t.Assert(classifyStatement("RENAME TABLE old_name TO new_name"), SQLStatementRenameTable)
		t.Assert(classifyStatement("COMMENT ON COLUMN users.name IS 'User name'"), SQLStatementComment)
		t.Assert(classifyStatement("SELECT * FROM users"), SQLStatementUnknown)
		t.Assert(classifyStatement("INSERT INTO users VALUES (1)"), SQLStatementUnknown)
	})
}

func Test_unquoteIdentifier(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(unquoteIdentifier("`users`"), "users")
		t.Assert(unquoteIdentifier(`"users"`), "users")
		t.Assert(unquoteIdentifier("[users]"), "users")
		t.Assert(unquoteIdentifier("users"), "users")
		t.Assert(unquoteIdentifier("a"), "a")
	})
}

func Test_GetSQLParser(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.AssertNE(GetSQLParser(SQLDialectMySQL), nil)
		t.AssertNE(GetSQLParser(SQLDialectPgSQL), nil)
		t.AssertNE(GetSQLParser(SQLDialectMSSQL), nil)
		t.AssertNE(GetSQLParser(SQLDialectOracle), nil)
		t.AssertNE(GetSQLParser(SQLDialectSQLite), nil)
		t.AssertNil(GetSQLParser(SQLDialect("unknown")))
	})
}

func Test_extractDefaultValue(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		v, rest := extractDefaultValue("NOT NULL")
		t.AssertNil(v)
		t.Assert(rest, "NOT NULL")

		v, rest = extractDefaultValue("DEFAULT NULL COMMENT 'x'")
		t.AssertNil(v)
		t.Assert(rest, "COMMENT 'x'")

		v, rest = extractDefaultValue("DEFAULT ((0)) NOT NULL")
		t.Assert(v, "((0))")
		t.Assert(rest, "NOT NULL")

		v, rest = extractDefaultValue("DEFAULT 'a'';b' NOT NULL")
		t.Assert(v, "a';b")
		t.Assert(rest, "NOT NULL")

		v, rest = extractDefaultValueWithOptions(`DEFAULT 'it\'s; ok' NOT NULL`, true)
		t.Assert(v, "it's; ok")
		t.Assert(rest, "NOT NULL")
	})
}

func Test_extractTableName(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(extractTableName("CREATE TABLE users"), "users")
		t.Assert(extractTableName("CREATE TABLE IF NOT EXISTS users"), "users")
		t.Assert(extractTableName("CREATE TABLE `users`"), "users")
		t.Assert(extractTableName("CREATE TABLE mydb.users"), "users")
		t.Assert(extractTableName("CREATE TEMPORARY TABLE temp_users"), "temp_users")
	})
}

func Test_applyDropTable(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		tables := map[string]map[string]*gdb.TableField{
			"users": {},
			"logs":  {},
		}
		applyDropTable("DROP TABLE IF EXISTS users", tables)
		t.Assert(len(tables), 1)
		_, ok := tables["users"]
		t.Assert(ok, false)
	})
}

// Test_SQLFileRead checks missing and empty migration files without relying on Unix permissions.
func Test_SQLFileRead(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			path   = filepath.Join(t.TempDir(), "002_alter.sql")
			tables = make(map[string]map[string]*gdb.TableField)
			parser = &MySQLParser{}
		)
		err := processSQLFile(parser, path, tables)
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), path), true)
		t.AssertNil(gfile.PutContents(path, ""))
		t.AssertNil(processSQLFile(parser, path, tables))
		t.Assert(len(tables), 0)
	})
}

// Test_MigrationReplay checks that guarded DDL preserves existing columns and their order.
func Test_MigrationReplay(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		tables := make(map[string]map[string]*gdb.TableField)
		t.AssertNil(processSQL(&PgSQLParser{}, `
			CREATE TABLE users (id INT, name TEXT);
			CREATE TABLE IF NOT EXISTS users (id INT);
			CREATE TABLE IF  NOT
				EXISTS users (status TEXT);
			ALTER TABLE users ADD COLUMN IF NOT EXISTS id TEXT;
			ALTER TABLE users ADD COLUMN IF NOT EXISTS age INT;
		`, tables))
		t.Assert(len(tables), 1)
		t.Assert(len(tables["users"]), 3)
		t.Assert(strings.ToLower(tables["users"]["id"].Type), "int")
		t.Assert(tables["users"]["id"].Index, 0)
		t.Assert(tables["users"]["age"].Index, 2)
	})
}

// Test_RenamePairs checks left-to-right processing including a quoted comma.
func Test_RenamePairs(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		tables := map[string]map[string]*gdb.TableField{
			"a": {"id": {Name: "id"}}, "c": {"title": {Name: "title"}},
		}
		t.AssertNil(processSQL(&MySQLParser{}, "RENAME TABLE a TO b, c TO d, b TO `new, name`", tables))
		t.Assert(len(tables), 2)
		t.AssertNE(tables["new, name"]["id"], nil)
		t.AssertNE(tables["d"]["title"], nil)
	})
}

func Test_applyRenameTable_MySQL(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		tables := map[string]map[string]*gdb.TableField{
			"old_name": {"id": {Index: 0, Name: "id", Type: "int"}},
		}
		applyRenameTable("RENAME TABLE old_name TO new_name", tables)
		t.Assert(len(tables), 1)
		_, ok := tables["new_name"]
		t.Assert(ok, true)
	})
}

func Test_applyRenameTable_PgSQL(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		tables := map[string]map[string]*gdb.TableField{
			"old_name": {"id": {Index: 0, Name: "id", Type: "int"}},
		}
		applyRenameTable("ALTER TABLE old_name RENAME TO new_name", tables)
		t.Assert(len(tables), 1)
		_, ok := tables["new_name"]
		t.Assert(ok, true)
	})
}

// ===========================
// Abnormal/edge-case parsing tests
// ===========================

func Test_processSQL_OnlyDMLStatements(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		parser := &MySQLParser{}
		sql := `
INSERT INTO users (id, name) VALUES (1, 'Alice');
INSERT INTO users (id, name) VALUES (2, 'Bob');
DELETE FROM users WHERE id = 1;
UPDATE users SET name = 'Charlie' WHERE id = 2;
SELECT * FROM users;
`
		tables := make(map[string]map[string]*gdb.TableField)
		err := processSQL(parser, sql, tables)
		t.AssertNil(err)
		t.Assert(len(tables), 0)
	})
}

func Test_processSQL_EmptySQL(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		parser := &MySQLParser{}
		tables := make(map[string]map[string]*gdb.TableField)

		// Empty string
		err := processSQL(parser, "", tables)
		t.AssertNil(err)
		t.Assert(len(tables), 0)

		// Only whitespace and newlines
		err = processSQL(parser, "   \n\n  \t  ", tables)
		t.AssertNil(err)
		t.Assert(len(tables), 0)
	})
}

func Test_processSQL_OnlyComments(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		parser := &MySQLParser{}
		sql := `
-- This is a line comment
/* This is a block comment */
-- Another comment
`
		tables := make(map[string]map[string]*gdb.TableField)
		err := processSQL(parser, sql, tables)
		t.AssertNil(err)
		t.Assert(len(tables), 0)
	})
}

func Test_processSQL_AlterNonExistentTable(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		parser := &MySQLParser{}
		sql := `
ALTER TABLE non_existent ADD COLUMN email VARCHAR(200);
ALTER TABLE non_existent DROP COLUMN name;
ALTER TABLE non_existent MODIFY COLUMN name VARCHAR(200);
`
		tables := make(map[string]map[string]*gdb.TableField)
		err := processSQL(parser, sql, tables)
		t.AssertNil(err)
		t.Assert(len(tables), 0)
	})
}

func Test_processSQL_DropNonExistentTable(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		parser := &MySQLParser{}
		sql := `DROP TABLE IF EXISTS non_existent;`
		tables := make(map[string]map[string]*gdb.TableField)
		err := processSQL(parser, sql, tables)
		t.AssertNil(err)
		t.Assert(len(tables), 0)
	})
}

func Test_processSQL_MixedDDLAndDML(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		parser := &MySQLParser{}
		sql := `
INSERT INTO logs (msg) VALUES ('starting migration');
CREATE TABLE users (
    id INT NOT NULL AUTO_INCREMENT,
    name VARCHAR(100) NOT NULL,
    PRIMARY KEY (id)
);
INSERT INTO users (name) VALUES ('Alice');
ALTER TABLE users ADD COLUMN email VARCHAR(200);
UPDATE users SET email = 'alice@example.com' WHERE id = 1;
DELETE FROM logs WHERE msg = 'starting migration';
`
		tables := make(map[string]map[string]*gdb.TableField)
		err := processSQL(parser, sql, tables)
		t.AssertNil(err)
		// Only DDL statements should be processed; DML should be skipped.
		t.Assert(len(tables), 1)
		fields := tables["users"]
		t.Assert(len(fields), 3)
		t.Assert(fields["id"].Key, "PRI")
		t.Assert(fields["email"].Name, "email")
	})
}

func Test_processSQL_CommentOnNonExistentTable(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		parser := &PgSQLParser{}
		sql := `COMMENT ON COLUMN non_existent.col1 IS 'some comment';`
		tables := make(map[string]map[string]*gdb.TableField)
		err := processSQL(parser, sql, tables)
		t.AssertNil(err)
		t.Assert(len(tables), 0)
	})
}

func Test_processSQL_RenameNonExistentTable(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		parser := &MySQLParser{}
		sql := `RENAME TABLE non_existent TO new_name;`
		tables := make(map[string]map[string]*gdb.TableField)
		err := processSQL(parser, sql, tables)
		t.AssertNil(err)
		t.Assert(len(tables), 0)
	})
}

func Test_processSQL_DropColumnFromNonExistentTable(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		parser := &MySQLParser{}
		sql := `
CREATE TABLE users (id INT, name VARCHAR(100), PRIMARY KEY (id));
ALTER TABLE orders DROP COLUMN status;
`
		tables := make(map[string]map[string]*gdb.TableField)
		err := processSQL(parser, sql, tables)
		t.AssertNil(err)
		// users table should still exist, orders ALTER should be silently ignored.
		t.Assert(len(tables), 1)
		t.Assert(len(tables["users"]), 2)
	})
}

// ===========================
// CheckLocalTypeForFieldType Tests
// ===========================

func Test_CheckLocalTypeForFieldType(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		tests := []struct {
			fieldType string
			expected  string
		}{
			{"int(10)", "int"},
			{"int(10) unsigned", "uint"},
			{"bigint(20)", "int64"},
			{"bigint(20) unsigned", "uint64"},
			{"tinyint(1)", "int"},
			{"varchar(100)", "string"},
			{"text", "string"},
			{"datetime", "datetime"},
			{"timestamp", "datetime"},
			{"timestamptz", "datetime"},
			{"date", "date"},
			{"time", "time"},
			{"json", "json"},
			{"jsonb", "jsonb"},
			{"float", "float64"},
			{"double", "float64"},
			{"decimal(10,2)", "string"},
			{"bool", "bool"},
			{"boolean", "bool"},
			{"blob", "[]byte"},
			{"binary(16)", "[]byte"},
			{"bit(1)", "bool"},
		}
		for _, tt := range tests {
			localType, err := gdb.CheckLocalTypeForFieldType(tt.fieldType)
			t.AssertNil(err)
			t.Assert(string(localType), tt.expected)
		}
	})
}
