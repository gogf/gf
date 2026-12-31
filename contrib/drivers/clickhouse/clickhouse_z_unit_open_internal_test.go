// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package clickhouse

import (
	"testing"
	"time"

	chdriver "github.com/ClickHouse/clickhouse-go/v2"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/test/gtest"
)

func Test_configNodeToSource(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(configNodeToSource(&gdb.ConfigNode{
			User: "default",
			Host: "127.0.0.1",
			Port: "9000",
			Name: "default",
		}), "clickhouse://default@127.0.0.1:9000/default?debug=false")
	})

	gtest.C(t, func(t *gtest.T) {
		t.Assert(configNodeToSource(&gdb.ConfigNode{
			User:  "u",
			Pass:  `p@ss/w:o?rd%`,
			Host:  "127.0.0.1",
			Port:  "9000",
			Name:  "gf/db",
			Debug: true,
			Extra: "dial_timeout=200ms",
		}), "clickhouse://u:p%40ss%2Fw%3Ao%3Frd%25@127.0.0.1:9000/gf%2Fdb?debug=true&dial_timeout=200ms")
	})
}

// Test_configNodeToSource_parsedByConnector parses the produced DSN back with the
// driver and checks that every value reaches it unchanged.
func Test_configNodeToSource_parsedByConnector(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		source := configNodeToSource(&gdb.ConfigNode{
			User:  "u",
			Pass:  `p@ss/w:o?rd%`,
			Host:  "127.0.0.1",
			Port:  "9000",
			Name:  "gf/db",
			Extra: "dial_timeout=200ms",
		})

		options, err := chdriver.ParseDSN(source)
		t.AssertNil(err)
		t.Assert(options.Auth.Username, "u")
		t.Assert(options.Auth.Password, `p@ss/w:o?rd%`)
		t.Assert(options.Auth.Database, "gf/db")
		t.Assert(options.DialTimeout, 200*time.Millisecond)
		t.Assert(len(options.Addr), 1)
		t.Assert(options.Addr[0], "127.0.0.1:9000")
	})

	// A colon in a username without a password must stay in the username.
	gtest.C(t, func(t *gtest.T) {
		source := configNodeToSource(&gdb.ConfigNode{
			User: "team:reader",
			Host: "127.0.0.1",
			Port: "9000",
			Name: "default",
		})
		options, err := chdriver.ParseDSN(source)
		t.AssertNil(err)
		t.Assert(options.Auth.Username, "team:reader")
		t.Assert(options.Auth.Password, "")
	})

	// Negative control: an unencoded password is silently split by the URL parser.
	gtest.C(t, func(t *gtest.T) {
		options, err := chdriver.ParseDSN("clickhouse://u:p@ss/w@127.0.0.1:9000/db?debug=false")
		t.AssertNil(err)
		t.AssertNE(options.Auth.Password, "p@ss/w")
		t.AssertNE(options.Addr[0], "127.0.0.1:9000")
	})
}
