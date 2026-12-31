// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file implements the loopback run control HTTP server and request authentication.

package runstate

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// controlTokenBytes is the number of random bytes in a control server token.
	controlTokenBytes = 32
	// controlReadHeaderTimeout bounds control request header reads.
	controlReadHeaderTimeout = 5 * time.Second
	// controlShutdownTimeout bounds graceful HTTP server shutdown.
	controlShutdownTimeout = 3 * time.Second
	// controlStopTimeout bounds a control-triggered stop operation.
	controlStopTimeout = 30 * time.Second
)

// ControlOptions configures the local loopback control server.
type ControlOptions struct {
	Root    string                      // Root is the workspace root bound to control requests.
	Manager *Manager                    // Manager supplies status and logs.
	Stop    func(context.Context) error // Stop is invoked once for a stop request.
}

// ControlServer serves local run status, logs and stop requests over loopback HTTP.
type ControlServer struct {
	root      string                      // root is the canonical workspace root.
	token     string                      // token authenticates control requests.
	sessionID string                      // sessionID identifies the owning run session.
	listener  net.Listener                // listener accepts loopback connections.
	server    *http.Server                // server handles control requests.
	manager   *Manager                    // manager supplies status and logs.
	stop      func(context.Context) error // stop is invoked once for a stop request.
	stopOnce  sync.Once                   // stopOnce ensures a stop request runs once.
}

// StartControl starts a loopback control server and publishes its discovery file.
// The endpoint authenticates loopback requests with a random bearer token and the
// workspace root, but it is not a security boundary against other processes
// running as the same OS user; stale discovery files may remain after a crash.
func StartControl(options ControlOptions) (*ControlServer, error) {
	if options.Manager == nil {
		return nil, fmt.Errorf("run manager is required")
	}
	root := CanonicalRoot(options.Root)
	if options.Root == "" {
		root = CanonicalRoot(options.Manager.Status().Root)
	}
	token, err := controlToken()
	if err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listen on loopback control address: %w", err)
	}
	status := options.Manager.Status()
	control := &ControlServer{
		root:      root,
		token:     token,
		sessionID: status.SessionID,
		listener:  listener,
		manager:   options.Manager,
		stop:      options.Stop,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/status", control.authorize(control.handleStatus))
	mux.HandleFunc("/v1/logs", control.authorize(control.handleLogs))
	mux.HandleFunc("/v1/stop", control.authorize(control.handleStop))
	control.server = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: controlReadHeaderTimeout,
	}
	discovery := Discovery{
		Root:      root,
		Address:   listener.Addr().String(),
		Token:     token,
		PID:       os.Getpid(),
		SessionID: status.SessionID,
		StartedAt: status.StartedAt.Format(time.RFC3339Nano),
	}
	if err = WriteDiscovery(root, discovery); err != nil {
		closeErr := listener.Close()
		if closeErr != nil {
			return nil, fmt.Errorf("publish discovery file: %v (close listener: %v)", err, closeErr)
		}
		return nil, err
	}
	go func() {
		if serveErr := control.server.Serve(listener); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			slog.Warn("gf run control server stopped", "error", serveErr)
		}
	}()
	return control, nil
}

// Address returns the loopback address the control server listens on.
func (s *ControlServer) Address() string {
	return s.listener.Addr().String()
}

// Token returns the authentication token required by control requests.
func (s *ControlServer) Token() string {
	return s.token
}

// Close shuts down the control server and removes its discovery file.
func (s *ControlServer) Close(ctx context.Context) error {
	if s == nil || s.server == nil {
		return nil
	}
	shutdownCtx, cancel := context.WithTimeout(ctx, controlShutdownTimeout)
	defer cancel()
	shutdownErr := s.server.Shutdown(shutdownCtx)
	if shutdownErr != nil {
		closeErr := s.server.Close()
		if closeErr != nil {
			return fmt.Errorf("shutdown control server: %v (force close: %v)", shutdownErr, closeErr)
		}
	}
	if err := RemoveDiscovery(s.root, s.sessionID); err != nil {
		if shutdownErr != nil {
			return fmt.Errorf("shutdown control server: %v (remove discovery: %v)", shutdownErr, err)
		}
		return err
	}
	return shutdownErr
}

// authorize validates loopback origin, bearer token and workspace root.
func (s *ControlServer) authorize(next http.HandlerFunc) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		if !isLoopbackRemote(request.RemoteAddr) {
			writeControlError(writer, http.StatusForbidden, "control endpoint only accepts loopback requests")
			return
		}
		authorization := request.Header.Get("Authorization")
		const bearerPrefix = "Bearer "
		if !strings.HasPrefix(authorization, bearerPrefix) {
			writeControlError(writer, http.StatusUnauthorized, "missing bearer token")
			return
		}
		providedToken := strings.TrimPrefix(authorization, bearerPrefix)
		if subtle.ConstantTimeCompare([]byte(providedToken), []byte(s.token)) != 1 {
			writeControlError(writer, http.StatusUnauthorized, "invalid bearer token")
			return
		}
		requestRoot := request.URL.Query().Get("root")
		if requestRoot == "" || CanonicalRoot(requestRoot) != s.root {
			writeControlError(writer, http.StatusForbidden, "workspace root does not match control server")
			return
		}
		next(writer, request)
	}
}

// handleStatus returns the current structured run status.
func (s *ControlServer) handleStatus(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeControlError(writer, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeControlJSON(writer, http.StatusOK, s.manager.Status())
}

// handleLogs returns incremental log entries after a cursor.
func (s *ControlServer) handleLogs(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeControlError(writer, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	since, err := parseQueryInt64(request, "cursor", 0)
	if err != nil || since < 0 {
		writeControlError(writer, http.StatusBadRequest, "invalid cursor")
		return
	}
	limitValue, err := parseQueryInt64(request, "limit", defaultLogPageLimit)
	if err != nil || limitValue <= 0 || limitValue > maxLogPageLimit {
		writeControlError(writer, http.StatusBadRequest, "invalid limit")
		return
	}
	writeControlJSON(writer, http.StatusOK, s.manager.Logs(since, int(limitValue)))
}

// handleStop triggers a single asynchronous stop operation.
func (s *ControlServer) handleStop(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeControlError(writer, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.stop == nil {
		writeControlError(writer, http.StatusNotImplemented, "stop is not available")
		return
	}
	writeControlJSON(writer, http.StatusOK, map[string]bool{"stopping": true})
	s.stopOnce.Do(func() {
		go func() {
			stopCtx, cancel := context.WithTimeout(context.Background(), controlStopTimeout)
			defer cancel()
			if err := s.stop(stopCtx); err != nil {
				slog.Warn("gf run control stop failed", "error", err)
			}
		}()
	})
}

// parseQueryInt64 parses an optional integer query parameter.
func parseQueryInt64(request *http.Request, name string, defaultValue int64) (int64, error) {
	value := request.URL.Query().Get(name)
	if value == "" {
		return defaultValue, nil
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, err
	}
	return parsed, nil
}

// isLoopbackRemote reports whether a request remote address is a loopback address.
func isLoopbackRemote(remoteAddress string) bool {
	host, _, err := net.SplitHostPort(remoteAddress)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// controlToken generates a random bearer token.
func controlToken() (string, error) {
	buffer := make([]byte, controlTokenBytes)
	if _, err := rand.Read(buffer); err != nil {
		return "", fmt.Errorf("generate control token: %w", err)
	}
	return hex.EncodeToString(buffer), nil
}

// writeControlJSON encodes a JSON response body.
func writeControlJSON(writer http.ResponseWriter, status int, payload any) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	if err := json.NewEncoder(writer).Encode(payload); err != nil {
		slog.Warn("write gf run control response failed", "error", err)
	}
}

// writeControlError encodes a JSON error response body.
func writeControlError(writer http.ResponseWriter, status int, message string) {
	writeControlJSON(writer, status, map[string]string{"error": message})
}
