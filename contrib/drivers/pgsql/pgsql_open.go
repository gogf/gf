// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package pgsql

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/text/gstr"
)

// Open creates and returns an underlying sql.DB object for pgsql.
// https://pkg.go.dev/github.com/lib/pq
func (d *Driver) Open(config *gdb.ConfigNode) (db *sql.DB, err error) {
	source, err := configNodeToSource(config)
	if err != nil {
		return nil, err
	}
	underlyingDriverName := "postgres"
	if db, err = sql.Open(underlyingDriverName, source); err != nil {
		err = gerror.WrapCodef(
			gcode.CodeDbOperationError, err,
			`sql.Open failed for driver "%s" by source "%s"`, underlyingDriverName, source,
		)
		return nil, err
	}
	return
}

// quoteDSNValue quotes a value for the keyword/value DSN format accepted by lib/pq.
// Single quotes and backslashes inside the value are escaped with a backslash, so the
// value reaches the server literally instead of being reinterpreted by the DSN parser.
func quoteDSNValue(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `'`, `\'`)
	return `'` + value + `'`
}

func configNodeToSource(config *gdb.ConfigNode) (string, error) {
	var source string
	source = fmt.Sprintf(
		"user=%s password=%s host=%s sslmode=disable",
		quoteDSNValue(config.User), quoteDSNValue(config.Pass), quoteDSNValue(config.Host),
	)
	if config.Port != "" {
		source = fmt.Sprintf("%s port=%s", source, quoteDSNValue(config.Port))
	}
	if config.Name != "" {
		source = fmt.Sprintf("%s dbname=%s", source, quoteDSNValue(config.Name))
	}
	if config.Namespace != "" {
		source = fmt.Sprintf("%s search_path=%s", source, quoteDSNValue(config.Namespace))
	}
	if config.Timezone != "" {
		source = fmt.Sprintf("%s timezone=%s", source, quoteDSNValue(config.Timezone))
	}
	if config.Extra != "" {
		extraMap, err := gstr.Parse(config.Extra)
		if err != nil {
			return "", gerror.WrapCodef(
				gcode.CodeInvalidParameter,
				err,
				`invalid extra configuration: %s`, config.Extra,
			)
		}
		// Extra is appended verbatim: it is documented as additional DSN options, so
		// callers may already provide lib/pq quoting here, e.g. options='-c a=b'.
		for k, v := range extraMap {
			// A schema selected by DB.Schema or gen dao takes precedence over the link.
			if config.Namespace != "" && gstr.Equal(k, "search_path") {
				continue
			}
			source += fmt.Sprintf(` %s=%s`, k, v)
		}
	}
	return source, nil
}
