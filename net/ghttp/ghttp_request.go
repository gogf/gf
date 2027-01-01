// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package ghttp

import (
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/gogf/gf/v2/internal/intlog"
	"github.com/gogf/gf/v2/os/gres"
	"github.com/gogf/gf/v2/os/gsession"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/os/gview"
	"github.com/gogf/gf/v2/text/gstr"
	"github.com/gogf/gf/v2/util/guid"
)

// clientIpHeaderNames are the request header names for client ip retrieving, in fallback order.
var clientIpHeaderNames = []string{
	headerProxyClientIp,
	headerWlProxyClientIp,
	headerHttpClientIp,
	headerHttpXForwardedFor,
	HeaderXRealIp,
}

// Request is the context object for a request.
type Request struct {
	*http.Request
	Server     *Server           // Server.
	Cookie     *Cookie           // Cookie.
	Session    *gsession.Session // Session.
	Response   *Response         // Corresponding Response of this request.
	Router     *Router           // Matched Router for this request. Note that it's not available in HOOK handler.
	EnterTime  *gtime.Time       // Request starting time in milliseconds.
	LeaveTime  *gtime.Time       // Request to end time in milliseconds.
	Middleware *middleware       // Middleware manager.
	StaticFile *staticFile       // Static file object for static file serving.

	// =================================================================================================================
	// Private attributes for internal usage purpose.
	// =================================================================================================================

	handlers        []*HandlerItemParsed // All matched handlers containing handler, hook and middleware for this request.
	serveHandler    *HandlerItemParsed   // Real business handler serving for this request, not hook or middleware handler.
	handlerResponse any                  // Handler response object for Request/Response handler.
	hasHookHandler  bool                 // A bool marking whether there's hook handler in the handlers for performance purpose.
	hasServeHandler bool                 // A bool marking whether there's serving handler in the handlers for performance purpose.
	allowedMethods  []string             // HTTP methods that the request path is registered with, which is nil if there's serving handler for this request.
	parsedQuery     bool                 // A bool marking whether the GET parameters parsed.
	parsedBody      bool                 // A bool marking whether the request body parsed.
	parsedForm      bool                 // A bool marking whether request Form parsed for HTTP method PUT, POST, PATCH.
	parsedRepeated  bool                 // A bool marking whether the repeated query parameters parsed into repeatedQuery.
	paramsMap       map[string]any       // Custom parameters map.
	routerMap       map[string]string    // Router parameters map, which might be nil if there are no router parameters.
	queryMap        map[string]any       // Query parameters map, which is nil if there's no query string.
	customQueryKeys map[string]struct{}  // Query parameter keys of the custom values set by SetQuery.
	repeatedQuery   map[string][]string  // All values of the repeated plain query parameters, which is nil if there's none.
	formMap         map[string]any       // Form parameters map, which is nil if there's no form of data from the client.
	bodyMap         map[string]any       // Body parameters map, which might be nil if their nobody content.
	bodyArray       []any                // Body parameters array, which is nil unless the request body is a JSON array for a handler that declares a field tagged with `body:"*"`.
	error           error                // Current executing error of the request.
	exitAll         bool                 // A bool marking whether current request is exited.
	parsedHost      string               // The parsed host name for current host used by GetHost function.
	clientIp        string               // The parsed client ip for current host used by GetClientIp function.
	bodyContent     []byte               // Request body content.
	isFileRequest   bool                 // A bool marking whether current request is file serving.
	viewObject      *gview.View          // Custom template view engine object for this response.
	viewParams      gview.Params         // Custom template view variables for this response.
	originUrlPath   string               // Original URL path that passed from client.
}

// staticFile is the file struct for static file service.
type staticFile struct {
	File     *gres.File // Resource file object.
	Path     string     // File path.
	RootPath string     // Root directory of `Path` for searched disk files, empty for explicit paths.
	IsDir    bool       // Is directory.
}

// newRequest creates and returns a new request object.
func newRequest(s *Server, r *http.Request, w http.ResponseWriter) *Request {
	request := &Request{
		Server:        s,
		Request:       r,
		Response:      newResponse(s, w),
		EnterTime:     gtime.Now(),
		originUrlPath: r.URL.Path,
	}
	request.Cookie = GetCookie(request)
	request.Session = s.sessionManager.New(
		r.Context(),
		request.GetSessionId(),
	)
	request.Response.Request = request
	request.Middleware = &middleware{
		request: request,
	}
	// Custom session id creating function.
	err := request.Session.SetIdFunc(func(ttl time.Duration) string {
		var (
			address = request.RemoteAddr
			header  = fmt.Sprintf("%v", request.Header)
			id      = guid.S([]byte(address), []byte(header))
		)
		// Only the derived id is logged: request headers may contain credentials
		// such as Authorization or Cookie and must not be written to logs.
		intlog.Print(r.Context(), address, id)
		return id
	})
	if err != nil {
		panic(err)
	}
	// Remove char '/' in the tail of URI.
	if request.URL.Path != "/" {
		for len(request.URL.Path) > 0 && request.URL.Path[len(request.URL.Path)-1] == '/' {
			request.URL.Path = request.URL.Path[:len(request.URL.Path)-1]
		}
	}

	// Default URI value if it's empty.
	if request.URL.Path == "" {
		request.URL.Path = "/"
	}
	return request
}

// WebSocket upgrades current request as a websocket request.
// It returns a new WebSocket object if success, or the error if failure.
// Note that the request should be a websocket request, or it will surely fail upgrading.
//
// Deprecated: will be removed in the future, please use third-party websocket library instead.
func (r *Request) WebSocket() (*WebSocket, error) {
	if conn, err := wsUpGrader.Upgrade(r.Response.Writer, r.Request, nil); err == nil {
		return &WebSocket{
			conn,
		}, nil
	} else {
		return nil, err
	}
}

// Exit exits executing of current HTTP handler.
func (r *Request) Exit() {
	panic(exceptionExit)
}

// ExitAll exits executing of current and following HTTP handlers.
func (r *Request) ExitAll() {
	r.exitAll = true
	panic(exceptionExitAll)
}

// ExitHook exits executing of current and following HTTP HOOK handlers.
func (r *Request) ExitHook() {
	panic(exceptionExitHook)
}

// IsExited checks and returns whether current request is exited.
func (r *Request) IsExited() bool {
	return r.exitAll
}

// GetHeader retrieves and returns the header value with given `key`.
// It returns the optional `def` parameter if the header does not exist.
func (r *Request) GetHeader(key string, def ...string) string {
	value := r.Header.Get(key)
	if value == "" && len(def) > 0 {
		value = def[0]
	}
	return value
}

// GetHost returns current request host name, which might be a domain or an IP without port.
func (r *Request) GetHost() string {
	if len(r.parsedHost) == 0 {
		host, port, err := net.SplitHostPort(r.Host)
		switch {
		case err != nil:
			r.parsedHost = r.Host
		case host == "":
			return r.Host
		case port == "" || strings.Trim(port, "0123456789") != "":
			r.parsedHost = r.Host
		case strings.HasPrefix(r.Host, "["):
			r.parsedHost = "[" + host + "]"
		default:
			r.parsedHost = host
		}
	}
	return r.parsedHost
}

// IsFileRequest checks and returns whether current request is serving file.
func (r *Request) IsFileRequest() bool {
	return r.isFileRequest
}

// IsAjaxRequest checks and returns whether current request is an AJAX request.
func (r *Request) IsAjaxRequest() bool {
	return strings.EqualFold(r.Header.Get(HeaderXRequestedWith), "XMLHttpRequest")
}

// GetClientIp returns the client ip of this request without port.
// Note that this ip address might be modified by client header.
func (r *Request) GetClientIp() string {
	if r.clientIp != "" {
		return r.clientIp
	}
	realIps := r.Header.Get(HeaderXForwardedFor)
	if realIps != "" && len(realIps) != 0 && !strings.EqualFold("unknown", realIps) {
		r.clientIp, _, _ = strings.Cut(realIps, ",")
	}
	if r.clientIp == "" {
		for _, headerName := range clientIpHeaderNames {
			if ip := r.Header.Get(headerName); ip != "" {
				r.clientIp = ip
				break
			}
		}
	}
	if r.clientIp == "" {
		r.clientIp = r.GetRemoteIp()
	}
	return r.clientIp
}

// GetRemoteIp returns the ip from RemoteAddr.
func (r *Request) GetRemoteIp() string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// GetSchema returns the schema of this request.
func (r *Request) GetSchema() string {
	var (
		scheme = schemeHttp
		proto  = r.Header.Get(HeaderXForwardedProto)
	)
	if r.TLS != nil || gstr.Equal(proto, schemeHttps) {
		scheme = schemeHttps
	}
	return scheme
}

// GetUrl returns current URL of this request.
func (r *Request) GetUrl() string {
	var (
		scheme = schemeHttp
		proto  = r.Header.Get(HeaderXForwardedProto)
	)

	if r.TLS != nil || gstr.Equal(proto, schemeHttps) {
		scheme = schemeHttps
	}
	return fmt.Sprintf(`%s://%s%s`, scheme, r.Host, r.URL.String())
}

// GetSessionId retrieves and returns session id from cookie or header.
func (r *Request) GetSessionId() string {
	id := r.Cookie.GetSessionId()
	if id == "" {
		id = r.Header.Get(r.Server.GetSessionIdName())
	}
	return id
}

// GetReferer returns referer of this request.
func (r *Request) GetReferer() string {
	return r.Header.Get(HeaderReferer)
}

// GetError returns the error occurs in the procedure of the request.
// It returns nil if there's no error.
func (r *Request) GetError() error {
	return r.error
}

// SetError sets custom error for current request.
func (r *Request) SetError(err error) {
	r.error = err
}

// writeUnservedStatus writes the status for the request that no serving handler matches:
// 405 along with the `Allow` header if its path is registered with other methods, or else 404.
func (r *Request) writeUnservedStatus() {
	if len(r.allowedMethods) == 0 {
		r.Response.WriteHeader(http.StatusNotFound)
		return
	}
	r.Response.Header().Set(headerAllow, strings.Join(r.allowedMethods, ", "))
	r.Response.WriteHeader(http.StatusMethodNotAllowed)
}

// ReloadParam is used for modifying request parameter.
// Sometimes, we want to modify request parameters through middleware, but directly modifying Request.Body
// is invalid, so it clears the parsed* marks of Request to make the parameters reparsed.
func (r *Request) ReloadParam() {
	r.parsedBody = false
	r.parsedForm = false
	r.parsedQuery = false
	r.bodyContent = nil
}
