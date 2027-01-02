// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// Static file hook authorization and path canonicalization security tests.

package ghttp_test

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/encoding/gurl"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/os/gres"
	"github.com/gogf/gf/v2/test/gtest"
	"github.com/gogf/gf/v2/util/guid"
)

const (
	testAuthHeaderName  = "X-Test-Auth"
	testAuthHeaderToken = "allow"
)

// rawStaticHTTPGet sends a raw HTTP/1.1 GET request without client-side URL normalization.
func rawStaticHTTPGet(t *gtest.T, port int, rawTarget string, headers map[string]string) (int, string) {
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 2*time.Second)
	t.AssertNil(err)
	defer func() {
		t.AssertNil(conn.Close())
	}()

	var builder strings.Builder
	builder.WriteString(fmt.Sprintf("GET %s HTTP/1.1\r\nHost: 127.0.0.1:%d\r\nConnection: close\r\n", rawTarget, port))
	for k, v := range headers {
		builder.WriteString(fmt.Sprintf("%s: %s\r\n", k, v))
	}
	builder.WriteString("\r\n")

	_, err = conn.Write([]byte(builder.String()))
	t.AssertNil(err)

	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	t.AssertNil(err)
	defer func() {
		t.AssertNil(resp.Body.Close())
	}()

	body, err := io.ReadAll(resp.Body)
	t.AssertNil(err)
	return resp.StatusCode, strings.TrimSpace(string(body))
}

// staticAuthHook blocks unauthenticated requests with 401 and terminates further handling.
func staticAuthHook(r *ghttp.Request) {
	if r.Header.Get(testAuthHeaderName) != testAuthHeaderToken {
		r.Response.WriteStatus(http.StatusUnauthorized, "UNAUTHORIZED")
		r.ExitAll()
	}
}

func Test_Static_Hook_Auth_Bypass_ServerRoot(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			rootDir = t.TempDir()
			privDir = gfile.Join(rootDir, "private")
			pubDir  = gfile.Join(rootDir, "public")
		)
		t.AssertNil(gfile.Mkdir(privDir))
		t.AssertNil(gfile.Mkdir(pubDir))
		t.AssertNil(gfile.PutContents(gfile.Join(privDir, "secret.txt"), "TOP_SECRET"))
		t.AssertNil(gfile.PutContents(gfile.Join(privDir, "index.html"), "TOP_SECRET_INDEX"))
		t.AssertNil(gfile.PutContents(gfile.Join(privDir, "中文G146(1)-icon.txt"), "UTF8_SECRET"))
		t.AssertNil(gfile.PutContents(gfile.Join(pubDir, "hello.txt"), "PUBLIC_HELLO"))

		symlinkCreated := os.Symlink("secret.txt", gfile.Join(privDir, "alias.txt")) == nil

		s := g.Server(guid.S())
		s.SetServerRoot(rootDir)
		s.BindHookHandler("/private/*", ghttp.HookBeforeServe, staticAuthHook)
		s.SetDumpRouterMap(false)
		s.SetAccessLogEnabled(false)
		s.SetAddr("127.0.0.1:0")
		t.AssertNil(s.Start())
		defer func() {
			t.AssertNil(s.Shutdown())
		}()
		time.Sleep(100 * time.Millisecond)

		var (
			port        = s.GetListenedPort()
			authHeaders = map[string]string{testAuthHeaderName: testAuthHeaderToken}
		)

		// Unauthenticated bypass attempts must never disclose protected content.
		for _, tc := range []struct {
			rawPath    string
			wantStatus int
		}{
			{"/private/secret.txt", http.StatusUnauthorized},
			{"/private", http.StatusUnauthorized},
			{"/private/", http.StatusUnauthorized},
			{"/private%2Fsecret.txt", http.StatusNotFound},
			{"/private%2fsecret.txt", http.StatusNotFound},
			{"/%2Fprivate/secret.txt", http.StatusNotFound},
			{"/%70rivate/secret.txt", http.StatusUnauthorized},
			{"/%70rivate", http.StatusUnauthorized},
			{"/./private/secret.txt", http.StatusNotFound},
			{"/a/../private/secret.txt", http.StatusNotFound},
			{"/public/../private/secret.txt", http.StatusNotFound},
			{"//private/secret.txt", http.StatusUnauthorized},
			{"/PRIVATE/secret.txt", http.StatusNotFound},
			{"/PRIVATE", http.StatusNotFound},
			{"/private/SECRET.TXT", http.StatusUnauthorized},
			{"/private%5Csecret.txt", http.StatusNotFound},
			{"/%5Cprivate%5Csecret.txt", http.StatusNotFound},
			{"/private/./secret.txt", http.StatusUnauthorized},
			{"/private/" + gurl.Encode("中文G146(1)-icon.txt"), http.StatusUnauthorized},
		} {
			status, body := rawStaticHTTPGet(t, port, tc.rawPath, nil)
			t.Assert(status, tc.wantStatus)
			t.Assert(strings.Contains(body, "SECRET"), false)
		}

		// Public static files remain accessible without authentication.
		status, body := rawStaticHTTPGet(t, port, "/public/hello.txt", nil)
		t.Assert(status, http.StatusOK)
		t.Assert(body, "PUBLIC_HELLO")

		// Authenticated canonical requests still succeed, including UTF-8 and valid symlinks.
		status, body = rawStaticHTTPGet(t, port, "/private/secret.txt", authHeaders)
		t.Assert(status, http.StatusOK)
		t.Assert(body, "TOP_SECRET")

		status, body = rawStaticHTTPGet(t, port, "/private", authHeaders)
		t.Assert(status, http.StatusOK)
		t.Assert(body, "TOP_SECRET_INDEX")

		status, body = rawStaticHTTPGet(t, port, "/private/"+gurl.Encode("中文G146(1)-icon.txt"), authHeaders)
		t.Assert(status, http.StatusOK)
		t.Assert(body, "UTF8_SECRET")

		if symlinkCreated {
			status, body = rawStaticHTTPGet(t, port, "/private/alias.txt", nil)
			t.Assert(status, http.StatusUnauthorized)
			status, body = rawStaticHTTPGet(t, port, "/private/alias.txt", authHeaders)
			t.Assert(status, http.StatusOK)
			t.Assert(body, "TOP_SECRET")
		}

		// Non-canonical requests are rejected even when authenticated.
		for _, nonCanonical := range []string{
			"/private%2Fsecret.txt",
			"/./private/secret.txt",
			"/private/./secret.txt",
			"/PRIVATE/secret.txt",
			"/private/SECRET.TXT",
		} {
			status, body = rawStaticHTTPGet(t, port, nonCanonical, authHeaders)
			t.Assert(status, http.StatusNotFound)
			t.Assert(strings.Contains(body, "SECRET"), false)
		}
	})
}

func Test_Static_Hook_Auth_Bypass_AddStaticPath(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			baseDir = t.TempDir()
			privDir = gfile.Join(baseDir, "priv")
			altDir  = gfile.Join(baseDir, "alt")
		)
		t.AssertNil(gfile.Mkdir(privDir))
		t.AssertNil(gfile.Mkdir(altDir))
		t.AssertNil(gfile.PutContents(gfile.Join(privDir, "secret.txt"), "TOP_SECRET"))
		t.AssertNil(gfile.PutContents(gfile.Join(privDir, "index.html"), "TOP_SECRET_INDEX"))
		t.AssertNil(gfile.PutContents(gfile.Join(altDir, "info.txt"), "ALT_INFO"))

		s := g.Server(guid.S())
		s.AddStaticPath("/private", privDir)
		s.AddStaticPath("/PrivateAlt", altDir)
		s.BindHookHandler("/private/*", ghttp.HookBeforeServe, staticAuthHook)
		s.SetDumpRouterMap(false)
		s.SetAccessLogEnabled(false)
		s.SetAddr("127.0.0.1:0")
		t.AssertNil(s.Start())
		defer func() {
			t.AssertNil(s.Shutdown())
		}()
		time.Sleep(100 * time.Millisecond)

		var (
			port        = s.GetListenedPort()
			authHeaders = map[string]string{testAuthHeaderName: testAuthHeaderToken}
		)

		for _, tc := range []struct {
			rawPath    string
			wantStatus int
		}{
			{"/private/secret.txt", http.StatusUnauthorized},
			{"/private", http.StatusUnauthorized},
			{"/private%2Fsecret.txt", http.StatusNotFound},
			{"/private%2fsecret.txt", http.StatusNotFound},
			{"/%70rivate/secret.txt", http.StatusUnauthorized},
			{"/%70rivate", http.StatusUnauthorized},
			{"/PRIVATE/secret.txt", http.StatusNotFound},
			{"/PRIVATE", http.StatusNotFound},
			{"/private/SECRET.TXT", http.StatusUnauthorized},
			{"/./private/secret.txt", http.StatusNotFound},
			{"/private%5Csecret.txt", http.StatusNotFound},
		} {
			status, body := rawStaticHTTPGet(t, port, tc.rawPath, nil)
			t.Assert(status, tc.wantStatus)
			t.Assert(strings.Contains(body, "SECRET"), false)
		}

		// Exact case on second static path works, mismatched case does not.
		status, body := rawStaticHTTPGet(t, port, "/PrivateAlt/info.txt", nil)
		t.Assert(status, http.StatusOK)
		t.Assert(body, "ALT_INFO")

		status, _ = rawStaticHTTPGet(t, port, "/privatealt/info.txt", nil)
		t.Assert(status, http.StatusNotFound)

		// Authenticated access to /private succeeds; wrong filename case still returns 404.
		status, body = rawStaticHTTPGet(t, port, "/private/secret.txt", authHeaders)
		t.Assert(status, http.StatusOK)
		t.Assert(body, "TOP_SECRET")

		status, _ = rawStaticHTTPGet(t, port, "/private/SECRET.TXT", authHeaders)
		t.Assert(status, http.StatusNotFound)
	})
}

func Test_Static_Hook_Auth_Bypass_PackedResource(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			rootDir = t.TempDir()
			privDir = gfile.Join(rootDir, "private")
			prefix  = "static-hook-res-" + guid.S()
		)
		t.AssertNil(gfile.Mkdir(privDir))
		t.AssertNil(gfile.PutContents(gfile.Join(privDir, "secret.txt"), "TOP_SECRET"))
		t.AssertNil(gfile.PutContents(gfile.Join(privDir, "index.html"), "TOP_SECRET_INDEX"))

		packedBytes, err := gres.PackWithOption(rootDir, gres.Option{Prefix: "/" + prefix})
		t.AssertNil(err)
		t.AssertNil(gres.Add(string(packedBytes)))

		s := g.Server(guid.S())
		s.SetServerRoot("/" + prefix)
		s.BindHookHandler("/private/*", ghttp.HookBeforeServe, staticAuthHook)
		s.SetDumpRouterMap(false)
		s.SetAccessLogEnabled(false)
		s.SetAddr("127.0.0.1:0")
		t.AssertNil(s.Start())
		defer func() {
			t.AssertNil(s.Shutdown())
		}()
		time.Sleep(100 * time.Millisecond)

		var (
			port        = s.GetListenedPort()
			authHeaders = map[string]string{testAuthHeaderName: testAuthHeaderToken}
		)

		for _, tc := range []struct {
			rawPath    string
			wantStatus int
		}{
			{"/private/secret.txt", http.StatusUnauthorized},
			{"/private%2Fsecret.txt", http.StatusNotFound},
			{"/%70rivate/secret.txt", http.StatusUnauthorized},
			{"/%70rivate", http.StatusUnauthorized},
			{"/private%5Csecret.txt", http.StatusNotFound},
			{"/%5Cprivate%5Csecret.txt", http.StatusNotFound},
			{"/./private/secret.txt", http.StatusNotFound},
			{"/PRIVATE/secret.txt", http.StatusNotFound},
		} {
			status, body := rawStaticHTTPGet(t, port, tc.rawPath, nil)
			t.Assert(status, tc.wantStatus)
			t.Assert(strings.Contains(body, "SECRET"), false)
		}

		status, body := rawStaticHTTPGet(t, port, "/private/secret.txt", authHeaders)
		t.Assert(status, http.StatusOK)
		t.Assert(body, "TOP_SECRET")
	})
}

func Test_Static_Hook_Auth_Bypass_GlobalHook_ExactHook_Rewrite_IndexFolder(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			rootDir = t.TempDir()
			privDir = gfile.Join(rootDir, "private")
			pubDir  = gfile.Join(rootDir, "public")
		)
		t.AssertNil(gfile.Mkdir(privDir))
		t.AssertNil(gfile.Mkdir(pubDir))
		t.AssertNil(gfile.PutContents(gfile.Join(privDir, "secret.txt"), "TOP_SECRET"))
		t.AssertNil(gfile.PutContents(gfile.Join(pubDir, "hello.txt"), "PUBLIC_HELLO"))

		authHeaders := map[string]string{testAuthHeaderName: testAuthHeaderToken}

		// 1. Global hook "/*" with /public/ allowlist must not be bypassed by dot segments,
		// double slashes, backslashes, or case-insensitive AddStaticPath prefixes.
		sGlobal := g.Server(guid.S())
		sGlobal.SetServerRoot(rootDir)
		sGlobal.AddStaticPath("/staticpriv", privDir)
		sGlobal.BindHookHandler("/*", ghttp.HookBeforeServe, func(r *ghttp.Request) {
			if strings.HasPrefix(r.URL.Path, "/public/") {
				return
			}
			staticAuthHook(r)
		})
		sGlobal.SetDumpRouterMap(false)
		sGlobal.SetAccessLogEnabled(false)
		sGlobal.SetAddr("127.0.0.1:0")
		t.AssertNil(sGlobal.Start())
		defer func() {
			t.AssertNil(sGlobal.Shutdown())
		}()

		// 2. Exact hook + Rewrite + IndexFolder.
		sExact := g.Server(guid.S())
		sExact.SetServerRoot(rootDir)
		sExact.SetIndexFolder(true)
		sExact.SetRewrite("/alias", "/private/secret.txt")
		sExact.BindHookHandler("/private/secret.txt", ghttp.HookBeforeServe, staticAuthHook)
		sExact.BindHookHandler("/private/*", ghttp.HookBeforeServe, staticAuthHook)
		sExact.SetDumpRouterMap(false)
		sExact.SetAccessLogEnabled(false)
		sExact.SetAddr("127.0.0.1:0")
		t.AssertNil(sExact.Start())
		defer func() {
			t.AssertNil(sExact.Shutdown())
		}()

		// 3. Dynamic /:param route coexisting with FileServerEnabled.
		sDynamic := g.Server(guid.S())
		sDynamic.SetServerRoot(rootDir)
		sDynamic.BindHandler("/:param", func(r *ghttp.Request) {
			r.Response.Write(r.Get("param"))
		})
		sDynamic.SetDumpRouterMap(false)
		sDynamic.SetAccessLogEnabled(false)
		sDynamic.SetAddr("127.0.0.1:0")
		t.AssertNil(sDynamic.Start())
		defer func() {
			t.AssertNil(sDynamic.Shutdown())
		}()

		time.Sleep(100 * time.Millisecond)

		globalPort := sGlobal.GetListenedPort()
		status, body := rawStaticHTTPGet(t, globalPort, "/public/hello.txt", nil)
		t.Assert(status, http.StatusOK)
		t.Assert(body, "PUBLIC_HELLO")

		for _, bypassPath := range []string{
			"/public/../private/secret.txt",
			"/./private/secret.txt",
			"/a/../private/secret.txt",
			"//private/secret.txt",
			"/PRIVATE/secret.txt",
			"/STATICPRIV/secret.txt",
			"/private%2Fsecret.txt",
		} {
			status, body = rawStaticHTTPGet(t, globalPort, bypassPath, nil)
			t.AssertNE(status, http.StatusOK)
			t.Assert(strings.Contains(body, "SECRET"), false)
		}

		exactPort := sExact.GetListenedPort()
		for _, tc := range []struct {
			rawPath    string
			wantStatus int
		}{
			{"/private/secret.txt", http.StatusUnauthorized},
			{"/private/secret%2Etxt", http.StatusUnauthorized},
			{"/private/./secret.txt", http.StatusUnauthorized},
			{"/private/a/../secret.txt", http.StatusUnauthorized},
			{"/private%2Fsecret.txt", http.StatusNotFound},
			{"/alias", http.StatusUnauthorized},
			{"/%61lias", http.StatusUnauthorized},
			{"/%70rivate", http.StatusUnauthorized},
			{"/./private", http.StatusNotFound},
			{"/PRIVATE", http.StatusNotFound},
		} {
			status, body = rawStaticHTTPGet(t, exactPort, tc.rawPath, nil)
			t.Assert(status, tc.wantStatus)
			t.Assert(strings.Contains(body, "SECRET"), false)
			t.Assert(strings.Contains(body, "Index of"), false)
		}

		// Authenticated rewrite via encoded alias still serves the rewritten file.
		status, body = rawStaticHTTPGet(t, exactPort, "/%61lias", authHeaders)
		t.Assert(status, http.StatusOK)
		t.Assert(body, "TOP_SECRET")

		// Dynamic route parameter containing encoded slashes continues to work alongside FileServerEnabled.
		dynamicPort := sDynamic.GetListenedPort()
		status, body = rawStaticHTTPGet(t, dynamicPort, "/"+gurl.Encode("net/http/get"), nil)
		t.Assert(status, http.StatusOK)
		t.Assert(body, "net/http/get")

		// Case-mismatched directory request does not shadow dynamic route on case-insensitive OSes.
		status, body = rawStaticHTTPGet(t, dynamicPort, "/PRIVATE", nil)
		t.Assert(status, http.StatusOK)
		t.Assert(body, "PRIVATE")
	})
}
