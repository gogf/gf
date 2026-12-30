// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package mssql

import (
	"testing"

	"github.com/microsoft/go-mssqldb/msdsn"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/test/gtest"
)

func Test_configNodeToSource(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		source, err := configNodeToSource(&gdb.ConfigNode{
			User: `gf"user`,
			Pass: `p;w`,
			Host: "127.0.0.1",
		})
		t.AssertNil(err)
		t.Assert(source, `user id="gf""user";password="p;w";server="127.0.0.1";encrypt=disable;timezone="Local"`)
	})

	gtest.C(t, func(t *gtest.T) {
		source, err := configNodeToSource(&gdb.ConfigNode{
			User:     "gf",
			Pass:     "123456",
			Host:     "127.0.0.1",
			Port:     "1433",
			Name:     "gf db",
			Timezone: "UTC",
		})
		t.AssertNil(err)
		t.Assert(source, `user id="gf";password="123456";server="127.0.0.1";encrypt=disable;database="gf db";port="1433";timezone="UTC"`)
	})

	// Extra is appended verbatim, and its timezone replaces the default one.
	gtest.C(t, func(t *gtest.T) {
		source, err := configNodeToSource(&gdb.ConfigNode{
			User:  "gf",
			Pass:  "123456",
			Host:  "127.0.0.1",
			Extra: `timezone="Asia/Shanghai"`,
		})
		t.AssertNil(err)
		t.Assert(source, `user id="gf";password="123456";server="127.0.0.1";encrypt=disable;timezone="Asia/Shanghai"`)
	})
}

// Test_configNodeToSource_parsedByConnector parses the produced DSN back with the
// upstream parser and checks that every value reaches it unchanged.
func Test_configNodeToSource_parsedByConnector(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		source, err := configNodeToSource(&gdb.ConfigNode{
			User: `gf"user`,
			Pass: `p;w d`,
			Host: "127.0.0.1",
			Port: "1433",
			Name: `gf;db`,
		})
		t.AssertNil(err)

		config, err := msdsn.Parse(source)
		t.AssertNil(err)
		t.Assert(config.User, `gf"user`)
		t.Assert(config.Password, `p;w d`)
		t.Assert(config.Database, `gf;db`)
		t.Assert(config.Host, "127.0.0.1")
		t.Assert(config.Port, uint64(1433))
	})

	// Negative control: the same values without quoting are silently truncated.
	gtest.C(t, func(t *gtest.T) {
		config, err := msdsn.Parse(`user id=u;password=p;w;server=127.0.0.1;encrypt=disable`)
		t.AssertNil(err)
		t.Assert(config.Password, "p")
		t.AssertNE(config.Password, "p;w")
	})
}

func Test_quoteDSNValue(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(quoteDSNValue(""), `""`)
		t.Assert(quoteDSNValue("plain"), `"plain"`)
		t.Assert(quoteDSNValue(`a"b`), `"a""b"`)
		t.Assert(quoteDSNValue(`p;w`), `"p;w"`)
		t.Assert(quoteDSNValue(`"`), `""""`)
	})
}
