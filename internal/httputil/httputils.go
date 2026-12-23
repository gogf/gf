// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// Package httputil provides HTTP functions for internal usage only.
package httputil

import (
	"net/http"
	"strings"

	"github.com/gogf/gf/v2/encoding/gurl"
	"github.com/gogf/gf/v2/internal/empty"
	"github.com/gogf/gf/v2/util/gconv"
)

const (
	// Deprecated: implicit "@file:" prefix handling is retained only for v2 backward
	// compatibility in BuildParams and will be removed in a future major version due to
	// arbitrary local file exfiltration risks when user-controlled parameters are forwarded.
	fileUploadingKey = "@file:"
)

// BuildParams builds the request string for the http client. The `params` can be type of:
// string/[]byte/map/struct/*struct.
//
// The optional parameter `noUrlEncode` specifies whether ignore the url encoding for the data.
//
// Note: skipping URL encoding for values starting with "@file:" is deprecated due to arbitrary
// local file exfiltration risks in gclient and is kept only for v2 backward compatibility.
// It will be removed in a future major version; prefer BuildParamsStrict or gclient.UploadFile
// together with gclient.Client.DisableAutoFileUpload.
func BuildParams(params any, noUrlEncode ...bool) (encodedParamStr string) {
	return buildParams(params, true, noUrlEncode...)
}

// BuildParamsStrict builds the request string for the http client and unconditionally
// URL-encodes string parameter values when URL encoding is enabled, without skipping
// the deprecated "@file:" prefix.
func BuildParamsStrict(params any, noUrlEncode ...bool) (encodedParamStr string) {
	return buildParams(params, false, noUrlEncode...)
}

// buildParams implements request parameter serialization with optional legacy "@file:"
// URL-encoding exemption for v2 backward compatibility.
func buildParams(params any, allowFilePrefix bool, noUrlEncode ...bool) (encodedParamStr string) {
	// If given string/[]byte, converts and returns it directly as string.
	switch v := params.(type) {
	case string, []byte:
		return gconv.String(params)
	case []any:
		if len(v) > 0 {
			params = v[0]
		} else {
			params = nil
		}
	}
	// Else converts it to map and does the url encoding.
	m, urlEncode := gconv.Map(params, gconv.MapOption{
		OmitEmpty: true,
	}), true
	if len(m) == 0 {
		return gconv.String(params)
	}
	if len(noUrlEncode) == 1 {
		urlEncode = !noUrlEncode[0]
	}
	var builder strings.Builder
	for k, v := range m {
		// Ignore nil attributes.
		if empty.IsNil(v) {
			continue
		}
		if builder.Len() > 0 {
			builder.WriteByte('&')
		}
		s := gconv.String(v)
		if urlEncode {
			if allowFilePrefix && strings.HasPrefix(s, fileUploadingKey) {
				// Deprecated: kept only for v2 backward compatibility with "@file:" uploads;
				// will be removed in a future major version.
			} else {
				s = gurl.Encode(s)
			}
		}
		builder.WriteString(k)
		builder.WriteByte('=')
		builder.WriteString(s)
	}
	return builder.String()
}

// HeaderToMap coverts request headers to map.
func HeaderToMap(header http.Header) map[string]any {
	m := make(map[string]any)
	for k, v := range header {
		if len(v) > 1 {
			m[k] = v
		} else if len(v) == 1 {
			m[k] = v[0]
		}
	}
	return m
}
