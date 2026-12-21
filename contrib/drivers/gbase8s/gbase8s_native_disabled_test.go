//go:build !gbase8s_gci || !cgo

// Connection validation must precede the missing SDK error.

package gbase8s

import (
	"testing"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/test/gtest"
)

func TestOpenWithoutGCI(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		config := testConfig()
		d := new(Driver)
		pool, err := d.Open(&config)
		t.AssertNil(pool)
		t.Assert(gerror.Code(err), gcode.CodeNotSupported)

		config.Port = "0"
		pool, err = d.Open(&config)
		t.AssertNil(pool)
		t.Assert(gerror.Code(err), gcode.CodeInvalidConfiguration)
	})
}
