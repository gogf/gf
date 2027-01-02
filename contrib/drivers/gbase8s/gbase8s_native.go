//go:build gbase8s_gci && cgo

package gbase8s

import (
	"context"
	"database/sql"
	"database/sql/driver"

	gci "gitee.com/GBase8s/go-gci"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
)

// nativeConnector prevents connection errors from exposing the native connection string.
type nativeConnector struct {
	source string
}

// Connect uses the upstream Open path; its native connection call cannot be interrupted.
func (c nativeConnector) Connect(ctx context.Context) (driver.Conn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	conn, err := c.Driver().Open(c.source)
	if err != nil {
		return nil, gerror.NewCode(gcode.CodeDbOperationError, "gbase8s could not establish a GCI connection; check the server, protocol, database and credentials")
	}
	return conn, nil
}

// Driver returns the underlying database/sql driver.
func (nativeConnector) Driver() driver.Driver { return gci.Driver }

// openNative creates a lazy pool around the native GCI connection path.
func openNative(source string) (*sql.DB, error) {
	return sql.OpenDB(nativeConnector{source: source}), nil
}
