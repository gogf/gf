// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gini_test

import (
	"strings"
	"testing"

	"github.com/gogf/gf/v2/encoding/gini"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/test/gtest"
)

var iniContent = `

;注释
aa=bb
[addr] 
#注释
ip = 127.0.0.1
port=9001
enable=true
command=/bin/echo "gf=GoFrame"

	[DBINFO]
	type=mysql
	user=root
	password=password
[键]
呵呵=值

`

func TestDecode(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		res, err := gini.Decode([]byte(iniContent))
		if err != nil {
			gtest.Fatal(err)
		}
		t.Assert(res["addr"].(map[string]any)["ip"], "127.0.0.1")
		t.Assert(res["addr"].(map[string]any)["port"], "9001")
		t.Assert(res["addr"].(map[string]any)["command"], `/bin/echo "gf=GoFrame"`)
		t.Assert(res["DBINFO"].(map[string]any)["user"], "root")
		t.Assert(res["DBINFO"].(map[string]any)["type"], "mysql")
		t.Assert(res["键"].(map[string]any)["呵呵"], "值")
	})

	gtest.C(t, func(t *gtest.T) {
		errContent := `
		a = b
`
		_, err := gini.Decode([]byte(errContent))
		if err == nil {
			gtest.Fatal(err)
		}
	})
}

func TestDecode_LastLineWithoutNewline(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		res, err := gini.Decode([]byte("[addr]\nip=127.0.0.1"))
		t.AssertNil(err)
		t.Assert(res["addr"].(map[string]any)["ip"], "127.0.0.1")
	})
	// Lines are not limited to the Scanner default token size.
	gtest.C(t, func(t *gtest.T) {
		value := strings.Repeat("x", 128*1024)
		res, err := gini.Decode([]byte("[addr]\nip=" + value))
		t.AssertNil(err)
		t.Assert(res["addr"].(map[string]any)["ip"], value)
	})
}

// A "]" placed before the "[" of a section header used to slice the line with a
// reversed range and panic. Such a line is now ignored instead.
func TestDecode_SectionBracketOrder(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		res, err := gini.Decode([]byte("[sec]\nab]c[d"))
		t.AssertNil(err)
		// The reversed bracket line is ignored, no key is recorded for the section.
		t.Assert(res["sec"], nil)
	})

	// The reversed bracket order is only ignored, the following lines still parse.
	gtest.C(t, func(t *gtest.T) {
		res, err := gini.Decode([]byte("[sec]\nab]c[d\nip=127.0.0.1"))
		t.AssertNil(err)
		t.Assert(res["sec"].(map[string]any)["ip"], "127.0.0.1")
	})

	// A well formed header still works.
	gtest.C(t, func(t *gtest.T) {
		res, err := gini.Decode([]byte("[sec]\nip=127.0.0.1"))
		t.AssertNil(err)
		t.Assert(res["sec"].(map[string]any)["ip"], "127.0.0.1")
	})
}

// Brackets inside a value used to start a new section, which moved the key and
// all the following ones out of their section.
func TestDecode_BracketsInValue(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		res, err := gini.Decode([]byte("[app]\nname=x\nhosts = [a, b]\nre=^[a-z]+$\nport=1"))
		t.AssertNil(err)
		t.Assert(len(res), 1)
		t.Assert(res["app"], map[string]any{
			"name": "x", "hosts": "[a, b]", "re": "^[a-z]+$", "port": "1",
		})
	})
	// Such a line does not open a section either.
	gtest.C(t, func(t *gtest.T) {
		_, err := gini.Decode([]byte("hosts=[a, b]"))
		t.AssertNE(err, nil)
	})
	// A header line holds no key, even if it has a "=" in the name or a comment.
	gtest.C(t, func(t *gtest.T) {
		res, err := gini.Decode([]byte("[a=b] ; c=d\nport=1"))
		t.AssertNil(err)
		t.Assert(res["a=b"], map[string]any{"port": "1"})
	})
	// A byte order mark before the first header is skipped.
	gtest.C(t, func(t *gtest.T) {
		res, err := gini.Decode([]byte("\uFEFF[app]\nport=1"))
		t.AssertNil(err)
		t.Assert(res["app"], map[string]any{"port": "1"})
	})
}

func TestEncode(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		iniMap, err := gini.Decode([]byte(iniContent))
		if err != nil {
			gtest.Fatal(err)
		}

		iniStr, err := gini.Encode(iniMap)
		if err != nil {
			gtest.Fatal(err)
		}

		res, err := gini.Decode(iniStr)
		if err != nil {
			gtest.Fatal(err)
		}

		t.Assert(res["addr"].(map[string]any)["ip"], "127.0.0.1")
		t.Assert(res["addr"].(map[string]any)["port"], "9001")
		t.Assert(res["DBINFO"].(map[string]any)["user"], "root")
		t.Assert(res["DBINFO"].(map[string]any)["type"], "mysql")

	})
}

func TestToJson(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		jsonStr, err := gini.ToJson([]byte(iniContent))
		if err != nil {
			gtest.Fatal(err)
		}

		json, err := gjson.LoadContent(jsonStr)
		if err != nil {
			gtest.Fatal(err)
		}

		iniMap, err := gini.Decode([]byte(iniContent))
		t.AssertNil(err)

		t.Assert(iniMap["addr"].(map[string]any)["ip"], json.Get("addr.ip").String())
		t.Assert(iniMap["addr"].(map[string]any)["port"], json.Get("addr.port").String())
		t.Assert(iniMap["DBINFO"].(map[string]any)["user"], json.Get("DBINFO.user").String())
		t.Assert(iniMap["DBINFO"].(map[string]any)["type"], json.Get("DBINFO.type").String())
	})
}
