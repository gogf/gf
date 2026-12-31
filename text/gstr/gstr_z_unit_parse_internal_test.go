// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gstr

import (
	"net/url"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/internal/utils"
)

// Test_Parse_PlainKeyContract checks that the slow-path key rewriting leaves every key accepted
// by IsPlainQueryKey unchanged and Parse really stores such keys as they are. Parse itself
// cannot check the rewriting, as these keys take the fast path and never reach it.
func Test_Parse_PlainKeyContract(t *testing.T) {
	keys := []string{"name", "名字", "a]b"}
	for b := range 256 {
		c := string([]byte{byte(b)})
		keys = append(keys, c, "a"+c, c+"a")
	}
	for _, key := range keys {
		if !utils.IsPlainQueryKey(key) {
			continue
		}
		slowKeys := parseSlowKey(key)
		if len(slowKeys) != 1 || strings.Trim(slowKeys[0], "'\"") != key {
			t.Fatalf("slow path rewrites plain key %q into %q", key, slowKeys)
		}
		m, err := Parse(url.QueryEscape(key) + "=v")
		if err != nil {
			t.Fatalf("Parse failed for key %q: %v", key, err)
		}
		if len(m) != 1 || m[key] != "v" {
			t.Fatalf("Parse stores plain key %q as %v", key, m)
		}
	}
}
