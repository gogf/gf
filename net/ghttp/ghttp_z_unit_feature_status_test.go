// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// static service testing.

package ghttp_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/test/gtest"
	"github.com/gogf/gf/v2/util/guid"
)

func Test_StatusHandler(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		s := g.Server(guid.S())
		s.BindStatusHandlerByMap(map[int]ghttp.HandlerFunc{
			404: func(r *ghttp.Request) { r.Response.WriteOver("404") },
			502: func(r *ghttp.Request) { r.Response.WriteOver("502") },
		})
		s.BindHandler("/502", func(r *ghttp.Request) {
			r.Response.WriteStatusExit(502)
		})
		s.SetDumpRouterMap(false)
		s.Start()
		defer s.Shutdown()
		time.Sleep(100 * time.Millisecond)
		client := g.Client()
		client.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))

		t.Assert(client.GetContent(ctx, "/404"), "404")
		t.Assert(client.GetContent(ctx, "/502"), "502")
	})
}

func Test_StatusHandler_Multi(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		s := g.Server(guid.S())
		s.BindStatusHandler(502, func(r *ghttp.Request) {
			r.Response.WriteOver("1")
		})
		s.BindStatusHandler(502, func(r *ghttp.Request) {
			r.Response.Write("2")
		})
		s.BindHandler("/502", func(r *ghttp.Request) {
			r.Response.WriteStatusExit(502)
		})
		s.SetDumpRouterMap(false)
		s.Start()
		defer s.Shutdown()
		time.Sleep(100 * time.Millisecond)
		client := g.Client()
		client.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))

		t.Assert(client.GetContent(ctx, "/502"), "12")
	})
}

// It checks that a panic in the custom status handler of a failed request gets a response.
func Test_StatusHandler_Panic(t *testing.T) {
	s := g.Server(guid.S())
	s.BindStatusHandler(http.StatusInternalServerError, func(r *ghttp.Request) {
		r.Response.ClearBuffer()
		panic("status handler panic")
	})
	s.BindHandler("/", func(r *ghttp.Request) {
		panic("handler panic")
	})
	s.SetDumpRouterMap(false)
	s.SetErrorLogEnabled(false)
	s.Start()
	defer s.Shutdown()

	time.Sleep(100 * time.Millisecond)
	gtest.C(t, func(t *gtest.T) {
		client := g.Client()
		client.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))

		res, err := client.Get(ctx, "/")
		t.AssertNil(err)
		defer res.Close()
		t.Assert(res.StatusCode, http.StatusInternalServerError)
		t.Assert(res.ReadAllString(), http.StatusText(http.StatusInternalServerError))
	})
}
