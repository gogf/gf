// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// Tests for closing and draining goroutine pools.

package grpool_test

import (
	"context"
	"testing"
	"time"

	"github.com/gogf/gf/v2/os/grpool"
	"github.com/gogf/gf/v2/test/gtest"
)

// blockedPool starts a job that holds the pool's only worker until released.
func blockedPool(t *gtest.T) (*grpool.Pool, chan struct{}) {
	t.Helper()
	var (
		pool    = grpool.New(1)
		started = make(chan struct{})
		release = make(chan struct{})
	)
	t.Cleanup(pool.Close)
	t.AssertNil(pool.Add(t.Context(), func(ctx context.Context) {
		close(started)
		select {
		case <-release:
		case <-ctx.Done():
		}
	}))
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.T.Fatal("worker did not start")
	}
	return pool, release
}

// TestShutdown checks that both modes wait for the running job.
func TestShutdown(t *testing.T) {
	for _, tc := range []struct {
		name    string
		options []grpool.ShutdownOption
		wantRun bool
	}{
		{name: "drain", wantRun: true},
		{name: "discard", options: []grpool.ShutdownOption{{DiscardQueued: true}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gtest.C(t, func(t *gtest.T) {
				pool, release := blockedPool(t)
				ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
				defer cancel()
				var (
					ran  = make(chan struct{}, 1)
					done = make(chan error, 1)
				)
				t.AssertNil(pool.Add(ctx, func(context.Context) { ran <- struct{}{} }))
				go func() { done <- pool.Shutdown(ctx, tc.options...) }()
				t.Assert(waitUntil(time.Second, pool.IsClosed), true)
				t.AssertNE(pool.Add(ctx, func(context.Context) {}), nil)
				select {
				case err := <-done:
					t.Fatalf("Shutdown returned while the worker was blocked: %v", err)
				default:
				}
				close(release)
				select {
				case err := <-done:
					t.AssertNil(err)
				case <-ctx.Done():
					t.T.Fatal("Shutdown did not return after release")
				}
				t.Assert(pool.Size(), 0)
				t.Assert(len(ran) == 1, tc.wantRun)
				t.AssertNil(pool.Shutdown(ctx))
				t.Assert(len(ran) == 1, tc.wantRun)
			})
		})
	}
}

// TestShutdownCancel checks that cancellation stops waiting and leaves the pool closed.
func TestShutdownCancel(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		pool, release := blockedPool(t)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := make(chan error, 1)
		go func() { done <- pool.Shutdown(ctx) }()
		t.Assert(waitUntil(time.Second, pool.IsClosed), true)
		cancel()
		select {
		case err := <-done:
			t.Assert(err == context.Canceled, true)
		case <-time.After(5 * time.Second):
			t.T.Fatal("Shutdown did not return on cancellation")
		}
		t.Assert(pool.IsClosed(), true)
		t.Assert(pool.Size(), 1)
		close(release)
		t.AssertNil(pool.Shutdown(t.Context()))
	})
}

// TestShutdownAfterClose checks that Close returns immediately and keeps queued jobs unrun.
func TestShutdownAfterClose(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		pool, release := blockedPool(t)
		t.AssertNil(pool.Add(t.Context(), func(context.Context) {}))
		closed := make(chan struct{})
		go func() {
			pool.Close()
			close(closed)
		}()
		select {
		case <-closed:
		case <-time.After(5 * time.Second):
			t.T.Fatal("Close waited for a blocked job")
		}
		t.AssertNE(pool.Add(t.Context(), func(context.Context) {}), nil)
		close(release)
		t.AssertNil(pool.Shutdown(t.Context()))
		t.Assert(pool.Size(), 0)
		t.Assert(pool.Jobs(), 1)
	})
}

// TestShutdownPaused checks that shutdown drains a queue with no active worker.
func TestShutdownPaused(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		pool := grpool.New(1)
		t.Assert(pool.Pause(), true)
		t.AssertNil(pool.Add(ctx, func(context.Context) {}))
		t.AssertNil(pool.Shutdown(ctx))
		t.Assert(pool.Jobs(), 0)
		t.Assert(pool.Size(), 0)
	})
}
