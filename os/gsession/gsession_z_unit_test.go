// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gsession

import (
	"context"
	"encoding/hex"
	"path/filepath"
	"testing"
	"time"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/test/gtest"
)

var ctx = context.TODO()

// customSizeOnlyStorage implements Storage with GetSession disabled to test the GetSize fallback.
type customSizeOnlyStorage struct {
	StorageBase
	sessions map[string]map[string]any
}

// Get retrieves a key from the in-memory map for testing.
func (s *customSizeOnlyStorage) Get(_ context.Context, sessionId, key string) (any, error) {
	if m, ok := s.sessions[sessionId]; ok {
		return m[key], nil
	}
	return nil, nil
}

// GetSize returns the number of keys stored under sessionId, rejecting invalid ids.
func (s *customSizeOnlyStorage) GetSize(_ context.Context, sessionId string) (int, error) {
	if sessionId == "invalid-param-id" {
		return 0, gerror.NewCode(gcode.CodeInvalidParameter, "invalid session id")
	}
	if sessionId == "storage-io-error" {
		return 0, gerror.NewCode(gcode.CodeInternalError, "storage unavailable")
	}
	return len(s.sessions[sessionId]), nil
}

// Set stores a key-value pair under sessionId.
func (s *customSizeOnlyStorage) Set(_ context.Context, sessionId, key string, value any, _ time.Duration) error {
	if s.sessions[sessionId] == nil {
		s.sessions[sessionId] = make(map[string]any)
	}
	s.sessions[sessionId][key] = value
	return nil
}

// failingNewStorage implements Storage whose New method returns a non-disabled backend error.
type failingNewStorage struct {
	StorageBase
}

// New returns an internal storage error to verify session ID creation error propagation.
func (s *failingNewStorage) New(_ context.Context, _ time.Duration) (string, error) {
	return "", gerror.NewCode(gcode.CodeInternalError, "storage id generation failed")
}

// Test_Session_StorageNewError verifies that non-ErrorDisabled errors from Storage.New
// are propagated by both Session.Id (lazy init) and Session.RegenerateId.
func Test_Session_StorageNewError(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		manager := New(time.Hour, &failingNewStorage{})

		// Lazy initialization without a pre-existing ID fails when Storage.New returns an error.
		s1 := manager.New(ctx)
		id, err := s1.Id()
		t.AssertNE(err, nil)
		t.Assert(id, "")

		// RegenerateId on an already initialized session propagates Storage.New errors.
		s2 := manager.New(ctx)
		t.AssertNil(s2.SetId("preset-server-session-id"))
		newId, err := s2.RegenerateId(true)
		t.AssertNE(err, nil)
		t.Assert(newId, "")
	})
}

func Test_NewSessionId(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		id1 := NewSessionId()
		id2 := NewSessionId()
		t.AssertNE(id1, id2)
		t.Assert(len(id1), 32)
		t.Assert(len(id2), 32)
		decoded, err := hex.DecodeString(id1)
		t.AssertNil(err)
		t.Assert(len(decoded), 16)
	})
}

func Test_Session_RegenerateId(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		// 1. Test with memory storage
		storage := NewStorageMemory()
		manager := New(time.Hour, storage)
		session := manager.New(ctx)

		// Store some data
		err := session.Set("key1", "value1")
		t.AssertNil(err)
		err = session.Set("key2", "value2")
		t.AssertNil(err)

		// Get original session id
		oldId := session.MustId()

		// Test regenerate with deleteOld = true
		newId1, err := session.RegenerateId(true)
		t.AssertNil(err)
		t.AssertNE(oldId, newId1)

		// Verify data is preserved
		v1 := session.MustGet("key1")
		t.Assert(v1.String(), "value1")
		v2 := session.MustGet("key2")
		t.Assert(v2.String(), "value2")

		// Verify old session is deleted
		oldSession := manager.New(ctx)
		err = oldSession.SetId(oldId)
		t.AssertNil(err)
		v3 := oldSession.MustGet("key1")
		t.Assert(v3.IsNil(), true)

		// Test regenerate with deleteOld = false
		currentId := newId1
		newId2, err := session.RegenerateId(false)
		t.AssertNil(err)
		t.AssertNE(currentId, newId2)

		// Verify data is preserved in new session
		v4 := session.MustGet("key1")
		t.Assert(v4.String(), "value1")

		// Create another session instance with the previous id
		prevSession := manager.New(ctx)
		err = prevSession.SetId(currentId)
		t.AssertNil(err)
		// Data should still be accessible in previous session
		v5 := prevSession.MustGet("key1")
		t.Assert(v5.String(), "value1")
	})

	gtest.C(t, func(t *gtest.T) {
		// 2. Test with custom id function
		storage := NewStorageMemory()
		manager := New(time.Hour, storage)
		session := manager.New(ctx)

		customId := "custom_session_id"
		err := session.SetIdFunc(func(ttl time.Duration) string {
			return customId
		})
		t.AssertNil(err)

		newId, err := session.RegenerateId(true)
		t.AssertNil(err)
		t.Assert(newId, customId)
	})

	gtest.C(t, func(t *gtest.T) {
		// 3. Test with disabled storage
		storage := &StorageBase{} // implements Storage interface but all methods return ErrorDisabled
		manager := New(time.Hour, storage)
		session := manager.New(ctx)

		// Should still work even with disabled storage
		newId, err := session.RegenerateId(true)
		t.AssertNil(err)
		t.Assert(len(newId), 32)
	})
}

// Test MustRegenerateId
func Test_Session_MustRegenerateId(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		storage := NewStorageMemory()
		manager := New(time.Hour, storage)
		session := manager.New(ctx)

		// Normal case should not panic
		t.AssertNil(session.Set("key", "value"))
		newId := session.MustRegenerateId(true)
		t.Assert(len(newId), 32)

		// Test with disabled storage (should not panic)
		storage2 := &StorageBase{}
		manager2 := New(time.Hour, storage2)
		session2 := manager2.New(ctx)
		newId2 := session2.MustRegenerateId(true)
		t.Assert(len(newId2), 32)
	})
}

// Test_Session_NewFromClient_StrictMode verifies that untrusted client-supplied session ids
// are rejected when they do not match an existing stored session, while explicit SetId and
// valid existing sessions continue to work.
func Test_Session_NewFromClient_StrictMode(t *testing.T) {
	// StorageMemory: unknown id is discarded and replaced with a fresh server id.
	gtest.C(t, func(t *gtest.T) {
		var (
			storage    = NewStorageMemory()
			manager    = New(time.Hour, storage)
			attackerId = "attacker-fixed-memory-id"
		)
		s := manager.NewFromClient(ctx, attackerId)
		t.AssertNil(s.Set("user", "victim"))
		freshId, err := s.Id()
		t.AssertNil(err)
		t.AssertNE(freshId, attackerId)
		t.Assert(len(freshId), 32)
		t.AssertNil(s.Close())

		// Attacker id has no stored session; fresh id holds the victim session.
		attackerData, err := storage.GetSession(ctx, attackerId, time.Hour)
		t.AssertNil(err)
		t.AssertNil(attackerData)

		validSession := manager.NewFromClient(ctx, freshId)
		gotId, err := validSession.Id()
		t.AssertNil(err)
		t.Assert(gotId, freshId)
		v, err := validSession.Get("user")
		t.AssertNil(err)
		t.Assert(v.String(), "victim")
		t.AssertNil(validSession.Close())
	})

	// StorageFile: unknown id and path-traversal id are both discarded in NewFromClient.
	gtest.C(t, func(t *gtest.T) {
		var (
			storage     = NewStorageFile(t.TempDir(), time.Hour)
			manager     = New(time.Hour, storage)
			attackerId  = "attacker-fixed-file-id"
			traversalId = filepath.Join("..", "outside")
		)
		s := manager.NewFromClient(ctx, attackerId)
		t.AssertNil(s.Set("user", "alice"))
		freshId, err := s.Id()
		t.AssertNil(err)
		t.AssertNE(freshId, attackerId)
		t.AssertNil(s.Close())

		attackerData, err := storage.GetSession(ctx, attackerId, time.Hour)
		t.AssertNil(err)
		t.AssertNil(attackerData)

		sTraversal := manager.NewFromClient(ctx, traversalId)
		t.AssertNil(sTraversal.Set("user", "bob"))
		traversalFreshId, err := sTraversal.Id()
		t.AssertNil(err)
		t.AssertNE(traversalFreshId, traversalId)
		t.Assert(len(traversalFreshId), 32)
		t.AssertNil(sTraversal.Close())
	})

	// Explicit SetId before start overrides client-supplied strict mode.
	gtest.C(t, func(t *gtest.T) {
		var (
			storage  = NewStorageMemory()
			manager  = New(time.Hour, storage)
			customId = "server-explicit-custom-id"
		)
		s := manager.NewFromClient(ctx, "ignored-client-id")
		t.AssertNil(s.SetId(customId))
		t.AssertNil(s.Set("role", "admin"))
		gotId, err := s.Id()
		t.AssertNil(err)
		t.Assert(gotId, customId)
		t.AssertNil(s.Close())
	})

	// Custom storage with GetSession disabled falls back to GetSize for existence checks.
	gtest.C(t, func(t *gtest.T) {
		var (
			storage = &customSizeOnlyStorage{
				sessions: map[string]map[string]any{
					"existing-id": {"user": "alice"},
				},
			}
			manager = New(time.Hour, storage)
		)
		// Existing session id is adopted.
		sValid := manager.NewFromClient(ctx, "existing-id")
		gotValidId, err := sValid.Id()
		t.AssertNil(err)
		t.Assert(gotValidId, "existing-id")
		v, err := sValid.Get("user")
		t.AssertNil(err)
		t.Assert(v.String(), "alice")

		// Unknown session id is discarded.
		sUnknown := manager.NewFromClient(ctx, "unknown-id")
		gotUnknownId, err := sUnknown.Id()
		t.AssertNil(err)
		t.AssertNE(gotUnknownId, "unknown-id")
		t.Assert(len(gotUnknownId), 32)

		// Invalid-parameter error from GetSize is discarded and replaced.
		sInvalid := manager.NewFromClient(ctx, "invalid-param-id")
		gotInvalidId, err := sInvalid.Id()
		t.AssertNil(err)
		t.AssertNE(gotInvalidId, "invalid-param-id")

		// Non-parameter backend error from GetSize is propagated.
		sErr := manager.NewFromClient(ctx, "storage-io-error")
		_, err = sErr.Id()
		t.AssertNE(err, nil)
	})

	// Manager with nil storage discards client-supplied ids and still generates a fresh id.
	gtest.C(t, func(t *gtest.T) {
		manager := &Manager{ttl: time.Hour, storage: nil}
		s := manager.NewFromClient(ctx, "attacker-nil-storage-id")
		gotId, err := s.Id()
		t.AssertNil(err)
		t.AssertNE(gotId, "attacker-nil-storage-id")
		t.Assert(len(gotId), 32)
		newId, err := s.RegenerateId(true)
		t.AssertNil(err)
		t.AssertNE(newId, gotId)
		t.Assert(len(newId), 32)
	})
}
