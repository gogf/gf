// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gconv_test

import (
	"encoding/json"
	"strconv"
	"testing"
	"time"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/test/gtest"
	"github.com/gogf/gf/v2/util/gconv"
)

type structExpect struct {
	PlanetName   string
	Planet_Place string
	planetTime   string
}

type structTagGconvExpect struct {
	PlanetNameGconv  string `gconv:"PlanetName"`
	PlanetPlaceGconv string `gconv:"-"`
}
type structTagParamExpect struct {
	PlanetNameParam  string `param:"PlanetName"`
	PlanetPlaceParam string `param:"-"`
}
type structTagCExpect struct {
	PlanetNameC  string `c:"PlanetName"`
	PlanetPlaceC string `c:"-"`
}
type structTagPExpect struct {
	PlanetNameP  string `p:"PlanetName"`
	PlanetPlaceP string `p:"-"`
}
type structTagJsonExpect struct {
	PlanetNameJson  string `json:"PlanetName"`
	PlanetPlaceJson string `json:"-"`
}

var structValueTests = []map[string]string{
	{
		"planetname":  "Earth",
		"planetplace": "亚马逊雨林",
		"planettime":  "2021-01-01",
	},
	{
		"planetName":  "Earth",
		"planetPlace": "亚马逊雨林",
		"planetTime":  "2021-01-01",
	},
	{
		"planet-name":  "Earth",
		"planet-place": "亚马逊雨林",
		"planet-time":  "2021-01-01",
	},
	{
		"planet_name":  "Earth",
		"planet_place": "亚马逊雨林",
		"planet_time":  "2021-01-01",
	},
	{
		"planet name":  "Earth",
		"planet place": "亚马逊雨林",
		"planet time":  "2021-01-01",
	},
	{
		"PLANETNAME":  "Earth",
		"PLANETPLACE": "亚马逊雨林",
		"PLANETTIME":  "2021-01-01",
	},
	{
		"PLANETnAME":  "Earth",
		"PLANETpLACE": "亚马逊雨林",
		"PLANETtIME":  "2021-01-01",
	},
	{
		"PLANET-NAME":  "Earth",
		"PLANET-PLACE": "亚马逊雨林",
		"PLANET-TIME":  "2021-01-01",
	},
	{
		"PLANET_NAME":  "Earth",
		"PLANET_PLACE": "亚马逊雨林",
		"PLANET_TIME":  "2021-01-01",
	},
	{
		"PLANET NAME":  "Earth",
		"PLANET PLACE": "亚马逊雨林",
		"PLANET TIME":  "2021-01-01",
	},
	{
		"PlanetName":  "Earth",
		"PlanetPlace": "亚马逊雨林",
		"PlanetTime":  "2021-01-01",
	},
	{
		"Planet-Name":  "Earth",
		"Planet-Place": "亚马逊雨林",
		"Planet-Time":  "2021-01-01",
	},
	{
		"Planet_Name":  "Earth",
		"Planet_Place": "亚马逊雨林",
		"Planet_Time":  "2021-01-01",
	},
	{
		"Planet Name":  "Earth",
		"Planet Place": "亚马逊雨林",
		"Planet Time":  "2021-01-01",
	},
}

func TestStruct(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		for _, test := range structValueTests {
			var (
				err    error
				expect = new(structExpect)
			)
			err = gconv.Struct(test, expect)
			t.AssertNil(err)
			t.Assert(expect.PlanetName, "Earth")
			t.Assert(expect.Planet_Place, "亚马逊雨林")
			t.Assert(expect.planetTime, "")

			tagTestValue, ok := test["PlanetName"]
			if !ok {
				continue
			}
			var (
				expectTagGconv = new(structTagGconvExpect)
				expectTagParam = new(structTagParamExpect)
				expectTagC     = new(structTagCExpect)
				expectTagP     = new(structTagPExpect)
				expectTagJson  = new(structTagJsonExpect)
			)
			err = gconv.Struct(test, expectTagGconv)
			t.AssertNil(err)
			t.Assert(expectTagGconv.PlanetNameGconv, tagTestValue)
			t.Assert(expectTagGconv.PlanetPlaceGconv, "")

			err = gconv.Struct(test, expectTagParam)
			t.AssertNil(err)
			t.Assert(expectTagParam.PlanetNameParam, tagTestValue)
			t.Assert(expectTagParam.PlanetPlaceParam, "")

			err = gconv.Struct(test, expectTagC)
			t.AssertNil(err)
			t.Assert(expectTagC.PlanetNameC, tagTestValue)
			t.Assert(expectTagC.PlanetPlaceC, "")

			err = gconv.Struct(test, expectTagP)
			t.AssertNil(err)
			t.Assert(expectTagP.PlanetNameP, tagTestValue)
			t.Assert(expectTagP.PlanetPlaceP, "")

			err = gconv.Struct(test, expectTagJson)
			t.AssertNil(err)
			t.Assert(expectTagJson.PlanetNameJson, tagTestValue)
			t.Assert(expectTagJson.PlanetPlaceJson, "")
		}
	})

	// Test for nil.
	gtest.C(t, func(t *gtest.T) {
		var (
			err    error
			expect = new(structExpect)
		)

		err = gconv.Struct(nil, nil)
		t.AssertNil(err)
		t.Assert(expect.PlanetName, "")
		t.Assert(expect.Planet_Place, "")
		t.Assert(expect.planetTime, "")
	})
}

func TestStructDuplicateField(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		m := map[string]any{
			"ID": 100,
		}
		type Nested1 struct {
			ID string
		}
		type Nested2 struct {
			ID uint
		}
		type Nested3 struct {
			ID int
		}
		type Dest struct {
			ID int
			Nested1
			Nested2
			Nested3
		}
		var (
			err  error
			dest = new(Dest)
		)
		err = gconv.Struct(m, dest)
		t.AssertNil(err)
		t.Assert(dest.ID, m["ID"])
		t.Assert(dest.Nested1.ID, strconv.Itoa(m["ID"].(int)))
		t.Assert(dest.Nested2.ID, m["ID"])
		t.Assert(dest.Nested3.ID, m["ID"])
	})
}

// TestStructFuzzyKeyCache asserts that converting the same parameters gives the same
// result every time. Each attribute caches the key that it fuzzy-matched last time,
// and binding the cached key must follow the rules of fuzzy matching.
func TestStructFuzzyKeyCache(t *testing.T) {
	// The cached key keeps binding on later conversions.
	gtest.C(t, func(t *gtest.T) {
		type User struct {
			UserName string
		}
		for range 3 {
			var user *User
			t.AssertNil(gconv.Struct(map[string]any{"user_name": "john"}, &user))
			t.Assert(user, &User{UserName: "john"})
		}
	})
	// A key bound by one attribute is not bound again by another attribute whose name
	// also matches it.
	gtest.C(t, func(t *gtest.T) {
		type User struct {
			UserName  string
			User_Name string
		}
		for range 3 {
			var user *User
			t.AssertNil(gconv.Struct(map[string]any{"user_name": "john"}, &user))
			t.Assert(user, &User{UserName: "john"})
		}
	})
	// A cached key that another attribute has bound in this converting is not bound
	// again. User_Name caches "user_name" in the first converting, where UserName binds
	// its own key; in the later ones UserName fuzzy-matches "user_name" first.
	gtest.C(t, func(t *gtest.T) {
		type User struct {
			UserName  string
			User_Name string
		}
		var user *User
		t.AssertNil(gconv.Struct(map[string]any{"UserName": "a", "user_name": "b"}, &user))
		t.Assert(user, &User{UserName: "a", User_Name: "b"})
		for range 2 {
			user = nil
			t.AssertNil(gconv.Struct(map[string]any{"user_name": "john"}, &user))
			t.Assert(user, &User{UserName: "john"})
		}
	})
	// An attribute that matched nothing does not take the value of an empty key.
	gtest.C(t, func(t *gtest.T) {
		type User struct {
			Name     string
			Nickname string
		}
		for range 3 {
			var user *User
			t.AssertNil(gconv.Struct(map[string]any{"name": "john", "": "x"}, &user))
			t.Assert(user, &User{Name: "john"})
		}
	})
	// A key bound through the mapping is not bound again by an attribute that cached it.
	// UserName caches "user_name" in the first converting, which has no mapping; in the
	// later ones the mapping binds "user_name" to Alias.
	gtest.C(t, func(t *gtest.T) {
		type User struct {
			Alias    string
			UserName string
			Age      int
		}
		var user *User
		t.AssertNil(gconv.Struct(map[string]any{"user_name": "x", "age": 1}, &user))
		t.Assert(user, &User{UserName: "x", Age: 1})
		for range 2 {
			user = nil
			t.AssertNil(gconv.Struct(
				map[string]any{"user_name": "m", "age": 1}, &user,
				map[string]string{"user_name": "Alias"},
			))
			t.Assert(user, &User{Alias: "m", Age: 1})
		}
	})
}

func TestStructErr(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		type Score struct {
			Name   string
			Result int
		}
		type User struct {
			Score Score
		}

		user := new(User)
		scores := map[string]any{
			"Score": 1,
		}
		err := gconv.Struct(scores, user)
		t.AssertNE(err, nil)
	})

	gtest.C(t, func(t *gtest.T) {
		type CustomString string
		type CustomStruct struct {
			S string
		}
		var (
			a CustomString = "abc"
			b *CustomStruct
		)
		err := gconv.Scan(a, &b)
		t.AssertNE(err, nil)
		t.Assert(b, nil)
	})

	gtest.C(t, func(t *gtest.T) {
		var i *int = nil
		err := gconv.Struct(map[string]string{}, i)
		t.AssertNE(err, nil)
	})
}

// Test for Struct containing time.Time attribute.
func TestStructWithTime(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		type S struct {
			T *gtime.Time
		}
		var (
			err error
			now = time.Now()
			s   = new(S)
		)
		err = gconv.Struct(g.Map{
			"t": &now,
		}, s)
		t.AssertNil(err)
		t.Assert(s.T.UTC().Time.String(), now.UTC().String())
	})
}

func TestStructs(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		for _, test := range structValueTests {
			var (
				err     error
				tests   = []map[string]string{test, test}
				expects []*structExpect
			)
			err = gconv.SliceStruct(tests, &expects)
			t.AssertNil(err)
			t.Assert(len(expects), 2)
			for _, expect := range expects {
				t.Assert(expect.PlanetName, "Earth")
				t.Assert(expect.Planet_Place, "亚马逊雨林")
				t.Assert(expect.planetTime, "")
			}

			tagTestValue, ok := test["PlanetName"]
			if !ok {
				continue
			}
			var (
				expectTagGconvs = []*structTagGconvExpect{}
				expectTagParams = []*structTagParamExpect{}
				expectTagCs     = []*structTagCExpect{}
				expectTagPs     = []*structTagPExpect{}
				expectTagJsons  = []*structTagJsonExpect{}
			)

			err = gconv.SliceStruct(tests, &expectTagGconvs)
			t.AssertNil(err)
			t.Assert(len(expectTagGconvs), 2)
			for _, expect := range expectTagGconvs {
				t.Assert(expect.PlanetNameGconv, tagTestValue)
				t.Assert(expect.PlanetPlaceGconv, "")
			}

			err = gconv.SliceStruct(tests, &expectTagParams)
			t.AssertNil(err)
			t.Assert(len(expectTagParams), 2)
			for _, expect := range expectTagParams {
				t.Assert(expect.PlanetNameParam, tagTestValue)
				t.Assert(expect.PlanetPlaceParam, "")
			}

			err = gconv.SliceStruct(tests, &expectTagCs)
			t.AssertNil(err)
			t.Assert(len(expectTagCs), 2)
			for _, expect := range expectTagCs {
				t.Assert(expect.PlanetNameC, tagTestValue)
				t.Assert(expect.PlanetPlaceC, "")
			}

			err = gconv.SliceStruct(tests, &expectTagPs)
			t.AssertNil(err)
			t.Assert(len(expectTagPs), 2)
			for _, expect := range expectTagPs {
				t.Assert(expect.PlanetNameP, tagTestValue)
				t.Assert(expect.PlanetPlaceP, "")
			}

			err = gconv.SliceStruct(tests, &expectTagJsons)
			t.AssertNil(err)
			t.Assert(len(expectTagJsons), 2)
			for _, expect := range expectTagJsons {
				t.Assert(expect.PlanetNameJson, tagTestValue)
				t.Assert(expect.PlanetPlaceJson, "")
			}
		}
	})
}

func TestStructRawMessageSliceFromSingleValue(t *testing.T) {
	type tFF struct {
		Val []json.RawMessage `json:"val"`
	}
	gtest.C(t, func(t *gtest.T) {
		ff := &tFF{}
		err := gconv.Struct(map[string]any{
			"val": map[string]any{"hello": "world"},
		}, ff)
		t.AssertNil(err)
		t.AssertEQ(len(ff.Val), 1)
		t.Assert(ff.Val[0], []byte(`{"hello":"world"}`))
	})
	gtest.C(t, func(t *gtest.T) {
		ff := &tFF{}
		err := gconv.Struct(map[string]any{
			"val": []any{map[string]any{"hello": "world"}},
		}, ff)
		t.AssertNil(err)
		t.AssertEQ(len(ff.Val), 1)
		t.Assert(ff.Val[0], []byte(`{"hello":"world"}`))
	})
}

func TestStructCustomRawMessageSlice(t *testing.T) {
	type RawMessage []byte
	type tFF struct {
		Val []RawMessage `json:"val"`
	}
	gtest.C(t, func(t *gtest.T) {
		ff := &tFF{}
		err := gconv.Struct(map[string]any{
			"val": map[string]any{"hello": "world"},
		}, ff)
		t.AssertNil(err)
		t.AssertEQ(len(ff.Val), 1)
		t.Assert(string(ff.Val[0]), `{"hello":"world"}`)
	})
	gtest.C(t, func(t *gtest.T) {
		ff := &tFF{}
		err := gconv.Struct(map[string]any{
			"val": []any{map[string]any{"hello": "world"}},
		}, ff)
		t.AssertNil(err)
		t.AssertEQ(len(ff.Val), 1)
		t.Assert(string(ff.Val[0]), `{"hello":"world"}`)
	})
}

// TestStructFuzzyMatchingKeys covers attributes that match no parameter key exactly
// and are bound by comparing names case-insensitively without symbols.
func TestStructFuzzyMatchingKeys(t *testing.T) {
	type User struct {
		Id       int
		UserName string
		Nickname string
	}
	// Parameters of an uncommon map type, like the records of a database result.
	gtest.C(t, func(t *gtest.T) {
		var user *User
		err := gconv.Struct(map[string]*gvar.Var{
			"ID":        gvar.New(1),
			"user_name": gvar.New("john"),
			"nick":      gvar.New("j"),
		}, &user)
		t.AssertNil(err)
		t.Assert(user, &User{Id: 1, UserName: "john"})
	})
	// Parameters of the common map type.
	gtest.C(t, func(t *gtest.T) {
		var user *User
		err := gconv.Struct(map[string]any{
			"user-NAME": "john",
			"nick_name": "j",
		}, &user)
		t.AssertNil(err)
		t.Assert(user, &User{UserName: "john", Nickname: "j"})
	})
}

// TestStruct_SliceOfPointers covers binding a slice of maps to a slice of struct
// pointers, whose element type name is resolved once per slice.
func TestStruct_SliceOfPointers(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		type Item struct {
			Id   int
			Name string
		}
		type S struct {
			Items []*Item
		}
		var s S
		err := gconv.Struct(map[string]any{
			"Items": []any{
				map[string]any{"Id": 1, "Name": "a"},
				map[string]any{"Id": 2, "Name": "b"},
			},
		}, &s)
		t.AssertNil(err)
		t.Assert(len(s.Items), 2)
		t.Assert(s.Items[0].Name, "a")
		t.Assert(s.Items[1].Id, 2)
		t.Assert(s.Items[1].Name, "b")
	})
}
