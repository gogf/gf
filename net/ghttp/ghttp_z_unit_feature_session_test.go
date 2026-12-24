// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package ghttp_test

import (
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/internal/utils"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gsession"
	"github.com/gogf/gf/v2/test/gtest"
	"github.com/gogf/gf/v2/util/guid"
)

func Test_Session_Cookie(t *testing.T) {
	s := g.Server(guid.S())
	s.BindHandler("/set", func(r *ghttp.Request) {
		r.Session.Set(r.Get("k").String(), r.Get("v").String())
	})
	s.BindHandler("/get", func(r *ghttp.Request) {
		r.Response.Write(r.Session.Get(r.Get("k").String()))
	})
	s.BindHandler("/remove", func(r *ghttp.Request) {
		r.Session.Remove(r.Get("k").String())
	})
	s.BindHandler("/clear", func(r *ghttp.Request) {
		r.Session.RemoveAll()
	})
	s.SetDumpRouterMap(false)
	s.Start()
	defer s.Shutdown()

	time.Sleep(100 * time.Millisecond)
	gtest.C(t, func(t *gtest.T) {
		client := g.Client()
		client.SetBrowserMode(true)
		client.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))
		r1, e1 := client.Get(ctx, "/set?k=key1&v=100")
		if r1 != nil {
			defer r1.Close()
		}
		t.Assert(e1, nil)
		t.Assert(r1.ReadAllString(), "")

		t.Assert(client.GetContent(ctx, "/set?k=key2&v=200"), "")

		t.Assert(client.GetContent(ctx, "/get?k=key1"), "100")
		t.Assert(client.GetContent(ctx, "/get?k=key2"), "200")
		t.Assert(client.GetContent(ctx, "/get?k=key3"), "")
		t.Assert(client.GetContent(ctx, "/remove?k=key1"), "")
		t.Assert(client.GetContent(ctx, "/remove?k=key3"), "")
		t.Assert(client.GetContent(ctx, "/remove?k=key4"), "")
		t.Assert(client.GetContent(ctx, "/get?k=key1"), "")
		t.Assert(client.GetContent(ctx, "/get?k=key2"), "200")
		t.Assert(client.GetContent(ctx, "/clear"), "")
		t.Assert(client.GetContent(ctx, "/get?k=key2"), "")
	})
}

func Test_Session_IdLogDoesNotLeakHeaders(t *testing.T) {
	oldDebug := utils.IsDebugEnabled()
	utils.SetDebugEnabled(true)
	defer utils.SetDebugEnabled(oldDebug)

	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatalf("create pipe failed: %v", err)
	}
	oldStdout := os.Stdout
	os.Stdout = writer
	defer func() {
		os.Stdout = oldStdout
	}()

	s := g.Server(guid.S())
	s.BindHandler("/", func(r *ghttp.Request) {
		r.Session.Get("k")
		r.Response.Write("ok")
	})
	s.SetDumpRouterMap(false)
	s.Start()
	defer s.Shutdown()

	time.Sleep(100 * time.Millisecond)
	client := g.Client()
	client.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))
	client.SetHeader("Authorization", "Bearer top-secret-token")
	response, err := client.Get(ctx, "/")
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if err = response.Close(); err != nil {
		t.Fatalf("close response failed: %v", err)
	}

	time.Sleep(100 * time.Millisecond)
	if err = writer.Close(); err != nil {
		t.Fatalf("close pipe writer failed: %v", err)
	}
	os.Stdout = oldStdout
	output, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("read pipe failed: %v", err)
	}
	if err = reader.Close(); err != nil {
		t.Fatalf("close pipe reader failed: %v", err)
	}
	if strings.Contains(string(output), "top-secret-token") {
		t.Fatalf("sensitive request header leaked to the log output")
	}
}

func Test_Session_Header(t *testing.T) {
	s := g.Server(guid.S())
	s.BindHandler("/set", func(r *ghttp.Request) {
		r.Session.Set(r.Get("k").String(), r.Get("v").String())
	})
	s.BindHandler("/get", func(r *ghttp.Request) {
		r.Response.Write(r.Session.Get(r.Get("k").String()))
	})
	s.BindHandler("/remove", func(r *ghttp.Request) {
		r.Session.Remove(r.Get("k").String())
	})
	s.BindHandler("/clear", func(r *ghttp.Request) {
		r.Session.RemoveAll()
	})
	s.SetDumpRouterMap(false)
	s.Start()
	defer s.Shutdown()

	time.Sleep(100 * time.Millisecond)
	gtest.C(t, func(t *gtest.T) {
		client := g.Client()
		client.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))
		response, e1 := client.Get(ctx, "/set?k=key1&v=100")
		if response != nil {
			defer response.Close()
		}
		sessionId := response.GetCookie(s.GetSessionIdName())
		t.Assert(e1, nil)
		t.AssertNE(sessionId, nil)
		t.Assert(response.ReadAllString(), "")

		client.SetHeader(s.GetSessionIdName(), sessionId)

		t.Assert(client.GetContent(ctx, "/set?k=key2&v=200"), "")

		t.Assert(client.GetContent(ctx, "/get?k=key1"), "100")
		t.Assert(client.GetContent(ctx, "/get?k=key2"), "200")
		t.Assert(client.GetContent(ctx, "/get?k=key3"), "")
		t.Assert(client.GetContent(ctx, "/remove?k=key1"), "")
		t.Assert(client.GetContent(ctx, "/remove?k=key3"), "")
		t.Assert(client.GetContent(ctx, "/remove?k=key4"), "")
		t.Assert(client.GetContent(ctx, "/get?k=key1"), "")
		t.Assert(client.GetContent(ctx, "/get?k=key2"), "200")
		t.Assert(client.GetContent(ctx, "/clear"), "")
		t.Assert(client.GetContent(ctx, "/get?k=key2"), "")
	})
}

func Test_Session_StorageFile(t *testing.T) {
	sessionId := ""
	s := g.Server(guid.S())
	s.BindHandler("/set", func(r *ghttp.Request) {
		r.Session.Set(r.Get("k").String(), r.Get("v").String())
		r.Response.Write(r.Get("k").String(), "=", r.Get("v").String())
	})
	s.BindHandler("/get", func(r *ghttp.Request) {
		r.Response.Write(r.Session.Get(r.Get("k").String()))
	})
	s.SetDumpRouterMap(false)
	s.Start()
	defer s.Shutdown()

	time.Sleep(100 * time.Millisecond)

	gtest.C(t, func(t *gtest.T) {
		client := g.Client()
		client.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))
		response, e1 := client.Get(ctx, "/set?k=key&v=100")
		if response != nil {
			defer response.Close()
		}
		sessionId = response.GetCookie(s.GetSessionIdName())
		t.Assert(e1, nil)
		t.AssertNE(sessionId, nil)
		t.Assert(response.ReadAllString(), "key=100")
	})
	time.Sleep(time.Second)
	gtest.C(t, func(t *gtest.T) {
		client := g.Client()
		client.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))
		client.SetHeader(s.GetSessionIdName(), sessionId)
		t.Assert(client.GetContent(ctx, "/get?k=key"), "100")
		t.Assert(client.GetContent(ctx, "/get?k=key1"), "")
	})
}

func Test_Session_Custom_Id(t *testing.T) {
	var (
		sessionId = "1234567890"
		key       = "key"
		value     = "value"
		s         = g.Server(guid.S())
	)
	s.BindHandler("/id", func(r *ghttp.Request) {
		if err := r.Session.SetId(sessionId); err != nil {
			r.Response.WriteExit(err.Error())
		}
		if err := r.Session.Set(key, value); err != nil {
			r.Response.WriteExit(err.Error())
		}
		r.Response.WriteExit(r.Session.Id())
	})
	s.BindHandler("/value", func(r *ghttp.Request) {
		r.Response.WriteExit(r.Session.Get(key))
	})
	s.SetDumpRouterMap(false)
	s.Start()
	defer s.Shutdown()

	time.Sleep(100 * time.Millisecond)

	gtest.C(t, func(t *gtest.T) {
		client := g.Client()
		client.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))
		r, err := client.Get(ctx, "/id")
		t.AssertNil(err)
		defer r.Close()
		t.Assert(r.ReadAllString(), sessionId)
		t.Assert(r.GetCookie(s.GetSessionIdName()), sessionId)
	})
	gtest.C(t, func(t *gtest.T) {
		client := g.Client()
		client.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))
		client.SetHeader(s.GetSessionIdName(), sessionId)
		t.Assert(client.GetContent(ctx, "/value"), value)
	})
}

func Test_Session_New_Id(t *testing.T) {
	var (
		sessionId     = "1234567890"
		newSessionId  = "0987654321"
		newSessionId2 = "abcdefghij"
		key           = "key"
		value         = "value"
		s             = g.Server(guid.S())
	)
	s.BindHandler("/id", func(r *ghttp.Request) {
		if err := r.Session.SetId(sessionId); err != nil {
			r.Response.WriteExit(err.Error())
		}
		if err := r.Session.Set(key, value); err != nil {
			r.Response.WriteExit(err.Error())
		}
		r.Response.WriteExit(r.Session.Id())
	})

	s.BindHandler("/newIdBySession", func(r *ghttp.Request) {
		// Use before session init
		if err := r.Session.SetId(newSessionId); err != nil {
			r.Response.WriteExit(err.Error())
		}
		if err := r.Session.Set(key, value); err != nil {
			r.Response.WriteExit(err.Error())
		}
		r.Response.WriteExit(r.Session.Id())
	})

	s.BindHandler("/newIdByCookie", func(r *ghttp.Request) {
		if err := r.Session.Remove("someKey"); err != nil {
			r.Response.WriteExit(err.Error())
		}

		r.Cookie.SetSessionId(newSessionId2)
		//r.Response.WriteExit(r.Session.Id())    // only change in cookie

		r.Response.WriteExit(newSessionId2)
	})

	s.BindHandler("/value", func(r *ghttp.Request) {
		r.Response.WriteExit(r.Session.Get(key))
	})
	s.SetDumpRouterMap(false)
	s.Start()
	defer s.Shutdown()

	time.Sleep(100 * time.Millisecond)

	gtest.C(t, func(t *gtest.T) {
		client := g.Client()
		client.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))
		r, err := client.Get(ctx, "/id")
		t.AssertNil(err)
		defer r.Close()
		t.Assert(r.ReadAllString(), sessionId)
		t.Assert(r.GetCookie(s.GetSessionIdName()), sessionId)
	})
	gtest.C(t, func(t *gtest.T) {
		client := g.Client()
		client.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))
		client.SetHeader(s.GetSessionIdName(), sessionId)
		t.Assert(client.GetContent(ctx, "/value"), value)
	})

	gtest.C(t, func(t *gtest.T) {
		client := g.Client()
		client.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))
		client.SetHeader(s.GetSessionIdName(), sessionId)
		r, err := client.Get(ctx, "/newIdBySession")
		t.AssertNil(err)
		defer r.Close()
		t.Assert(r.ReadAllString(), newSessionId)
		t.Assert(r.GetCookie(s.GetSessionIdName()), newSessionId)
	})

	gtest.C(t, func(t *gtest.T) {
		client := g.Client()
		client.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))
		r, err := client.Get(ctx, "/newIdByCookie")
		client.SetHeader(s.GetSessionIdName(), sessionId)
		t.AssertNil(err)
		defer r.Close()
		t.Assert(r.ReadAllString(), newSessionId2)
		t.Assert(r.GetCookie(s.GetSessionIdName()), newSessionId2)
	})
}

// Test_Session_Fixation_Prevention verifies that arbitrary client-supplied session ids
// (via cookie or header, across both file and memory storages) are rejected and rotated
// to a fresh cryptographically random server-generated session id by default, while
// explicit server-side Session.SetId continues to work.
func Test_Session_Fixation_Prevention(t *testing.T) {
	runCases := func(t *testing.T, storage gsession.Storage) {
		s := g.Server(guid.S())
		if storage != nil {
			s.SetSessionStorage(storage)
		}
		s.BindHandler("/login", func(r *ghttp.Request) {
			if err := r.Session.Set("user", "victim"); err != nil {
				r.Response.WriteStatusExit(500, err.Error())
			}
			id, err := r.Session.Id()
			if err != nil {
				r.Response.WriteStatusExit(500, err.Error())
			}
			r.Response.Write(id)
		})
		s.BindHandler("/custom", func(r *ghttp.Request) {
			if err := r.Session.SetId("server-chosen-id"); err != nil {
				r.Response.WriteStatusExit(500, err.Error())
			}
			if err := r.Session.Set("user", "custom-user"); err != nil {
				r.Response.WriteStatusExit(500, err.Error())
			}
			id, err := r.Session.Id()
			if err != nil {
				r.Response.WriteStatusExit(500, err.Error())
			}
			r.Response.Write(id)
		})
		s.BindHandler("/profile", func(r *ghttp.Request) {
			v, err := r.Session.Get("user")
			if err != nil {
				r.Response.WriteStatusExit(500, err.Error())
			}
			r.Response.Write(v.String())
		})
		s.SetDumpRouterMap(false)
		gtest.AssertNil(s.Start())
		defer func() {
			gtest.AssertNil(s.Shutdown())
		}()

		time.Sleep(100 * time.Millisecond)
		prefix := fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort())

		// Fixation via attacker-supplied cookie.
		gtest.C(t, func(t *gtest.T) {
			attackerSid := "attacker-fixed-cookie-sid"
			client := g.Client().SetPrefix(prefix).Cookie(g.MapStrStr{
				s.GetSessionIdName(): attackerSid,
			})
			resp, err := client.Get(ctx, "/login")
			t.AssertNil(err)
			defer func() {
				t.AssertNil(resp.Close())
			}()
			t.Assert(resp.StatusCode, 200)
			issuedId := resp.ReadAllString()
			cookieId := resp.GetCookie(s.GetSessionIdName())
			t.AssertNE(issuedId, "")
			t.AssertNE(issuedId, attackerSid)
			t.Assert(cookieId, issuedId)
			t.Assert(len(issuedId), 32)

			// Attacker cannot reuse attackerSid to access victim's session.
			t.Assert(client.GetContent(ctx, "/profile"), "")

			// Victim with the server-issued cookie accesses the session normally.
			victimClient := g.Client().SetPrefix(prefix).Cookie(g.MapStrStr{
				s.GetSessionIdName(): issuedId,
			})
			t.Assert(victimClient.GetContent(ctx, "/profile"), "victim")
		})

		// Fixation via attacker-supplied HTTP header.
		gtest.C(t, func(t *gtest.T) {
			attackerSid := "attacker-fixed-header-sid"
			client := g.Client().SetPrefix(prefix).Header(g.MapStrStr{
				s.GetSessionIdName(): attackerSid,
			})
			resp, err := client.Get(ctx, "/login")
			t.AssertNil(err)
			defer func() {
				t.AssertNil(resp.Close())
			}()
			t.Assert(resp.StatusCode, 200)
			issuedId := resp.ReadAllString()
			t.AssertNE(issuedId, attackerSid)
			t.Assert(resp.GetCookie(s.GetSessionIdName()), issuedId)

			// Attacker cannot reuse attackerSid via header either.
			t.Assert(client.GetContent(ctx, "/profile"), "")
		})

		// Malformed traversal session id in cookie is discarded cleanly and rotated.
		gtest.C(t, func(t *gtest.T) {
			traversalSid := "../../outside"
			client := g.Client().SetPrefix(prefix).Cookie(g.MapStrStr{
				s.GetSessionIdName(): traversalSid,
			})
			resp, err := client.Get(ctx, "/login")
			t.AssertNil(err)
			defer func() {
				t.AssertNil(resp.Close())
			}()
			t.Assert(resp.StatusCode, 200)
			issuedId := resp.ReadAllString()
			t.AssertNE(issuedId, traversalSid)
			t.Assert(resp.GetCookie(s.GetSessionIdName()), issuedId)
			t.Assert(len(issuedId), 32)
		})

		// Explicit server-side SetId still works by default.
		gtest.C(t, func(t *gtest.T) {
			client := g.Client().SetPrefix(prefix).Cookie(g.MapStrStr{
				s.GetSessionIdName(): "ignored-client-sid",
			})
			resp, err := client.Get(ctx, "/custom")
			t.AssertNil(err)
			defer func() {
				t.AssertNil(resp.Close())
			}()
			t.Assert(resp.ReadAllString(), "server-chosen-id")
			t.Assert(resp.GetCookie(s.GetSessionIdName()), "server-chosen-id")
		})
	}

	t.Run("StorageFile", func(t *testing.T) {
		runCases(t, nil)
	})
	t.Run("StorageMemory", func(t *testing.T) {
		runCases(t, gsession.NewStorageMemory())
	})
}
