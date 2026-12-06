// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file defines the cached table names item used by the schema metadata caches.

package gdb

// tableNamesCacheItem is the cached table list of a schema, with a set for
// O(1) table existence checks.
type tableNamesCacheItem struct {
	names []string
	set   map[string]struct{}
}

// newTableNamesCacheItem creates and returns a tableNamesCacheItem for `names`.
func newTableNamesCacheItem(names []string) *tableNamesCacheItem {
	set := make(map[string]struct{}, len(names))
	for _, name := range names {
		set[name] = struct{}{}
	}
	return &tableNamesCacheItem{names: names, set: set}
}

// has checks and returns whether `name` is in the cached table list.
func (t *tableNamesCacheItem) has(name string) bool {
	_, ok := t.set[name]
	return ok
}
