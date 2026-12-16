//go:build !gbase8s_gci || !cgo

package gbase8s

import (
	"database/sql"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
)

// openNative reports that the optional native client was not linked.
func openNative(string) (*sql.DB, error) {
	return nil, gerror.NewCode(gcode.CodeNotSupported, "gbase8s requires the GCI SDK and a build with CGO_ENABLED=1 and -tags gbase8s_gci")
}
