// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package clickhouse

import (
	"database/sql"
	"fmt"
	"net/url"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
)

// Open creates and returns an underlying sql.DB object for clickhouse.
func (d *Driver) Open(config *gdb.ConfigNode) (db *sql.DB, err error) {
	source := configNodeToSource(config)
	if db, err = sql.Open(driverName, source); err != nil {
		err = gerror.WrapCodef(
			gcode.CodeDbOperationError, err,
			`sql.Open failed for driver "%s" by source "%s"`, driverName, source,
		)
		return nil, err
	}
	return
}

// configNodeToSource builds the DSN for `config`. The user name and the password are
// percent-encoded for the URL userinfo part, and the database name for the path, so
// characters like `@`, `:` or `/` cannot move the host or the database of the connection.
// clickhouse://username:password@host1:9000,host2:9000/database?dial_timeout=200ms&max_execution_time=60
func configNodeToSource(config *gdb.ConfigNode) string {
	var userInfo string
	if config.Pass != "" {
		userInfo = url.UserPassword(config.User, config.Pass).String()
	} else {
		userInfo = url.User(config.User).String()
	}
	source := fmt.Sprintf(
		"clickhouse://%s@%s:%s/%s?debug=%t",
		userInfo, config.Host, config.Port, url.PathEscape(config.Name), config.Debug,
	)
	if config.Extra != "" {
		source = fmt.Sprintf("%s&%s", source, config.Extra)
	}
	return source
}
