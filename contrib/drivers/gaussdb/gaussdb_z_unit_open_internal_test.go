// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gaussdb

import (
	"testing"

	pq "gitee.com/opengauss/openGauss-connector-go-pq"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/test/gtest"
)

func Test_configNodeToSource(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		source, err := configNodeToSource(&gdb.ConfigNode{
			User: "gaussdb",
			Pass: `p@ss'word\`,
			Host: "127.0.0.1",
		})
		t.AssertNil(err)
		t.Assert(source, `user='gaussdb' password='p@ss\'word\\' host='127.0.0.1' sslmode=disable`)
	})

	gtest.C(t, func(t *gtest.T) {
		source, err := configNodeToSource(&gdb.ConfigNode{
			User:      "gaussdb",
			Pass:      "123456",
			Host:      "127.0.0.1",
			Port:      "9950",
			Name:      "postgres",
			Namespace: "public",
			Timezone:  "UTC",
		})
		t.AssertNil(err)
		t.Assert(source, `user='gaussdb' password='123456' host='127.0.0.1' sslmode=disable port='9950' dbname='postgres' search_path='public' timezone='UTC'`)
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

	// Parsing Extra preserves the caller's quotes around a value containing spaces.
	gtest.C(t, func(t *gtest.T) {
		source, err := configNodeToSource(&gdb.ConfigNode{
			User:  "gaussdb",
			Pass:  "123456",
			Host:  "127.0.0.1",
			Extra: `options='-c statement_timeout=4321'`,
		})
		t.AssertNil(err)
		t.Assert(source, `user='gaussdb' password='123456' host='127.0.0.1' sslmode=disable options='-c statement_timeout=4321'`)
	})
}

// Test_configNodeToSource_parsedByConnector parses the produced DSN back with the
// connector and checks that every value reaches it unchanged.
func Test_configNodeToSource_parsedByConnector(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		source, err := configNodeToSource(&gdb.ConfigNode{
			User:      `gf'user`,
			Pass:      `p@ss'word\`,
			Host:      "127.0.0.1",
			Port:      "9950",
			Name:      `gf'db`,
			Namespace: "tenant_a",
			Timezone:  "Asia/Shanghai",
			Extra:     `options='-c statement_timeout=4321'&application_name=gf%2Btest`,
		})
		t.AssertNil(err)

		config, err := pq.ParseConfig(source)
		t.AssertNil(err)
		t.Assert(config.User, `gf'user`)
		t.Assert(config.Password, `p@ss'word\`)
		t.Assert(config.Database, `gf'db`)
		t.Assert(config.Host, "127.0.0.1")
		t.Assert(config.Port, uint16(9950))
		t.Assert(config.RuntimeParams["search_path"], "tenant_a")
		t.Assert(config.RuntimeParams["timezone"], "Asia/Shanghai")
		t.Assert(config.RuntimeParams["application_name"], "gf+test")
		t.Assert(config.RuntimeParams["options"], "-c statement_timeout=4321")
	})

	// Negative control: the same values without quoting are silently changed by the
	// parser, which is the behaviour the escaping prevents.
	gtest.C(t, func(t *gtest.T) {
		config, err := pq.ParseConfig(
			"user=gf'user password='p'w' host=127.0.0.1 sslmode=disable dbname=gf'db",
		)
		t.AssertNil(err)
		t.AssertNE(config.Password, `p'w`)
		t.AssertNE(config.Host, "127.0.0.1")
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
