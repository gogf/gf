// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package runstate

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gogf/gf/v2/test/gtest"
)

// controlHTTPRequest sends one authenticated control request.
func controlHTTPRequest(t *gtest.T, method, address, path, token, root string) (*http.Response, []byte) {
	values := url.Values{}
	if root != "" {
		values.Set("root", root)
	}
	requestURL := "http://" + address + path
	if encoded := values.Encode(); encoded != "" {
		separator := "?"
		if strings.Contains(path, "?") {
			separator = "&"
		}
		requestURL += separator + encoded
	}
	request, err := http.NewRequest(method, requestURL, nil)
	t.AssertNil(err)
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	client := &http.Client{Timeout: 3 * time.Second}
	response, err := client.Do(request)
	t.AssertNil(err)
	defer func() {
		t.AssertNil(response.Body.Close())
	}()
	body, err := io.ReadAll(response.Body)
	t.AssertNil(err)
	return response, body
}

func TestControl_StatusLogsAndStop(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		isolateTempDir(t)
		root := t.TempDir()
		manager := NewManager(root)
		manager.MarkProcessStarted(4321, 8080)
		manager.AppendLog(LogSourceApp, LogStreamStdout, "first")
		manager.AppendLog(LogSourceApp, LogStreamStdout, "second")

		stopped := make(chan struct{})
		var stopCalls int32
		control, err := StartControl(ControlOptions{
			Root:    root,
			Manager: manager,
			Stop: func(_ context.Context) error {
				atomic.AddInt32(&stopCalls, 1)
				close(stopped)
				return nil
			},
		})
		t.AssertNil(err)
		t.AssertNE(control.Address(), "")
		t.AssertNE(control.Token(), "")

		discovery, err := ReadDiscovery(root)
		t.AssertNil(err)
		t.AssertNE(discovery, nil)
		t.Assert(discovery.Address, control.Address())
		t.Assert(discovery.Token, control.Token())
		t.Assert(discovery.SessionID, manager.Status().SessionID)

		response, body := controlHTTPRequest(t, http.MethodGet, control.Address(), "/v1/status", control.Token(), root)
		t.Assert(response.StatusCode, http.StatusOK)
		var status Status
		t.AssertNil(json.Unmarshal(body, &status))
		t.Assert(status.Phase, PhaseRunning)
		t.Assert(status.PID, 4321)
		t.Assert(status.Port, 8080)

		response, body = controlHTTPRequest(t, http.MethodGet, control.Address(), "/v1/logs?cursor=0&limit=1", control.Token(), root)
		t.Assert(response.StatusCode, http.StatusOK)
		var page LogPage
		t.AssertNil(json.Unmarshal(body, &page))
		t.Assert(len(page.Entries), 1)
		t.Assert(page.NextCursor, int64(1))

		response, body = controlHTTPRequest(t, http.MethodGet, control.Address(), "/v1/logs?cursor=1&limit=10", control.Token(), root)
		t.Assert(response.StatusCode, http.StatusOK)
		t.AssertNil(json.Unmarshal(body, &page))
		t.Assert(len(page.Entries), 1)
		t.Assert(page.Entries[0].Message, "second")

		response, _ = controlHTTPRequest(t, http.MethodPost, control.Address(), "/v1/stop", control.Token(), root)
		t.Assert(response.StatusCode, http.StatusOK)
		select {
		case <-stopped:
		case <-time.After(2 * time.Second):
			t.Fatal("stop callback was not invoked")
		}
		response, _ = controlHTTPRequest(t, http.MethodPost, control.Address(), "/v1/stop", control.Token(), root)
		t.Assert(response.StatusCode, http.StatusOK)
		time.Sleep(20 * time.Millisecond)
		t.Assert(atomic.LoadInt32(&stopCalls), int32(1))

		t.AssertNil(control.Close(context.Background()))
		t.AssertNil(control.Close(context.Background()))
		removed, err := ReadDiscovery(root)
		t.AssertNil(err)
		t.Assert(removed, nil)
	})
}

func TestControl_AuthorizationAndValidation(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		isolateTempDir(t)
		root := t.TempDir()
		manager := NewManager(root)
		control, err := StartControl(ControlOptions{
			Root:    root,
			Manager: manager,
			Stop:    func(_ context.Context) error { return nil },
		})
		t.AssertNil(err)
		defer func() {
			t.AssertNil(control.Close(context.Background()))
		}()

		response, _ := controlHTTPRequest(t, http.MethodGet, control.Address(), "/v1/status", "", root)
		t.Assert(response.StatusCode, http.StatusUnauthorized)
		response, _ = controlHTTPRequest(t, http.MethodGet, control.Address(), "/v1/status", "wrong-token", root)
		t.Assert(response.StatusCode, http.StatusUnauthorized)
		response, _ = controlHTTPRequest(t, http.MethodGet, control.Address(), "/v1/status", control.Token(), "")
		t.Assert(response.StatusCode, http.StatusForbidden)
		response, _ = controlHTTPRequest(t, http.MethodGet, control.Address(), "/v1/status", control.Token(), t.TempDir())
		t.Assert(response.StatusCode, http.StatusForbidden)

		response, _ = controlHTTPRequest(t, http.MethodPost, control.Address(), "/v1/status", control.Token(), root)
		t.Assert(response.StatusCode, http.StatusMethodNotAllowed)
		response, _ = controlHTTPRequest(t, http.MethodGet, control.Address(), "/v1/stop", control.Token(), root)
		t.Assert(response.StatusCode, http.StatusMethodNotAllowed)
		response, _ = controlHTTPRequest(t, http.MethodPost, control.Address(), "/v1/logs", control.Token(), root)
		t.Assert(response.StatusCode, http.StatusMethodNotAllowed)

		for _, query := range []string{"cursor=abc", "cursor=-1", "limit=0", "limit=10000", "limit=-2"} {
			path := "/v1/logs?" + query
			response, body := controlHTTPRequest(t, http.MethodGet, control.Address(), path, control.Token(), root)
			t.Assert(response.StatusCode, http.StatusBadRequest)
			t.Assert(strings.Contains(string(body), "error"), true)
		}

		// Direct handler invocation simulates a non-loopback remote address.
		request := httptest.NewRequest(http.MethodGet, "/v1/status?root="+url.QueryEscape(root), nil)
		request.RemoteAddr = "192.0.2.1:1234"
		request.Header.Set("Authorization", "Bearer "+control.Token())
		recorder := httptest.NewRecorder()
		control.server.Handler.ServeHTTP(recorder, request)
		t.Assert(recorder.Code, http.StatusForbidden)
		t.Assert(strings.Contains(recorder.Body.String(), "loopback"), true)

		t.Assert(isLoopbackRemote("invalid"), false)
	})
}

func TestControl_StartErrorsAndNoStop(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		isolateTempDir(t)
		_, err := StartControl(ControlOptions{})
		t.AssertNE(err, nil)

		root := t.TempDir()
		manager := NewManager(root)
		control, err := StartControl(ControlOptions{Manager: manager})
		t.AssertNil(err)
		defer func() {
			t.AssertNil(control.Close(context.Background()))
		}()
		response, _ := controlHTTPRequest(t, http.MethodPost, control.Address(), "/v1/stop", control.Token(), root)
		t.Assert(response.StatusCode, http.StatusNotImplemented)

		// A directory at the discovery path makes StartControl fail and close its listener.
		otherRoot := t.TempDir()
		t.AssertNil(os.Mkdir(DiscoveryPath(otherRoot), 0o700))
		_, err = StartControl(ControlOptions{Root: otherRoot, Manager: NewManager(otherRoot)})
		t.AssertNE(err, nil)
	})
}
