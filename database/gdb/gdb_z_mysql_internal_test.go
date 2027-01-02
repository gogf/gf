// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gdb

import (
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
	"github.com/gogf/gf/v2/text/gregex"
)

func Test_GetConverter(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		c := GetConverter()
		s, err := c.String(1)
		t.AssertNil(err)
		t.AssertEQ(s, "1")
	})
}

func Test_HookSelect_Regex(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			err              error
			toBeCommittedSql = `select * from "user" where 1=1`
		)
		toBeCommittedSql, err = gregex.ReplaceStringFuncMatch(
			`(?i) FROM ([\S]+)`,
			toBeCommittedSql,
			func(match []string) string {

				return fmt.Sprintf(` FROM "%s"`, "user_1")
			},
		)
		t.AssertNil(err)
		t.Assert(toBeCommittedSql, `select * FROM "user_1" where 1=1`)
	})
	gtest.C(t, func(t *gtest.T) {
		var (
			err              error
			toBeCommittedSql = `select * from user`
		)
		toBeCommittedSql, err = gregex.ReplaceStringFuncMatch(
			`(?i) FROM ([\S]+)`,
			toBeCommittedSql,
			func(match []string) string {
				return fmt.Sprintf(` FROM %s`, "user_1")
			},
		)
		t.AssertNil(err)
		t.Assert(toBeCommittedSql, `select * FROM user_1`)
	})
}

func Test_parseConfigNodeLink_WithType(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		node := &ConfigNode{
			Link: `mysql:root:CxzhD*624:27jh@tcp(9.135.69.119:3306)/khaos_oss?loc=Local&parseTime=true&charset=latin`,
		}
		newNode, err := parseConfigNodeLink(node)
		t.AssertNil(err)
		t.Assert(newNode.Type, `mysql`)
		t.Assert(newNode.User, `root`)
		t.Assert(newNode.Pass, `CxzhD*624:27jh`)
		t.Assert(newNode.Host, `9.135.69.119`)
		t.Assert(newNode.Port, `3306`)
		t.Assert(newNode.Name, `khaos_oss`)
		t.Assert(newNode.Extra, `loc=Local&parseTime=true&charset=latin`)
		t.Assert(newNode.Charset, `latin`)
		t.Assert(newNode.Protocol, `tcp`)
	})
	gtest.C(t, func(t *gtest.T) {
		node := &ConfigNode{
			Link: `mysql:root:CxzhD*624:27jh@tcp(9.135.69.119:3306)/khaos_oss?`,
		}
		newNode, err := parseConfigNodeLink(node)
		t.AssertNil(err)
		t.Assert(newNode.Type, `mysql`)
		t.Assert(newNode.User, `root`)
		t.Assert(newNode.Pass, `CxzhD*624:27jh`)
		t.Assert(newNode.Host, `9.135.69.119`)
		t.Assert(newNode.Port, `3306`)
		t.Assert(newNode.Name, `khaos_oss`)
		t.Assert(newNode.Extra, ``)
		t.Assert(newNode.Charset, defaultCharset)
		t.Assert(newNode.Protocol, `tcp`)
	})
	gtest.C(t, func(t *gtest.T) {
		node := &ConfigNode{
			Link: `mysql:root:CxzhD*624:27jh@tcp(9.135.69.119:3306)/khaos_oss`,
		}
		newNode, err := parseConfigNodeLink(node)
		t.AssertNil(err)
		t.Assert(newNode.Type, `mysql`)
		t.Assert(newNode.User, `root`)
		t.Assert(newNode.Pass, `CxzhD*624:27jh`)
		t.Assert(newNode.Host, `9.135.69.119`)
		t.Assert(newNode.Port, `3306`)
		t.Assert(newNode.Name, `khaos_oss`)
		t.Assert(newNode.Extra, ``)
		t.Assert(newNode.Charset, defaultCharset)
		t.Assert(newNode.Protocol, `tcp`)
	})
	// empty database preselect.
	gtest.C(t, func(t *gtest.T) {
		node := &ConfigNode{
			Link: `mysql:root:CxzhD*624:27jh@tcp(9.135.69.119:3306)/?loc=Local&parseTime=true&charset=latin`,
		}
		newNode, err := parseConfigNodeLink(node)
		t.AssertNil(err)
		t.Assert(newNode.Type, `mysql`)
		t.Assert(newNode.User, `root`)
		t.Assert(newNode.Pass, `CxzhD*624:27jh`)
		t.Assert(newNode.Host, `9.135.69.119`)
		t.Assert(newNode.Port, `3306`)
		t.Assert(newNode.Name, ``)
		t.Assert(newNode.Extra, `loc=Local&parseTime=true&charset=latin`)
		t.Assert(newNode.Charset, `latin`)
		t.Assert(newNode.Protocol, `tcp`)
	})
	gtest.C(t, func(t *gtest.T) {
		node := &ConfigNode{
			Link: `mysql:root:CxzhD*624:27jh@tcp(9.135.69.119:3306)?loc=Local&parseTime=true&charset=latin`,
		}
		newNode, err := parseConfigNodeLink(node)
		t.AssertNil(err)
		t.Assert(newNode.Type, `mysql`)
		t.Assert(newNode.User, `root`)
		t.Assert(newNode.Pass, `CxzhD*624:27jh`)
		t.Assert(newNode.Host, `9.135.69.119`)
		t.Assert(newNode.Port, `3306`)
		t.Assert(newNode.Name, ``)
		t.Assert(newNode.Extra, `loc=Local&parseTime=true&charset=latin`)
		t.Assert(newNode.Charset, `latin`)
		t.Assert(newNode.Protocol, `tcp`)
	})
	gtest.C(t, func(t *gtest.T) {
		node := &ConfigNode{
			Link: `mysql:root:CxzhD*624:27jh@tcp(9.135.69.119:3306)/`,
		}
		newNode, err := parseConfigNodeLink(node)
		t.AssertNil(err)
		t.Assert(newNode.Type, `mysql`)
		t.Assert(newNode.User, `root`)
		t.Assert(newNode.Pass, `CxzhD*624:27jh`)
		t.Assert(newNode.Host, `9.135.69.119`)
		t.Assert(newNode.Port, `3306`)
		t.Assert(newNode.Name, ``)
		t.Assert(newNode.Extra, ``)
		t.Assert(newNode.Charset, defaultCharset)
		t.Assert(newNode.Protocol, `tcp`)
	})
	gtest.C(t, func(t *gtest.T) {
		node := &ConfigNode{
			Link: `mysql:root:CxzhD*624:27jh@tcp(9.135.69.119:3306)`,
		}
		newNode, err := parseConfigNodeLink(node)
		t.AssertNil(err)
		t.Assert(newNode.Type, `mysql`)
		t.Assert(newNode.User, `root`)
		t.Assert(newNode.Pass, `CxzhD*624:27jh`)
		t.Assert(newNode.Host, `9.135.69.119`)
		t.Assert(newNode.Port, `3306`)
		t.Assert(newNode.Name, ``)
		t.Assert(newNode.Extra, ``)
		t.Assert(newNode.Charset, defaultCharset)
		t.Assert(newNode.Protocol, `tcp`)
	})
	// udp.
	gtest.C(t, func(t *gtest.T) {
		node := &ConfigNode{
			Link: `mysql:root:CxzhD*624:27jh@udp(9.135.69.119:3306)`,
		}
		newNode, err := parseConfigNodeLink(node)
		t.AssertNil(err)
		t.Assert(newNode.Type, `mysql`)
		t.Assert(newNode.User, `root`)
		t.Assert(newNode.Pass, `CxzhD*624:27jh`)
		t.Assert(newNode.Host, `9.135.69.119`)
		t.Assert(newNode.Port, `3306`)
		t.Assert(newNode.Name, ``)
		t.Assert(newNode.Extra, ``)
		t.Assert(newNode.Charset, defaultCharset)
		t.Assert(newNode.Protocol, `udp`)
	})
	gtest.C(t, func(t *gtest.T) {
		node := &ConfigNode{
			Link: `sqlite:root:CxzhD*624:27jh@file(/var/data/db.sqlite3)?local=Local&parseTime=true`,
		}
		newNode, err := parseConfigNodeLink(node)
		t.AssertNil(err)
		t.Assert(newNode.Type, `sqlite`)
		t.Assert(newNode.User, `root`)
		t.Assert(newNode.Pass, `CxzhD*624:27jh`)
		t.Assert(newNode.Host, ``)
		t.Assert(newNode.Port, ``)
		t.Assert(newNode.Name, `/var/data/db.sqlite3`)
		t.Assert(newNode.Extra, `local=Local&parseTime=true`)
		t.Assert(newNode.Charset, defaultCharset)
		t.Assert(newNode.Protocol, `file`)
	})
	gtest.C(t, func(t *gtest.T) {
		node := &ConfigNode{
			Link: `sqlite::CxzhD*624:2@7jh@file(/var/data/db.sqlite3)`,
		}
		newNode, err := parseConfigNodeLink(node)
		t.AssertNil(err)
		t.Assert(newNode.Type, `sqlite`)
		t.Assert(newNode.User, ``)
		t.Assert(newNode.Pass, `CxzhD*624:2@7jh`)
		t.Assert(newNode.Host, ``)
		t.Assert(newNode.Port, ``)
		t.Assert(newNode.Name, `/var/data/db.sqlite3`)
		t.Assert(newNode.Extra, ``)
		t.Assert(newNode.Charset, defaultCharset)
		t.Assert(newNode.Protocol, `file`)
	})
	gtest.C(t, func(t *gtest.T) {
		node := &ConfigNode{
			Link: `sqlite::@file(/var/data/db.sqlite3)`,
		}
		newNode, err := parseConfigNodeLink(node)
		t.AssertNil(err)
		t.Assert(newNode.Type, `sqlite`)
		t.Assert(newNode.User, ``)
		t.Assert(newNode.Pass, ``)
		t.Assert(newNode.Host, ``)
		t.Assert(newNode.Port, ``)
		t.Assert(newNode.Name, `/var/data/db.sqlite3`)
		t.Assert(newNode.Extra, ``)
		t.Assert(newNode.Charset, defaultCharset)
		t.Assert(newNode.Protocol, `file`)
	})
	// #3146
	gtest.C(t, func(t *gtest.T) {
		node := &ConfigNode{
			Link: `pgsql:BASIC$xxxx:123456@tcp(xxxx.hologres.aliyuncs.com:80)/xxx`,
		}
		newNode, err := parseConfigNodeLink(node)
		t.AssertNil(err)
		t.Assert(newNode.Type, `pgsql`)
		t.Assert(newNode.User, `BASIC$xxxx`)
		t.Assert(newNode.Pass, `123456`)
		t.Assert(newNode.Host, `xxxx.hologres.aliyuncs.com`)
		t.Assert(newNode.Port, `80`)
		t.Assert(newNode.Name, `xxx`)
		t.Assert(newNode.Extra, ``)
		t.Assert(newNode.Charset, defaultCharset)
		t.Assert(newNode.Protocol, `tcp`)
	})
	// https://github.com/gogf/gf/issues/3755
	gtest.C(t, func(t *gtest.T) {
		node := &ConfigNode{
			Link: "mysql:user:pwd@tcp(rdsid.mysql.rds.aliyuncs.com)/dbname?charset=utf8&loc=Local",
		}
		newNode, err := parseConfigNodeLink(node)
		t.AssertNil(err)
		t.Assert(newNode.Type, `mysql`)
		t.Assert(newNode.User, `user`)
		t.Assert(newNode.Pass, `pwd`)
		t.Assert(newNode.Host, `rdsid.mysql.rds.aliyuncs.com`)
		t.Assert(newNode.Port, ``)
		t.Assert(newNode.Name, `dbname`)
		t.Assert(newNode.Extra, `charset=utf8&loc=Local`)
		t.Assert(newNode.Charset, `utf8`)
		t.Assert(newNode.Protocol, `tcp`)
	})
	// https://github.com/gogf/gf/issues/3862
	gtest.C(t, func(t *gtest.T) {
		node := &ConfigNode{
			Link: "mysql:username:password@unix(/tmp/mysql.sock)/dbname",
		}
		newNode, err := parseConfigNodeLink(node)
		t.AssertNil(err)
		t.Assert(newNode.Type, `mysql`)
		t.Assert(newNode.User, `username`)
		t.Assert(newNode.Pass, `password`)
		t.Assert(newNode.Host, `/tmp/mysql.sock`)
		t.Assert(newNode.Port, ``)
		t.Assert(newNode.Name, `dbname`)
		t.Assert(newNode.Extra, ``)
		t.Assert(newNode.Charset, `utf8`)
		t.Assert(newNode.Protocol, `unix`)
	})
	gtest.C(t, func(t *gtest.T) {
		node := &ConfigNode{
			Type: "mysql",
			Link: "username:password@unix(/tmp/mysql.sock)/dbname",
		}
		newNode, err := parseConfigNodeLink(node)
		t.AssertNil(err)
		t.Assert(newNode.Type, `mysql`)
		t.Assert(newNode.User, `username`)
		t.Assert(newNode.Pass, `password`)
		t.Assert(newNode.Host, `/tmp/mysql.sock`)
		t.Assert(newNode.Port, ``)
		t.Assert(newNode.Name, `dbname`)
		t.Assert(newNode.Extra, ``)
		t.Assert(newNode.Charset, `utf8`)
		t.Assert(newNode.Protocol, `unix`)
	})
	// https://github.com/gogf/gf/issues/4059
	gtest.C(t, func(t *gtest.T) {
		node := &ConfigNode{
			Link: "tidb:2hcmRccccxxx9Fizz.root:wP3xxxxPIDc@tcp(xxxx.tidbcloud.com:4000)/db_name?tls=true",
		}
		newNode, err := parseConfigNodeLink(node)
		t.AssertNil(err)
		t.Assert(newNode.Type, `tidb`)
		t.Assert(newNode.User, `2hcmRccccxxx9Fizz.root`)
		t.Assert(newNode.Pass, `wP3xxxxPIDc`)
		t.Assert(newNode.Host, `xxxx.tidbcloud.com`)
		t.Assert(newNode.Port, `4000`)
		t.Assert(newNode.Name, `db_name`)
		t.Assert(newNode.Extra, `tls=true`)
		t.Assert(newNode.Charset, `utf8`)
		t.Assert(newNode.Protocol, `tcp`)
	})
	gtest.C(t, func(t *gtest.T) {
		node := &ConfigNode{
			Type: "tidb",
			Link: "2hcmRccccxxx9Fizz.root:wP3xxxxPIDc@tcp(xxxx.tidbcloud.com:4000)/db_name?tls=true",
		}
		newNode, err := parseConfigNodeLink(node)
		t.AssertNil(err)
		t.Assert(newNode.Type, `tidb`)
		t.Assert(newNode.User, `2hcmRccccxxx9Fizz.root`)
		t.Assert(newNode.Pass, `wP3xxxxPIDc`)
		t.Assert(newNode.Host, `xxxx.tidbcloud.com`)
		t.Assert(newNode.Port, `4000`)
		t.Assert(newNode.Name, `db_name`)
		t.Assert(newNode.Extra, `tls=true`)
		t.Assert(newNode.Charset, `utf8`)
		t.Assert(newNode.Protocol, `tcp`)
	})
	// https://github.com/gogf/gf/issues/4759
	gtest.C(t, func(t *gtest.T) {
		node := &ConfigNode{
			Link: "mysql:root:12345678@tcp(127.0.0.1:3306)/test?loc=UTC&time_zone=%27%2B00%3A00%27&parseTime=True",
		}
		newNode, err := parseConfigNodeLink(node)
		t.AssertNil(err)
		t.Assert(newNode.Timezone, ``)
		t.Assert(newNode.Extra, `loc=UTC&time_zone=%27%2B00%3A00%27&parseTime=True`)
	})
	gtest.C(t, func(t *gtest.T) {
		node := &ConfigNode{
			Link: "mysql:root:12345678@tcp(127.0.0.1:3306)/test?TIME_ZONE=%27%2B08%3A00%27&parseTime=True",
		}
		newNode, err := parseConfigNodeLink(node)
		t.AssertNil(err)
		t.Assert(newNode.Timezone, ``)
		t.Assert(newNode.Extra, `TIME_ZONE=%27%2B08%3A00%27&parseTime=True`)
	})
	gtest.C(t, func(t *gtest.T) {
		node := &ConfigNode{
			Link: "mysql:root:12345678@tcp(127.0.0.1:3306)/test?Time_Zone=%27%2B08%3A00%27&parseTime=True",
		}
		newNode, err := parseConfigNodeLink(node)
		t.AssertNil(err)
		t.Assert(newNode.Timezone, ``)
		t.Assert(newNode.Extra, `Time_Zone=%27%2B08%3A00%27&parseTime=True`)
	})
}

func Test_Func_doQuoteWord(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		array := map[string]string{
			"user":                   "`user`",
			"user u":                 "user u",
			"user_detail":            "`user_detail`",
			"user,user_detail":       "user,user_detail",
			"user u, user_detail ut": "user u, user_detail ut",
			"u.id asc":               "u.id asc",
			"u.id asc, ut.uid desc":  "u.id asc, ut.uid desc",
		}
		for k, v := range array {
			t.Assert(doQuoteWord(k, "`", "`"), v)
		}
	})
}

func Test_Func_doQuoteString(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		array := map[string]string{
			"user":                             "`user`",
			"user u":                           "`user` u",
			"user,user_detail":                 "`user`,`user_detail`",
			"user u, user_detail ut":           "`user` u,`user_detail` ut",
			"u.id, u.name, u.age":              "`u`.`id`,`u`.`name`,`u`.`age`",
			"u.id asc":                         "`u`.`id` asc",
			"u.id asc, ut.uid desc":            "`u`.`id` asc,`ut`.`uid` desc",
			"user.user u, user.user_detail ut": "`user`.`user` u,`user`.`user_detail` ut",
			// mssql global schema access with double dots.
			"user..user u, user.user_detail ut": "`user`..`user` u,`user`.`user_detail` ut",
		}
		for k, v := range array {
			t.Assert(doQuoteString(k, "`", "`"), v)
		}
	})
}

func Test_Func_addTablePrefix(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		prefix := ""
		array := map[string]string{
			"user":                         "`user`",
			"user u":                       "`user` u",
			"user as u":                    "`user` as u",
			"user,user_detail":             "`user`,`user_detail`",
			"user u, user_detail ut":       "`user` u,`user_detail` ut",
			"`user`.user_detail":           "`user`.`user_detail`",
			"`user`.`user_detail`":         "`user`.`user_detail`",
			"user as u, user_detail as ut": "`user` as u,`user_detail` as ut",
			"UserCenter.user as u, UserCenter.user_detail as ut": "`UserCenter`.`user` as u,`UserCenter`.`user_detail` as ut",
			// mssql global schema access with double dots.
			"UserCenter..user as u, user_detail as ut": "`UserCenter`..`user` as u,`user_detail` as ut",
		}
		for k, v := range array {
			t.Assert(doQuoteTableName(k, prefix, "`", "`"), v)
		}
	})
	gtest.C(t, func(t *gtest.T) {
		prefix := "gf_"
		array := map[string]string{
			"user":                         "`gf_user`",
			"user u":                       "`gf_user` u",
			"user as u":                    "`gf_user` as u",
			"user,user_detail":             "`gf_user`,`gf_user_detail`",
			"user u, user_detail ut":       "`gf_user` u,`gf_user_detail` ut",
			"`user`.user_detail":           "`user`.`gf_user_detail`",
			"`user`.`user_detail`":         "`user`.`gf_user_detail`",
			"user as u, user_detail as ut": "`gf_user` as u,`gf_user_detail` as ut",
			"UserCenter.user as u, UserCenter.user_detail as ut": "`UserCenter`.`gf_user` as u,`UserCenter`.`gf_user_detail` as ut",
			// mssql global schema access with double dots.
			"UserCenter..user as u, user_detail as ut": "`UserCenter`..`gf_user` as u,`gf_user_detail` as ut",
		}
		for k, v := range array {
			t.Assert(doQuoteTableName(k, prefix, "`", "`"), v)
		}
	})
}

func Test_isSubQuery(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(isSubQuery("user"), false)
		t.Assert(isSubQuery("user.uid"), false)
		t.Assert(isSubQuery("u, user.uid"), false)
		t.Assert(isSubQuery("select 1"), true)
	})
}

// Test_HasPrimaryKeys covers empty input, case-insensitive keys, composite keys, and batch rows.
func Test_HasPrimaryKeys(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(HasPrimaryKeys(nil, []string{"id"}), false)
		t.Assert(HasPrimaryKeys(List{}, []string{"id"}), false)
		t.Assert(HasPrimaryKeys(List{Map{"id": 1}}, nil), false)
		t.Assert(HasPrimaryKeys(List{Map{"id": 1}}, []string{}), false)

		t.Assert(HasPrimaryKeys(List{Map{"id": 1, "name": "a"}}, []string{"id"}), true)
		t.Assert(HasPrimaryKeys(List{Map{"ID": 1}}, []string{"id"}), true)
		t.Assert(HasPrimaryKeys(List{Map{"name": "a"}}, []string{"id"}), false)

		t.Assert(HasPrimaryKeys(List{Map{"a": 1, "b": 2}}, []string{"a", "b"}), true)
		t.Assert(HasPrimaryKeys(List{Map{"a": 1}}, []string{"a", "b"}), false)

		// Quoted identifiers may differ only by case. Each requires its own key.
		keys := []string{"id", "ID"}
		complete := Map{"id": 1, "ID": 2}
		t.Assert(HasPrimaryKeys(List{complete}, keys), true)
		t.Assert(HasPrimaryKeys(List{complete, Map{"id": 3, "name": "x"}}, keys), false)
		t.Assert(HasPrimaryKeys(List{Map{"ID": 3, "Id": 4}}, keys), false)
		t.Assert(HasPrimaryKeys(List{Map{"ID": 1, "NAME": "a"}}, []string{"id", "name"}), true)

		t.Assert(HasPrimaryKeys(List{
			Map{"id": 1, "name": "a"},
			Map{"id": 2, "name": "b"},
		}, []string{"id"}), true)
		t.Assert(HasPrimaryKeys(List{
			Map{"id": 1, "name": "a"},
			Map{"name": "b"},
		}, []string{"id"}), false)
	})
}

// Test_PrimaryKeyFields orders composite primary keys by Index instead of map iteration.
func Test_PrimaryKeyFields(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.AssertNil(PrimaryKeyFields(nil))
		t.Assert(len(PrimaryKeyFields(map[string]*TableField{})), 0)

		fields := map[string]*TableField{
			"name": {Name: "name", Key: "", Index: 2},
			"b":    {Name: "b", Key: "pri", Index: 1},
			"a":    {Name: "a", Key: "PRI", Index: 0},
		}
		keys := PrimaryKeyFields(fields)
		t.Assert(len(keys), 2)
		t.Assert(keys[0].Name, "a")
		t.Assert(keys[1].Name, "b")
	})
}

// Test_InsertIDField prefers a generated primary-key column over the first column in table order.
func Test_InsertIDField(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.AssertNil(InsertIDField(nil))
		t.AssertNil(InsertIDField([]*TableField{}))

		id := &TableField{Name: "id", Type: "int", Index: 0}
		t.Assert(InsertIDField([]*TableField{id}).Name, "id")

		tenantID := &TableField{Name: "tenant_id", Type: "int4(32)", Key: "pri", Index: 0}
		serialID := &TableField{
			Name:    "id",
			Type:    "int8(64)",
			Key:     "pri",
			Index:   1,
			Default: "nextval('t_id_seq'::regclass)",
		}
		t.Assert(InsertIDField([]*TableField{tenantID, serialID}).Name, "id")
		t.Assert(InsertIDField([]*TableField{
			tenantID,
			{Name: "id", Type: "BIGSERIAL", Key: "pri", Index: 1},
		}).Name, "id")
		t.Assert(InsertIDField([]*TableField{
			tenantID,
			{Name: "id", Type: "number", Key: "pri", Index: 1, Extra: "auto_increment"},
		}).Name, "id")
		t.Assert(InsertIDField([]*TableField{
			tenantID,
			{Name: "id", Type: "number", Key: "pri", Index: 1, Extra: "GENERATED BY DEFAULT AS IDENTITY"},
		}).Name, "id")
		t.Assert(InsertIDField([]*TableField{tenantID, {Name: "id", Type: "int8(64)", Key: "pri", Index: 1}}).Name, "tenant_id")
	})
}

// Test_mapHasKey covers case-insensitive map key matching.
func Test_mapHasKey(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(mapHasKey(Map{"id": 1}, "id"), true)
		t.Assert(mapHasKey(Map{"ID": 1}, "id"), true)
		t.Assert(mapHasKey(Map{"name": "a"}, "id"), false)
		t.Assert(mapHasKey(Map{}, "id"), false)
	})
}
