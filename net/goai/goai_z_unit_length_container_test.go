// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package goai_test

import (
	"testing"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/goai"
	"github.com/gogf/gf/v2/test/gtest"
)

// Test_ValidationRules_LengthOnContainers asserts that the length related rules of a
// container field are reported in the keywords that apply to its type: `minItems` and
// `maxItems` for an array, `minProperties` and `maxProperties` for a map.
//
// gvalid counts the elements of an array or a map in these rules. `minLength` and
// `maxLength` constrain the number of characters of a string and say nothing about an
// array or an object, so a container field used to carry its bound in a keyword that
// no client could apply to it.
func Test_ValidationRules_LengthOnContainers(t *testing.T) {
	type Req struct {
		g.Meta `path:"/length-on-containers" method:"POST" tags:"Rules" summary:"Length rules on containers."`
		Tags   []string          `v:"required|max-length:20" dc:"Tags"`
		Ids    []uint64          `v:"length:1,500" dc:"Ids"`
		Codes  []int             `v:"min-length:2" dc:"Codes"`
		Attrs  map[string]string `v:"length:1,10" dc:"Attrs"`
		Labels map[string]int    `v:"min-length:2" dc:"Labels"`
		Extra  *map[string]any   `v:"max-length:5" dc:"Extra"`
		Name   string            `v:"min-length:3|max-length:32" dc:"Name"`
		Raw    []byte            `v:"max-length:64" dc:"Raw"`
	}

	gtest.C(t, func(t *gtest.T) {
		var (
			err error
			oai = goai.New()
			req = new(Req)
		)
		err = oai.Add(goai.AddInput{Object: req})
		t.AssertNil(err)

		schema := oai.Components.Schemas.Get("github.com.gogf.gf.v2.net.goai_test.Req").Value

		// An array carries its bound in the item keywords.
		tags := schema.Properties.Get("Tags").Value
		t.Assert(tags.Type, goai.TypeArray)
		t.Assert(tags.MaxItems, 20)
		t.AssertNil(tags.MaxLength)

		ids := schema.Properties.Get("Ids").Value
		t.Assert(ids.MinItems, 1)
		t.Assert(ids.MaxItems, 500)
		t.Assert(ids.MinLength, 0)
		t.AssertNil(ids.MaxLength)

		codes := schema.Properties.Get("Codes").Value
		t.Assert(codes.MinItems, 2)
		t.Assert(codes.MinLength, 0)

		// A map carries its bound in the property keywords.
		attrs := schema.Properties.Get("Attrs").Value
		t.Assert(attrs.Type, goai.TypeObject)
		t.AssertNE(attrs.AdditionalProperties, nil)
		t.Assert(attrs.MinProps, 1)
		t.Assert(attrs.MaxProps, 10)
		t.Assert(attrs.MinLength, 0)
		t.AssertNil(attrs.MaxLength)

		labels := schema.Properties.Get("Labels").Value
		t.Assert(labels.MinProps, 2)
		t.Assert(labels.MinLength, 0)

		extra := schema.Properties.Get("Extra").Value
		t.Assert(extra.Type, goai.TypeObject)
		t.Assert(extra.MaxProps, 5)
		t.AssertNil(extra.MaxLength)

		// A string, including []byte, keeps carrying its bound in the length keywords.
		name := schema.Properties.Get("Name").Value
		t.Assert(name.Type, goai.TypeString)
		t.Assert(name.MinLength, 3)
		t.Assert(name.MaxLength, 32)
		t.Assert(name.MinItems, 0)
		t.AssertNil(name.MaxItems)
		t.Assert(name.MinProps, 0)
		t.AssertNil(name.MaxProps)

		raw := schema.Properties.Get("Raw").Value
		t.Assert(raw.Type, goai.TypeString)
		t.Assert(raw.MaxLength, 64)
		t.AssertNil(raw.MaxItems)
		t.AssertNil(raw.MaxProps)
	})
}
