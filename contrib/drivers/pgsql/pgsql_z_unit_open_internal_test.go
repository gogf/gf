// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package pgsql

import (
	"fmt"
	"testing"

	"github.com/lib/pq"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/test/gtest"
)

func Test_configNodeToSource(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		source, err := configNodeToSource(&gdb.ConfigNode{
			User: "root",
			Pass: `p@ss'word\`,
			Host: "127.0.0.1",
		})
		t.AssertNil(err)
		t.Assert(source, `user='root' password='p@ss\'word\\' host='127.0.0.1' sslmode=disable`)
	})

	gtest.C(t, func(t *gtest.T) {
		source, err := configNodeToSource(&gdb.ConfigNode{
			User:      "root",
			Pass:      "123456",
			Host:      "127.0.0.1",
			Port:      "5432",
			Name:      "test",
			Namespace: "public",
			Timezone:  "UTC",
		})
		t.AssertNil(err)
		t.Assert(source, `user='root' password='123456' host='127.0.0.1' sslmode=disable port='5432' dbname='test' search_path='public' timezone='UTC'`)
	})

	// Values that could contain spaces are quoted as well.
	gtest.C(t, func(t *gtest.T) {
		source, err := configNodeToSource(&gdb.ConfigNode{
			User: "gf user",
			Pass: "a b",
			Host: "127.0.0.1",
			Name: "gf db",
		})
		t.AssertNil(err)
		t.Assert(source, `user='gf user' password='a b' host='127.0.0.1' sslmode=disable dbname='gf db'`)
	})

	// Extra is appended verbatim, so values quoted by the caller are kept as is.
	gtest.C(t, func(t *gtest.T) {
		source, err := configNodeToSource(&gdb.ConfigNode{
			User:  "root",
			Pass:  "123456",
			Host:  "127.0.0.1",
			Extra: `options='-c statement_timeout=4321'`,
		})
		t.AssertNil(err)
		t.Assert(source, `user='root' password='123456' host='127.0.0.1' sslmode=disable options='-c statement_timeout=4321'`)
	})
}

// Test_configNodeToSource_dsn checks that lib/pq accepts the produced DSN,
// while the unescaped form of the same values is rejected by its parser.
func Test_configNodeToSource_dsn(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		node := &gdb.ConfigNode{
			User:      `gf'user`,
			Pass:      `p@ss'word\`,
			Host:      "127.0.0.1",
			Port:      "5432",
			Name:      `gf'db`,
			Namespace: "public",
			Timezone:  "UTC",
			Extra:     `options='-c statement_timeout=4321'`,
		}
		source, err := configNodeToSource(node)
		t.AssertNil(err)

		_, err = pq.NewConnector(source)
		t.AssertNil(err)
	})

	// Negative control: the same values without escaping produce a broken DSN.
	gtest.C(t, func(t *gtest.T) {
		source := fmt.Sprintf(
			"user=%s password='%s' host=%s sslmode=disable dbname=%s",
			`gf'user`, `p@ss'word\`, "127.0.0.1", `gf'db`,
		)
		_, err := pq.NewConnector(source)
		t.AssertNE(err, nil)
	})
}

func Test_quoteDSNValue(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(quoteDSNValue(""), `''`)
		t.Assert(quoteDSNValue("plain"), `'plain'`)
		t.Assert(quoteDSNValue(`a'b`), `'a\'b'`)
		t.Assert(quoteDSNValue(`a\b`), `'a\\b'`)
		t.Assert(quoteDSNValue(`a' b\`), `'a\' b\\'`)
	})
}
