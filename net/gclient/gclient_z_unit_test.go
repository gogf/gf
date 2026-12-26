// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gclient_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/gogf/gf/v2/debug/gdebug"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/gclient"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/test/gtest"
	"github.com/gogf/gf/v2/text/gstr"
	"github.com/gogf/gf/v2/util/guid"
)

var (
	ctx = context.TODO()
)

func Test_Client_Basic(t *testing.T) {
	s := g.Server(guid.S())
	s.BindHandler("/hello", func(r *ghttp.Request) {
		r.Response.Write("hello")
	})
	s.BindHandler("/postForm", func(r *ghttp.Request) {
		r.Response.Write(r.Get("key1"))
	})
	s.SetDumpRouterMap(false)
	s.Start()
	defer s.Shutdown()

	time.Sleep(100 * time.Millisecond)
	gtest.C(t, func(t *gtest.T) {
		url := fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort())
		client := g.Client()
		client.SetPrefix(url)

		t.Assert(g.Client().GetContent(ctx, ""), ``)
		t.Assert(client.GetContent(ctx, "/hello"), `hello`)

		_, err := g.Client().Post(ctx, "")
		t.AssertNE(err, nil)

		_, err = g.Client().PostForm(ctx, "/postForm", nil)
		t.AssertNE(err, nil)
		data, _ := g.Client().PostForm(ctx, url+"/postForm", map[string]string{
			"key1": "value1",
		})
		t.Assert(data.ReadAllString(), "value1")
	})
}

func Test_Client_BasicAuth(t *testing.T) {
	s := g.Server(guid.S())
	s.BindHandler("/auth", func(r *ghttp.Request) {
		if r.BasicAuth("admin", "admin") {
			r.Response.Write("1")
		} else {
			r.Response.Write("0")
		}
	})
	s.SetDumpRouterMap(false)
	s.Start()
	defer s.Shutdown()

	time.Sleep(100 * time.Millisecond)
	gtest.C(t, func(t *gtest.T) {
		c := g.Client()
		c.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))
		t.Assert(c.BasicAuth("admin", "123").GetContent(ctx, "/auth"), "0")
		t.Assert(c.BasicAuth("admin", "admin").GetContent(ctx, "/auth"), "1")
	})
}

func Test_Client_Cookie(t *testing.T) {
	s := g.Server(guid.S())
	s.BindHandler("/cookie", func(r *ghttp.Request) {
		r.Response.Write(r.Cookie.Get("test"))
	})
	s.SetDumpRouterMap(false)
	s.Start()
	defer s.Shutdown()

	time.Sleep(100 * time.Millisecond)
	gtest.C(t, func(t *gtest.T) {
		c := g.Client()
		c.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))

		c.SetCookie("test", "0123456789")
		t.Assert(c.PostContent(ctx, "/cookie"), "0123456789")
	})
}

func Test_Client_MapParam(t *testing.T) {
	s := g.Server(guid.S())
	s.BindHandler("/map", func(r *ghttp.Request) {
		r.Response.Write(r.Get("test"))
	})
	s.SetDumpRouterMap(false)
	s.Start()
	defer s.Shutdown()

	time.Sleep(100 * time.Millisecond)
	gtest.C(t, func(t *gtest.T) {
		c := g.Client()
		c.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))

		t.Assert(c.GetContent(ctx, "/map", g.Map{"test": "1234567890"}), "1234567890")
	})
}

func Test_Client_Cookies(t *testing.T) {
	s := g.Server(guid.S())
	s.BindHandler("/cookie", func(r *ghttp.Request) {
		r.Cookie.Set("test1", "1")
		r.Cookie.Set("test2", "2")
		r.Response.Write("ok")
	})
	s.SetDumpRouterMap(false)
	s.Start()
	defer s.Shutdown()

	time.Sleep(100 * time.Millisecond)
	gtest.C(t, func(t *gtest.T) {
		c := g.Client()
		c.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))

		resp, err := c.Get(ctx, "/cookie")
		t.AssertNil(err)
		defer resp.Close()

		t.AssertNE(resp.Header.Get("Set-Cookie"), "")

		m := resp.GetCookieMap()
		t.Assert(len(m), 2)
		t.Assert(m["test1"], 1)
		t.Assert(m["test2"], 2)
		t.Assert(resp.GetCookie("test1"), 1)
		t.Assert(resp.GetCookie("test2"), 2)
	})
}

func Test_Client_Chain_Header(t *testing.T) {
	s := g.Server(guid.S())
	s.BindHandler("/header1", func(r *ghttp.Request) {
		r.Response.Write(r.Header.Get("test1"))
	})
	s.BindHandler("/header2", func(r *ghttp.Request) {
		r.Response.Write(r.Header.Get("test2"))
	})
	s.SetDumpRouterMap(false)
	s.Start()
	defer s.Shutdown()

	time.Sleep(100 * time.Millisecond)
	gtest.C(t, func(t *gtest.T) {
		c := g.Client()
		c.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))

		t.Assert(c.Header(g.MapStrStr{"test1": "1234567890"}).GetContent(ctx, "/header1"), "1234567890")
		t.Assert(c.HeaderRaw("test1: 1234567890\ntest2: abcdefg").GetContent(ctx, "/header1"), "1234567890")
		t.Assert(c.HeaderRaw("test1: 1234567890\ntest2: abcdefg").GetContent(ctx, "/header2"), "abcdefg")
	})
	gtest.C(t, func(t *gtest.T) {
		c := g.Client()
		c.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))

		t.Assert(c.GetContent(ctx, "/header1"), "")

		copyWithHeader := c.Header(g.MapStrStr{"test1": "1234567890"})
		t.Assert(copyWithHeader.GetContent(ctx, "/header1"), "1234567890")

		t.Assert(c.GetContent(ctx, "/header1"), "")
	})
}

func Test_Client_Chain_Cookie(t *testing.T) {
	s := g.Server(guid.S())
	s.BindHandler("/cookie", func(r *ghttp.Request) {
		r.Response.Write(r.Cookie.Get("test", "def"))
	})
	s.SetDumpRouterMap(false)
	s.Start()
	defer s.Shutdown()

	time.Sleep(100 * time.Millisecond)
	gtest.C(t, func(t *gtest.T) {
		c := g.Client()
		c.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))

		t.Assert(c.GetContent(ctx, "/cookie"), "def")

		copyWithCookie := c.Cookie(g.MapStrStr{"test": "1234567890"})
		t.Assert(copyWithCookie.GetContent(ctx, "/cookie"), "1234567890")

		t.Assert(c.GetContent(ctx, "/cookie"), "def")
	})
}

func Test_Client_Chain_Context(t *testing.T) {
	s := g.Server(guid.S())
	s.BindHandler("/context", func(r *ghttp.Request) {
		time.Sleep(1 * time.Second)
		r.Response.Write("ok")
	})
	s.SetDumpRouterMap(false)
	s.Start()
	defer s.Shutdown()

	time.Sleep(100 * time.Millisecond)
	gtest.C(t, func(t *gtest.T) {
		c := g.Client()
		c.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))

		ctx, _ := context.WithTimeout(context.Background(), 100*time.Millisecond)
		t.Assert(c.GetContent(ctx, "/context"), "")

		ctx, _ = context.WithTimeout(context.Background(), 2000*time.Millisecond)
		t.Assert(c.GetContent(ctx, "/context"), "ok")
	})
}

func Test_Client_Chain_Timeout(t *testing.T) {
	s := g.Server(guid.S())
	s.BindHandler("/timeout", func(r *ghttp.Request) {
		time.Sleep(1 * time.Second)
		r.Response.Write("ok")
	})
	s.SetDumpRouterMap(false)
	s.Start()
	defer s.Shutdown()

	time.Sleep(100 * time.Millisecond)
	gtest.C(t, func(t *gtest.T) {
		c := g.Client()
		c.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))
		t.Assert(c.Timeout(100*time.Millisecond).GetContent(ctx, "/timeout"), "")
		t.Assert(c.Timeout(2000*time.Millisecond).GetContent(ctx, "/timeout"), "ok")
	})
}

func Test_Client_Chain_ContentJson(t *testing.T) {
	s := g.Server(guid.S())
	s.BindHandler("/json", func(r *ghttp.Request) {
		r.Response.Write(r.Get("name"), r.Get("score"))
	})
	s.SetDumpRouterMap(false)
	s.Start()
	defer s.Shutdown()

	time.Sleep(100 * time.Millisecond)
	gtest.C(t, func(t *gtest.T) {
		c := g.Client()
		c.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))
		t.Assert(c.ContentJson().PostContent(ctx, "/json", g.Map{
			"name":  "john",
			"score": 100,
		}), "john100")
		t.Assert(c.ContentJson().PostContent(ctx, "/json", `{"name":"john", "score":100}`), "john100")

		type User struct {
			Name  string `json:"name"`
			Score int    `json:"score"`
		}
		t.Assert(c.ContentJson().PostContent(ctx, "/json", User{"john", 100}), "john100")
	})
}

func Test_Client_Chain_ContentXml(t *testing.T) {
	s := g.Server(guid.S())
	s.BindHandler("/xml", func(r *ghttp.Request) {
		r.Response.Write(r.Get("name"), r.Get("score"))
	})
	s.SetDumpRouterMap(false)
	s.Start()
	defer s.Shutdown()

	time.Sleep(100 * time.Millisecond)
	gtest.C(t, func(t *gtest.T) {
		c := g.Client()
		c.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))
		t.Assert(c.ContentXml().PostContent(ctx, "/xml", g.Map{
			"name":  "john",
			"score": 100,
		}), "john100")
		t.Assert(c.ContentXml().PostContent(ctx, "/xml", `{"name":"john", "score":100}`), "john100")

		type User struct {
			Name  string `json:"name"`
			Score int    `json:"score"`
		}
		t.Assert(c.ContentXml().PostContent(ctx, "/xml", User{"john", 100}), "john100")
	})
}

func Test_Client_Param_Containing_Special_Char(t *testing.T) {
	s := g.Server(guid.S())
	s.BindHandler("/", func(r *ghttp.Request) {
		r.Response.Write("k1=", r.Get("k1"), "&k2=", r.Get("k2"))
	})
	s.SetDumpRouterMap(false)
	s.Start()
	defer s.Shutdown()

	time.Sleep(100 * time.Millisecond)
	gtest.C(t, func(t *gtest.T) {
		c := g.Client()
		c.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))
		t.Assert(c.PostContent(ctx, "/", "k1=MTIxMg==&k2=100"), "k1=MTIxMg==&k2=100")
		t.Assert(c.PostContent(ctx, "/", g.Map{
			"k1": "MTIxMg==",
			"k2": 100,
		}), "k1=MTIxMg==&k2=100")
	})
}

// It posts data along with file uploading.
// It does not url-encodes the parameters.
func Test_Client_File_And_Param(t *testing.T) {
	s := g.Server(guid.S())
	s.BindHandler("/", func(r *ghttp.Request) {
		tmpPath := gfile.Temp(guid.S())
		err := gfile.Mkdir(tmpPath)
		gtest.AssertNil(err)
		defer gfile.Remove(tmpPath)

		file := r.GetUploadFile("file")
		_, err = file.Save(tmpPath)
		gtest.AssertNil(err)
		r.Response.Write(
			r.Get("json"),
			gfile.GetContents(gfile.Join(tmpPath, gfile.Basename(file.Filename))),
		)
	})
	s.SetDumpRouterMap(false)
	s.Start()
	defer s.Shutdown()

	time.Sleep(100 * time.Millisecond)

	gtest.C(t, func(t *gtest.T) {
		path := gtest.DataPath("upload", "file1.txt")
		data := g.Map{
			"file": "@file:" + path,
			"json": `{"uuid": "luijquiopm", "isRelative": false, "fileName": "test111.xls"}`,
		}
		c := g.Client()
		c.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))
		t.Assert(c.PostContent(ctx, "/", data), data["json"].(string)+gfile.GetContents(path))
	})
}

func Test_Client_Middleware(t *testing.T) {
	s := g.Server(guid.S())
	isServerHandler := false
	s.BindHandler("/", func(r *ghttp.Request) {
		isServerHandler = true
	})
	s.SetDumpRouterMap(false)
	s.Start()
	defer s.Shutdown()

	time.Sleep(100 * time.Millisecond)

	gtest.C(t, func(t *gtest.T) {
		var (
			str1 = ""
			str2 = "resp body"
		)
		c := g.Client().SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))
		c.Use(func(c *gclient.Client, r *http.Request) (resp *gclient.Response, err error) {
			str1 += "a"
			resp, err = c.Next(r)
			if err != nil {
				return nil, err
			}
			str1 += "b"
			return
		})
		c.Use(func(c *gclient.Client, r *http.Request) (resp *gclient.Response, err error) {
			str1 += "c"
			resp, err = c.Next(r)
			if err != nil {
				return nil, err
			}
			str1 += "d"
			return
		})
		c.Use(func(c *gclient.Client, r *http.Request) (resp *gclient.Response, err error) {
			str1 += "e"
			resp, err = c.Next(r)
			if err != nil {
				return nil, err
			}
			resp.Response.Body = io.NopCloser(bytes.NewBufferString(str2))
			str1 += "f"
			return
		})
		resp, err := c.Get(ctx, "/")
		t.Assert(str1, "acefdb")
		t.AssertNil(err)
		t.Assert(resp.ReadAllString(), str2)
		t.Assert(isServerHandler, true)

		// test abort, abort will not send
		var (
			str3     = ""
			abortStr = "abort request"
		)

		c = g.Client().SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))
		c.Use(func(c *gclient.Client, r *http.Request) (resp *gclient.Response, err error) {
			str3 += "a"
			resp, err = c.Next(r)
			str3 += "b"
			return
		})
		c.Use(func(c *gclient.Client, r *http.Request) (*gclient.Response, error) {
			str3 += "c"
			return nil, gerror.New(abortStr)
		})
		c.Use(func(c *gclient.Client, r *http.Request) (resp *gclient.Response, err error) {
			str3 += "f"
			resp, err = c.Next(r)
			str3 += "g"
			return
		})
		resp, err = c.Get(ctx, "/")
		t.Assert(err, abortStr)
		t.Assert(str3, "acb")
		t.Assert(resp, nil)
	})
}

func Test_Client_Agent(t *testing.T) {
	s := g.Server(guid.S())
	s.BindHandler("/", func(r *ghttp.Request) {
		r.Response.Write(r.UserAgent())
	})
	s.SetDumpRouterMap(false)
	s.Start()
	defer s.Shutdown()

	time.Sleep(100 * time.Millisecond)

	gtest.C(t, func(t *gtest.T) {
		c := g.Client().SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))
		c.SetAgent("test")
		t.Assert(c.GetContent(ctx, "/"), "test")
	})
}

func Test_Client_Request_13_Dump(t *testing.T) {
	s := g.Server(guid.S())
	s.BindHandler("/hello", func(r *ghttp.Request) {
		r.Response.WriteHeader(200)
		r.Response.WriteJson(g.Map{"field": "test_for_response_body"})
	})
	s.BindHandler("/hello2", func(r *ghttp.Request) {
		r.Response.WriteHeader(200)
		r.Response.Writeln(g.Map{"field": "test_for_response_body"})
	})
	s.SetDumpRouterMap(false)
	s.Start()
	defer s.Shutdown()

	time.Sleep(100 * time.Millisecond)
	gtest.C(t, func(t *gtest.T) {
		url := fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort())
		client := g.Client().SetPrefix(url).ContentJson()
		r, err := client.Post(ctx, "/hello", g.Map{"field": "test_for_request_body"})
		t.AssertNil(err)
		dumpedText := r.RawRequest()
		t.Assert(gstr.Contains(dumpedText, "test_for_request_body"), true)
		dumpedText2 := r.RawResponse()
		fmt.Println(dumpedText2)
		t.Assert(gstr.Contains(dumpedText2, "test_for_response_body"), true)

		client2 := g.Client().SetPrefix(url).ContentType("text/html")
		r2, err := client2.Post(ctx, "/hello2", g.Map{"field": "test_for_request_body"})
		t.AssertNil(err)
		dumpedText3 := r2.RawRequest()
		t.Assert(gstr.Contains(dumpedText3, "test_for_request_body"), true)
		dumpedText4 := r2.RawResponse()
		t.Assert(gstr.Contains(dumpedText4, "test_for_request_body"), false)
		r2 = nil
		t.Assert(r2.RawRequest(), "")
	})

	gtest.C(t, func(t *gtest.T) {
		url := fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort())
		response, _ := g.Client().Get(ctx, url, g.Map{
			"id":   10000,
			"name": "john",
		})
		response = nil
		t.Assert(response.RawRequest(), "")
	})

	gtest.C(t, func(t *gtest.T) {
		url := fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort())
		response, _ := g.Client().Get(ctx, url, g.Map{
			"id":   10000,
			"name": "john",
		})
		response.RawDump()
		t.AssertGT(len(response.Raw()), 0)
	})
}

func Test_WebSocketClient(t *testing.T) {
	s := g.Server(guid.S())
	s.BindHandler("/ws", func(r *ghttp.Request) {
		ws, err := r.WebSocket()
		if err != nil {
			r.Exit()
		}
		for {
			msgType, msg, err := ws.ReadMessage()
			if err != nil {
				return
			}
			if err = ws.WriteMessage(msgType, msg); err != nil {
				return
			}
		}
	})
	s.SetDumpRouterMap(false)
	s.Start()
	// No closing in case of DATA RACE due to keep alive connection of WebSocket.
	// defer s.Shutdown()

	time.Sleep(100 * time.Millisecond)
	gtest.C(t, func(t *gtest.T) {
		client := gclient.NewWebSocket()
		client.Proxy = http.ProxyFromEnvironment
		client.HandshakeTimeout = time.Minute

		conn, _, err := client.Dial(fmt.Sprintf("ws://127.0.0.1:%d/ws", s.GetListenedPort()), nil)
		t.AssertNil(err)
		defer conn.Close()

		msg := []byte("hello")
		err = conn.WriteMessage(websocket.TextMessage, msg)
		t.AssertNil(err)

		mt, data, err := conn.ReadMessage()
		t.AssertNil(err)
		t.Assert(mt, websocket.TextMessage)
		t.Assert(data, msg)
	})
}

func TestLoadKeyCrt(t *testing.T) {
	var (
		testCrtFile = gfile.Dir(gdebug.CallerFilePath()) + gfile.Separator + "testdata/upload/file1.txt"
		testKeyFile = gfile.Dir(gdebug.CallerFilePath()) + gfile.Separator + "testdata/upload/file2.txt"
		crtFile     = gfile.Dir(gdebug.CallerFilePath()) + gfile.Separator + "testdata/server.crt"
		keyFile     = gfile.Dir(gdebug.CallerFilePath()) + gfile.Separator + "testdata/server.key"
		tlsConfig   = &tls.Config{}
	)

	gtest.C(t, func(t *gtest.T) {
		tlsConfig, _ = gclient.LoadKeyCrt("crtFile", "keyFile")
		t.AssertNil(tlsConfig)

		tlsConfig, _ = gclient.LoadKeyCrt(crtFile, "keyFile")
		t.AssertNil(tlsConfig)

		tlsConfig, _ = gclient.LoadKeyCrt(testCrtFile, testKeyFile)
		t.AssertNil(tlsConfig)

		tlsConfig, _ = gclient.LoadKeyCrt(crtFile, keyFile)
		t.AssertNE(tlsConfig, nil)
	})
}

func TestClient_SetTLSKeyCrt_KeepsVerificationSetting(t *testing.T) {
	var (
		crtFile = gfile.Dir(gdebug.CallerFilePath()) + gfile.Separator + "testdata/server.crt"
		keyFile = gfile.Dir(gdebug.CallerFilePath()) + gfile.Separator + "testdata/server.key"
	)
	gtest.C(t, func(t *gtest.T) {
		client := gclient.New()
		transport := client.Transport.(*http.Transport)
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: false}

		t.AssertNil(client.SetTLSKeyCrt(crtFile, keyFile))
		t.Assert(client.Transport.(*http.Transport).TLSClientConfig.InsecureSkipVerify, false)
	})
	gtest.C(t, func(t *gtest.T) {
		client := gclient.New()
		transport := client.Transport.(*http.Transport)
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}

		t.AssertNil(client.SetTLSKeyCrt(crtFile, keyFile))
		t.Assert(client.Transport.(*http.Transport).TLSClientConfig.InsecureSkipVerify, true)
	})
}

func TestClient_DoRequest(t *testing.T) {
	s := g.Server(guid.S())
	s.BindHandler("/hello", func(r *ghttp.Request) {
		r.Response.WriteHeader(200)
		r.Response.WriteJson(g.Map{"field": "test_for_response_body"})
	})
	s.SetDumpRouterMap(false)
	s.Start()
	defer s.Shutdown()

	time.Sleep(100 * time.Millisecond)
	gtest.C(t, func(t *gtest.T) {
		c := g.Client()
		url := fmt.Sprintf("127.0.0.1:%d/hello", s.GetListenedPort())
		resp, err := c.DoRequest(ctx, http.MethodGet, url)
		t.AssertNil(err)
		t.AssertNE(resp, nil)
		t.Assert(resp.ReadAllString(), "{\"field\":\"test_for_response_body\"}")

		resp.Response = nil
		bytes := resp.ReadAll()
		t.Assert(bytes, []byte{})
		resp.Close()
	})

	gtest.C(t, func(t *gtest.T) {
		c := g.Client()
		url := "127.0.0.1:99999/hello"
		resp, err := c.DoRequest(ctx, http.MethodGet, url)
		t.AssertNil(resp.Response)
		t.AssertNE(err, nil)
	})
}

func TestClient_RequestVar(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			url = "http://127.0.0.1:99999/var/jsons"
		)
		varValue := g.Client().RequestVar(ctx, http.MethodGet, url)
		t.AssertNil(varValue)
	})
	gtest.C(t, func(t *gtest.T) {
		type User struct {
			Id   int
			Name string
		}
		var (
			users []User
			url   = "http://127.0.0.1:8999/var/jsons"
		)
		err := g.Client().RequestVar(ctx, http.MethodGet, url).Scan(&users)
		t.AssertNil(err)
		t.AssertNE(users, nil)
	})
}

func TestClient_SetBodyContent(t *testing.T) {
	s := g.Server(guid.S())
	s.BindHandler("/", func(r *ghttp.Request) {
		r.Response.Write("hello")
	})
	s.SetDumpRouterMap(false)
	s.Start()
	defer s.Shutdown()

	time.Sleep(100 * time.Millisecond)
	gtest.C(t, func(t *gtest.T) {
		c := g.Client()
		c.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))
		res, err := c.Get(ctx, "/")
		t.AssertNil(err)
		defer res.Close()
		t.Assert(res.ReadAllString(), "hello")
		res.SetBodyContent([]byte("world"))
		t.Assert(res.ReadAllString(), "world")
	})
}

func TestClient_SetNoUrlEncode(t *testing.T) {
	s := g.Server(guid.S())
	s.BindHandler("/", func(r *ghttp.Request) {
		r.Response.Write(r.URL.RawQuery)
	})
	s.SetDumpRouterMap(false)
	s.Start()
	defer s.Shutdown()

	time.Sleep(100 * time.Millisecond)
	gtest.C(t, func(t *gtest.T) {
		c := g.Client()
		c.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))

		var params = g.Map{
			"path": "/data/binlog",
		}
		t.Assert(c.GetContent(ctx, `/`, params), `path=%2Fdata%2Fbinlog`)

		c.SetNoUrlEncode(true)
		t.Assert(c.GetContent(ctx, `/`, params), `path=/data/binlog`)

		c.SetNoUrlEncode(false)
		t.Assert(c.GetContent(ctx, `/`, params), `path=%2Fdata%2Fbinlog`)
	})
}

func TestClient_NoUrlEncode(t *testing.T) {
	s := g.Server(guid.S())
	s.BindHandler("/", func(r *ghttp.Request) {
		r.Response.Write(r.URL.RawQuery)
	})
	s.SetDumpRouterMap(false)
	s.Start()
	defer s.Shutdown()

	time.Sleep(100 * time.Millisecond)
	gtest.C(t, func(t *gtest.T) {
		c := g.Client()
		c.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))

		var params = g.Map{
			"path": "/data/binlog",
		}
		t.Assert(c.GetContent(ctx, `/`, params), `path=%2Fdata%2Fbinlog`)

		t.Assert(c.NoUrlEncode().GetContent(ctx, `/`, params), `path=/data/binlog`)
	})
}

func TestClient_Get_UrlWithFragment(t *testing.T) {
	s := g.Server(guid.S())
	s.BindHandler("/path", func(r *ghttp.Request) {
		r.Response.Write(r.URL.RawQuery)
	})
	s.SetDumpRouterMap(false)
	gtest.C(t, func(t *gtest.T) {
		t.AssertNil(s.Start())
		defer func() {
			t.AssertNil(s.Shutdown())
		}()

		time.Sleep(100 * time.Millisecond)

		c := g.Client()
		c.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))

		var params = g.Map{
			"a": 1,
		}
		// Parameters must still be sent if the url carries a fragment,
		// and the fragment must be kept in the request.
		resp, err := c.Get(ctx, `/path#frag`, params)
		t.AssertNil(err)
		t.Assert(resp.ReadAllString(), `a=1`)
		t.Assert(resp.Request.URL.Fragment, `frag`)
		t.AssertNil(resp.Close())

		// Existing query parameters are kept before the fragment.
		resp, err = c.Get(ctx, `/path?b=2#frag`, params)
		t.AssertNil(err)
		t.Assert(resp.ReadAllString(), `b=2&a=1`)
		t.Assert(resp.Request.URL.Fragment, `frag`)
		t.AssertNil(resp.Close())

		// An empty query is replaced by the parameters.
		resp, err = c.Get(ctx, `/path?#frag`, params)
		t.AssertNil(err)
		t.Assert(resp.ReadAllString(), `a=1`)
		t.Assert(resp.Request.URL.Fragment, `frag`)
		t.AssertNil(resp.Close())

		// A question mark inside the fragment does not start a query.
		resp, err = c.Get(ctx, `/path#frag?b=2`, params)
		t.AssertNil(err)
		t.Assert(resp.ReadAllString(), `a=1`)
		t.Assert(resp.Request.URL.Fragment, `frag?b=2`)
		t.AssertNil(resp.Close())

		// Raw parameters that are not encoded survive the fragment handling.
		t.Assert(c.NoUrlEncode().GetContent(ctx, `/path#frag`, g.Map{
			"path": "/data/binlog",
		}), `path=/data/binlog`)
	})
}

func TestClient_NewWithHttpClient_NilPanics(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var panicked bool
		func() {
			defer func() {
				if r := recover(); r != nil {
					panicked = true
					t.Assert(fmt.Sprintf("%v", r), `gclient: client must not be nil`)
				}
			}()
			gclient.NewWithHttpClient(nil)
		}()
		t.Assert(panicked, true)
	})
}

func TestClient_SetTransportTimeout_ShouldUpdateTransportTimeouts(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		client := gclient.New()
		responseHeaderTimeout := 5 * time.Second
		tlsHandshakeTimeout := 3 * time.Second
		expectContinueTimeout := 2 * time.Second

		// Set transport timeouts
		client.SetTransportTimeout(responseHeaderTimeout, tlsHandshakeTimeout, expectContinueTimeout)

		// Verify transport timeouts
		transport, ok := client.Transport.(*http.Transport)
		t.Assert(ok, true)
		t.Assert(transport.ResponseHeaderTimeout, responseHeaderTimeout)
		t.Assert(transport.TLSHandshakeTimeout, tlsHandshakeTimeout)
		t.Assert(transport.ExpectContinueTimeout, expectContinueTimeout)

		// Verify that client timeout remains at default (30s from New())
		t.Assert(client.Client.Timeout, 30*time.Second)

		// Verify that IdleConnTimeout is not changed (should remain default from DefaultTransport)
		defaultTransport, ok := http.DefaultTransport.(*http.Transport)
		t.Assert(ok, true)
		t.Assert(transport.IdleConnTimeout, defaultTransport.IdleConnTimeout)
	})
}

func TestClient_SetTimeout_ShouldOnlyUpdateClientTimeout(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		client := gclient.New()
		timeout := 5 * time.Second

		// Set timeout
		client.SetTimeout(timeout)

		// Verify client timeout
		t.Assert(client.Client.Timeout, timeout)

		// Verify transport timeouts are not changed (should remain defaults)
		transport, ok := client.Transport.(*http.Transport)
		t.Assert(ok, true)
		defaultTransport, ok := http.DefaultTransport.(*http.Transport)
		t.Assert(ok, true)
		// ResponseHeaderTimeout should match DefaultTransport
		t.Assert(transport.ResponseHeaderTimeout, defaultTransport.ResponseHeaderTimeout)
		// TLSHandshakeTimeout should match DefaultTransport
		t.Assert(transport.TLSHandshakeTimeout, defaultTransport.TLSHandshakeTimeout)
		// ExpectContinueTimeout should match DefaultTransport
		t.Assert(transport.ExpectContinueTimeout, defaultTransport.ExpectContinueTimeout)
	})
}

func TestClient_SetTimeout_WithDifferentValues(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		client := gclient.New()

		// Test with various timeout values
		testCases := []time.Duration{
			1 * time.Second,
			10 * time.Second,
			30 * time.Second,
			1 * time.Minute,
		}

		for _, timeout := range testCases {
			client.SetTimeout(timeout)

			// Verify client timeout is set correctly
			t.Assert(client.Client.Timeout, timeout)

			// Verify transport timeouts remain unchanged (defaults)
			transport, ok := client.Transport.(*http.Transport)
			t.Assert(ok, true)
			// ResponseHeaderTimeout should remain 0 (not set by default)
			t.Assert(transport.ResponseHeaderTimeout, 0*time.Second)
		}
	})
}

func TestClient_Clone_ShouldPreserveTimeoutSettings(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		original := gclient.New()
		timeout := 5 * time.Second
		original.SetTimeout(timeout)

		// Clone the client
		cloned := original.Clone()

		// Verify cloned client has same timeout
		t.Assert(cloned.Client.Timeout, timeout)

		// Verify transport timeouts are preserved (should be defaults from DefaultTransport)
		transport, ok := cloned.Transport.(*http.Transport)
		t.Assert(ok, true)
		defaultTransport, ok := http.DefaultTransport.(*http.Transport)
		t.Assert(ok, true)
		// ResponseHeaderTimeout should match DefaultTransport
		t.Assert(transport.ResponseHeaderTimeout, defaultTransport.ResponseHeaderTimeout)
		// TLSHandshakeTimeout should match DefaultTransport
		t.Assert(transport.TLSHandshakeTimeout, defaultTransport.TLSHandshakeTimeout)

		// Modify cloned client's timeout
		newTimeout := 10 * time.Second
		cloned.SetTimeout(newTimeout)

		// Verify original client's timeout is unchanged
		t.Assert(original.Client.Timeout, timeout)

		// Verify cloned client has new timeout
		t.Assert(cloned.Client.Timeout, newTimeout)
	})

	gtest.C(t, func(t *gtest.T) {
		client := gclient.New()
		client.SetResponseHeaderTimeout(5 * time.Second)
		transport, ok := client.Transport.(*http.Transport)
		t.Assert(ok, true)
		t.Assert(transport.ResponseHeaderTimeout, 5*time.Second)

		client.SetTLSHandshakeTimeout(3 * time.Second)
		t.Assert(transport.TLSHandshakeTimeout, 3*time.Second)

		client.SetExpectContinueTimeout(2 * time.Second)
		t.Assert(transport.ExpectContinueTimeout, 2*time.Second)

		// Verify client timeout is still at default (30s from New())
		t.Assert(client.Client.Timeout, 30*time.Second)
	})
}

func TestClient_SetTransportTimeout_WithIndividualMethods(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		client := gclient.New()

		// Test SetResponseHeaderTimeout
		client.SetResponseHeaderTimeout(5 * time.Second)
		transport, ok := client.Transport.(*http.Transport)
		t.Assert(ok, true)
		t.Assert(transport.ResponseHeaderTimeout, 5*time.Second)

		// Test SetTLSHandshakeTimeout
		client.SetTLSHandshakeTimeout(3 * time.Second)
		t.Assert(transport.TLSHandshakeTimeout, 3*time.Second)

		// Test SetExpectContinueTimeout
		client.SetExpectContinueTimeout(2 * time.Second)
		t.Assert(transport.ExpectContinueTimeout, 2*time.Second)

		// Verify client timeout is still at default (30s from New())
		t.Assert(client.Client.Timeout, 30*time.Second)

		// Verify that other timeouts are preserved from DefaultTransport
		defaultTransport, ok := http.DefaultTransport.(*http.Transport)
		t.Assert(ok, true)
		t.Assert(transport.IdleConnTimeout, defaultTransport.IdleConnTimeout)
	})
}

func TestClient_SetTransportTimeout_ShouldNotAffectClientTimeout(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		client := gclient.New()
		clientTimeout := 10 * time.Second
		client.SetTimeout(clientTimeout)

		// Set transport timeouts
		client.SetTransportTimeout(5*time.Second, 3*time.Second, 2*time.Second)

		// Verify client timeout is unchanged
		t.Assert(client.Client.Timeout, clientTimeout)

		// Verify transport timeouts are set
		transport, ok := client.Transport.(*http.Transport)
		t.Assert(ok, true)
		t.Assert(transport.ResponseHeaderTimeout, 5*time.Second)
		t.Assert(transport.TLSHandshakeTimeout, 3*time.Second)
		t.Assert(transport.ExpectContinueTimeout, 2*time.Second)
	})
}

func TestClient_SetTransportTimeout_ZeroValues(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		client := gclient.New()

		// Set zero values (effectively disable timeouts)
		client.SetTransportTimeout(0, 0, 0)

		transport, ok := client.Transport.(*http.Transport)
		t.Assert(ok, true)
		t.Assert(transport.ResponseHeaderTimeout, 0*time.Second)
		t.Assert(transport.TLSHandshakeTimeout, 0*time.Second)
		t.Assert(transport.ExpectContinueTimeout, 0*time.Second)
	})
}

// TestClient_SetRetry_SharedClient checks that every request of a shared client has
// the full configured retry count, no matter how many retries other requests used.
func TestClient_SetRetry_SharedClient(t *testing.T) {
	const retryCount = 2

	// newServer creates a server that drops the connection of a request without
	// response if `drop` returns true for the sequence number of the request.
	newServer := func(attempts *atomic.Int64, drop func(attempt int64) bool) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if drop(attempts.Add(1)) {
				panic(http.ErrAbortHandler)
			}
			if _, err := io.WriteString(w, "ok"); err != nil {
				t.Error(err)
			}
		}))
	}

	// Sequential requests, each one succeeds at its last retry.
	gtest.C(t, func(t *gtest.T) {
		var attempts atomic.Int64
		s := newServer(&attempts, func(attempt int64) bool {
			return attempt%(retryCount+1) != 0
		})
		defer s.Close()

		client := gclient.New().SetRetry(retryCount, time.Millisecond)
		for i := 1; i <= 3; i++ {
			resp, err := client.Get(ctx, s.URL)
			t.AssertNil(err)
			t.Assert(resp.ReadAllString(), "ok")
			t.AssertNil(resp.Close())
			t.Assert(attempts.Load(), i*(retryCount+1))
		}
	})

	// Concurrent requests, all of them fail after using their own retries.
	gtest.C(t, func(t *gtest.T) {
		const requests = 5
		var (
			attempts atomic.Int64
			failures atomic.Int64
			wg       sync.WaitGroup
		)
		s := newServer(&attempts, func(int64) bool { return true })
		defer s.Close()

		client := gclient.New().SetRetry(retryCount, time.Millisecond)
		for range requests {
			wg.Go(func() {
				if _, err := client.Get(ctx, s.URL); err != nil {
					failures.Add(1)
				}
			})
		}
		wg.Wait()
		t.Assert(failures.Load(), requests)
		t.Assert(attempts.Load(), requests*(retryCount+1))
	})
}
