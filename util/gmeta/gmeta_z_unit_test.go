// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gmeta_test

import (
	"reflect"
	"sync"
	"testing"

	"github.com/gogf/gf/v2/internal/json"
	"github.com/gogf/gf/v2/test/gtest"
	"github.com/gogf/gf/v2/util/gconv"
	"github.com/gogf/gf/v2/util/gmeta"
	"github.com/gogf/gf/v2/util/gtag"
)

func TestMeta_Basic(t *testing.T) {
	type A struct {
		gmeta.Meta `tag:"123" orm:"456"`
		Id         int
		Name       string
	}

	gtest.C(t, func(t *gtest.T) {
		a := &A{
			Id:   100,
			Name: "john",
		}
		t.Assert(len(gmeta.Data(a)), 2)
		t.AssertEQ(gmeta.Get(a, "tag").String(), "123")
		t.AssertEQ(gmeta.Get(a, "orm").String(), "456")
		t.AssertEQ(gmeta.Get(a, "none"), nil)

		b, err := json.Marshal(a)
		t.AssertNil(err)
		t.Assert(b, `{"Id":100,"Name":"john"}`)
	})
}

func TestMeta_Convert_Map(t *testing.T) {
	type A struct {
		gmeta.Meta `tag:"123" orm:"456"`
		Id         int
		Name       string
	}

	gtest.C(t, func(t *gtest.T) {
		a := &A{
			Id:   100,
			Name: "john",
		}
		m := gconv.Map(a)
		t.Assert(len(m), 2)
		t.Assert(m[`Meta`], nil)
	})
}

func TestMeta_Json(t *testing.T) {
	type A struct {
		gmeta.Meta `tag:"123" orm:"456"`
		Id         int
	}

	gtest.C(t, func(t *gtest.T) {
		a := &A{
			Id: 100,
		}
		b, err := json.Marshal(a)
		t.AssertNil(err)
		t.Assert(string(b), `{"Id":100}`)
	})
}

func TestMeta_Data_Types(t *testing.T) {
	type A struct {
		gmeta.Meta `tag:"123" orm:"456"`
		Id         int
	}
	type B struct {
		Id int
	}

	gtest.C(t, func(t *gtest.T) {
		var (
			a      *A
			expect = map[string]string{"tag": "123", "orm": "456"}
		)
		for _, object := range []any{
			reflect.ValueOf(&A{}), A{}, &A{}, a, &a, []A{}, []*A{}, &[]A{}, reflect.TypeOf(a), reflect.ValueOf(a),
		} {
			// The first call parses the metadata, the second one reads it from cache.
			t.Assert(gmeta.Data(object), expect)
			t.Assert(gmeta.Data(object), expect)
		}

		t.AssertNE(gmeta.Data(B{}), nil)
		t.Assert(len(gmeta.Data(B{})), 0)
		t.AssertNil(gmeta.Get(B{}, "tag"))
		t.AssertNil(gmeta.Data(1))
		t.AssertNil(gmeta.Data(reflect.Value{}))
		t.Assert(len(gmeta.Data(reflect.TypeOf(1))), 0)
		t.AssertNil(gmeta.Data(nil))
	})
}

// TestMeta_Data_Placeholder checks that startup overrides apply to already read types.
func TestMeta_Data_Placeholder(t *testing.T) {
	type A struct {
		gmeta.Meta `tag:"{gmeta_test_label}"`
	}
	type B struct {
		gmeta.Meta `tag:"\x7bgmeta_test_label}"`
	}
	gtest.C(t, func(t *gtest.T) {
		gtag.SetOver("gmeta_test_label", "old")
		t.Assert(gmeta.Data(A{})["tag"], "old")
		t.Assert(gmeta.Data(B{})["tag"], "old")
		gtag.SetOver("gmeta_test_label", "new")
		t.Assert(gmeta.Data(A{})["tag"], "new")
		t.Assert(gmeta.Data(B{})["tag"], "new")
		t.Assert(gmeta.Data(&A{})["tag"], "new")
		t.Assert(gmeta.Get(A{}, "tag").String(), "new")
	})
}

func TestMeta_Data_SameTypeName(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		type A struct {
			gmeta.Meta `tag:"1"`
		}
		t.AssertEQ(gmeta.Get(A{}, "tag").String(), "1")
	})
	gtest.C(t, func(t *gtest.T) {
		type A struct {
			gmeta.Meta `tag:"2"`
		}
		t.AssertEQ(gmeta.Get(A{}, "tag").String(), "2")
	})
}

func TestMeta_Data_Modify(t *testing.T) {
	type A struct {
		gmeta.Meta `tag:"123"`
	}

	gtest.C(t, func(t *gtest.T) {
		var wg sync.WaitGroup
		for i := 0; i < 10; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				data := gmeta.Data(&A{})
				data["tag"] = "changed"
				data["new"] = "new"
			}()
		}
		wg.Wait()
		t.Assert(gmeta.Data(&A{}), map[string]string{"tag": "123"})
		t.AssertNil(gmeta.Get(&A{}, "new"))
	})
}
