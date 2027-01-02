package gbase8s

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/glog"
	"github.com/gogf/gf/v2/test/gtest"
)

// recordedDriver uses the real adapter but supplies a local database/sql pool.
type recordedDriver struct {
	*Driver
	pool  *sql.DB
	pools map[string]*sql.DB
}

// New installs the adapter on the real GoFrame core.
func (d recordedDriver) New(core *gdb.Core, _ *gdb.ConfigNode) (gdb.DB, error) {
	d.Driver = &Driver{Core: core}
	return d, nil
}

// Open returns the recorder without making a connection to the network.
func (d recordedDriver) Open(config *gdb.ConfigNode) (*sql.DB, error) {
	if pool := d.pools[config.Name]; pool != nil {
		return pool, nil
	}
	if d.pool == nil {
		return nil, errors.New("unexpected database: " + config.Name)
	}
	return d.pool, nil
}

// newSQLRecorder configures exact matching and checks all expected calls on cleanup.
func newSQLRecorder(t *testing.T) (*sql.DB, sqlmock.Sqlmock) {
	t.Helper()
	pool, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		mock.ExpectClose()
		if err := pool.Close(); err != nil {
			t.Error(err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
	return pool, mock
}

// newRecordedDB creates an adapter with a single exact-match recorder.
func newRecordedDB(t *testing.T) (gdb.DB, sqlmock.Sqlmock) {
	t.Helper()
	pool, mock := newSQLRecorder(t)
	config := testConfig()
	config.Type = "gbase8s_recorded"
	if err := gdb.Register(config.Type, recordedDriver{pool: pool}); err != nil {
		t.Fatal(err)
	}
	db, err := gdb.New(config)
	if err != nil {
		t.Fatal(err)
	}
	return db, mock
}

// sampleFields includes a composite key and an optional value with a SQL NULL default.
func sampleFields() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"column_name", "column_type", "is_nullable", "column_default", "column_key", "extra", "column_comment"}).
		AddRow("id", "bigint", "NO", nil, "PRI", "auto_increment", "id comment").
		AddRow("tenant", "integer", "NO", nil, "PRI", "", "").
		AddRow("note", "varchar(40)", "YES", nil, "", "", "")
}

// TestCatalogCalls checks bound catalog inputs, independent scopes, column order and caching.
func TestCatalogCalls(t *testing.T) {
	db, mock := newRecordedDB(t)
	gtest.C(t, func(t *gtest.T) {
		ctx := context.Background()
		mock.ExpectQuery(tablesQuery).WithoutArgs().WillReturnRows(sqlmock.NewRows([]string{"TABLE_NAME"}).AddRow("items"))
		tables, err := db.Tables(ctx)
		t.AssertNil(err)
		t.Assert(tables, []string{"items"})
		mock.ExpectQuery(fieldsQuery).WithArgs("items").WillReturnRows(sampleFields())
		fields, err := db.TableFields(ctx, "`sample`.`Items`")
		t.AssertNil(err)
		t.Assert(fields["id"].Key, "PRI")
		t.Assert(fields["tenant"].Key, "PRI")
		t.Assert(fields["note"].Index, 2)
		t.AssertNil(fields["note"].Default)
		_, err = db.TableFields(ctx, "`sample`.`Items`")
		t.AssertNil(err)
		mock.ExpectQuery(fieldsQuery).WithArgs("items").WillReturnRows(sqlmock.NewRows([]string{"column_name"}))
		fields, err = db.TableFields(ctx, "items", "second")
		t.AssertNil(err)
		t.Assert(len(fields), 0)
		_, err = db.TableFields(ctx, "other_owner.items")
		t.Assert(gerror.Code(err), gcode.CodeNotSupported)
	})
}

// TestCatalogCacheNames checks that read, clear and seed share the same key for equivalent identifiers.
func TestCatalogCacheNames(t *testing.T) {
	db, mock := newRecordedDB(t)
	gtest.C(t, func(t *gtest.T) {
		ctx := context.Background()
		mock.ExpectQuery(fieldsQuery).WithArgs("items").WillReturnRows(sampleFields())
		fields, err := db.TableFields(ctx, "`sample`.`Items`")
		t.AssertNil(err)
		t.AssertNE(fields["note"], nil)
		t.AssertNil(db.GetCore().ClearTableFields(ctx, "items"))
		mock.ExpectQuery(fieldsQuery).WithArgs("items").WillReturnRows(sampleFields().RowError(0, errors.New("catalog refreshed")))
		_, err = db.TableFields(ctx, "`sample`.`Items`")
		t.AssertNE(err, nil)

		seed := map[string]*gdb.TableField{"seed": {Name: "seed"}}
		t.AssertNil(db.GetCore().SetTableFields(ctx, "Items", seed))
		fields, err = db.TableFields(ctx, "`sample`.`Items`")
		t.AssertNil(err)
		t.Assert(fields, seed)
		_, err = db.TableFields(ctx, "`other`.`Items`")
		t.Assert(gerror.Code(err), gcode.CodeNotSupported)
	})
}

// newRoutedDB gives the configured default and alternate databases independent pools.
func newRoutedDB(t *testing.T) (gdb.DB, sqlmock.Sqlmock, sqlmock.Sqlmock) {
	t.Helper()
	defaultPool, defaultMock := newSQLRecorder(t)
	otherPool, otherMock := newSQLRecorder(t)
	config := testConfig()
	config.Type = "gbase8s_routed"
	if err := gdb.Register(config.Type, recordedDriver{pools: map[string]*sql.DB{config.Name: defaultPool, "other": otherPool}}); err != nil {
		t.Fatal(err)
	}
	if err := gdb.SetConfigGroup(t.Name(), gdb.ConfigGroup{config}); err != nil {
		t.Fatal(err)
	}
	db, err := gdb.NewByGroup(t.Name())
	if err != nil {
		t.Fatal(err)
	}
	return db, defaultMock, otherMock
}

// TestAlternateDatabaseWrites verifies that both metadata and SQL use the selected database.
func TestAlternateDatabaseWrites(t *testing.T) {
	db, defaultMock, otherMock := newRoutedDB(t)
	gtest.C(t, func(t *gtest.T) {
		ctx := context.Background()
		defaultMock.ExpectQuery(fieldsQuery).WithArgs("items").WillReturnRows(sqlmock.NewRows(
			[]string{"column_name", "column_type", "is_nullable"}).AddRow("id", "integer", "NO"))
		fields, err := db.TableFields(ctx, "`items`")
		t.AssertNil(err)
		t.AssertNil(fields["note"])

		otherMock.ExpectQuery(fieldsQuery).WithArgs("items").WillReturnRows(sampleFields())
		otherMock.ExpectExec("INSERT INTO `items`(`id`,`note`) VALUES(:1,:2)").WithArgs(7, "other").
			WillReturnResult(sqlmock.NewResult(0, 1))
		model := db.Model("items").Ctx(ctx).Schema("other").Safe()
		_, err = model.Insert(gdb.Map{"id": 7, "note": "other"})
		t.AssertNil(err)
		otherMock.ExpectExec("UPDATE `items` SET `note`=:1 WHERE `id`=:2").WithArgs("updated", 7).
			WillReturnResult(sqlmock.NewResult(0, 1))
		_, err = model.Where("id", 7).Update(gdb.Map{"note": "updated"})
		t.AssertNil(err)
		t.Assert(db.GetSchema(), "sample")
	})
}

// TestAlternateDatabaseCatalogInTransaction rejects cross-database reads without caching the wrong columns.
func TestAlternateDatabaseCatalogInTransaction(t *testing.T) {
	db, defaultMock, otherMock := newRoutedDB(t)
	gtest.C(t, func(t *gtest.T) {
		ctx := context.Background()
		other := db.Schema("other")
		defaultMock.ExpectBegin()
		defaultMock.ExpectCommit()
		err := db.TransactionWithOptions(ctx, gdb.DefaultTxOptions(), func(ctx context.Context, tx gdb.TX) error {
			d := &Driver{Core: other.GetCore()}
			result, err := d.DoInsert(ctx, tx, "items", gdb.List{{"note": "other"}}, gdb.DoInsertOption{})
			t.Assert(gerror.Code(err), gcode.CodeNotSupported)
			t.AssertNil(result)
			_, err = other.TableFields(ctx, "items")
			t.Assert(gerror.Code(err), gcode.CodeNotSupported)
			_, err = other.Tables(ctx)
			t.Assert(gerror.Code(err), gcode.CodeNotSupported)
			return nil
		})
		t.AssertNil(err)
		otherMock.ExpectQuery(fieldsQuery).WithArgs("items").WillReturnRows(sampleFields())
		fields, err := other.TableFields(ctx, "items")
		t.AssertNil(err)
		t.AssertNE(fields["note"], nil)

		defaultMock.ExpectBegin()
		defaultMock.ExpectCommit()
		err = db.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
			_, err := other.TableFields(ctx, "`items`")
			t.Assert(gerror.Code(err), gcode.CodeNotSupported)
			return nil
		})
		t.AssertNil(err)

		otherMock.ExpectBegin()
		otherMock.ExpectCommit()
		err = other.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
			fields, err := other.TableFields(ctx, "Items")
			t.AssertNil(err)
			t.AssertNE(fields["note"], nil)
			return nil
		})
		t.AssertNil(err)
	})
}

// TestSQLFlow verifies that ordinary execution, slice/Raw expansion and Prepare preserve bindings.
func TestSQLFlow(t *testing.T) {
	db, mock := newRecordedDB(t)
	gtest.C(t, func(t *gtest.T) {
		ctx := context.Background()
		mock.ExpectQuery("SELECT id FROM items WHERE id IN (:1,:2) ORDER BY id LIMIT 1,1").WithArgs(4, 9).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(9))
		rows, err := db.Query(ctx, "SELECT id FROM items WHERE id IN (?) ORDER BY id LIMIT 1,1", []int{4, 9})
		t.AssertNil(err)
		t.Assert(rows[0]["id"].Int(), 9)
		mock.ExpectExec("UPDATE items SET note = NULL WHERE id = :1").WithArgs(9).WillReturnResult(sqlmock.NewResult(771, 1))
		result, err := db.Exec(ctx, "UPDATE items SET note = ? WHERE id = ?", gdb.Raw("NULL"), 9)
		t.AssertNil(err)
		n, err := result.RowsAffected()
		t.AssertNil(err)
		t.Assert(n, int64(1))
		_, err = result.LastInsertId()
		t.Assert(gerror.Code(err), gcode.CodeNotSupported)
		mock.ExpectExec("UPDATE items SET note = NULL, tenant = 42 WHERE id = :1").WithArgs(7).
			WillReturnResult(sqlmock.NewResult(0, 1))
		_, err = db.Exec(ctx, "UPDATE items SET note = ?, tenant = ? WHERE id = ?", gdb.Raw("NULL"), gdb.Raw("42"), 7)
		t.AssertNil(err)
		mock.ExpectExec("UPDATE items SET note = '??', tenant = 42 WHERE id IN (:1,:2)").WithArgs(7, 8).
			WillReturnResult(sqlmock.NewResult(0, 2))
		_, err = db.Exec(ctx, "UPDATE items SET note = ?, tenant = ? WHERE id IN (?)", gdb.Raw("'??'"), gdb.Raw("42"), []int{7, 8})
		t.AssertNil(err)
		mock.ExpectPrepare("DELETE FROM items WHERE note <> '?' AND id = :1").WillBeClosed().
			ExpectExec().WithArgs(9).WillReturnResult(sqlmock.NewResult(771, 1))
		stmt, err := db.Prepare(ctx, "DELETE FROM items WHERE note <> '?' AND id = ?")
		t.AssertNil(err)
		result, err = stmt.ExecContext(ctx, 9)
		t.AssertNil(err)
		_, err = result.LastInsertId()
		t.Assert(gerror.Code(err), gcode.CodeNotSupported)
		t.AssertNil(stmt.Close())
		_, err = db.Query(ctx, "SELECT '?' FROM items WHERE id IN (?)", []int{4, 9})
		t.Assert(gerror.Code(err), gcode.CodeInvalidParameter)
	})
}

// TestPreparedQueryRow checks the public prepared statement API through the adapter.
func TestPreparedQueryRow(t *testing.T) {
	db, mock := newRecordedDB(t)
	db.GetConfig().QueryTimeout = time.Second
	gtest.C(t, func(t *gtest.T) {
		ctx := context.Background()
		const query = "SELECT note FROM items WHERE id = :1"
		mock.ExpectPrepare(query).WillBeClosed()
		stmt, err := db.Prepare(ctx, "SELECT note FROM items WHERE id = ?")
		t.AssertNil(err)
		defer func() { t.AssertNil(stmt.Close()) }()

		mock.ExpectQuery(query).WithArgs(7).WillReturnRows(sqlmock.NewRows([]string{"note"}).AddRow("found"))
		var note string
		row := stmt.QueryRowContext(ctx, 7)
		runtime.Gosched()
		t.AssertNil(row.Scan(&note))
		t.Assert(note, "found")

		mock.ExpectQuery(query).WithArgs(8).WillReturnRows(sqlmock.NewRows([]string{"note"}))
		t.Assert(stmt.QueryRow(8).Scan(&note), sql.ErrNoRows)

		var log bytes.Buffer
		logger := glog.New()
		logger.SetWriter(&log)
		db.SetLogger(logger)
		db.SetDebug(true)
		sentinel := errors.New("query failed")
		mock.ExpectQuery(query).WithArgs(9).WillReturnError(sentinel)
		t.Assert(errors.Is(stmt.QueryRowContext(ctx, 9).Scan(&note), sentinel), true)
		t.Assert(strings.Contains(log.String(), "Error: "+sentinel.Error()), true)

		mock.ExpectQuery(query).WithArgs(9).WillReturnError(sentinel)
		failedRows, err := stmt.QueryContext(ctx, 9)
		t.Assert(errors.Is(err, sentinel), true)
		t.AssertNil(failedRows)

		mock.ExpectQuery(query).WithArgs(10).WillReturnRows(sqlmock.NewRows([]string{"note"}).AddRow("streamed"))
		rows, err := stmt.QueryContext(ctx, 10)
		t.AssertNil(err)
		defer func() { t.AssertNil(rows.Close()) }()
		runtime.Gosched()
		t.Assert(rows.Next(), true)
		t.AssertNil(rows.Scan(&note))
		t.Assert(note, "streamed")
	})
}

// TestModelWrites verifies single-row model inserts and the pre-execution guards.
func TestModelWrites(t *testing.T) {
	db, mock := newRecordedDB(t)
	gtest.C(t, func(t *gtest.T) {
		ctx := context.Background()
		mock.ExpectQuery(fieldsQuery).WithArgs("items").WillReturnRows(sampleFields())
		mock.ExpectExec("INSERT INTO `items`(`id`,`tenant`,`note`) VALUES(:1,:2,:3)").WithArgs(7, 2, "中文").
			WillReturnResult(sqlmock.NewResult(771, 1))
		type row struct{ Id, Tenant, Note any }
		model := db.Model("items").Ctx(ctx)
		result, err := model.Insert(row{7, 2, "中文"})
		t.AssertNil(err)
		n, err := result.RowsAffected()
		t.AssertNil(err)
		t.Assert(n, int64(1))
		_, err = result.LastInsertId()
		t.Assert(gerror.Code(err), gcode.CodeNotSupported)
		for _, insert := range []func() (sql.Result, error){
			func() (sql.Result, error) { return model.Save(row{7, 2, "a"}) },
			func() (sql.Result, error) { return model.Replace(row{7, 2, "a"}) },
			func() (sql.Result, error) { return model.InsertIgnore(row{7, 2, "a"}) },
		} {
			_, err = insert()
			t.Assert(gerror.Code(err), gcode.CodeNotSupported)
		}
	})
}

// TestSingleRowBatches checks that Batch(1) keeps the caller's selected statement size and transaction.
func TestSingleRowBatches(t *testing.T) {
	type row struct{ Id, Tenant, Note any }
	const insert = "INSERT INTO `items`(`id`,`tenant`,`note`) VALUES(:1,:2,:3)"
	t.Run("affected rows", func(t *testing.T) {
		db, mock := newRecordedDB(t)
		gtest.C(t, func(t *gtest.T) {
			mock.ExpectQuery(fieldsQuery).WithArgs("items").WillReturnRows(sampleFields())
			mock.ExpectExec(insert).WithArgs(7, 2, "first").WillReturnResult(sqlmock.NewResult(771, 1))
			mock.ExpectExec(insert).WithArgs(8, 2, nil).WillReturnResult(sqlmock.NewResult(772, 1))
			result, err := db.Model("items").Batch(1).Insert([]row{{7, 2, "first"}, {8, 2, nil}})
			t.AssertNil(err)
			n, err := result.RowsAffected()
			t.AssertNil(err)
			t.Assert(n, int64(2))
			_, err = result.LastInsertId()
			t.Assert(gerror.Code(err), gcode.CodeNotSupported)
		})
	})
	t.Run("keeps mixed field sets in input order", func(t *testing.T) {
		db, mock := newRecordedDB(t)
		gtest.C(t, func(t *gtest.T) {
			mock.ExpectQuery(fieldsQuery).WithArgs("items").WillReturnRows(sampleFields())
			mock.ExpectExec(insert).WithArgs(7, 2, "first").WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectExec("INSERT INTO `items`(`id`,`tenant`) VALUES(:1,:2)").WithArgs(8, 2).
				WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectExec(insert).WithArgs(9, 2, nil).WillReturnResult(sqlmock.NewResult(0, 1))
			result, err := db.Model("items").Batch(1).Insert(gdb.List{
				{"id": 7, "tenant": 2, "note": "first"},
				{"id": 8, "tenant": 2},
				{"id": 9, "tenant": 2, "note": nil},
			})
			t.AssertNil(err)
			n, err := result.RowsAffected()
			t.AssertNil(err)
			t.Assert(n, int64(3))
		})
	})
	t.Run("rolls back after a later failure", func(t *testing.T) {
		db, mock := newRecordedDB(t)
		gtest.C(t, func(t *gtest.T) {
			ctx := context.Background()
			duplicate := errors.New("duplicate primary key")
			mock.ExpectBegin()
			mock.ExpectQuery(fieldsQuery).WithArgs("items").WillReturnRows(sampleFields())
			mock.ExpectExec(insert).WithArgs(7, 2, "first").WillReturnResult(sqlmock.NewResult(771, 1))
			mock.ExpectExec(insert).WithArgs(7, 2, "duplicate").WillReturnError(duplicate)
			mock.ExpectRollback()
			err := db.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
				_, err := tx.Model("items").Ctx(ctx).Batch(1).Insert([]row{
					{7, 2, "first"}, {7, 2, "duplicate"}, {8, 2, "never executed"},
				})
				return err
			})
			t.Assert(errors.Is(err, duplicate), true)
		})
	})
}

// Equal-width rows with different columns require separate writes, even when the second one fails.
func TestMixedBatchFailure(t *testing.T) {
	for _, failure := range []string{"execution", "affected rows"} {
		t.Run(failure, func(t *testing.T) {
			db, mock := newRecordedDB(t)
			gtest.C(t, func(t *gtest.T) {
				sentinel := errors.New("second insert failed")
				mock.ExpectQuery(fieldsQuery).WithArgs("items").WillReturnRows(sampleFields())
				mock.ExpectExec("INSERT INTO `items`(`tenant`) VALUES(:1)").WithArgs(2).WillReturnResult(sqlmock.NewResult(0, 1))
				second := mock.ExpectExec("INSERT INTO `items`(`note`) VALUES(:1)").WithArgs("second")
				if failure == "execution" {
					second.WillReturnError(sentinel)
				} else {
					second.WillReturnResult(sqlmock.NewErrorResult(sentinel))
				}
				result, err := db.Model("items").Batch(2).Insert(gdb.List{{"tenant": 2}, {"note": "second"}})
				t.Assert(errors.Is(err, sentinel), true)
				n, err := result.RowsAffected()
				t.AssertNil(err)
				t.Assert(n, int64(1))
			})
		})
	}
}

// TestMultiValueBatches verifies batch boundaries and aggregate affected rows.
func TestMultiValueBatches(t *testing.T) {
	db, mock := newRecordedDB(t)
	gtest.C(t, func(t *gtest.T) {
		mock.ExpectQuery(fieldsQuery).WithArgs("items").WillReturnRows(sampleFields())
		mock.ExpectExec("INSERT INTO `items`(`id`,`tenant`,`note`) VALUES(:1,:2,:3),(:4,:5,:6)").
			WithArgs(1, 2, "first", 2, 2, nil).WillReturnResult(sqlmock.NewResult(771, 2))
		mock.ExpectExec("INSERT INTO `items`(`id`,`tenant`,`note`) VALUES(:1,:2,:3)").
			WithArgs(3, 2, "last").WillReturnResult(sqlmock.NewResult(772, 1))
		result, err := db.Model("items").Batch(2).Insert([]struct{ Id, Tenant, Note any }{
			{1, 2, "first"}, {2, 2, nil}, {3, 2, "last"},
		})
		t.AssertNil(err)
		n, err := result.RowsAffected()
		t.AssertNil(err)
		t.Assert(n, int64(3))
		_, err = result.LastInsertId()
		t.Assert(gerror.Code(err), gcode.CodeNotSupported)

		link, err := db.GetCore().MasterLink()
		t.AssertNil(err)
		_, err = db.DoInsert(context.Background(), link, "items", gdb.List{
			{"id": 4, "tenant": 2}, {},
		}, gdb.DoInsertOption{BatchCount: 2})
		t.Assert(gerror.Code(err), gcode.CodeInvalidParameter)
	})
}

// TestTargetedConflictWrites exercises native MERGE without assuming MySQL's any-unique-key semantics.
func TestTargetedConflictWrites(t *testing.T) {
	db, mock := newRecordedDB(t)
	const (
		merge  = "MERGE INTO `app`.`items` d USING (SELECT :1 AS `id`,:2 AS `note`,:3 AS `tenant` FROM systables WHERE tabid = 1) s ON d.`id` = s.`id` AND d.`tenant` = s.`tenant`"
		insert = " WHEN NOT MATCHED THEN INSERT (`id`,`note`,`tenant`) VALUES (s.`id`,s.`note`,s.`tenant`)"
	)
	gtest.C(t, func(t *gtest.T) {
		type row struct{ Id, Tenant, Note any }
		mock.ExpectQuery(fieldsQuery).WithArgs("items").WillReturnRows(sampleFields())
		mock.ExpectQuery(mergePrimaryKeyQuery).WithArgs("items").WillReturnRows(sampleMergePrimaryKey())
		mock.ExpectExec(merge+" WHEN MATCHED THEN UPDATE SET `note` = s.`note`"+insert).
			WithArgs(7, "changed", 2).WillReturnResult(sqlmock.NewResult(771, 1))

		model := db.Model("items").Safe().OnConflict("ID", "TENANT")
		result, err := model.OnDuplicate("NOTE").Save(row{7, 2, "changed"})
		t.AssertNil(err)
		n, err := result.RowsAffected()
		t.AssertNil(err)
		t.Assert(n, int64(1))
		_, err = result.LastInsertId()
		t.Assert(gerror.Code(err), gcode.CodeNotSupported)

		mock.ExpectQuery(mergePrimaryKeyQuery).WithArgs("items").WillReturnRows(sampleMergePrimaryKey())
		mock.ExpectExec(merge+insert).WithArgs(7, nil, 2).WillReturnResult(sqlmock.NewResult(771, 0))
		result, err = model.InsertIgnore(row{7, 2, nil})
		t.AssertNil(err)
		n, err = result.RowsAffected()
		t.AssertNil(err)
		t.Assert(n, int64(0))

		mock.ExpectQuery(mergePrimaryKeyQuery).WithArgs("items").WillReturnRows(sampleMergePrimaryKey())
		_, err = model.OnConflict("id").Save(row{7, 2, "must not update"})
		t.Assert(gerror.Code(err), gcode.CodeNotSupported)
		mock.ExpectQuery(mergePrimaryKeyQuery).WithArgs("items").WillReturnRows(sampleMergePrimaryKey())
		mock.ExpectExec(merge+insert).WithArgs(7, "must not update", 2).WillReturnResult(sqlmock.NewResult(0, 0))
		_, err = model.OnDuplicateEx("NOTE").Save(row{7, 2, "must not update"})
		t.AssertNil(err)
		_, err = model.OnDuplicate(gdb.Raw("note = 'raw SQL'")).Save(row{7, 2, "must not update"})
		t.Assert(gerror.Code(err), gcode.CodeNotSupported)
	})
}

// sampleMergePrimaryKey mirrors the enabled composite key returned by the server catalog.
func sampleMergePrimaryKey() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"table_owner", "column_name"}).AddRow("app", "id").AddRow("app", "tenant")
}

func TestSpecialWritesSQLPreview(t *testing.T) {
	db, mock := newRecordedDB(t)
	gtest.C(t, func(t *gtest.T) {
		mock.ExpectQuery(fieldsQuery).WithArgs("items").WillReturnRows(sampleFields())
		mock.ExpectQuery(mergePrimaryKeyQuery).WithArgs("items").WillReturnRows(sampleMergePrimaryKey())
		query, err := gdb.ToSQL(context.Background(), func(ctx context.Context) error {
			_, err := db.Model("items").Ctx(ctx).OnConflict("id", "tenant").Save(gdb.Map{"id": 7, "tenant": 2, "note": "preview"})
			return err
		})
		t.AssertNil(err)
		t.Assert(query, "MERGE INTO `app`.`items` d USING (SELECT 7 AS `id`,'preview' AS `note`,2 AS `tenant` FROM systables WHERE tabid = 1) s ON d.`id` = s.`id` AND d.`tenant` = s.`tenant` WHEN MATCHED THEN UPDATE SET `note` = s.`note` WHEN NOT MATCHED THEN INSERT (`id`,`note`,`tenant`) VALUES (s.`id`,s.`note`,s.`tenant`)")

		mock.ExpectQuery(generatedKeyFieldsQuery).WithArgs("items").WillReturnRows(sqlmock.NewRows(
			[]string{"table_owner", "column_name", "is_primary"}).AddRow("app", "id", 1))
		query, err = gdb.ToSQL(context.Background(), func(ctx context.Context) error {
			_, err := db.InsertAndGetId(ctx, "items", gdb.Map{"tenant": 2, "note": "preview"})
			return err
		})
		t.AssertNil(err)
		t.Assert(query, "INSERT INTO `app`.`items`(`note`,`tenant`) VALUES('preview',2)")

		query, err = gdb.ToSQL(context.Background(), func(ctx context.Context) error {
			_, err := db.Exec(ctx, "UPDATE items SET note = '?' WHERE id = ? /* :1 ? */", 7)
			return err
		})
		t.AssertNil(err)
		t.Assert(query, "UPDATE items SET note = '?' WHERE id = 7 /* :1 ? */")
	})
}

func TestInsertErrorsAfterWriteInvalidateNamedCache(t *testing.T) {
	for _, operation := range []string{"batch", "mixed batch", "first write failed", "affected rows failed", "generated key"} {
		t.Run(operation, func(t *testing.T) {
			db, mock := newRecordedDB(t)
			gtest.C(t, func(t *gtest.T) {
				const query = "SELECT `note` FROM `items`"
				mock.ExpectQuery(fieldsQuery).WithArgs("items").WillReturnRows(sampleFields())
				mock.ExpectQuery(query).WillReturnRows(sqlmock.NewRows([]string{"note"}).AddRow("before"))
				read := db.Model("items").Fields("note").Cache(gdb.CacheOption{Name: "items-notes"})
				before, err := read.All()
				t.AssertNil(err)
				t.Assert(before[0]["note"].String(), "before")

				failed := errors.New("insert or key lookup failed")
				write := db.Model("items").Cache(gdb.CacheOption{Name: "items-notes", Duration: -1})
				const insert = "INSERT INTO `items`(`tenant`,`note`) VALUES(:1,:2)"
				type row struct{ Tenant, Note any }
				switch operation {
				case "batch", "mixed batch":
					rows := gdb.List{{"tenant": 2, "note": "after"}, {"tenant": 2, "note": "failed"}}
					wantAffected := int64(1)
					if operation == "mixed batch" {
						mock.ExpectExec("INSERT INTO `items`(`tenant`) VALUES(:1)").WithArgs(2).
							WillReturnResult(sqlmock.NewResult(0, 1))
						rows = append(gdb.List{{"tenant": 2}}, rows...)
						wantAffected++
					}
					mock.ExpectExec(insert).WithArgs(2, "after").WillReturnResult(sqlmock.NewResult(0, 1))
					mock.ExpectExec(insert).WithArgs(2, "failed").WillReturnError(failed)
					result, insertErr := write.Batch(1).Insert(rows)
					err = insertErr
					t.AssertNE(result, nil)
					affected, affectedErr := result.RowsAffected()
					t.AssertNil(affectedErr)
					t.Assert(affected, wantAffected)
				case "first write failed":
					mock.ExpectExec(insert).WithArgs(2, "failed").WillReturnError(failed)
					result, insertErr := write.Batch(1).Insert(gdb.List{{"tenant": 2, "note": "failed"}, {"tenant": 2}})
					err = insertErr
					t.AssertNil(result)
				case "affected rows failed":
					// The database executed the write before the driver failed to report its count.
					mock.ExpectExec(insert).WithArgs(2, "after").WillReturnResult(sqlmock.NewErrorResult(failed))
					result, insertErr := write.Insert(gdb.Map{"tenant": 2, "note": "after"})
					err = insertErr
					t.AssertNE(result, nil)
					_, affectedErr := result.RowsAffected()
					t.Assert(errors.Is(affectedErr, failed), true)
				case "generated key":
					mock.ExpectQuery(generatedKeyFieldsQuery).WithArgs("items").WillReturnRows(sqlmock.NewRows(
						[]string{"table_owner", "column_name", "is_primary"}).AddRow("app", "id", 1))
					mock.ExpectExec("INSERT INTO `app`.`items`(`note`,`tenant`) VALUES(:1,:2)").
						WithArgs("after", 2).WillReturnResult(sqlmock.NewResult(0, 1))
					mock.ExpectQuery(generatedKeyQuery).WillReturnError(failed)
					_, err = write.InsertAndGetId(row{2, "after"})
				}
				t.Assert(errors.Is(err, failed), true)
				wantNote := "before"
				if operation != "first write failed" {
					wantNote = "after"
					mock.ExpectQuery(query).WillReturnRows(sqlmock.NewRows([]string{"note"}).AddRow(wantNote))
				}
				after, err := read.All()
				t.AssertNil(err)
				t.Assert(after[0]["note"].String(), wantNote)
			})
		})
	}
}

// TestGeneratedID checks model key retrieval on the same write connection and failure before an unsafe insert.
func TestGeneratedID(t *testing.T) {
	db, mock := newRecordedDB(t)
	gtest.C(t, func(t *gtest.T) {
		type row struct{ Tenant, Note any }
		mock.ExpectQuery(fieldsQuery).WithArgs("items").WillReturnRows(sampleFields())
		mock.ExpectQuery(generatedKeyFieldsQuery).WithArgs("items").WillReturnRows(sqlmock.NewRows(
			[]string{"table_owner", "column_name", "is_primary"}).AddRow("app", "id", 1))
		mock.ExpectExec("INSERT INTO `app`.`items`(`note`,`tenant`) VALUES(:1,:2)").
			WithArgs("generated", 2).WillReturnResult(sqlmock.NewResult(999, 1))
		mock.ExpectQuery(generatedKeyQuery).WithoutArgs().WillReturnRows(sqlmock.NewRows([]string{"generated_key"}).AddRow("9007199254741111"))
		key, err := db.Model("items").InsertAndGetId(row{2, "generated"})
		t.AssertNil(err)
		t.Assert(key, int64(9007199254741111))

		mock.ExpectQuery(generatedKeyFieldsQuery).WithArgs("items").WillReturnRows(sqlmock.NewRows(
			[]string{"table_owner", "column_name", "is_primary"}).AddRow("app", "id", 1))
		_, err = db.Model("items").InsertAndGetId(struct{ Id, Tenant any }{42, 2})
		t.Assert(gerror.Code(err), gcode.CodeNotSupported)
	})
}

// Only reserving a dedicated connection returns this error; pooled queries use the recorded link.
type unavailablePool struct {
	gdb.Link
	err error
}

func (p unavailablePool) Conn(context.Context) (*sql.Conn, error) {
	return nil, p.err
}

// Generated IDs require exclusive use of the write connection, with no fallback to pooled queries.
func TestGeneratedIDConnectionErrors(t *testing.T) {
	db, _ := newRecordedDB(t)
	gtest.C(t, func(t *gtest.T) {
		link, err := db.GetCore().MasterLink()
		t.AssertNil(err)
		var (
			d      = &Driver{Core: db.GetCore()}
			row    = gdb.List{{"note": "one"}}
			option = gdb.DoInsertOption{ReturnGeneratedID: true}
		)
		result, err := d.DoInsert(t.Context(), struct{ gdb.Link }{link}, "items", row, option)
		t.Assert(gerror.Code(err), gcode.CodeNotSupported)
		t.AssertNil(result)

		sentinel := errors.New("connection reservation failed")
		result, err = d.DoInsert(t.Context(), unavailablePool{link, sentinel}, "items", row, option)
		t.Assert(errors.Is(err, sentinel), true)
		t.AssertNil(result)
	})
}

// TestGeneratedIDWithTransactionContext checks that DB writes use the connection already held by the transaction.
func TestGeneratedIDWithTransactionContext(t *testing.T) {
	db, mock := newRecordedDB(t)
	gtest.C(t, func(t *gtest.T) {
		pool, err := db.Master()
		t.AssertNil(err)
		pool.SetMaxOpenConns(1)
		mock.ExpectBegin()
		mock.ExpectQuery(fieldsQuery).WithArgs("items").WillReturnRows(sampleFields())
		mock.ExpectQuery(generatedKeyFieldsQuery).WithArgs("items").WillReturnRows(sqlmock.NewRows(
			[]string{"table_owner", "column_name", "is_primary"}).AddRow("app", "id", 1))
		mock.ExpectExec("INSERT INTO `app`.`items`(`note`,`tenant`) VALUES(:1,:2)").
			WithArgs("generated", 2).WillReturnResult(sqlmock.NewResult(999, 1))
		mock.ExpectQuery(generatedKeyQuery).WithoutArgs().WillReturnRows(sqlmock.NewRows([]string{"generated_key"}).AddRow("42"))
		mock.ExpectRollback()
		abort := errors.New("abort after generated key")
		err = db.Transaction(context.Background(), func(ctx context.Context, _ gdb.TX) error {
			ctx, cancel := context.WithTimeout(ctx, time.Second)
			defer cancel()
			key, err := db.InsertAndGetId(ctx, "items", struct{ Tenant, Note any }{2, "generated"})
			if err != nil {
				return err
			}
			t.Assert(key, int64(42))
			return abort
		})
		if !errors.Is(err, abort) {
			t.Fatalf("expected rollback after reading the key, got %v", err)
		}
	})
}

// TestTransactions checks context routing, prepared execution, commit and rollback.
func TestTransactions(t *testing.T) {
	db, mock := newRecordedDB(t)
	gtest.C(t, func(t *gtest.T) {
		ctx := context.Background()
		mock.ExpectBegin()
		mock.ExpectPrepare("UPDATE items SET note = :1 WHERE id = :2").WillBeClosed().
			ExpectExec().WithArgs("value", 1).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
		err := db.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
			stmt, err := tx.Prepare("UPDATE items SET note = ? WHERE id = ?")
			if err != nil {
				return err
			}
			_, err = stmt.ExecContext(ctx, "value", 1)
			return errors.Join(err, stmt.Close())
		})
		t.AssertNil(err)
		sentinel := errors.New("abort transaction")
		mock.ExpectBegin()
		mock.ExpectExec("DELETE FROM items WHERE id = :1").WithArgs(1).WillReturnError(sentinel)
		mock.ExpectRollback()
		err = db.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
			_, err := db.Exec(ctx, "DELETE FROM items WHERE id = ?", 1)
			return err
		})
		t.Assert(errors.Is(err, sentinel), true)
		for _, opts := range []gdb.TxOptions{{ReadOnly: true}, {Isolation: sql.LevelSerializable}} {
			_, err = db.BeginWithOptions(ctx, opts)
			t.Assert(gerror.Code(err), gcode.CodeNotSupported)
		}
		mock.ExpectBegin()
		mock.ExpectCommit()
		err = db.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
			err := tx.TransactionWithOptions(ctx, gdb.TxOptions{ReadOnly: true}, func(context.Context, gdb.TX) error {
				t.Fatal("unsupported options must not start a callback on an existing transaction")
				return nil
			})
			t.Assert(gerror.Code(err), gcode.CodeNotSupported)
			return nil
		})
		t.AssertNil(err)
	})
}
