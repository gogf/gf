// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package ghttp_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"runtime"
	"testing"
	"time"

	"github.com/gogf/gf/v2/encoding/gurl"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/internal/httputil"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/genv"
	"github.com/gogf/gf/v2/test/gtest"
	"github.com/gogf/gf/v2/util/guid"
)

var (
	ctx = context.TODO()
)

func init() {
	genv.Set("UNDER_TEST", "1")
}

func Test_GetUrl(t *testing.T) {
	s := g.Server(guid.S())
	s.BindHandler("/url", func(r *ghttp.Request) {
		r.Response.Write(r.GetUrl())
	})
	s.SetDumpRouterMap(false)
	s.Start()
	defer s.Shutdown()

	time.Sleep(100 * time.Millisecond)
	gtest.C(t, func(t *gtest.T) {
		prefix := fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort())
		client := g.Client()
		client.SetBrowserMode(true)
		client.SetPrefix(prefix)

		t.Assert(client.GetContent(ctx, "/url"), prefix+"/url")
	})
}

// Test_XUrlPath checks that application code can route a request to another
// handler without changing the client URL path.
func Test_XUrlPath(t *testing.T) {
	s := g.Server(guid.S())
	s.BindHandler("/test1", func(r *ghttp.Request) {
		r.Response.Write(`test1`)
	})
	s.BindHandler("/test2", func(r *ghttp.Request) {
		r.Response.Write("test2:" + r.URL.Path)
	})
	s.SetHandler(func(w http.ResponseWriter, r *http.Request) {
		r = ghttp.RequestWithServePath(r, "/test2")
		s.ServeHTTP(w, r)
	})
	s.SetDumpRouterMap(false)
	if err := s.Start(); err != nil {
		t.Fatalf("start server: %v", err)
	}
	defer func() {
		if err := s.Shutdown(); err != nil {
			t.Errorf("shutdown server: %v", err)
		}
	}()

	time.Sleep(100 * time.Millisecond)
	gtest.C(t, func(t *gtest.T) {
		c := g.Client()
		c.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))

		t.Assert(c.GetContent(ctx, "/"), "test2:/")
		t.Assert(c.GetContent(ctx, "/test/test"), "test2:/test/test")
		t.Assert(c.GetContent(ctx, "/test1"), "test2:/test1")
	})
}

// Test_XUrlPath_ClientHeaderIgnored checks that a client cannot choose the
// handler by sending the X-Url-Path header.
func Test_XUrlPath_ClientHeaderIgnored(t *testing.T) {
	s := g.Server(guid.S())
	s.BindHandler("/public", func(r *ghttp.Request) {
		r.Response.Write("public:" + r.URL.Path + ":" + r.Header.Get(ghttp.HeaderXUrlPath))
	})
	s.Group("/admin", func(group *ghttp.RouterGroup) {
		group.Middleware(func(r *ghttp.Request) {
			r.Response.Write("mw:")
			r.Middleware.Next()
		})
		group.GET("/secret", func(r *ghttp.Request) {
			r.Response.Write("secret:" + r.URL.Path + ":" + r.Header.Get(ghttp.HeaderXUrlPath))
		})
	})
	s.SetDumpRouterMap(false)
	if err := s.Start(); err != nil {
		t.Fatalf("start server: %v", err)
	}
	defer func() {
		if err := s.Shutdown(); err != nil {
			t.Errorf("shutdown server: %v", err)
		}
	}()

	time.Sleep(100 * time.Millisecond)
	gtest.C(t, func(t *gtest.T) {
		c := g.Client()
		c.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))
		c.SetHeader(ghttp.HeaderXUrlPath, "/admin/secret")

		t.Assert(c.GetContent(ctx, "/public"), "public:/public:")
		t.Assert(c.GetContent(ctx, "/admin/secret"), "mw:secret:/admin/secret:")
	})
}

// Test_XUrlPath_ServePathContext checks that an in-process routing path selects
// the target handler and its middleware, and that a client X-Url-Path header
// does not replace that choice.
func Test_XUrlPath_ServePathContext(t *testing.T) {
	s := g.Server(guid.S())
	s.BindHandler("/dispatch", func(r *ghttp.Request) {
		r.Response.Write("dispatch:" + r.URL.Path)
	})
	s.Group("/admin", func(group *ghttp.RouterGroup) {
		group.Middleware(func(r *ghttp.Request) {
			r.Response.Write("mw:")
			r.Middleware.Next()
		})
		group.GET("/secret", func(r *ghttp.Request) {
			r.Response.Write("secret:" + r.URL.Path + ":" + r.Header.Get(ghttp.HeaderXUrlPath))
		})
	})
	s.SetHandler(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/dispatch" {
			r = ghttp.RequestWithServePath(r, "/admin/secret")
		}
		s.ServeHTTP(w, r)
	})
	s.SetDumpRouterMap(false)
	if err := s.Start(); err != nil {
		t.Fatalf("start server: %v", err)
	}
	defer func() {
		if err := s.Shutdown(); err != nil {
			t.Errorf("shutdown server: %v", err)
		}
	}()

	time.Sleep(100 * time.Millisecond)
	gtest.C(t, func(t *gtest.T) {
		c := g.Client()
		c.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))
		c.SetHeader(ghttp.HeaderXUrlPath, "/dispatch")

		t.Assert(c.GetContent(ctx, "/dispatch"), "mw:secret:/dispatch:")
		t.Assert(c.GetContent(ctx, "/admin/secret"), "mw:secret:/admin/secret:")
	})
}

func Test_GetListenedAddress(t *testing.T) {
	s := g.Server(guid.S())
	s.BindHandler("/", func(r *ghttp.Request) {
		r.Response.Write(`test`)
	})
	s.SetDumpRouterMap(false)
	s.Start()
	defer s.Shutdown()

	time.Sleep(100 * time.Millisecond)
	gtest.C(t, func(t *gtest.T) {
		c := g.Client()
		c.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))
		t.Assert(c.GetContent(ctx, "/"), "test")
	})
	gtest.C(t, func(t *gtest.T) {
		t.Assert(fmt.Sprintf(`:%d`, s.GetListenedPort()), s.GetListenedAddress())
	})
}

func Test_GetListenedAddressWithHost(t *testing.T) {
	s := g.Server(guid.S())
	s.BindHandler("/", func(r *ghttp.Request) {
		r.Response.Write(`test`)
	})
	s.SetAddr("127.0.0.1:0")
	s.SetDumpRouterMap(false)
	s.Start()
	defer s.Shutdown()

	time.Sleep(100 * time.Millisecond)
	gtest.C(t, func(t *gtest.T) {
		c := g.Client()
		c.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))
		t.Assert(c.GetContent(ctx, "/"), "test")
	})
	gtest.C(t, func(t *gtest.T) {
		t.Assert(fmt.Sprintf(`127.0.0.1:%d`, s.GetListenedPort()), s.GetListenedAddress())
	})
}

func Test_RoutePathParams(t *testing.T) {
	s := g.Server(guid.S())
	s.BindHandler("/:param", func(r *ghttp.Request) {
		r.Response.Write(r.Get("param"), ",", r.Get("c"))
	})
	s.SetAddr("127.0.0.1:0")
	s.SetDumpRouterMap(false)
	s.Start()
	defer s.Shutdown()

	time.Sleep(100 * time.Millisecond)
	gtest.C(t, func(t *gtest.T) {
		c := g.Client()
		param := "net/http/get"
		c.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))
		t.Assert(c.GetContent(
			ctx,
			"/"+gurl.Encode(param)+"?a=1&b=2&c="+gurl.Encode(param)),
			"net/http/get,net/http/get",
		)
	})
}

func Test_BuildParams(t *testing.T) {
	// normal && special cases
	params := map[string]string{
		"val":   "12345678",
		"code1": "x&a=1", // for fix
		"code2": "x&a=111",
		"id":    "1+- ", // for fix
		"f":     "1#a=+- ",
		"v":     "",
		"n":     "null",
	}

	gtest.C(t, func(t *gtest.T) {
		res1 := httputil.BuildParams(params)
		vs, _ := url.ParseQuery(res1)
		t.Assert(len(params), len(vs))
		for k := range vs {
			vv := vs.Get(k)
			_, ok := params[k]
			// check no additional param
			t.Assert(ok, true)
			// check equal
			t.AssertEQ(params[k], vv)
		}
	})
}

func Test_ServerSignal(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Log("skip windows")
		return
	}
	s := g.Server(guid.S())
	s.BindHandler("/", func(r *ghttp.Request) {
		r.Response.Write("hello world")
	})
	gtest.Assert(s.Start(), nil)
	g.Wait()
	time.Sleep(100 * time.Millisecond)
	gtest.C(t, func(t *gtest.T) {
		t.AssertEQ(s.Shutdown(), nil)
	})
}
