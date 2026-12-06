// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package sqlite_test

import (
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/test/gtest"
)

func Test_Model_Join_SoftDeleteScope(t *testing.T) {
	var (
		tableA = gtime.TimestampNanoStr() + "_join_soft_a"
		tableB = gtime.TimestampNanoStr() + "_join_soft_b"
	)
	for _, table := range []string{tableA, tableB} {
		_, err := db.Exec(ctx, fmt.Sprintf(`
CREATE TABLE %s (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	a_id       INTEGER,
	deleted_at DATETIME
)`, db.GetCore().QuoteWord(table)))
		gtest.AssertNil(err)
		defer dropTableWithDb(db, table)
	}
	_, err := db.Model(tableA).Data(g.List{
		{"id": 1},
		{"id": 2, "deleted_at": gtime.Now()},
		{"id": 3},
	}).Insert()
	gtest.AssertNil(err)
	_, err = db.Model(tableB).Data(g.List{
		{"id": 1, "a_id": 1},
		{"id": 2, "a_id": 2},
		{"id": 3, "a_id": 1, "deleted_at": gtime.Now()},
		{"id": 4, "a_id": 3, "deleted_at": gtime.Now()},
	}).Insert()
	gtest.AssertNil(err)

	gtest.C(t, func(t *gtest.T) {
		all, err := db.Model(tableA, "a").
			LeftJoin(tableB, "b", "b.a_id=a.id").
			Fields("a.id AS a_id, b.id AS b_id").
			Order("a.id asc").
			All()
		t.AssertNil(err)
		t.Assert(len(all), 2)

		var (
			aIDs     []int
			bIDs     []int
			nilCount int
		)
		for _, record := range all {
			aIDs = append(aIDs, record["a_id"].Int())
			if record["b_id"].IsNil() {
				nilCount++
				continue
			}
			bIDs = append(bIDs, record["b_id"].Int())
		}
		t.Assert(aIDs, []int{1, 3})
		t.Assert(bIDs, []int{1})
		t.Assert(nilCount, 1)
	})

	gtest.C(t, func(t *gtest.T) {
		// The right join preserves the joined table: its soft-deleted rows are hidden,
		// and a joined row whose only match is soft-deleted is kept with NULL base columns.
		all, err := db.Model(tableA, "a").
			RightJoin(tableB, "b", "b.a_id=a.id").
			Fields("a.id AS a_id, b.id AS b_id").
			Order("b.id asc").
			All()
		t.AssertNil(err)
		t.Assert(len(all), 2)
		t.Assert(all[0]["a_id"].Int(), 1)
		t.Assert(all[0]["b_id"].Int(), 1)
		t.Assert(all[1]["a_id"].IsNil(), true)
		t.Assert(all[1]["b_id"].Int(), 2)
	})
}
