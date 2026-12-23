// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package mysql

import (
	"database/sql"
	"fmt"
	"net/url"
	"strings"

	mysqlDriver "github.com/go-sql-driver/mysql"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
)

// Open creates and returns an underlying sql.DB object for mysql.
// Note that it converts time.Time argument to local timezone in default.
func (d *Driver) Open(config *gdb.ConfigNode) (db *sql.DB, err error) {
	var (
		underlyingDriverName = "mysql"
	)
	source, err := configNodeToSource(config)
	if err != nil {
		return nil, err
	}
	if db, err = sql.Open(underlyingDriverName, source); err != nil {
		err = gerror.WrapCodef(
			gcode.CodeDbOperationError, err,
			`sql.Open failed for driver "%s" by source "%s"`, underlyingDriverName, source,
		)
		return nil, err
	}
	return
}

// configNodeToSource builds the DSN for `config` and checks that it parses back to the
// same values. The MySQL DSN grammar has no escaping for some fields, for example a colon
// in the user name or a question mark in the database name, so such values are rejected
// instead of silently connecting as a different user or to a different database.
// [username[:password]@][protocol[(address)]]/dbname[?param1=value1&...&paramN=valueN]
func configNodeToSource(config *gdb.ConfigNode) (source string, err error) {
	var portStr string
	if config.Port != "" {
		portStr = ":" + config.Port
	}
	source = fmt.Sprintf(
		"%s:%s@%s(%s%s)/%s?charset=%s",
		config.User, config.Pass, config.Protocol, config.Host, portStr, config.Name, config.Charset,
	)
	if config.Timezone != "" {
		if strings.Contains(config.Timezone, "/") {
			config.Timezone = url.QueryEscape(config.Timezone)
		}
		source = fmt.Sprintf("%s&loc=%s", source, config.Timezone)
	}
	if config.Extra != "" {
		source = fmt.Sprintf("%s&%s", source, config.Extra)
	}

	parsedConfig, parseErr := mysqlDriver.ParseDSN(source)
	if parseErr != nil {
		return "", gerror.WrapCodef(
			gcode.CodeInvalidParameter, parseErr, `invalid mysql connection configuration`,
		)
	}
	if parsedConfig.User != config.User ||
		parsedConfig.Passwd != config.Pass ||
		parsedConfig.DBName != config.Name {
		return "", gerror.NewCodef(
			gcode.CodeInvalidParameter,
			`mysql connection configuration cannot be represented in DSN, `+
				`user "%s" or dbname "%s" contains characters reserved by the DSN syntax`,
			config.User, config.Name,
		)
	}
	return source, nil
}
