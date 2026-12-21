package gbase8s

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/test/gtest"
)

// testConfig returns a synthetic connection configuration; no test opens this endpoint.
func testConfig() gdb.ConfigNode {
	return gdb.ConfigNode{
		Type: "gbase8s", Host: "db.example", Port: "9088", Name: "sample",
		User: "test:user", Pass: "fake /@%+?=;",
		Extra: "GBASEDBTSERVER=test_instance&PROTOCOL=onsoctcp&sqlmode=mysql&CLIENT_LOCALE=zh_CN.utf8",
	}
}

// TestConnectionSource checks the two URL decoding stages of the pinned GCI parser.
func TestConnectionSource(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		config := testConfig()
		source, err := connectionSource(&config)
		t.AssertNil(err)
		parsed, err := url.Parse(source)
		t.AssertNil(err)
		t.Assert(parsed.Scheme, "gbase8s")
		t.Assert(parsed.Host, "db.example:9088")
		t.Assert(parsed.Path, "/sample")
		t.Assert(parsed.User.Username(), "test%3Auser")
		password, ok := parsed.User.Password()
		t.Assert(ok, true)
		t.Assert(password, "fake%20%2F%40%25%2B%3F%3D%3B")
		t.Assert(parsed.Query().Get("GBASEDBTSERVER"), "test_instance")
		t.Assert(parsed.Query().Get("PROTOCOL"), "onsoctcp")
		t.Assert(parsed.Query().Get("sqlmode"), "mysql")
		t.Assert(parsed.Query().Get("CLIENT_LOCALE"), "zh_CN.utf8")
	})
}

// TestInvalidConnectionSourceRejectsUnsafeOptions verifies rejection without echoing input.
func TestInvalidConnectionSourceRejectsUnsafeOptions(t *testing.T) {
	for _, tt := range []struct {
		name string
		edit func(*gdb.ConfigNode)
	}{
		{"missing database", func(c *gdb.ConfigNode) { c.Name = "" }},
		{"database delimiter", func(c *gdb.ConfigNode) { c.Name = "name;unsafe_value" }},
		{"invalid host", func(c *gdb.ConfigNode) { c.Host = "host;unsafe_value" }},
		{"invalid port", func(c *gdb.ConfigNode) { c.Port = "65536" }},
		{"embedded NUL", func(c *gdb.ConfigNode) { c.Pass = "unsafe_value\x00" }},
		{"link", func(c *gdb.ConfigNode) { c.Link = "unsafe_value" }},
		{"malformed option", func(c *gdb.ConfigNode) { c.Extra += "&CLIENT_LOCALE=%QQunsafe_value" }},
		{"repeated option", func(c *gdb.ConfigNode) { c.Extra += "&sqlmode=mysql" }},
		{"wrong mode", func(c *gdb.ConfigNode) { c.Extra = strings.Replace(c.Extra, "mysql", "oracle", 1) }},
		{"wrong protocol", func(c *gdb.ConfigNode) { c.Extra = strings.Replace(c.Extra, "onsoctcp", "tcp", 1) }},
		{"missing server", func(c *gdb.ConfigNode) { c.Extra = "PROTOCOL=onsoctcp&sqlmode=mysql" }},
		{"native delimiter", func(c *gdb.ConfigNode) { c.Extra += "&DB_LOCALE=en_US%3Bunsafe_value" }},
		{"enable trace", func(c *gdb.ConfigNode) { c.Extra += "&GOGCILogTrace=1" }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			gtest.C(t, func(t *gtest.T) {
				config := testConfig()
				tt.edit(&config)
				source, err := connectionSource(&config)
				t.AssertNE(err, nil)
				t.Assert(source, "")
				t.Assert(strings.Contains(err.Error(), "unsafe_value"), false)
			})
		})
	}
}

// TestRegistrationAndBinding verifies the dialect selected through the public registration.
func TestRegistrationAndBinding(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		db, err := gdb.New(testConfig())
		t.AssertNil(err)
		t.Assert(db.GetCore().QuoteString("owner.order"), "`owner`.`order`")
		args := []any{1, "value"}
		query, actualArgs, err := db.DoFilter(context.Background(), nil, "SELECT ?, ? LIMIT 2,3", args)
		t.AssertNil(err)
		t.Assert(query, "SELECT :1, :2 LIMIT 2,3")
		t.Assert(actualArgs, args)
	})
}

// Prepared and direct SQL must reject mixed placeholder styles before reaching the link.
func TestMixedBindings(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		const query = "SELECT :1, ?"
		d := new(Driver)
		_, _, err := d.DoFilter(t.Context(), nil, query, []any{1, 2})
		t.Assert(gerror.Code(err), gcode.CodeInvalidParameter)
		stmt, err := d.DoPrepare(t.Context(), nil, query)
		t.AssertNil(stmt)
		t.Assert(gerror.Code(err), gcode.CodeInvalidParameter)
	})
}

// Diagnostic SQL must not consume arguments for identifier suffixes or partially render malformed SQL.
func TestFormatSqlWithArgs(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		d := new(Driver)
		t.Assert(d.FormatSqlWithArgs("SELECT :12abc, :10", []any{42}), "SELECT :12abc, 42")
		const malformed = "SELECT :1, 'unfinished"
		t.Assert(d.FormatSqlWithArgs(malformed, []any{1, 2}), malformed)
	})
}

// TestRewriteBindings checks the syntax that may contain non-parameter question marks.
func TestRewriteBindings(t *testing.T) {
	for _, tt := range []struct {
		query string
		want  string
		count int
	}{
		{"SELECT '?', ?, \"?\", `q?`, ?", "SELECT '?', :1, \"?\", `q?`, :2", 2},
		{"SELECT 'can''t?', `a``?`, ?", "SELECT 'can''t?', `a``?`, :1", 1},
		{`SELECT 'can\'t?', ?`, `SELECT 'can\'t?', :1`, 1},
		{"/* ? */ SELECT ? -- ?\n, ? # ?\n", "/* ? */ SELECT :1 -- ?\n, :2 # ?\n", 2},
		{"SELECT ? FROM db:items", "SELECT :1 FROM db:items", 1},
		{"SELECT 1--?", "SELECT 1--:1", 1},
		{"SELECT ? --\t?", "SELECT :1 --\t?", 1},
		{"SELECT :2, :1, :named, '?'", "SELECT :2, :1, :named, '?'", 0},
	} {
		gtest.C(t, func(t *gtest.T) {
			got, count, err := rewriteBindings(tt.query)
			t.AssertNil(err)
			t.Assert(got, tt.want)
			t.Assert(count, tt.count)
		})
	}
	for _, query := range []string{"SELECT :1, ?", "SELECT ?, :named", "SELECT 'unfinished ?", "SELECT /* unfinished ?"} {
		gtest.C(t, func(t *gtest.T) {
			_, _, err := rewriteBindings(query)
			t.AssertNE(err, nil)
		})
	}
}
