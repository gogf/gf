// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// Internal tests for passing listener file descriptors to a reloaded process.

package ghttp

import (
	"testing"

	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/test/gtest"
)

// Test_bufferToServerFdMap_DottedName checks that server names containing "."
// survive the encode/decode round trip of the reload fd map.
func Test_bufferToServerFdMap_DottedName(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		sfm := map[string]listenerFdMap{
			"api.v1":  {schemeHttp: ":8080#3", schemeHttps: ""},
			"default": {schemeHttp: ":8081#4", schemeHttps: ":8443#5"},
		}
		buffer, err := gjson.Encode(sfm)
		t.AssertNil(err)
		t.Assert(bufferToServerFdMap(buffer), sfm)
	})
}
