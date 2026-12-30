// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// go test *.go

package garray_test

import (
	"testing"
	"time"

	"github.com/gogf/gf/v2/container/garray"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/internal/empty"
	"github.com/gogf/gf/v2/internal/json"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/test/gtest"
	"github.com/gogf/gf/v2/util/gconv"
)

func Test_TArray_Basic(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		expect := []int{0, 1, 2, 3}
		array := garray.NewTArrayFrom(expect)
		array2 := garray.NewTArrayFrom(expect)
		array3 := garray.NewTArrayFrom([]int{})

		t.Assert(array.Slice(), expect)
		t.Assert(array.Interfaces(), expect)
		err := array.Set(0, 100) // 100, 1, 2, 3
		t.AssertNil(err)

		err = array.Set(100, 100)
		t.AssertNE(err, nil)

		t.Assert(array.IsEmpty(), false)

		copyArray := array.DeepCopy()
		ca := copyArray.(*garray.TArray[int])
		ca.Set(0, 1)
		cval, _ := ca.Get(0)
		val, _ := array.Get(0)
		t.AssertNE(cval, val)

		v, ok := array.Get(0)
		t.Assert(v, 100)
		t.Assert(ok, true)

		v, ok = array.Get(1)
		t.Assert(v, 1)
		t.Assert(ok, true)

		v, ok = array.Get(4)
		t.Assert(v, 0)
		t.Assert(ok, false)

		t.Assert(array.Search(100), 0)
		t.Assert(array3.Search(100), -1)
		t.Assert(array.Contains(100), true)

		v, ok = array.Remove(0) // 1, 2, 3
		t.Assert(v, 100)
		t.Assert(ok, true)
		t.Assert(array.Slice(), []int{1, 2, 3})

		v, ok = array.Remove(-1)
		t.Assert(v, 0)
		t.Assert(ok, false)
		t.Assert(array.Slice(), []int{1, 2, 3})

		v, ok = array.Remove(100000)
		t.Assert(v, 0)
		t.Assert(ok, false)
		t.Assert(array.Slice(), []int{1, 2, 3})

		v, ok = array2.Remove(3) // 0 1 2
		t.Assert(v, 3)
		t.Assert(ok, true)

		v, ok = array2.Remove(1) // 0 2
		t.Assert(v, 1)
		t.Assert(ok, true)

		t.Assert(array.Contains(100), false)
		array.Append(4) // 2, 2, 3, 4
		t.Assert(array.Slice(), []int{2, 2, 3, 4})
		t.Assert(array.Len(), 4)
		array.InsertBefore(0, 100) // 100, 2, 2, 3, 4
		t.Assert(array.Slice(), []int{100, 2, 2, 3, 4})
		array.InsertAfter(0, 200) // 100, 200, 2, 2, 3, 4
		t.Assert(array.Slice(), []int{100, 200, 2, 2, 3, 4})
		array.InsertBefore(5, 300)
		array.InsertAfter(6, 400)
		t.Assert(array.Slice(), []int{100, 200, 2, 2, 3, 300, 4, 400})
		t.Assert(array.Clear().Len(), 0)
		err = array.InsertBefore(99, 9900)
		t.AssertNE(err, nil)
		err = array.InsertAfter(99, 9900)
		t.AssertNE(err, nil)

		t.Assert(array.String(), "[]")
	})
}

func TestTArray_Sort(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		expect1 := []any{0, 1, 2, 3}
		expect2 := []any{3, 2, 1, 0}
		array := garray.NewTArray[int]()
		for i := 3; i >= 0; i-- {
			array.Append(i)
		}
		array.SortFunc(func(v1, v2 int) bool {
			return v1 < v2
		})
		t.Assert(array.Slice(), expect1)
		array.SortFunc(func(v1, v2 int) bool {
			return v1 > v2
		})
		t.Assert(array.Slice(), expect2)
	})
}

func TestTArray_Unique(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		expect := []int{1, 2, 3, 4, 5, 3, 2, 2, 3, 5, 5}
		array := garray.NewTArrayFrom(expect)
		t.Assert(array.Unique().Slice(), []int{1, 2, 3, 4, 5})
	})
	gtest.C(t, func(t *gtest.T) {
		expect := []int{}
		array := garray.NewTArrayFrom(expect)
		t.Assert(array.Unique().Slice(), []int{})
	})
}

func TestTArray_PushAndPop(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		expect := []any{0, 1, 2, 3}
		array := garray.NewTArrayFrom(expect)
		t.Assert(array.Slice(), expect)

		v, ok := array.PopLeft()
		t.Assert(v, 0)
		t.Assert(ok, true)

		v, ok = array.PopRight()
		t.Assert(v, 3)
		t.Assert(ok, true)

		v, ok = array.PopRand()
		t.AssertIN(v, []any{1, 2})
		t.Assert(ok, true)

		v, ok = array.PopRand()
		t.AssertIN(v, []any{1, 2})
		t.Assert(ok, true)

		t.Assert(array.Len(), 0)
		array.PushLeft(1).PushRight(2)
		t.Assert(array.Slice(), []any{1, 2})
	})
}

func TestTArray_PopRands(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		a1 := []any{100, 200, 300, 400, 500, 600}
		array := garray.NewFromCopy(a1)
		t.AssertIN(array.PopRands(2), []any{100, 200, 300, 400, 500, 600})
	})
}

func TestTArray_PopLeft(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		array := garray.NewFrom(g.Slice{1, 2, 3})
		v, ok := array.PopLeft()
		t.Assert(v, 1)
		t.Assert(ok, true)
		t.Assert(array.Len(), 2)
		v, ok = array.PopLeft()
		t.Assert(v, 2)
		t.Assert(ok, true)
		t.Assert(array.Len(), 1)
		v, ok = array.PopLeft()
		t.Assert(v, 3)
		t.Assert(ok, true)
		t.Assert(array.Len(), 0)
	})
}

func TestTArray_PopRight(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		array := garray.NewFrom(g.Slice{1, 2, 3})

		v, ok := array.PopRight()
		t.Assert(v, 3)
		t.Assert(ok, true)
		t.Assert(array.Len(), 2)

		v, ok = array.PopRight()
		t.Assert(v, 2)
		t.Assert(ok, true)
		t.Assert(array.Len(), 1)

		v, ok = array.PopRight()
		t.Assert(v, 1)
		t.Assert(ok, true)
		t.Assert(array.Len(), 0)
	})
}

func TestTArray_PopLefts(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		array := garray.NewFrom(g.Slice{1, 2, 3})
		t.Assert(array.PopLefts(2), g.Slice{1, 2})
		t.Assert(array.Len(), 1)
		t.Assert(array.PopLefts(2), g.Slice{3})
		t.Assert(array.Len(), 0)
	})
}

func TestTArray_PopRights(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		array := garray.NewFrom(g.Slice{1, 2, 3})
		t.Assert(array.PopRights(2), g.Slice{2, 3})
		t.Assert(array.Len(), 1)
		t.Assert(array.PopLefts(2), g.Slice{1})
		t.Assert(array.Len(), 0)
	})
}

func TestTArray_PopLeftsAndPopRights(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		array := garray.New()
		v, ok := array.PopLeft()
		t.Assert(v, nil)
		t.Assert(ok, false)
		t.Assert(array.PopLefts(10), nil)

		v, ok = array.PopRight()
		t.Assert(v, nil)
		t.Assert(ok, false)
		t.Assert(array.PopRights(10), nil)

		v, ok = array.PopRand()
		t.Assert(v, nil)
		t.Assert(ok, false)
		t.Assert(array.PopRands(10), nil)
	})

	gtest.C(t, func(t *gtest.T) {
		value1 := []any{0, 1, 2, 3, 4, 5, 6}
		value2 := []any{0, 1, 2, 3, 4, 5, 6}
		array1 := garray.NewTArrayFrom(value1)
		array2 := garray.NewTArrayFrom(value2)
		t.Assert(array1.PopLefts(2), []any{0, 1})
		t.Assert(array1.Slice(), []any{2, 3, 4, 5, 6})
		t.Assert(array1.PopRights(2), []any{5, 6})
		t.Assert(array1.Slice(), []any{2, 3, 4})
		t.Assert(array1.PopRights(20), []any{2, 3, 4})
		t.Assert(array1.Slice(), []any{})
		t.Assert(array2.PopLefts(20), []any{0, 1, 2, 3, 4, 5, 6})
		t.Assert(array2.Slice(), []any{})
	})
}

// The slice returned by PopLefts/PopRights must not share
// the writable part of the underlying array with the array.
func TestTArray_PopLeftsAndPopRights_NoAliasing(t *testing.T) {
	// The items popped from the right are kept after appending to the array.
	gtest.C(t, func(t *gtest.T) {
		array := garray.NewTArrayFrom([]int{1, 2, 3, 4, 5})
		popped := array.PopRights(2)
		array.Append(6)
		t.Assert(popped, []int{4, 5})
		t.Assert(array.Slice(), []int{1, 2, 3, 6})
	})
	// The array is kept after appending to the items popped from the left.
	gtest.C(t, func(t *gtest.T) {
		array := garray.NewTArrayFrom([]int{1, 2, 3, 4, 5})
		popped := array.PopLefts(2)
		popped = append(popped, 99)
		t.Assert(popped, []int{1, 2, 99})
		t.Assert(array.Slice(), []int{3, 4, 5})
	})
	// All items are popped.
	gtest.C(t, func(t *gtest.T) {
		array := garray.NewTArrayFrom([]int{1, 2, 3})
		popped := array.PopLefts(3)
		array.Append(7)
		t.Assert(popped, []int{1, 2, 3})
		t.Assert(array.Slice(), []int{7})

		array = garray.NewTArrayFrom([]int{1, 2, 3})
		popped = array.PopRights(10)
		array.Append(7)
		t.Assert(popped, []int{1, 2, 3})
		t.Assert(array.Slice(), []int{7})
	})
}

func TestTArray_Range(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		value1 := []any{0, 1, 2, 3, 4, 5, 6}
		array1 := garray.NewTArrayFrom(value1)
		array2 := garray.NewTArrayFrom(value1, true)
		t.Assert(array1.Range(0, 1), []any{0})
		t.Assert(array1.Range(1, 2), []any{1})
		t.Assert(array1.Range(0, 2), []any{0, 1})
		t.Assert(array1.Range(-1, 10), value1)
		t.Assert(array1.Range(10, 2), nil)
		t.Assert(array2.Range(1, 3), []any{1, 2})
	})
}

func TestTArray_Merge(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		func1 := func(v1, v2 any) int {
			if gconv.Int(v1) < gconv.Int(v2) {
				return 0
			}
			return 1
		}

		i1 := []any{0, 1, 2, 3}
		i2 := []any{4, 5, 6, 7}
		array1 := garray.NewTArrayFrom(i1)
		array2 := garray.NewTArrayFrom(i2)
		t.Assert(array1.Merge(array2).Slice(), []any{0, 1, 2, 3, 4, 5, 6, 7})

		// s1 := []string{"a", "b", "c", "d"}
		s2 := []string{"e", "f"}
		i3 := garray.NewIntArrayFrom([]int{1, 2, 3})
		i4 := garray.NewTArrayFrom([]any{3})
		s3 := garray.NewStrArrayFrom([]string{"g", "h"})
		s4 := garray.NewSortedArrayFrom([]any{4, 5}, func1)
		s5 := garray.NewSortedStrArrayFrom(s2)
		s6 := garray.NewSortedIntArrayFrom([]int{1, 2, 3})
		a1 := garray.NewTArrayFrom(i1)

		t.Assert(a1.Merge(s2).Len(), 6)
		t.Assert(a1.Merge(i3).Len(), 9)
		t.Assert(a1.Merge(i4).Len(), 10)
		t.Assert(a1.Merge(s3).Len(), 12)
		t.Assert(a1.Merge(s4).Len(), 14)
		t.Assert(a1.Merge(s5).Len(), 16)
		t.Assert(a1.Merge(s6).Len(), 19)
	})
}

func TestTArray_Fill(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		a1 := []any{0}
		a2 := []any{0}
		array1 := garray.NewTArrayFrom(a1)
		array2 := garray.NewTArrayFrom(a2, true)

		t.Assert(array1.Fill(1, 2, 100), nil)
		t.Assert(array1.Slice(), []any{0, 100, 100})

		t.Assert(array2.Fill(0, 2, 100), nil)
		t.Assert(array2.Slice(), []any{100, 100})

		t.AssertNE(array2.Fill(-1, 2, 100), nil)
		t.Assert(array2.Slice(), []any{100, 100})
	})
}

func TestTArray_Chunk(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		a1 := []any{1, 2, 3, 4, 5}
		array1 := garray.NewTArrayFrom(a1)
		chunks := array1.Chunk(2)
		t.Assert(len(chunks), 3)
		t.Assert(chunks[0], []any{1, 2})
		t.Assert(chunks[1], []any{3, 4})
		t.Assert(chunks[2], []any{5})
		t.Assert(array1.Chunk(0), nil)
	})
	gtest.C(t, func(t *gtest.T) {
		a1 := []any{1, 2, 3, 4, 5}
		array1 := garray.NewTArrayFrom(a1)
		chunks := array1.Chunk(3)
		t.Assert(len(chunks), 2)
		t.Assert(chunks[0], []any{1, 2, 3})
		t.Assert(chunks[1], []any{4, 5})
		t.Assert(array1.Chunk(0), nil)
	})
	gtest.C(t, func(t *gtest.T) {
		a1 := []any{1, 2, 3, 4, 5, 6}
		array1 := garray.NewTArrayFrom(a1)
		chunks := array1.Chunk(2)
		t.Assert(len(chunks), 3)
		t.Assert(chunks[0], []any{1, 2})
		t.Assert(chunks[1], []any{3, 4})
		t.Assert(chunks[2], []any{5, 6})
		t.Assert(array1.Chunk(0), nil)
	})
	gtest.C(t, func(t *gtest.T) {
		a1 := []any{1, 2, 3, 4, 5, 6}
		array1 := garray.NewTArrayFrom(a1)
		chunks := array1.Chunk(3)
		t.Assert(len(chunks), 2)
		t.Assert(chunks[0], []any{1, 2, 3})
		t.Assert(chunks[1], []any{4, 5, 6})
		t.Assert(array1.Chunk(0), nil)
	})
}

func TestTArray_Pad(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		a1 := []any{0}
		array1 := garray.NewTArrayFrom(a1)
		t.Assert(array1.Pad(3, 1).Slice(), []any{0, 1, 1})
		t.Assert(array1.Pad(-4, 1).Slice(), []any{1, 0, 1, 1})
		t.Assert(array1.Pad(3, 1).Slice(), []any{1, 0, 1, 1})
	})
}

func TestTArray_SubSlice(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		a1 := []any{0, 1, 2, 3, 4, 5, 6}
		array1 := garray.NewTArrayFrom(a1)
		array2 := garray.NewTArrayFrom(a1, true)
		t.Assert(array1.SubSlice(0, 2), []any{0, 1})
		t.Assert(array1.SubSlice(2, 2), []any{2, 3})
		t.Assert(array1.SubSlice(5, 8), []any{5, 6})
		t.Assert(array1.SubSlice(9, 1), nil)
		t.Assert(array1.SubSlice(-2, 2), []any{5, 6})
		t.Assert(array1.SubSlice(-9, 2), nil)
		t.Assert(array1.SubSlice(1, -2), nil)
		t.Assert(array2.SubSlice(0, 2), []any{0, 1})
	})
}

func TestTArray_Rand(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		a1 := []any{0, 1, 2, 3, 4, 5, 6}
		array1 := garray.NewTArrayFrom(a1)
		t.Assert(len(array1.Rands(2)), 2)
		t.Assert(len(array1.Rands(10)), 10)
		t.AssertIN(array1.Rands(1)[0], a1)
	})

	gtest.C(t, func(t *gtest.T) {
		s1 := []any{"a", "b", "c", "d"}
		a1 := garray.NewTArrayFrom(s1)
		i1, ok := a1.Rand()
		t.Assert(ok, true)
		t.Assert(a1.Contains(i1), true)
		t.Assert(a1.Len(), 4)
	})

	gtest.C(t, func(t *gtest.T) {
		a1 := []any{}
		array1 := garray.NewTArrayFrom(a1)
		rand, found := array1.Rand()
		t.AssertNil(rand)
		t.Assert(found, false)
	})

	gtest.C(t, func(t *gtest.T) {
		a1 := []any{}
		array1 := garray.NewTArrayFrom(a1)
		rand := array1.Rands(1)
		t.AssertNil(rand)
	})
}

func TestTArray_Shuffle(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		a1 := []any{0, 1, 2, 3, 4, 5, 6}
		array1 := garray.NewTArrayFrom(a1)
		t.Assert(array1.Shuffle().Len(), 7)
	})
}

func TestTArray_Reverse(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		a1 := []any{0, 1, 2, 3, 4, 5, 6}
		array1 := garray.NewTArrayFrom(a1)
		t.Assert(array1.Reverse().Slice(), []any{6, 5, 4, 3, 2, 1, 0})
	})
}

func TestTArray_Join(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		a1 := []any{0, 1, 2, 3, 4, 5, 6}
		array1 := garray.NewTArrayFrom(a1)
		t.Assert(array1.Join("."), `0.1.2.3.4.5.6`)
	})

	gtest.C(t, func(t *gtest.T) {
		a1 := []any{0, 1, `"a"`, `\a`}
		array1 := garray.NewTArrayFrom(a1)
		t.Assert(array1.Join("."), `0.1."a".\a`)
	})

	gtest.C(t, func(t *gtest.T) {
		a1 := []any{}
		array1 := garray.NewTArrayFrom(a1)
		t.Assert(len(array1.Join(".")), 0)
	})
}

func TestTArray_String(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		a1 := []any{0, 1, 2, 3, 4, 5, 6}
		array1 := garray.NewTArrayFrom(a1)
		t.Assert(array1.String(), `[0,1,2,3,4,5,6]`)
		array1 = nil
		t.Assert(array1.String(), "")
	})
}

func TestTArray_Replace(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		a1 := []any{0, 1, 2, 3, 4, 5, 6}
		a2 := []any{"a", "b", "c"}
		a3 := []any{"m", "n", "p", "z", "x", "y", "d", "u"}
		array1 := garray.NewTArrayFrom(a1)
		array2 := array1.Replace(a2)
		t.Assert(array2.Len(), 7)
		t.Assert(array2.Contains("b"), true)
		t.Assert(array2.Contains(4), true)
		t.Assert(array2.Contains("v"), false)
		array3 := array1.Replace(a3)
		t.Assert(array3.Len(), 7)
		t.Assert(array3.Contains(4), false)
		t.Assert(array3.Contains("p"), true)
		t.Assert(array3.Contains("u"), false)
	})
}

func TestTArray_SetArray(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		a1 := []any{0, 1, 2, 3, 4, 5, 6}
		a2 := []any{"a", "b", "c"}

		array1 := garray.NewTArrayFrom(a1)
		array1 = array1.SetArray(a2)
		t.Assert(array1.Len(), 3)
		t.Assert(array1.Contains("b"), true)
		t.Assert(array1.Contains("5"), false)
	})
}

func TestTArray_Sum(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		a1 := []any{0, 1, 2, 3}
		a2 := []any{"a", "b", "c"}
		a3 := []any{"a", "1", "2"}

		array1 := garray.NewTArrayFrom(a1)
		array2 := garray.NewTArrayFrom(a2)
		array3 := garray.NewTArrayFrom(a3)

		t.Assert(array1.Sum(), 6)
		t.Assert(array2.Sum(), 0)
		t.Assert(array3.Sum(), 3)

	})
}

func TestTArray_Clone(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		a1 := []any{0, 1, 2, 3}
		array1 := garray.NewTArrayFrom(a1)
		array2 := array1.Clone()

		t.Assert(array1.Len(), 4)
		t.Assert(array2.Sum(), 6)
		t.AssertEQ(array1, array2)

	})
	gtest.C(t, func(t *gtest.T) {
		// A nil underlying slice clones to a non-nil empty slice.
		array := garray.NewTArrayFrom[any](nil).Clone()
		t.Assert(array.Len(), 0)
		t.AssertNE(array.Slice(), nil)
	})
}

func TestTArray_CountValues(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		a1 := []any{"a", "b", "c", "d", "e", "d"}
		array1 := garray.NewTArrayFrom(a1)
		array2 := array1.CountValues()
		t.Assert(len(array2), 5)
		t.Assert(array2["b"], 1)
		t.Assert(array2["d"], 2)
	})
}

func TestTArray_LockFunc(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		s1 := []any{"a", "b", "c", "d"}
		a1 := garray.NewTArrayFrom(s1, true)

		ch1 := make(chan int64, 3)
		ch2 := make(chan int64, 3)
		// go1
		go a1.LockFunc(func(n1 []any) { // 读写锁
			time.Sleep(2 * time.Second) // 暂停2秒
			n1[2] = "g"
			ch2 <- gconv.Int64(time.Now().UnixNano() / 1000 / 1000)
		})

		// go2
		go func() {
			time.Sleep(100 * time.Millisecond) // 故意暂停0.01秒,等go1执行锁后，再开始执行.
			ch1 <- gconv.Int64(time.Now().UnixNano() / 1000 / 1000)
			a1.Len()
			ch1 <- gconv.Int64(time.Now().UnixNano() / 1000 / 1000)
		}()

		t1 := <-ch1
		t2 := <-ch1
		<-ch2 // 等待go1完成

		// 防止ci抖动,以豪秒为单位
		t.AssertGT(t2-t1, 20) // go1加的读写互斥锁，所go2读的时候被阻塞。
		t.Assert(a1.Contains("g"), true)
	})
}

func TestTArray_RLockFunc(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		s1 := []any{"a", "b", "c", "d"}
		a1 := garray.NewTArrayFrom(s1, true)

		ch1 := make(chan int64, 3)
		ch2 := make(chan int64, 1)
		// go1
		go a1.RLockFunc(func(n1 []any) { // read lock
			time.Sleep(2 * time.Second) // sleep 2 s
			n1[2] = "g"
			ch2 <- gconv.Int64(time.Now().UnixNano() / 1000 / 1000)
		})

		// go2
		go func() {
			time.Sleep(100 * time.Millisecond) // wait go1 do line lock for 0.01s. Then do.
			ch1 <- gconv.Int64(time.Now().UnixNano() / 1000 / 1000)
			a1.Len()
			ch1 <- gconv.Int64(time.Now().UnixNano() / 1000 / 1000)
		}()

		t1 := <-ch1
		t2 := <-ch1
		<-ch2 // wait for go1 done.

		//  Prevent CI jitter, in milliseconds.
		t.AssertLT(t2-t1, 20) // Go1 acquired a read lock, so when Go2 reads, it is not blocked.
		t.Assert(a1.Contains("g"), true)
	})
}

func TestTArray_Json(t *testing.T) {
	// pointer
	gtest.C(t, func(t *gtest.T) {
		s1 := []any{"a", "b", "d", "c"}
		a1 := garray.NewTArrayFrom(s1)
		b1, err1 := json.Marshal(a1)
		b2, err2 := json.Marshal(s1)
		t.Assert(b1, b2)
		t.Assert(err1, err2)

		a2 := garray.New()
		err2 = json.UnmarshalUseNumber(b2, &a2)
		t.Assert(err2, nil)
		t.Assert(a2.Slice(), s1)

		var a3 garray.Array
		err := json.UnmarshalUseNumber(b2, &a3)
		t.AssertNil(err)
		t.Assert(a3.Slice(), s1)
	})
	// value.
	gtest.C(t, func(t *gtest.T) {
		s1 := []any{"a", "b", "d", "c"}
		a1 := *garray.NewTArrayFrom(s1)
		b1, err1 := json.Marshal(a1)
		b2, err2 := json.Marshal(s1)
		t.Assert(b1, b2)
		t.Assert(err1, err2)

		a2 := garray.New()
		err2 = json.UnmarshalUseNumber(b2, &a2)
		t.Assert(err2, nil)
		t.Assert(a2.Slice(), s1)

		var a3 garray.Array
		err := json.UnmarshalUseNumber(b2, &a3)
		t.AssertNil(err)
		t.Assert(a3.Slice(), s1)
	})
	// pointer
	gtest.C(t, func(t *gtest.T) {
		type User struct {
			Name   string
			Scores *garray.Array
		}
		data := g.Map{
			"Name":   "john",
			"Scores": []int{99, 100, 98},
		}
		b, err := json.Marshal(data)
		t.AssertNil(err)

		user := new(User)
		err = json.UnmarshalUseNumber(b, user)
		t.AssertNil(err)
		t.Assert(user.Name, data["Name"])
		t.Assert(user.Scores, data["Scores"])
	})
	// value
	gtest.C(t, func(t *gtest.T) {
		type User struct {
			Name   string
			Scores garray.Array
		}
		data := g.Map{
			"Name":   "john",
			"Scores": []int{99, 100, 98},
		}
		b, err := json.Marshal(data)
		t.AssertNil(err)

		user := new(User)
		err = json.UnmarshalUseNumber(b, user)
		t.AssertNil(err)
		t.Assert(user.Name, data["Name"])
		t.Assert(user.Scores, data["Scores"])
	})
}

func TestTArray_Iterator(t *testing.T) {
	slice := g.Slice{"a", "b", "d", "c"}
	array := garray.NewTArrayFrom(slice)
	gtest.C(t, func(t *gtest.T) {
		array.Iterator(func(k int, v any) bool {
			t.Assert(v, slice[k])
			return true
		})
	})
	gtest.C(t, func(t *gtest.T) {
		array.IteratorAsc(func(k int, v any) bool {
			t.Assert(v, slice[k])
			return true
		})
	})
	gtest.C(t, func(t *gtest.T) {
		array.IteratorDesc(func(k int, v any) bool {
			t.Assert(v, slice[k])
			return true
		})
	})
	gtest.C(t, func(t *gtest.T) {
		index := 0
		array.Iterator(func(k int, v any) bool {
			index++
			return false
		})
		t.Assert(index, 1)
	})
	gtest.C(t, func(t *gtest.T) {
		index := 0
		array.IteratorAsc(func(k int, v any) bool {
			index++
			return false
		})
		t.Assert(index, 1)
	})
	gtest.C(t, func(t *gtest.T) {
		index := 0
		array.IteratorDesc(func(k int, v any) bool {
			index++
			return false
		})
		t.Assert(index, 1)
	})
}

func TestTArray_RemoveValue(t *testing.T) {
	slice := g.Slice{"a", "b", "d", "c"}
	array := garray.NewTArrayFrom(slice)
	gtest.C(t, func(t *gtest.T) {
		t.Assert(array.RemoveValue("e"), false)
		t.Assert(array.RemoveValue("b"), true)
		t.Assert(array.RemoveValue("a"), true)
		t.Assert(array.RemoveValue("c"), true)
		t.Assert(array.RemoveValue("f"), false)
	})
}

func TestTArray_RemoveValues(t *testing.T) {
	slice := g.SliceStr{"a", "b", "d", "c"}
	array := garray.NewTArrayFrom(slice)
	gtest.C(t, func(t *gtest.T) {
		array.RemoveValues("a", "b", "c")
		t.Assert(array.Slice(), g.Slice{"d"})
	})
}

func TestTArray_UnmarshalValue(t *testing.T) {
	type V struct {
		Name  string
		Array *garray.Array
	}
	// JSON
	gtest.C(t, func(t *gtest.T) {
		var v *V
		err := gconv.Struct(g.Map{
			"name":  "john",
			"array": []byte(`[1,2,3]`),
		}, &v)
		t.AssertNil(err)
		t.Assert(v.Name, "john")
		t.Assert(v.Array.Slice(), g.Slice{1, 2, 3})
	})
	// Map
	gtest.C(t, func(t *gtest.T) {
		var v *V
		err := gconv.Struct(g.Map{
			"name":  "john",
			"array": g.Slice{1, 2, 3},
		}, &v)
		t.AssertNil(err)
		t.Assert(v.Name, "john")
		t.Assert(v.Array.Slice(), g.Slice{1, 2, 3})
	})
}

func TestTArray_FilterNil(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		values := g.Slice{0, 1, 2, 3, 4, "", g.Slice{}}
		array := garray.NewTArrayFromCopy(values)
		t.Assert(array.FilterNil().Slice(), values)
	})
	gtest.C(t, func(t *gtest.T) {
		array := garray.NewTArrayFromCopy(g.Slice{nil, 1, 2, 3, 4, nil})
		t.Assert(array.FilterNil(), g.Slice{1, 2, 3, 4})
	})
}

func TestTArray_Filter(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		values := g.Slice{0, 1, 2, 3, 4, "", g.Slice{}}
		array := garray.NewTArrayFromCopy(values)
		t.Assert(array.Filter(func(index int, value any) bool {
			return empty.IsNil(value)
		}).Slice(), values)
	})
	gtest.C(t, func(t *gtest.T) {
		array := garray.NewTArrayFromCopy(g.Slice{nil, 1, 2, 3, 4, nil})
		t.Assert(array.Filter(func(index int, value any) bool {
			return empty.IsNil(value)
		}), g.Slice{1, 2, 3, 4})
	})
	gtest.C(t, func(t *gtest.T) {
		array := garray.NewTArrayFrom(g.Slice{0, 1, 2, 3, 4, "", g.Slice{}})

		t.Assert(array.Filter(func(index int, value any) bool {
			return empty.IsEmpty(value)
		}), g.Slice{1, 2, 3, 4})
	})
	gtest.C(t, func(t *gtest.T) {
		array := garray.NewTArrayFrom(g.Slice{1, 2, 3, 4})

		t.Assert(array.Filter(func(index int, value any) bool {
			return empty.IsEmpty(value)
		}), g.Slice{1, 2, 3, 4})
	})
}

func TestTArray_FilterEmpty(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		array := garray.NewTArrayFrom(g.Slice{0, 1, 2, 3, 4, "", g.Slice{}})
		t.Assert(array.FilterEmpty(), g.Slice{1, 2, 3, 4})
	})
	gtest.C(t, func(t *gtest.T) {
		array := garray.NewTArrayFrom(g.Slice{1, 2, 3, 4})
		t.Assert(array.FilterEmpty(), g.Slice{1, 2, 3, 4})
	})
}

func TestTArray_Walk(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		array := garray.NewTArrayFrom(g.Slice{"1", "2"})
		t.Assert(array.Walk(func(value any) any {
			return "key-" + gconv.String(value)
		}), g.Slice{"key-1", "key-2"})
	})
}

func Test_TArray_DeepCopy_Nil(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		array := garray.NewTArrayFrom([]any{1, nil, "a"})
		t.Assert(array.DeepCopy().(*garray.TArray[any]).Slice(), array.Slice())
	})
	gtest.C(t, func(t *gtest.T) {
		array := garray.NewArrayFrom([]any{1, nil, "a"})
		t.Assert(array.DeepCopy().(*garray.Array).Slice(), array.Slice())
	})
	// The DeepCopy function of nil *gtime.Time returns an untyped nil.
	gtest.C(t, func(t *gtest.T) {
		array := garray.NewTArrayFrom([]*gtime.Time{nil})
		copied := array.DeepCopy().(*garray.TArray[*gtime.Time]).Slice()
		t.Assert(len(copied), 1)
		t.Assert(copied[0] == nil, true)
	})
}

// deepCopyMismatch is a type whose DeepCopy function returns a value of another type.
type deepCopyMismatch struct{}

func (deepCopyMismatch) DeepCopy() any {
	return 1
}

func Test_TArray_DeepCopy_TypeMismatch(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		defer func() {
			t.AssertNE(recover(), nil)
		}()
		garray.NewTArrayFrom([]deepCopyMismatch{{}}).DeepCopy()
	})
}
