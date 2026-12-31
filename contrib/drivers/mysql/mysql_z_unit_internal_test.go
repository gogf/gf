// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package mysql

import (
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/test/gtest"
)

func Test_configNodeToSource(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		configNode := &gdb.ConfigNode{
			Host:     "/tmp/mysql.sock",
			Port:     "",
			User:     "username",
			Pass:     "password",
			Name:     "dbname",
			Type:     "mysql",
			Protocol: "unix",
		}
		source, err := configNodeToSource(configNode)
		t.AssertNil(err)
		t.Assert(source, "username:password@unix(/tmp/mysql.sock)/dbname?charset=")
	})

	// Characters that the DSN grammar handles unambiguously are kept as they are.
	gtest.C(t, func(t *gtest.T) {
		configNode := &gdb.ConfigNode{
			Host:     "127.0.0.1",
			Port:     "3306",
			User:     "username",
			Pass:     "p@ss/w:o?rd",
			Name:     "dbname",
			Protocol: "tcp",
			Charset:  "utf8",
			Timezone: "Asia/Shanghai",
			Extra:    "parseTime=true",
		}
		source, err := configNodeToSource(configNode)
		t.AssertNil(err)
		t.Assert(
			source,
			"username:p@ss/w:o?rd@tcp(127.0.0.1:3306)/dbname?charset=utf8&loc=Asia%2FShanghai&parseTime=true",
		)
	})
}

// Test_configNodeToSource_invalid covers mismatches and connector parse failures.
func Test_configNodeToSource_invalid(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		_, err := configNodeToSource(&gdb.ConfigNode{
			Host:     "127.0.0.1",
			Port:     "3306",
			Protocol: "tcp",
			Name:     "dbname",
			Extra:    "parseTime=invalid",
		})
		t.Assert(gerror.Code(err), gcode.CodeInvalidParameter)
	})
	gtest.C(t, func(t *gtest.T) {
		_, err := configNodeToSource(&gdb.ConfigNode{
			Host:     "127.0.0.1",
			Port:     "3306",
			User:     "user:name",
			Pass:     "password",
			Name:     "dbname",
			Protocol: "tcp",
		})
		t.Assert(gerror.Code(err), gcode.CodeInvalidParameter)
	})
	gtest.C(t, func(t *gtest.T) {
		_, err := configNodeToSource(&gdb.ConfigNode{
			Host:     "127.0.0.1",
			Port:     "3306",
			User:     "username",
			Pass:     "password",
			Name:     "db?name",
			Protocol: "tcp",
		})
		t.Assert(gerror.Code(err), gcode.CodeInvalidParameter)
	})
	gtest.C(t, func(t *gtest.T) {
		_, err := configNodeToSource(&gdb.ConfigNode{
			Host:     "127.0.0.1",
			Port:     "3306",
			User:     "username",
			Pass:     "password",
			Name:     "db/name",
			Protocol: "tcp",
		})
		t.Assert(gerror.Code(err), gcode.CodeInvalidParameter)
	})
}
