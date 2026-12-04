// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gaussdb

import (
	"context"
	"fmt"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/text/gregex"
	"github.com/gogf/gf/v2/text/gstr"
)

// DoFilter deals with the sql string before commits it to underlying sql driver.
func (d *Driver) DoFilter(
	ctx context.Context, link gdb.Link, sql string, args []any,
) (newSql string, newArgs []any, err error) {
	var index int
	// Convert placeholder char '?' to string "$x".
	newSql, err = gregex.ReplaceStringFunc(`\?`, sql, func(s string) string {
		index++
		return fmt.Sprintf(`$%d`, index)
	})
	if err != nil {
		return "", nil, err
	}
	// Handle pgsql jsonb feature support, which contains place-holder char '?'.
	// The jsonb existence operators `?`, `?|`, `?&` and `&?` may follow a
	// `::jsonb` cast and were converted to `$n` by the step above, so they must
	// be restored to `?`. Only whitespace, `)` and `&` (the prefix of `&?`) are
	// allowed between the cast and the placeholder. A comma or comparison
	// operator there means the `$n` is a genuine bound parameter (e.g.
	// `'{}'::jsonb, ?` or `data::jsonb = ?`), which must stay as `$n`.
	// Refer:
	// https://github.com/gogf/gf/issues/1537
	// https://www.postgresql.org/docs/12/functions-json.html
	newSql, err = gregex.ReplaceStringFuncMatch(
		`(::jsonb([\s)&]*)\$\d+)`,
		newSql,
		func(match []string) string {
			return fmt.Sprintf(`::jsonb%s?`, match[2])
		},
	)
	if err != nil {
		return "", nil, err
	}
	// Restore the `@?` jsonpath existence operator: the leading `?` was
	// converted to `$n` above, leaving `@$n`. Accept exactly one `@` between
	// the cast and the placeholder so that `@@` and `@>` keep their real
	// bound parameter.
	newSql, err = gregex.ReplaceStringFuncMatch(
		`(::jsonb([\s)]*)@\$\d+)`,
		newSql,
		func(match []string) string {
			return fmt.Sprintf(`::jsonb%s@?`, match[2])
		},
	)
	if err != nil {
		return "", nil, err
	}
	newSql, err = gregex.ReplaceString(` LIMIT (\d+),\s*(\d+)`, ` LIMIT $2 OFFSET $1`, newSql)
	if err != nil {
		return "", nil, err
	}

	// Handle gaussdb INSERT IGNORE.
	// The IGNORE keyword is removed here, converting the statement to a regular INSERT.
	// The actual "ignore" behavior (i.e., skipping inserts that would violate constraints)
	// is implemented at the DoInsert level by checking for existence before inserting.
	if gstr.HasPrefix(newSql, gdb.InsertOperationIgnore) {
		// Remove the IGNORE operation prefix and keep as regular INSERT
		newSql = "INSERT" + newSql[len(gdb.InsertOperationIgnore):]
	}

	newArgs = args

	return d.Core.DoFilter(ctx, link, newSql, newArgs)
}
