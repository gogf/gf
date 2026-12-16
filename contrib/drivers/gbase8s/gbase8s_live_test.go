package gbase8s

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/test/gtest"
	"github.com/gogf/gf/v2/util/gmeta"
)

// TestLiveGBase8s verifies SQL mode, native binding, catalog access, CRUD and rollback.
func TestLiveGBase8s(t *testing.T) {
	db, ctx := openLiveDB(t)
	table := createLiveTable(t, db, ctx, "(id INTEGER NOT NULL PRIMARY KEY, note VARCHAR(60))")
	checkLiveCRUD(t, db, ctx, table)
	checkLiveBatches(t, db, ctx, table)
	checkLiveNestedTransaction(t, db, ctx, table)
	t.Run("conflict_writes", func(t *testing.T) {
		checkLiveConflictWrites(t, db, ctx)
	})
	t.Run("generated_keys", func(t *testing.T) {
		checkLiveGeneratedKeys(t, db, ctx)
	})
}

// openLiveDB connects only when the user has opted in with a disposable database.
func openLiveDB(t *testing.T) (gdb.DB, context.Context) {
	t.Helper()
	if os.Getenv("GBASE8S_TEST_RUN") != "1" {
		t.Skip("set GBASE8S_TEST_RUN=1 only with a disposable GBase 8s database")
	}
	db, err := gdb.New(gdb.ConfigNode{
		Type: driverName, Host: os.Getenv("GBASE8S_TEST_HOST"), Port: os.Getenv("GBASE8S_TEST_PORT"),
		Name: os.Getenv("GBASE8S_TEST_DATABASE"), User: os.Getenv("GBASE8S_TEST_USER"),
		Pass: os.Getenv("GBASE8S_TEST_PASSWORD"), Extra: os.Getenv("GBASE8S_TEST_EXTRA"),
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	t.Cleanup(cancel)
	t.Cleanup(func() {
		if err := db.Close(context.Background()); err != nil {
			t.Error(err)
		}
	})
	pool, err := db.Master()
	if err != nil {
		t.Fatal(err)
	}
	if err = pool.PingContext(ctx); err != nil {
		t.Fatal(err)
	}
	return db, ctx
}

// createLiveTable drops only the uniquely named table that this call created.
func createLiveTable(t *testing.T, db gdb.DB, ctx context.Context, columns string) string {
	t.Helper()
	table := db.GetCore().QuoteWord("gf_gci_" + rand.Text())
	pool, err := db.Master()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.ExecContext(ctx, "CREATE TABLE "+table+" "+columns); err != nil {
		t.Fatalf("creating fixture %s: %v", table, err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := pool.ExecContext(ctx, "DROP TABLE "+table); err != nil {
			t.Errorf("dropping fixture %s: %v", table, err)
		}
	})
	return table
}

// checkLiveCRUD asserts actual result values, including SQL NULL and data after a rollback.
func checkLiveCRUD(t *testing.T, db gdb.DB, ctx context.Context, table string) {
	gtest.C(t, func(t *gtest.T) {
		type row struct {
			gmeta.Meta `orm:"do:true"`
			Id, Note   any
		}
		model := db.Model(table).Ctx(ctx).Safe()
		_, name, err := catalogTableName(table)
		t.AssertNil(err)
		tables, err := db.Tables(ctx)
		t.AssertNil(err)
		t.Assert(slices.Contains(tables, db.FoldIdentifier(name)), true)
		fields, err := db.TableFields(ctx, table)
		t.AssertNil(err)
		if fields["id"] == nil {
			t.Fatalf("id field missing for %s: fields=%v", table, fields)
		}
		t.Assert(fields["id"].Key, "PRI")
		_, err = model.Insert(row{Id: 1, Note: "中文"})
		t.AssertNil(err)
		_, err = model.Insert(row{Id: 2})
		t.AssertNil(err)
		first, err := model.Where("id", 1).One()
		t.AssertNil(err)
		t.Assert(first["note"].String(), "中文")
		page, total, err := model.OrderAsc("id").Page(2, 1).AllAndCount(false)
		t.AssertNil(err)
		t.Assert(total, 2)
		t.Assert(len(page), 1)
		t.Assert(page[0]["id"].Int(), 2)
		t.Assert(page[0]["note"].IsNil(), true)
		page, err = model.OrderAsc("id").Limit(1).Offset(1).All()
		t.AssertNil(err)
		t.Assert(len(page), 1)
		t.Assert(page[0]["id"].Int(), 2)
		result, err := db.Exec(ctx, "UPDATE "+table+" SET note = ? WHERE id = ? AND note IS ?", gdb.Raw("'raw'"), 2, gdb.Raw("NULL"))
		t.AssertNil(err)
		n, err := result.RowsAffected()
		t.AssertNil(err)
		t.Assert(n, int64(1))
		second, err := model.Where("id", 2).One()
		t.AssertNil(err)
		t.Assert(second["note"].String(), "raw")
		result, err = model.Where("id", 2).Update(row{Note: "changed"})
		t.AssertNil(err)
		n, err = result.RowsAffected()
		t.AssertNil(err)
		t.Assert(n, int64(1))
		rollback := errors.New("smoke test rollback")
		err = db.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
			stmt, err := tx.Prepare("DELETE FROM " + table + " WHERE id = ?")
			if err != nil {
				return err
			}
			_, err = stmt.ExecContext(ctx, 2)
			if closeErr := stmt.Close(); err != nil || closeErr != nil {
				return errors.Join(err, closeErr)
			}
			return rollback
		})
		t.Assert(errors.Is(err, rollback), true)
		count, err := model.Count()
		t.AssertNil(err)
		t.Assert(count, 2)
		_, err = model.Where("id", 2).Delete()
		t.AssertNil(err)
		count, err = model.Count()
		t.AssertNil(err)
		t.Assert(count, 1)
	})
}

// checkLiveBatches verifies multi-value execution and rollback across separate statements.
func checkLiveBatches(t *testing.T, db gdb.DB, ctx context.Context, table string) {
	gtest.C(t, func(t *gtest.T) {
		type row struct{ Id, Note any }
		model := db.Model(table).Ctx(ctx).Safe()
		result, err := model.Batch(2).Insert([]row{{3, "first"}, {4, "second"}, {5, "third"}})
		t.AssertNil(err)
		n, err := result.RowsAffected()
		t.AssertNil(err)
		t.Assert(n, int64(3))

		rollback := errors.New("batch rollback")
		err = db.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
			if _, err := tx.Model(table).Ctx(ctx).Batch(1).Insert([]row{{6, "rolled back"}, {7, "also rolled back"}}); err != nil {
				return err
			}
			return rollback
		})
		t.Assert(errors.Is(err, rollback), true)
		count, err := model.WhereIn("id", []int{6, 7}).Count()
		t.AssertNil(err)
		t.Assert(count, 0)
	})
}

// checkLiveNestedTransaction verifies that an inner rollback leaves the outer transaction writable.
func checkLiveNestedTransaction(t *testing.T, db gdb.DB, ctx context.Context, table string) {
	gtest.C(t, func(t *gtest.T) {
		rollback := errors.New("nested rollback")
		insert := "INSERT INTO " + table + " (id) VALUES(?)"
		err := db.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
			if _, err := tx.Exec(insert, 8); err != nil {
				return err
			}
			err := tx.Transaction(ctx, func(_ context.Context, nested gdb.TX) error {
				if _, err := nested.Exec(insert, 9); err != nil {
					return err
				}
				return rollback
			})
			if !errors.Is(err, rollback) {
				return fmt.Errorf("expected nested rollback: %v", err)
			}
			return tx.Transaction(ctx, func(_ context.Context, nested gdb.TX) error {
				_, err := nested.Exec(insert, 10)
				return err
			})
		})
		t.AssertNil(err)
		ids, err := db.GetArray(ctx, "SELECT id FROM "+table+" WHERE id BETWEEN 8 AND 10 ORDER BY id")
		t.AssertNil(err)
		t.Assert(len(ids), 2)
		t.Assert(ids[0].Int(), 8)
		t.Assert(ids[1].Int(), 10)
	})
}

// checkLiveConflictWrites exercises both MERGE actions and an unrelated unique constraint.
func checkLiveConflictWrites(t *testing.T, db gdb.DB, ctx context.Context) {
	table := createLiveTable(t, db, ctx, "(id INTEGER NOT NULL, tenant INTEGER NOT NULL, token INTEGER NOT NULL UNIQUE, note VARCHAR(60), PRIMARY KEY(id,tenant))")
	gtest.C(t, func(t *gtest.T) {
		type row struct{ Id, Tenant, Token, Note any }
		model := db.Model(table).Ctx(ctx).Safe().OnConflict("ID", "Tenant")
		_, err := model.Save(row{1, 1, 11, "first"})
		t.AssertNil(err)
		_, err = model.OnDuplicate("NOTE").Save(row{1, 1, 99, "changed"})
		t.AssertNil(err)
		_, err = model.OnDuplicateEx("token", "note").Save(row{1, 1, 99, "must not apply"})
		t.AssertNil(err)
		result, err := model.InsertIgnore(row{1, 1, 11, "must not apply"})
		t.AssertNil(err)
		n, err := result.RowsAffected()
		t.AssertNil(err)
		t.Assert(n, int64(0))
		_, err = model.InsertIgnore(row{1, 2, 12, nil})
		t.AssertNil(err)
		_, err = model.InsertIgnore(row{2, 1, 11, "unrelated unique key"})
		t.AssertNE(err, nil)
		rows, err := model.OrderAsc("tenant").All()
		t.AssertNil(err)
		t.Assert(len(rows), 2)
		t.Assert(rows[0]["note"].String(), "changed")
		t.Assert(rows[0]["token"].Int(), 11)
		t.Assert(rows[1]["note"].IsNil(), true)
	})
}

// checkLiveGeneratedKeys compares concurrent insert results to their stored values above 2^53.
func checkLiveGeneratedKeys(t *testing.T, db gdb.DB, ctx context.Context) {
	const start = int64(9007199254741111)
	table := createLiveTable(t, db, ctx, fmt.Sprintf("(id BIGSERIAL(%d) NOT NULL PRIMARY KEY, token INTEGER NOT NULL UNIQUE)", start))
	type row struct{ Token any }
	type inserted struct {
		token int
		id    int64
		err   error
	}
	results := make(chan inserted, 3)
	for token := 1; token <= cap(results); token++ {
		go func() {
			id, err := db.InsertAndGetId(ctx, table, row{token})
			results <- inserted{token, id, err}
		}()
	}
	for range cap(results) {
		result := <-results
		if result.err != nil {
			t.Error(result.err)
			continue
		}
		actual, err := db.GetValue(ctx, "SELECT CAST(id AS VARCHAR(32)) AS id FROM "+table+" WHERE token = ?", result.token)
		if err != nil || actual.Int64() != result.id || result.id < start {
			t.Errorf("token %d got id %d, stored value %v, query error %v", result.token, result.id, actual, err)
		}
	}
	gtest.C(t, func(t *gtest.T) {
		rollback := errors.New("generated-key rollback")
		err := db.Transaction(ctx, func(_ context.Context, tx gdb.TX) error {
			id, err := tx.InsertAndGetId(table, row{4})
			if err != nil {
				return err
			}
			if id < start {
				return fmt.Errorf("invalid transactional id %d", id)
			}
			return rollback
		})
		t.Assert(errors.Is(err, rollback), true)
		count, err := db.Model(table).Ctx(ctx).Where("token", 4).Count()
		t.AssertNil(err)
		t.Assert(count, 0)
	})
}

// TestLiveGBase8sWriteDialect probes server capabilities separately from the supported API.
func TestLiveGBase8sWriteDialect(t *testing.T) {
	if os.Getenv("GBASE8S_TEST_PROBE") != "1" {
		t.Skip("set GBASE8S_TEST_PROBE=1 to check dialect compatibility")
	}
	db, ctx := openLiveDB(t)
	t.Run("multi_value_insert", func(t *testing.T) {
		probeLiveMultiValueInsert(t, db, ctx)
	})
	t.Run("last_insert_id", func(t *testing.T) {
		probeLiveGeneratedID(t, db, ctx, "SERIAL", "LAST_INSERT_ID()")
	})
	t.Run("last_insert_id_serial8", func(t *testing.T) {
		probeLiveGeneratedID(t, db, ctx, "SERIAL8", "LAST_INSERT_ID()")
	})
	t.Run("last_insert_id_bigserial", func(t *testing.T) {
		probeLiveGeneratedID(t, db, ctx, "BIGSERIAL", "LAST_INSERT_ID()")
	})
	t.Run("dbinfo_serial", func(t *testing.T) {
		probeLiveGeneratedID(t, db, ctx, "SERIAL", "DBINFO('sqlca.sqlerrd1')")
	})
	t.Run("returning_into", func(t *testing.T) {
		probeLiveReturningID(t, db, ctx)
	})
	t.Run("savepoint", func(t *testing.T) {
		probeLiveSavepoint(t, db, ctx)
	})
	t.Run("merge", func(t *testing.T) {
		probeLiveMerge(t, db, ctx, "CAST(? AS INTEGER) AS id, CAST(? AS INTEGER) AS token, CAST(? AS VARCHAR(60)) AS note")
	})
	t.Run("merge_without_cast", func(t *testing.T) {
		probeLiveMerge(t, db, ctx, "? AS id, ? AS token, ? AS note")
	})
	t.Run("offset", func(t *testing.T) {
		probeLiveOffset(t, db, ctx)
	})
	for _, tc := range []struct {
		name, query string
		args        []any
		wantID      int
		wantNote    string
	}{
		{
			"save", "INSERT INTO %s(`id`,`token`,`note`) VALUES(?,?,?) ON DUPLICATE KEY UPDATE `note`=VALUES(`note`)",
			[]any{2, 11, "changed"}, 1, "changed",
		},
		{"insert_ignore", "INSERT IGNORE INTO %s(`id`,`token`) VALUES(?,?)", []any{2, 11}, 1, "original"},
		{"replace", "REPLACE INTO %s(`id`,`token`) VALUES(?,?)", []any{2, 11}, 2, "default note"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			table := createLiveTable(t, db, ctx, "(id INTEGER NOT NULL PRIMARY KEY, token INTEGER NOT NULL UNIQUE, note VARCHAR(60) DEFAULT 'default note')")
			gtest.C(t, func(t *gtest.T) {
				_, err := db.Exec(ctx, "INSERT INTO "+table+"(`id`,`token`,`note`) VALUES(?,?,?)", 1, 11, "original")
				t.AssertNil(err)
				_, err = db.Exec(ctx, fmt.Sprintf(tc.query, table), tc.args...)
				t.AssertNil(err)
				rows, err := db.Query(ctx, "SELECT id,note FROM "+table)
				t.AssertNil(err)
				t.Assert(len(rows), 1)
				t.Assert(rows[0]["id"].Int(), tc.wantID)
				t.Assert(rows[0]["note"].String(), tc.wantNote)
			})
		})
	}
}

// probeLiveMultiValueInsert checks bind order and whether a later duplicate leaves a partial write.
func probeLiveMultiValueInsert(t *testing.T, db gdb.DB, ctx context.Context) {
	table := createLiveTable(t, db, ctx, "(id INTEGER NOT NULL PRIMARY KEY, note VARCHAR(60))")
	gtest.C(t, func(t *gtest.T) {
		query := "INSERT INTO " + table + "(`id`,`note`) VALUES(?,?),(?,?)"
		result, err := db.Exec(ctx, query, 1, "first", 2, "second")
		t.AssertNil(err)
		n, err := result.RowsAffected()
		t.AssertNil(err)
		t.Assert(n, int64(2))
		rows, err := db.Query(ctx, "SELECT id,note FROM "+table+" ORDER BY id")
		t.AssertNil(err)
		t.Assert(len(rows), 2)
		t.Assert(rows[0]["id"].Int(), 1)
		t.Assert(rows[0]["note"].String(), "first")
		t.Assert(rows[1]["id"].Int(), 2)
		t.Assert(rows[1]["note"].String(), "second")

		_, err = db.Exec(ctx, query, 3, "must not persist", 2, "duplicate")
		t.AssertNE(err, nil)
		count, err := db.Model(table).Ctx(ctx).Where("id", 3).Count()
		t.AssertNil(err)
		t.Assert(count, 0)
	})
}

// probeLiveGeneratedID compares a session-local candidate with the actual serial column.
func probeLiveGeneratedID(t *testing.T, db gdb.DB, ctx context.Context, serialType, expression string) {
	table := createLiveTable(t, db, ctx, "(id "+serialType+" NOT NULL PRIMARY KEY, token INTEGER NOT NULL UNIQUE)")
	err := db.Transaction(ctx, func(_ context.Context, tx gdb.TX) error {
		for _, token := range []int{1, 2} {
			if _, err := tx.Exec("INSERT INTO "+table+"(`token`) VALUES(?)", token); err != nil {
				return err
			}
			key, err := tx.GetValue("SELECT CAST(" + expression + " AS VARCHAR(32)) AS generated_key FROM systables WHERE tabid = 1")
			if err != nil {
				return err
			}
			actual, err := tx.GetValue("SELECT CAST(id AS VARCHAR(32)) AS id FROM "+table+" WHERE token = ?", token)
			if err != nil {
				return err
			}
			if actual.Int64() == 0 || key.String() != actual.String() {
				return fmt.Errorf("%s returned %v; row has id %v", expression, key, actual)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// probeLiveReturningID checks whether the server and GCI support a statement-local output bind.
func probeLiveReturningID(t *testing.T, db gdb.DB, ctx context.Context) {
	table := createLiveTable(t, db, ctx, "(id SERIAL NOT NULL PRIMARY KEY, token INTEGER NOT NULL UNIQUE)")
	err := db.Transaction(ctx, func(_ context.Context, tx gdb.TX) error {
		var key int64
		if _, err := tx.Exec("INSERT INTO "+table+"(`token`) VALUES(?) RETURNING id INTO ?", 1, sql.Out{Dest: &key}); err != nil {
			return err
		}
		actual, err := tx.GetValue("SELECT CAST(id AS INTEGER) AS id FROM "+table+" WHERE token = ?", 1)
		if err != nil {
			return err
		}
		if key == 0 || key != actual.Int64() {
			return fmt.Errorf("RETURNING produced %d; row has id %v", key, actual)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// probeLiveMerge checks the bound one-row source and both native conflict actions.
func probeLiveMerge(t *testing.T, db gdb.DB, ctx context.Context, projection string) {
	table := createLiveTable(t, db, ctx, "(id INTEGER NOT NULL PRIMARY KEY, token INTEGER NOT NULL UNIQUE, note VARCHAR(60))")
	const (
		update = " WHEN MATCHED THEN UPDATE SET note = s.note"
		insert = " WHEN NOT MATCHED THEN INSERT (id, token, note) VALUES (s.id, s.token, s.note)"
	)
	gtest.C(t, func(t *gtest.T) {
		merge := "MERGE INTO " + table + " d USING (SELECT " + projection + " FROM systables WHERE tabid = 1) s ON d.id = s.id"
		_, err := db.Exec(ctx, merge+update+insert, 1, 11, "first")
		t.AssertNil(err)
		_, err = db.Exec(ctx, merge+update+insert, 1, 11, "changed")
		t.AssertNil(err)
		_, err = db.Exec(ctx, merge+insert, 1, 11, "must not apply")
		t.AssertNil(err)
		_, err = db.Exec(ctx, merge+insert, 2, 22, nil)
		t.AssertNil(err)
		value, err := db.GetValue(ctx, "SELECT note FROM "+table+" WHERE id = ?", 1)
		t.AssertNil(err)
		t.Assert(value.String(), "changed")
		value, err = db.GetValue(ctx, "SELECT note FROM "+table+" WHERE id = ?", 2)
		t.AssertNil(err)
		t.Assert(value.IsNil(), true)
	})
}

// probeLiveOffset tests the two OFFSET forms generated by the model.
func probeLiveOffset(t *testing.T, db gdb.DB, ctx context.Context) {
	table := createLiveTable(t, db, ctx, "(id INTEGER NOT NULL PRIMARY KEY)")
	gtest.C(t, func(t *gtest.T) {
		_, err := db.Exec(ctx, "INSERT INTO "+table+" (id) VALUES(?),(?),(?)", 1, 2, 3)
		t.AssertNil(err)
		model := db.Model(table).Ctx(ctx).Safe().OrderAsc("id")
		rows, err := model.Limit(1).Offset(1).All()
		t.AssertNil(err)
		t.Assert(len(rows), 1)
		t.Assert(rows[0]["id"].Int(), 2)
		rows, err = model.Offset(1).All()
		t.AssertNil(err)
		t.Assert(len(rows), 2)
		t.Assert(rows[0]["id"].Int(), 2)
		t.Assert(rows[1]["id"].Int(), 3)
	})
}

// probeLiveSavepoint checks rollback-to and release in the same writable transaction.
func probeLiveSavepoint(t *testing.T, db gdb.DB, ctx context.Context) {
	table := createLiveTable(t, db, ctx, "(id INTEGER NOT NULL PRIMARY KEY)")
	err := db.Transaction(ctx, func(_ context.Context, tx gdb.TX) error {
		insert := "INSERT INTO " + table + "(`id`) VALUES(?)"
		if _, err := tx.Exec(insert, 1); err != nil {
			return err
		}
		if err := tx.SavePoint("gf_probe"); err != nil {
			return err
		}
		if _, err := tx.Exec(insert, 2); err != nil {
			return err
		}
		if err := tx.RollbackTo("gf_probe"); err != nil {
			return err
		}
		_, err := tx.Exec("RELEASE SAVEPOINT `gf_probe`")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	gtest.C(t, func(t *gtest.T) {
		rows, err := db.Query(ctx, "SELECT id FROM "+table)
		t.AssertNil(err)
		t.Assert(len(rows), 1)
		t.Assert(rows[0]["id"].Int(), 1)
	})
}
