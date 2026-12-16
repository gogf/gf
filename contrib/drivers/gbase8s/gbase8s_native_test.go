//go:build gbase8s_gci && cgo

package gbase8s

import (
	"testing"

	gci "gitee.com/GBase8s/go-gci"

	"github.com/gogf/gf/v2/test/gtest"
)

// TestNativeDSNRoundTrip checks that both decoding stages preserve synthetic credentials.
func TestNativeDSNRoundTrip(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		config := testConfig()
		source, err := connectionSource(&config)
		t.AssertNil(err)
		parsed, err := gci.ParseDSN(source)
		t.AssertNil(err)
		t.Assert(parsed.Username, config.User)
		t.Assert(parsed.Password, config.Pass)
		t.Assert(parsed.GOGCILogTrace, false)
	})
}
