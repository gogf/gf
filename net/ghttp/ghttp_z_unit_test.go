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
	"sync/atomic"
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
// the target handler, its middleware, and its hooks while keeping URL.Path unchanged,
// ignores any client X-Url-Path header, and returns 404 without falling back to
// URL.Path when the serve path has no matching route.
func Test_XUrlPath_ServePathContext(t *testing.T) {
	var unmatchedCalled atomic.Bool
	s := g.Server(guid.S())
	s.BindHookHandler("/dispatch", ghttp.HookBeforeServe, func(r *ghttp.Request) {
		r.Response.Write("dispatch-hook:")
	})
	s.BindHandler("/dispatch", func(r *ghttp.Request) {
		r.Response.Write("dispatch:" + r.URL.Path)
	})
	s.BindHandler("/unmatched", func(r *ghttp.Request) {
		unmatchedCalled.Store(true)
		r.Response.Write("unmatched:" + r.URL.Path)
	})
	s.Group("/admin", func(group *ghttp.RouterGroup) {
		group.Hook("/*", ghttp.HookBeforeServe, func(r *ghttp.Request) {
			r.Response.Write("before:" + r.URL.Path + ":")
		})
		group.Hook("/*", ghttp.HookAfterServe, func(r *ghttp.Request) {
			r.Response.Write(":after:" + r.URL.Path)
		})
		group.Middleware(func(r *ghttp.Request) {
			r.Response.Write("mw:")
			r.Middleware.Next()
		})
		group.GET("/secret", func(r *ghttp.Request) {
			r.Response.Write("secret:" + r.URL.Path + ":" + r.Header.Get(ghttp.HeaderXUrlPath))
		})
	})
	s.SetHandler(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/dispatch":
			r = ghttp.RequestWithServePath(r, "/admin/secret")
		case "/unmatched":
			r = ghttp.RequestWithServePath(r, "/does-not-exist")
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

		t.Assert(c.GetContent(ctx, "/dispatch"), "before:/dispatch:mw:secret:/dispatch::after:/dispatch")
		t.Assert(c.GetContent(ctx, "/admin/secret"), "before:/admin/secret:mw:secret:/admin/secret::after:/admin/secret")

		resp, err := c.Get(ctx, "/unmatched")
		t.AssertNil(err)
		t.Assert(resp.StatusCode, http.StatusNotFound)
		t.Assert(resp.ReadAllString(), "Not Found")
		t.AssertNil(resp.Close())
		t.Assert(unmatchedCalled.Load(), false)
	})
}

// Test_XUrlPath_ServePathNormalized checks that RequestWithServePath normalizes
// trailing slashes and missing leading slashes (even in the presence of a "/*"
// fuzzy route), normalizes slash-only paths to "/", and clears overrides when
// given an empty string.
func Test_XUrlPath_ServePathNormalized(t *testing.T) {
	s := g.Server(guid.S())
	s.BindHandler("/", func(r *ghttp.Request) {
		r.Response.Write("root:" + r.URL.Path)
	})
	s.BindHandler("/*", func(r *ghttp.Request) {
		r.Response.Write("wildcard:" + r.URL.Path)
	})
	s.BindHandler("/admin/secret", func(r *ghttp.Request) {
		r.Response.Write("secret:" + r.URL.Path)
	})
	s.BindHandler("/cleared", func(r *ghttp.Request) {
		r.Response.Write("cleared:" + r.URL.Path)
	})
	s.SetHandler(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/trailing":
			r = ghttp.RequestWithServePath(r, "/admin/secret/")
		case "/relative":
			r = ghttp.RequestWithServePath(r, "admin/secret")
		case "/relative-trailing":
			r = ghttp.RequestWithServePath(r, "admin/secret/")
		case "/slashes":
			r = ghttp.RequestWithServePath(r, "///")
		case "/cleared":
			r = ghttp.RequestWithServePath(ghttp.RequestWithServePath(r, "/admin/secret"), "")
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

		t.Assert(c.GetContent(ctx, "/trailing"), "secret:/trailing")
		t.Assert(c.GetContent(ctx, "/relative"), "secret:/relative")
		t.Assert(c.GetContent(ctx, "/relative-trailing"), "secret:/relative-trailing")
		t.Assert(c.GetContent(ctx, "/slashes"), "root:/slashes")
		t.Assert(c.GetContent(ctx, "/cleared"), "cleared:/cleared")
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
