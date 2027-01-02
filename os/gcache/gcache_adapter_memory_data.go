// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gcache

import (
	"context"
	"sync"
	"time"

	"github.com/gogf/gf/v2/os/gtime"
)

type memoryData struct {
	mu       sync.RWMutex             // dataMu ensures the concurrent safety of underlying data map.
	data     map[any]memoryDataItem   // data is the underlying cache data which is stored in a hash table.
	keyMu    sync.Mutex               // keyMu ensures the concurrent safety of keyLocks.
	keyLocks map[any]*memoryKeyLocker // keyLocks holds the lockers of keys whose value functions are running.
}

// memoryDataItem holds the internal cache item data.
type memoryDataItem struct {
	v any   // Value.
	e int64 // Expire timestamp in milliseconds.
}

// memoryKeyLocker serializes the value functions of SetWithLock for one key.
type memoryKeyLocker struct {
	mu   sync.Mutex
	refs int // refs is the number of callers holding or waiting for mu.
}

func newMemoryData() *memoryData {
	return &memoryData{
		data:     make(map[any]memoryDataItem),
		keyLocks: make(map[any]*memoryKeyLocker),
	}
}

// lockKey locks `key` for running its value function and returns the function that unlocks it.
func (d *memoryData) lockKey(key any) (unlock func()) {
	d.keyMu.Lock()
	locker, ok := d.keyLocks[key]
	if !ok {
		locker = &memoryKeyLocker{}
		d.keyLocks[key] = locker
	}
	locker.refs++
	d.keyMu.Unlock()

	locker.mu.Lock()
	return func() {
		locker.mu.Unlock()
		d.keyMu.Lock()
		locker.refs--
		if locker.refs == 0 {
			delete(d.keyLocks, key)
		}
		d.keyMu.Unlock()
	}
}

// Update updates the value of `key` without changing its expiration and returns the old value.
// The returned value `exist` is false if the `key` does not exist in the cache.
//
// It deletes the `key` if given `value` is nil.
// It does nothing if `key` does not exist in the cache.
func (d *memoryData) Update(key any, value any) (oldValue any, exist bool, err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if item, ok := d.data[key]; ok {
		d.data[key] = memoryDataItem{
			v: value,
			e: item.e,
		}
		return item.v, true, nil
	}
	return nil, false, nil
}

// UpdateExpire updates the expiration of `key` and returns the old expiration duration value.
//
// It returns -1 and does nothing if the `key` does not exist in the cache.
// It deletes the `key` if `duration` < 0.
func (d *memoryData) UpdateExpire(key any, expireTime int64) (oldDuration time.Duration, err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if item, ok := d.data[key]; ok {
		d.data[key] = memoryDataItem{
			v: item.v,
			e: expireTime,
		}
		return time.Duration(item.e-gtime.TimestampMilli()) * time.Millisecond, nil
	}
	return -1, nil
}

// Remove deletes the one or more keys from cache, and returns its value.
// If multiple keys are given, it returns the value of the deleted last item.
func (d *memoryData) Remove(keys ...any) (removedKeys []any, value any, err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	removedKeys = make([]any, 0)
	for _, key := range keys {
		item, ok := d.data[key]
		if ok {
			value = item.v
			delete(d.data, key)
			removedKeys = append(removedKeys, key)
		}
	}
	return removedKeys, value, nil
}

// Data returns a copy of all key-value pairs in the cache as map type.
func (d *memoryData) Data() (map[any]any, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	var (
		data     = make(map[any]any, len(d.data))
		nowMilli = gtime.TimestampMilli()
	)
	for k, v := range d.data {
		if v.e > nowMilli {
			data[k] = v.v
		}
	}
	return data, nil
}

// Keys returns all keys in the cache as slice.
func (d *memoryData) Keys() ([]any, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	var (
		keys     = make([]any, 0, len(d.data))
		nowMilli = gtime.TimestampMilli()
	)
	for k, v := range d.data {
		if v.e > nowMilli {
			keys = append(keys, k)
		}
	}
	return keys, nil
}

// Values returns all values in the cache as slice.
func (d *memoryData) Values() ([]any, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	var (
		values   = make([]any, 0, len(d.data))
		nowMilli = gtime.TimestampMilli()
	)
	for _, v := range d.data {
		if v.e > nowMilli {
			values = append(values, v.v)
		}
	}
	return values, nil
}

// Size returns the size of the cache that not expired.
func (d *memoryData) Size() (size int, err error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	var nowMilli = gtime.TimestampMilli()
	for _, v := range d.data {
		if v.e > nowMilli {
			size++
		}
	}
	return size, nil
}

// Clear clears all data of the cache.
// Note that this function is sensitive and should be carefully used.
func (d *memoryData) Clear() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.data = make(map[any]memoryDataItem)
}

func (d *memoryData) Get(key any) (item memoryDataItem, ok bool) {
	d.mu.RLock()
	item, ok = d.data[key]
	d.mu.RUnlock()
	return
}

func (d *memoryData) Set(key any, value memoryDataItem) {
	d.mu.Lock()
	d.data[key] = value
	d.mu.Unlock()
}

// SetMap batch sets cache with key-value pairs by `data`, which is expired after `duration`.
//
// It does not expire if `duration` == 0.
// It deletes the keys of `data` if `duration` < 0 or given `value` is nil.
func (d *memoryData) SetMap(data map[any]any, expireTime int64) error {
	d.mu.Lock()
	for k, v := range data {
		d.data[k] = memoryDataItem{
			v: v,
			e: expireTime,
		}
	}
	d.mu.Unlock()
	return nil
}

// SetWithLock sets `key` with `value` if `key` does not exist or is expired.
// The returned `stored` is true if the item was written by this call, and `exists`
// is true if `key` is in the cache after the call. The expiration timestamp of the
// item is taken from `expire` when the item is written.
//
// If `value` is a function, it is called to get the value. The call holds a lock of
// `key` instead of the lock of the whole cache, so concurrent calls for the same key
// call it only once, and the function can still use other keys of the cache.
func (d *memoryData) SetWithLock(ctx context.Context, key any, value any, expire func() int64) (result any, stored, exists bool, err error) {
	f, ok := value.(Func)
	if !ok {
		// Compatible with raw function value.
		f, ok = value.(func(ctx context.Context) (value any, err error))
	}
	if !ok {
		return d.setIfNotExist(key, value, expire)
	}
	unlock := d.lockKey(key)
	defer unlock()
	if item, ok := d.Get(key); ok && !item.IsExpired() {
		return item.v, false, true, nil
	}
	if value, err = f(ctx); err != nil {
		return nil, false, false, err
	}
	if value == nil {
		return nil, false, false, nil
	}
	return d.setIfNotExist(key, value, expire)
}

// setIfNotExist sets `key` with `value` if `key` does not exist or is expired.
// It returns the value of `key` in the cache after the call.
func (d *memoryData) setIfNotExist(key any, value any, expire func() int64) (result any, stored, exists bool, err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if v, ok := d.data[key]; ok && !v.IsExpired() {
		return v.v, false, true, nil
	}
	d.data[key] = memoryDataItem{v: value, e: expire()}
	return value, true, true, nil
}

// DeleteExpired deletes `key` if it is expired, and removes it from `lru` if it is not in the cache afterwards.
// It returns the item and true if `key` exists and is kept as it is not expired.
//
// The `key` is removed from `lru` within the lock, as writing operations save the key to `lru` after
// writing the data. It otherwise might remove a key that has just been written again.
func (d *memoryData) DeleteExpired(key any, lru *memoryLru) (item memoryDataItem, kept bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	item, ok := d.data[key]
	if ok && !item.IsExpired() {
		return item, true
	}
	delete(d.data, key)
	lru.Remove(key)
	return memoryDataItem{}, false
}
