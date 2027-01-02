// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gins_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/gins"
	"github.com/gogf/gf/v2/internal/instance"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gcfg"
	"github.com/gogf/gf/v2/os/gctx"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/test/gtest"
)

func Test_Server(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			path                = gcfg.DefaultConfigFileName
			serverConfigContent = gtest.DataContent("server", "config.yaml")
			err                 = gfile.PutContents(path, serverConfigContent)
		)
		t.AssertNil(err)
		defer gfile.Remove(path)

		instance.Clear()
		defer instance.Clear()

		s := gins.Server("tempByInstanceName")
		s.BindHandler("/", func(r *ghttp.Request) {
			r.Response.Write("hello")
		})
		s.SetDumpRouterMap(false)
		s.Start()
		defer s.Shutdown()

		time.Sleep(100 * time.Millisecond)

		prefix := fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort())
		client := gins.HttpClient()
		client.SetPrefix(prefix)
		t.Assert(client.GetContent(gctx.New(), "/"), "hello")
	})
}

// Test_Server_IgnoredServerName exercises application configuration loading
// without opening a socket or registering with a discovery service.
func Test_Server_IgnoredServerName(t *testing.T) {
	for _, tc := range []struct {
		label    string
		settings string
		name     string
		warn     bool
	}{
		{"reported typo", "serverName: http-demo\n  JagerAgentHost: localhost:6831", "", true},
		{"explicit name", "serverName: http-demo\n  Name: frontend", "frontend", false},
		{"named server", "serverName:\n    address: ':8000'", "", false},
		{"empty typo", `serverName: ""`, "", false},
		{"custom field", "JagerAgentHost: localhost:6831", "", false},
		{"disabled warning", "serverName: http-demo\n  logLevel: error", "", false},
		{"nested logger", "serverName: http-demo\n  logger:\n    level: error", "", false},
		{"custom writer only", "serverName: http-demo\n  logStdout: false", "", true},
	} {
		t.Run(tc.label, func(t *testing.T) {
			gtest.C(t, func(t *gtest.T) {
				adapter, err := gcfg.NewAdapterContent("server:\n  " + tc.settings)
				t.AssertNil(err)
				config := gins.Config()
				defer config.SetAdapter(config.GetAdapter())
				config.SetAdapter(adapter)
				// Use a fresh instance so the first initialization reads this map.
				var (
					output strings.Builder
					id     = fmt.Sprintf("%s-%d", tc.label, time.Now().UnixNano())
					logger = ghttp.GetServer(id).Logger()
				)
				logger.SetWriter(&output)
				logger.SetStdoutPrint(false)
				expected := tc.name
				if expected == "" {
					expected = id
				}
				t.Assert(gins.Server(id).GetName(), expected)
				// A cached lookup must not emit another warning.
				t.Assert(gins.Server(id).GetName(), expected)
				if !tc.warn {
					t.Assert(output.Len(), 0)
					return
				}
				// The correction should identify both keys without disclosing the value.
				message := output.String()
				t.Assert(strings.Count(message, "serverName"), 1)
				t.Assert(strings.Contains(message, `"name"`), true)
				t.Assert(strings.Contains(message, "http-demo"), false)
			})
		})
	}
}
