// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gjson_test

import (
	"bytes"
	"testing"

	"github.com/gogf/gf/v2/container/garray"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/test/gtest"
	"github.com/gogf/gf/v2/text/gstr"
)

func Test_Set_NestedArray(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		j := gjson.New(`{"a":[[1]]}`)
		t.AssertNil(j.Set("a.0.3", 9))
		t.Assert(j.Get("a.0.3"), 9)
		t.Assert(j.Get("a.0").Array(), g.Array{1, nil, nil, 9})
	})
	gtest.C(t, func(t *gtest.T) {
		j := gjson.New(`{"a":[1]}`)
		t.AssertNil(j.Set("a.x", 2))
		t.Assert(j.Get("a.x"), 2)
	})
	gtest.C(t, func(t *gtest.T) {
		j := gjson.New(nil)
		t.AssertNil(j.Set("a", map[string]any{"b": map[string]any(nil)}))
		t.AssertNil(j.Set("a.b.c", 1))
		t.Assert(j.MustToJsonString(), `{"a":{"b":{"c":1}}}`)

		j = gjson.New(nil)
		t.AssertNil(j.Set("a", map[string]any{"b": map[string]any(nil)}))
		t.AssertNil(j.Set("a.b.c.d", 1))
		t.Assert(j.MustToJsonString(), `{"a":{"b":{"c":{"d":1}}}}`)
	})
}

func Test_Set1(t *testing.T) {
	e := []byte(`{"k1":{"k11":[1,2,3]},"k2":"v2"}`)
	p := gjson.New(map[string]string{
		"k1": "v1",
		"k2": "v2",
	})
	p.Set("k1.k11", []int{1, 2, 3})
	if c, err := p.ToJson(); err == nil {

		if !bytes.Equal(c, []byte(`{"k1":{"k11":[1,2,3]},"k2":"v2"}`)) {
			t.Error("expect:", string(e))
		}
	} else {
		t.Error(err)
	}
}

func Test_Set2(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		e := `[[null,1]]`
		p := gjson.New([]string{"a"})
		p.Set("0.1", 1)
		s := p.MustToJsonString()
		t.Assert(s, e)
	})
}

func Test_Set3(t *testing.T) {
	e := []byte(`{"kv":{"k1":"v1"}}`)
	p := gjson.New([]string{"a"})
	p.Set("kv", map[string]string{
		"k1": "v1",
	})
	if c, err := p.ToJson(); err == nil {
		if !bytes.Equal(c, e) {
			t.Error("expect:", string(e))
		}
	} else {
		t.Error(err)
	}
}

func Test_Set4(t *testing.T) {
	e := []byte(`["a",[{"k1":"v1"}]]`)
	p := gjson.New([]string{"a"})
	p.Set("1.0", map[string]string{
		"k1": "v1",
	})
	if c, err := p.ToJson(); err == nil {

		if !bytes.Equal(c, e) {
			t.Error("expect:", string(e))
		}
	} else {
		t.Error(err)
	}
}

func Test_Set5(t *testing.T) {
	e := []byte(`[[[[[[[[[[[[[[[[[[[[[1,2,3]]]]]]]]]]]]]]]]]]]]]`)
	p := gjson.New([]string{"a"})
	p.Set("0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0", []int{1, 2, 3})
	if c, err := p.ToJson(); err == nil {

		if !bytes.Equal(c, e) {
			t.Error("expect:", string(e))
		}
	} else {
		t.Error(err)
	}
}

func Test_Set6(t *testing.T) {
	e := []byte(`["a",[1,2,3]]`)
	p := gjson.New([]string{"a"})
	p.Set("1", []int{1, 2, 3})
	if c, err := p.ToJson(); err == nil {

		if !bytes.Equal(c, e) {
			t.Error("expect:", string(e))
		}
	} else {
		t.Error(err)
	}
}

func Test_Set7(t *testing.T) {
	e := []byte(`{"0":[null,[1,2,3]],"k1":"v1","k2":"v2"}`)
	p := gjson.New(map[string]string{
		"k1": "v1",
		"k2": "v2",
	})
	p.Set("0.1", []int{1, 2, 3})
	if c, err := p.ToJson(); err == nil {

		if !bytes.Equal(c, e) {
			t.Error("expect:", string(e))
		}
	} else {
		t.Error(err)
	}
}

func Test_Set8(t *testing.T) {
	e := []byte(`{"0":[[[[[[null,[1,2,3]]]]]]],"k1":"v1","k2":"v2"}`)
	p := gjson.New(map[string]string{
		"k1": "v1",
		"k2": "v2",
	})
	p.Set("0.0.0.0.0.0.1", []int{1, 2, 3})
	if c, err := p.ToJson(); err == nil {

		if !bytes.Equal(c, e) {
			t.Error("expect:", string(e))
		}
	} else {
		t.Error(err)
	}
}

func Test_Set9(t *testing.T) {
	e := []byte(`{"k1":[null,[1,2,3]],"k2":"v2"}`)
	p := gjson.New(map[string]string{
		"k1": "v1",
		"k2": "v2",
	})
	p.Set("k1.1", []int{1, 2, 3})
	if c, err := p.ToJson(); err == nil {

		if !bytes.Equal(c, e) {
			t.Error("expect:", string(e))
		}
	} else {
		t.Error(err)
	}
}

func Test_Set10(t *testing.T) {
	e := []byte(`{"a":{"b":{"c":1}}}`)
	p := gjson.New(nil)
	p.Set("a.b.c", 1)
	if c, err := p.ToJson(); err == nil {

		if !bytes.Equal(c, e) {
			t.Error("expect:", string(e))
		}
	} else {
		t.Error(err)
	}
}

func Test_Set11(t *testing.T) {
	e := []byte(`{"a":{"b":{}}}`)
	p, _ := gjson.LoadContent([]byte(`{"a":{"b":{"c":1}}}`))
	p.Remove("a.b.c")
	if c, err := p.ToJson(); err == nil {

		if !bytes.Equal(c, e) {
			t.Error("expect:", string(e))
		}
	} else {
		t.Error(err)
	}
}

func Test_Set12(t *testing.T) {
	e := []byte(`[0,1]`)
	p := gjson.New(nil)
	p.Set("0", 0)
	p.Set("1", 1)
	if c, err := p.ToJson(); err == nil {

		if !bytes.Equal(c, e) {
			t.Error("expect:", string(e))
		}
	} else {
		t.Error(err)
	}
}

func Test_Set13(t *testing.T) {
	e := []byte(`{"array":[0,1]}`)
	p := gjson.New(nil)
	p.Set("array.0", 0)
	p.Set("array.1", 1)
	if c, err := p.ToJson(); err == nil {

		if !bytes.Equal(c, e) {
			t.Error("expect:", string(e))
		}
	} else {
		t.Error(err)
	}
}

func Test_Set14(t *testing.T) {
	e := []byte(`{"f":{"a":1}}`)
	p := gjson.New(nil)
	p.Set("f", "m")
	p.Set("f.a", 1)
	if c, err := p.ToJson(); err == nil {

		if !bytes.Equal(c, e) {
			t.Error("expect:", string(e))
		}
	} else {
		t.Error(err)
	}
}

func Test_Set15(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		j := gjson.New(nil)

		t.Assert(j.Set("root.0.k1", "v1"), nil)
		t.Assert(j.Set("root.1.k2", "v2"), nil)
		t.Assert(j.Set("k", "v"), nil)

		s, err := j.ToJsonString()
		t.AssertNil(err)
		t.Assert(
			gstr.Contains(s, `"root":[{"k1":"v1"},{"k2":"v2"}`) ||
				gstr.Contains(s, `"root":[{"k2":"v2"},{"k1":"v1"}`),
			true,
		)
		t.Assert(
			gstr.Contains(s, `{"k":"v"`) ||
				gstr.Contains(s, `"k":"v"}`),
			true,
		)
	})
}

func Test_Set16(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		j := gjson.New(nil)

		t.Assert(j.Set("processors.0.set.0value", "1"), nil)
		t.Assert(j.Set("processors.0.set.0field", "2"), nil)
		t.Assert(j.Set("description", "3"), nil)

		s, err := j.ToJsonString()
		t.AssertNil(err)
		t.Assert(
			gstr.Contains(s, `"processors":[{"set":{"0field":"2","0value":"1"}}]`) ||
				gstr.Contains(s, `"processors":[{"set":{"0value":"1","0field":"2"}}]`),
			true,
		)
		t.Assert(
			gstr.Contains(s, `{"description":"3"`) || gstr.Contains(s, `"description":"3"}`),
			true,
		)
	})
}

func Test_Set17(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		j := gjson.New(nil)

		t.Assert(j.Set("0.k1", "v1"), nil)
		t.Assert(j.Set("1.k2", "v2"), nil)
		// overwrite the previous slice.
		t.Assert(j.Set("k", "v"), nil)

		s, err := j.ToJsonString()
		t.AssertNil(err)
		t.Assert(s, `{"k":"v"}`)
	})
}

func Test_Set18(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		j := gjson.New(nil)

		t.Assert(j.Set("0.1.k1", "v1"), nil)
		t.Assert(j.Set("0.2.k2", "v2"), nil)
		s, err := j.ToJsonString()
		t.AssertNil(err)
		t.Assert(s, `[[null,{"k1":"v1"},{"k2":"v2"}]]`)
	})
}

func Test_Set19(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		j := gjson.New(nil)

		t.Assert(j.Set("0.1.1.k1", "v1"), nil)
		t.Assert(j.Set("0.2.1.k2", "v2"), nil)
		s, err := j.ToJsonString()
		t.AssertNil(err)
		t.Assert(s, `[[null,[null,{"k1":"v1"}],[null,{"k2":"v2"}]]]`)
	})
}

func Test_Set20(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		j := gjson.New(nil)

		t.Assert(j.Set("k1", "v1"), nil)
		t.Assert(j.Set("k2", g.Slice{1, 2, 3}), nil)
		t.Assert(j.Set("k2.1", 20), nil)
		t.Assert(j.Set("k2.2", g.Map{"k3": "v3"}), nil)
		s, err := j.ToJsonString()
		t.AssertNil(err)
		t.Assert(gstr.InArray(
			g.SliceStr{
				`{"k1":"v1","k2":[1,20,{"k3":"v3"}]}`,
				`{"k2":[1,20,{"k3":"v3"}],"k1":"v1"}`,
			},
			s,
		), true)
	})
}

func Test_Set_GArray(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		j := gjson.New(nil)
		arr := garray.New().Append("test")
		t.AssertNil(j.Set("arr", arr))
		t.Assert(j.Get("arr").Array(), g.Slice{"test"})
	})
}

func Test_Set_WithEmptyStruct(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		j := gjson.New(&struct{}{})
		t.AssertNil(j.Set("aa", "123"))
		t.Assert(j.MustToJsonString(), `{"aa":"123"}`)
	})
}

// Test_Set_GrowNestedSlice checks that changes reach the parent of a resized slice.
func Test_Set_GrowNestedSlice(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		j := gjson.New(nil)
		t.AssertNil(j.Set("a.1.0", 1))
		t.AssertNil(j.Set("a.2.0", 2))
		t.Assert(j.Get("a.2.0"), 2)
		t.Assert(j.MustToJsonString(), `{"a":[null,[1],[2]]}`)
	})
	gtest.C(t, func(t *gtest.T) {
		j := gjson.New(`{"a":[[1]]}`)
		t.AssertNil(j.Set("a.0.2", 3))
		t.AssertNil(j.Set("a.1.0.k", "v"))
		t.Assert(j.MustToJsonString(), `{"a":[[1,null,3],[{"k":"v"}]]}`)
	})
	gtest.C(t, func(t *gtest.T) {
		j := gjson.New(`{"a":[[1]],"b":2}`)
		t.AssertNil(j.Set("a.0.b", 3))
		t.Assert(j.MustToJsonString(), `{"a":[{"b":3}],"b":2}`)
	})
}

// Test_Set_KeyOnSlice checks that a replacement map keeps the entire path.
func Test_Set_KeyOnSlice(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		j := gjson.New(`[1,2,3]`)
		t.AssertNil(j.Set("a.b", 1))
		t.Assert(j.MustToJsonString(), `{"a":{"b":1}}`)
	})
	gtest.C(t, func(t *gtest.T) {
		j := gjson.New(`[[1],{"keep":2}]`)
		t.AssertNil(j.Set("0.a.b", 3))
		// A numeric key on an existing map must not turn it into a slice.
		t.AssertNil(j.Set("1.0", 4))
		t.Assert(j.MustToJsonString(), `[{"a":{"b":3}},{"0":4,"keep":2}]`)
	})
}

// Test_Remove_MissingPath checks that removal only changes the requested node.
func Test_Remove_MissingPath(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		j := gjson.New(`[1,{"a":2}]`)
		t.AssertNil(j.Remove("a"))
		t.AssertNil(j.Remove("2.a"))
		t.AssertNil(j.Remove("1.b.0"))
		t.AssertNil(j.Remove("0.a"))
		t.Assert(j.MustToJsonString(), `[1,{"a":2}]`)
	})
	gtest.C(t, func(t *gtest.T) {
		j := gjson.New(`{"a":[1,{"b":2}]}`)
		t.AssertNil(j.Remove("a.1.b"))
		t.AssertNil(j.Remove("a.0"))
		t.Assert(j.MustToJsonString(), `{"a":[{}]}`)
	})
	gtest.C(t, func(t *gtest.T) {
		j := gjson.New(`{"a":[[1,2],[3]],"b":4}`)
		t.AssertNil(j.Remove("a.0.x.y"))
		t.Assert(j.MustToJsonString(), `{"a":[[1,2],[3]],"b":4}`)
		t.AssertNil(j.Remove("a.0.0"))
		t.Assert(j.MustToJsonString(), `{"a":[[2],[3]],"b":4}`)
	})
}

// Test_Set_InvalidSliceIndex checks that failed writes leave the original nodes intact.
func Test_Set_InvalidSliceIndex(t *testing.T) {
	// A negative index is rejected and leaves the data unchanged.
	gtest.C(t, func(t *gtest.T) {
		j := gjson.New(nil)
		t.AssertNE(j.Set("a.-1", 1), nil)
		t.Assert(j.IsNil(), true)
	})
	gtest.C(t, func(t *gtest.T) {
		j := gjson.New(`{"a":[[1]],"b":2}`)
		t.AssertNE(j.Set("a.0.x.-1", 3), nil)
		t.AssertNE(j.Set("a.2.0.-1", 3), nil)
		t.Assert(j.MustToJsonString(), `{"a":[[1]],"b":2}`)
	})
	gtest.C(t, func(t *gtest.T) {
		j := gjson.New(`{"a":{"b":1}}`)
		t.AssertNE(j.Set("a.c.-1", 1), nil)
		t.Assert(j.MustToJsonString(), `{"a":{"b":1}}`)
	})
	gtest.C(t, func(t *gtest.T) {
		j := gjson.New(`[1,2,3]`)
		t.AssertNE(j.Set("-1", 1), nil)
		t.Assert(j.MustToJsonString(), `[1,2,3]`)
	})
	gtest.C(t, func(t *gtest.T) {
		j := gjson.New(`[[1]]`)
		t.AssertNE(j.Set("0.-1", 1), nil)
		t.Assert(j.MustToJsonString(), `[[1]]`)
	})
	// An index overflowing int is rejected as well.
	gtest.C(t, func(t *gtest.T) {
		j := gjson.New(`{"a":[1]}`)
		t.AssertNE(j.Set("a.11111111111111111111111", 1), nil)
		t.Assert(j.MustToJsonString(), `{"a":[1]}`)
	})
}

// Test_Remove_InvalidSliceIndex distinguishes invalid indexes from missing elements.
func Test_Remove_InvalidSliceIndex(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		j := gjson.New(`[1,2,3]`)
		t.AssertNE(j.Remove("-1"), nil)
		t.AssertNil(j.Remove("3"))
		t.AssertNE(j.Remove("11111111111111111111111"), nil)
		t.Assert(j.MustToJsonString(), `[1,2,3]`)
	})
	gtest.C(t, func(t *gtest.T) {
		j := gjson.New(`{"a":[1,[2]]}`)
		t.AssertNE(j.Remove("a.-1"), nil)
		t.AssertNE(j.Remove("a.1.-1"), nil)
		t.AssertNil(j.Remove("a.5.0"))
		t.Assert(j.MustToJsonString(), `{"a":[1,[2]]}`)
	})
}
