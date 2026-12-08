// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file tests file storage TTL refresh, expiry and encryption.

package gsession

import (
	"context"
	"testing"
	"time"

	"github.com/gogf/gf/v2/container/gmap"
	"github.com/gogf/gf/v2/test/gtest"
)

// Test_StorageFile_updateSessionTTl refreshes existing sessions and rejects missing ones.
func Test_StorageFile_updateSessionTTl(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		ctx := context.Background()
		dir := t.TempDir()
		ttl := time.Hour
		s := NewStorageFile(dir, ttl)

		data := gmap.NewStrAnyMapFrom(map[string]any{"k": "v"}, true)
		t.AssertNil(s.SetSession(ctx, "s1", data, ttl))

		t.AssertNil(s.updateSessionTTl(ctx, "s1"))

		t.AssertNE(s.updateSessionTTl(ctx, "missing"), nil)

		t.AssertNE(s.updateSessionTTl(ctx, "../outside"), nil)
	})
}

// Test_StorageFile_GetSession_Expired returns nil without an error for an expired session.
func Test_StorageFile_GetSession_Expired(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		ctx := context.Background()
		dir := t.TempDir()
		ttl := time.Millisecond
		s := NewStorageFile(dir, ttl)

		data := gmap.NewStrAnyMapFrom(map[string]any{"k": "v"}, true)
		t.AssertNil(s.SetSession(ctx, "exp", data, ttl))

		time.Sleep(10 * time.Millisecond)
		got, err := s.GetSession(ctx, "exp", ttl)
		t.AssertNil(err)
		t.Assert(got, nil)
	})
}

// Test_StorageFile_CryptoGetSet round-trips a session with encryption enabled.
func Test_StorageFile_CryptoGetSet(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		ctx := context.Background()
		dir := t.TempDir()
		ttl := time.Hour
		s := NewStorageFile(dir, ttl)
		s.SetCryptoEnabled(true)

		data := gmap.NewStrAnyMapFrom(map[string]any{"secret": "value"}, true)
		t.AssertNil(s.SetSession(ctx, "enc", data, ttl))

		got, err := s.GetSession(ctx, "enc", ttl)
		t.AssertNil(err)
		t.AssertNE(got, nil)
		t.Assert(got.Get("secret"), "value")
	})
}
