// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gcache

import (
	"context"
	"testing"
	"time"

	"github.com/gogf/gf/v2/container/glist"
	"github.com/gogf/gf/v2/container/gtype"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/test/gtest"
)

// newAdapterMemoryWithoutTimer creates a memory adapter that is not cleaned up in background,
// so that the tests decide when the cleanup runs.
func newAdapterMemoryWithoutTimer() *AdapterMemory {
	return &AdapterMemory{
		data:        newMemoryData(),
		expireTimes: newMemoryExpireTimes(),
		expireSets:  newMemoryExpireSets(),
		eventList:   glist.NewT[*adapterMemoryEvent](true),
		closed:      gtype.NewBool(),
	}
}

// The cleanup runs after the item of an expired key is written again,
// but before the new expiration is pushed to the event list.
func TestAdapterMemory_Cleanup_KeepsRewrittenKey(t *testing.T) {
	ctx := context.Background()
	// It does not expire.
	gtest.C(t, func(t *gtest.T) {
		c := newAdapterMemoryWithoutTimer()
		t.AssertNil(c.Set(ctx, "k", "old", -2*time.Second))
		c.data.Set("k", memoryDataItem{v: "new", e: defaultMaxExpire})
		c.syncEventAndClearExpired(ctx)

		v, err := c.Get(ctx, "k")
		t.AssertNil(err)
		t.Assert(v, "new")
	})
	// It expires later, so it should be cleaned up later.
	gtest.C(t, func(t *gtest.T) {
		var (
			c      = newAdapterMemoryWithoutTimer()
			expire = gtime.TimestampMilli() + time.Hour.Milliseconds()
		)
		t.AssertNil(c.Set(ctx, "k", "old", -2*time.Second))
		c.data.Set("k", memoryDataItem{v: "new", e: expire})
		c.syncEventAndClearExpired(ctx)
		c.syncEventAndClearExpired(ctx)

		v, err := c.Get(ctx, "k")
		t.AssertNil(err)
		t.Assert(v, "new")
		t.Assert(c.expireTimes.Get("k"), c.makeExpireKey(expire))
		t.Assert(c.expireSets.Get(c.makeExpireKey(expire)).Contains("k"), true)
	})
}

// The cleanup does not change the LRU for a key that it keeps.
func TestAdapterMemory_Cleanup_KeepsLruOrder(t *testing.T) {
	ctx := context.Background()
	// The kept key is still the least recently used one.
	gtest.C(t, func(t *gtest.T) {
		c := newAdapterMemoryWithoutTimer()
		c.lru = newMemoryLru(2)
		t.AssertNil(c.Set(ctx, "k", "old", -2*time.Second))
		c.data.Set("k", memoryDataItem{v: "new", e: defaultMaxExpire})
		t.AssertNil(c.Set(ctx, "b", 1, 0))
		c.syncEventAndClearExpired(ctx)
		t.AssertNil(c.Set(ctx, "a", 2, 0))

		keys, err := c.Keys(ctx)
		t.AssertNil(err)
		t.Assert(len(keys), 2)
		t.AssertIN("a", keys)
		t.AssertIN("b", keys)
	})
	// The kept key has already been replaced by another one in the LRU, its data is not deleted yet.
	gtest.C(t, func(t *gtest.T) {
		c := newAdapterMemoryWithoutTimer()
		c.lru = newMemoryLru(1)
		c.data.Set("k", memoryDataItem{v: "new", e: defaultMaxExpire})
		t.AssertNil(c.Set(ctx, "b", 1, 0))
		c.deleteExpiredKey("k")

		exist, err := c.Contains(ctx, "b")
		t.AssertNil(err)
		t.Assert(exist, true)
		t.Assert(c.lru.data.Contains("b"), true)
		t.Assert(c.lru.data.Contains("k"), false)
	})
}

// The expiration of a kept key does not override a later change of it.
func TestAdapterMemory_Cleanup_LaterChangeTakesPrecedence(t *testing.T) {
	ctx := context.Background()
	gtest.C(t, func(t *gtest.T) {
		var (
			c      = newAdapterMemoryWithoutTimer()
			expire = gtime.TimestampMilli() - 2000
		)
		c.data.Set("k", memoryDataItem{v: "new", e: defaultMaxExpire})
		// The event of a change that is made while the cleanup handles the key.
		c.eventList.PushBack(&adapterMemoryEvent{k: "k", e: expire})
		c.deleteExpiredKey("k")
		c.data.Set("k", memoryDataItem{v: "short", e: expire})
		c.syncEventAndClearExpired(ctx)

		_, exist := c.data.Get("k")
		t.Assert(exist, false)
		t.Assert(c.expireTimes.Get("k"), 0)
	})
}

// The keys that are really expired are deleted from all internal data.
func TestAdapterMemory_Cleanup_DeletesExpiredKey(t *testing.T) {
	ctx := context.Background()
	gtest.C(t, func(t *gtest.T) {
		c := newAdapterMemoryWithoutTimer()
		c.lru = newMemoryLru(2)
		t.AssertNil(c.Set(ctx, "k", "old", -2*time.Second))
		c.syncEventAndClearExpired(ctx)

		_, exist := c.data.Get("k")
		t.Assert(exist, false)
		t.Assert(c.expireTimes.Get("k"), 0)
		t.Assert(c.lru.data.Contains("k"), false)
		t.Assert(c.eventList.Len(), 0)
	})
}
