// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gcache_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/gogf/gf/v2/container/gtype"
	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/gcache"
	"github.com/gogf/gf/v2/test/gtest"
)

// https://github.com/gogf/gf/issues/4145
func Test_Issue4145(t *testing.T) {
	// The function of GetOrSetFuncLock can read and fill other keys of the same cache.
	gtest.C(t, func(t *gtest.T) {
		var (
			cache = gcache.New()
			done  = make(chan struct{})
			v     *gvar.Var
			err   error
		)
		go func() {
			defer close(done)
			v, err = cache.GetOrSetFuncLock(ctx, "outer", func(ctx context.Context) (any, error) {
				if _, err := cache.Get(ctx, "missing"); err != nil {
					return nil, err
				}
				inner, err := cache.GetOrSetFuncLock(ctx, "inner", func(ctx context.Context) (any, error) {
					return 1, nil
				}, 0)
				if err != nil {
					return nil, err
				}
				return inner.Int() + 1, nil
			}, 0)
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("nested GetOrSetFuncLock call for another key did not return")
		}
		t.AssertNil(err)
		t.Assert(v, 2)
		inner, err := cache.Get(ctx, "inner")
		t.AssertNil(err)
		t.Assert(inner, 1)
		outer, err := cache.Get(ctx, "outer")
		t.AssertNil(err)
		t.Assert(outer, 2)
	})
	// The function still runs only once for concurrent calls on the same key.
	gtest.C(t, func(t *gtest.T) {
		var (
			cache   = gcache.New()
			calls   = gtype.NewInt()
			results = make([]string, 50)
			wg      sync.WaitGroup
		)
		for i := range results {
			wg.Go(func() {
				v, err := cache.GetOrSetFuncLock(ctx, "key", func(ctx context.Context) (any, error) {
					calls.Add(1)
					time.Sleep(10 * time.Millisecond)
					return "value", nil
				}, 0)
				if err != nil {
					results[i] = err.Error()
					return
				}
				results[i] = v.String()
			})
		}
		wg.Wait()
		t.Assert(calls.Val(), 1)
		for _, result := range results {
			t.Assert(result, "value")
		}
	})
	// A value set while the function runs is kept and returned.
	gtest.C(t, func(t *gtest.T) {
		var (
			cache = gcache.New()
			done  = make(chan struct{})
			v     *gvar.Var
			err   error
		)
		go func() {
			defer close(done)
			v, err = cache.GetOrSetFuncLock(ctx, "key", func(ctx context.Context) (any, error) {
				if err := cache.Set(ctx, "key", "set", 0); err != nil {
					return nil, err
				}
				return "func", nil
			}, 0)
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("Set inside the function of GetOrSetFuncLock did not return")
		}
		t.AssertNil(err)
		t.Assert(v, "set")
		v, err = cache.Get(ctx, "key")
		t.AssertNil(err)
		t.Assert(v, "set")
	})
}

// https://github.com/gogf/gf/issues/4145
func Test_Issue4145_SetIfNotExistFuncLock(t *testing.T) {
	// The function can set another key of the same cache.
	gtest.C(t, func(t *gtest.T) {
		var (
			cache = gcache.New()
			done  = make(chan struct{})
			ok    bool
			err   error
		)
		go func() {
			defer close(done)
			ok, err = cache.SetIfNotExistFuncLock(ctx, "outer", func(ctx context.Context) (any, error) {
				innerOk, err := cache.SetIfNotExistFuncLock(ctx, "inner", func(ctx context.Context) (any, error) {
					return 1, nil
				}, 0)
				if err != nil {
					return nil, err
				}
				return innerOk, nil
			}, 0)
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("nested SetIfNotExistFuncLock call for another key did not return")
		}
		t.AssertNil(err)
		t.Assert(ok, true)
		inner, err := cache.Get(ctx, "inner")
		t.AssertNil(err)
		t.Assert(inner, 1)
		outer, err := cache.Get(ctx, "outer")
		t.AssertNil(err)
		t.Assert(outer, true)
	})
	// Of concurrent calls on the same key, only the one that stores the key returns true.
	gtest.C(t, func(t *gtest.T) {
		var (
			cache = gcache.New()
			calls = gtype.NewInt()
			wins  = gtype.NewInt()
			errs  = gtype.NewInt()
			wg    sync.WaitGroup
		)
		for range 50 {
			wg.Go(func() {
				ok, err := cache.SetIfNotExistFuncLock(ctx, "key", func(ctx context.Context) (any, error) {
					calls.Add(1)
					time.Sleep(10 * time.Millisecond)
					return "value", nil
				}, 0)
				if err != nil {
					errs.Add(1)
				}
				if ok {
					wins.Add(1)
				}
			})
		}
		wg.Wait()
		t.Assert(errs.Val(), 0)
		t.Assert(calls.Val(), 1)
		t.Assert(wins.Val(), 1)
		v, err := cache.Get(ctx, "key")
		t.AssertNil(err)
		t.Assert(v, "value")
	})
	// A value set while the function runs is kept, and the call returns false.
	gtest.C(t, func(t *gtest.T) {
		cache := gcache.New()
		ok, err := cache.SetIfNotExistFuncLock(ctx, "key", func(ctx context.Context) (any, error) {
			if err := cache.Set(ctx, "key", "set", 0); err != nil {
				return nil, err
			}
			return "func", nil
		}, 0)
		t.AssertNil(err)
		t.Assert(ok, false)
		v, err := cache.Get(ctx, "key")
		t.AssertNil(err)
		t.Assert(v, "set")
	})
	// A function that returns nil stores nothing, and the call returns false.
	gtest.C(t, func(t *gtest.T) {
		cache := gcache.New()
		ok, err := cache.SetIfNotExistFuncLock(ctx, "key", func(ctx context.Context) (any, error) {
			return nil, nil
		}, 0)
		t.AssertNil(err)
		t.Assert(ok, false)
		contains, err := cache.Contains(ctx, "key")
		t.AssertNil(err)
		t.Assert(contains, false)
	})
}

// https://github.com/gogf/gf/issues/4145
func Test_Issue4145_SetIfNotExist(t *testing.T) {
	// Of concurrent calls on the same key, only the one that stores the key returns true.
	gtest.C(t, func(t *gtest.T) {
		for range 100 {
			var (
				cache  = gcache.New()
				start  = make(chan struct{})
				wins   = gtype.NewInt()
				winner = gtype.NewInt(-1)
				errs   = gtype.NewInt()
				wg     sync.WaitGroup
			)
			for i := range 50 {
				wg.Go(func() {
					<-start
					ok, err := cache.SetIfNotExist(ctx, "key", i, 0)
					if err != nil {
						errs.Add(1)
					}
					if ok {
						wins.Add(1)
						winner.Set(i)
					}
				})
			}
			close(start)
			wg.Wait()
			t.Assert(errs.Val(), 0)
			t.Assert(wins.Val(), 1)
			v, err := cache.Get(ctx, "key")
			t.AssertNil(err)
			t.Assert(v, winner.Val())
		}
	})
}

// https://github.com/gogf/gf/issues/4145
func Test_Issue4145_FuncLockReleasesKey(t *testing.T) {
	// The lock of a key is released when the function returns an error or panics,
	// so a following call for the same key runs its function.
	gtest.C(t, func(t *gtest.T) {
		var (
			cache     = gcache.New()
			done      = make(chan struct{})
			getErr    error
			setOk     bool
			setErr    error
			recovered any
			v         *gvar.Var
			err       error
		)
		go func() {
			defer close(done)
			_, getErr = cache.GetOrSetFuncLock(ctx, "key", func(ctx context.Context) (any, error) {
				return nil, gerror.New("error")
			}, 0)
			setOk, setErr = cache.SetIfNotExistFuncLock(ctx, "key", func(ctx context.Context) (any, error) {
				return nil, gerror.New("error")
			}, 0)
			func() {
				defer func() {
					recovered = recover()
				}()
				v, err = cache.GetOrSetFuncLock(ctx, "key", func(ctx context.Context) (any, error) {
					panic("panic")
				}, 0)
			}()
			v, err = cache.GetOrSetFuncLock(ctx, "key", func(ctx context.Context) (any, error) {
				return "value", nil
			}, 0)
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("a call for the key after an error or a panic of its function did not return")
		}
		t.AssertNE(getErr, nil)
		t.AssertNE(setErr, nil)
		t.Assert(setOk, false)
		t.AssertNE(recovered, nil)
		t.AssertNil(err)
		t.Assert(v, "value")
		ok, err := cache.SetIfNotExistFuncLock(ctx, "key", func(ctx context.Context) (any, error) {
			return "other", nil
		}, 0)
		t.AssertNil(err)
		t.Assert(ok, false)
	})
}

// https://github.com/gogf/gf/issues/4145
func Test_Issue4145_FuncLockExpire(t *testing.T) {
	// The expiration starts when the item is stored, not before the function runs.
	gtest.C(t, func(t *gtest.T) {
		var (
			cache    = gcache.New()
			duration = time.Second
			slow     = func(ctx context.Context) (any, error) {
				time.Sleep(duration + 200*time.Millisecond)
				return "value", nil
			}
		)
		v, err := cache.GetOrSetFuncLock(ctx, "get", slow, duration)
		t.AssertNil(err)
		t.Assert(v, "value")
		v, err = cache.Get(ctx, "get")
		t.AssertNil(err)
		t.Assert(v, "value")

		ok, err := cache.SetIfNotExistFuncLock(ctx, "set", slow, duration)
		t.AssertNil(err)
		t.Assert(ok, true)
		v, err = cache.Get(ctx, "set")
		t.AssertNil(err)
		t.Assert(v, "value")
	})
}
