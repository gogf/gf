// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// Pool operations and worker lifecycle.

package grpool

import (
	"context"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
)

// Add pushes a new job to the pool.
// The job will be executed asynchronously.
func (p *Pool) Add(ctx context.Context, f Func) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed.Val() {
		return gerror.NewCode(
			gcode.CodeInvalidOperation,
			"goroutine defaultPool is already closed",
		)
	}
	p.list.PushFront(&localPoolItem{
		Ctx:  ctx,
		Func: f,
	})
	p.forkWorkerLocked()
	return nil
}

// AddWithRecover pushes a new job to the pool with specified recover function.
//
// The optional `recoverFunc` is called when any panic during executing of `userFunc`.
// If `recoverFunc` is not passed or given nil, it ignores the panic from `userFunc`.
// The job will be executed asynchronously.
func (p *Pool) AddWithRecover(ctx context.Context, userFunc Func, recoverFunc RecoverFunc) error {
	return p.Add(ctx, func(ctx context.Context) {
		defer func() {
			if exception := recover(); exception != nil {
				if recoverFunc != nil {
					if v, ok := exception.(error); ok && gerror.HasStack(v) {
						recoverFunc(ctx, v)
					} else {
						recoverFunc(ctx, gerror.NewCodef(gcode.CodeInternalPanic, "%+v", exception))
					}
				}
			}
		}()
		userFunc(ctx)
	})
}

// Cap returns the capacity of the pool.
// This capacity is defined when pool is created.
// It returns -1 if there's no limit.
func (p *Pool) Cap() int {
	return int(p.limit.Load())
}

// SetCap changes the capacity and returns the pool capacity before the change.
// It returns -1 if there's no limit.
func (p *Pool) SetCap(cap int) int {
	if cap <= 0 {
		cap = -1
	}
	oldCap := int(p.limit.Swap(int64(cap)))
	if cap != oldCap {
		p.limitChanged.Store(true)
	}
	return oldCap
}

// Size returns current goroutine count of the pool.
func (p *Pool) Size() int {
	return p.count.Val()
}

// Jobs returns current job count of the pool.
// Note that, it does not return worker/goroutine count but the job/task count.
func (p *Pool) Jobs() int {
	return p.list.Size()
}

// ClearJobs clears all queued jobs and returns how many were cleared.
func (p *Pool) ClearJobs() (count int) {
	items := p.list.PopBackAll()
	return len(items)
}

// Pause pauses pool work. Jobs are kept in the queue and will be processed when the pool resumes.
func (p *Pool) Pause() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.IsClosed() {
		return false
	}
	if !p.paused.Swap(true) {
		if p.timer != nil {
			p.timer.Stop()
		}
	}
	return true
}

// IsPaused returns whether the pool is paused.
func (p *Pool) IsPaused() bool {
	return p.paused.Load()
}

// Resume resumes pool work.
func (p *Pool) Resume() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.IsClosed() {
		return false
	}
	if p.paused.Swap(false) {
		if p.timer != nil {
			p.timer.Start()
		}
	}
	return true
}

// IsClosed returns if pool is closed.
func (p *Pool) IsClosed() bool {
	return p.closed.Val()
}

// ShutdownOption controls how Shutdown handles queued jobs.
type ShutdownOption struct {
	// DiscardQueued leaves queued jobs unrun and waits only for jobs already taken by workers.
	// The queued jobs are not removed from the queue, so Jobs still reports them after Shutdown returns.
	DiscardQueued bool
}

// Close rejects new jobs and leaves queued jobs unrun in the queue without waiting for workers.
func (p *Pool) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closeLocked(true)
}

// closeLocked stops the supervisor and preserves any earlier decision to discard queued jobs.
func (p *Pool) closeLocked(discard bool) {
	if discard {
		p.discard.Set(true)
	}
	if p.closed.Cas(false, true) && p.timer != nil {
		p.timer.Close()
	}
}

// Shutdown rejects new jobs and waits for workers to exit. By default it drains
// queued jobs, even if the pool is paused, unless Close has already been called.
// With DiscardQueued, queued jobs are left unrun in the queue and are not removed.
// Only the first element of option is used.
// Canceling ctx stops the wait and leaves the pool closed. If there are no running
// workers and nothing to drain, Shutdown returns nil even if ctx is already canceled.
// A job must not call Shutdown on its own pool because it would wait for itself.
func (p *Pool) Shutdown(ctx context.Context, option ...ShutdownOption) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closeLocked(len(option) > 0 && option[0].DiscardQueued)

	// Take the same lock as Wait so cancellation cannot miss a waiter.
	stop := context.AfterFunc(ctx, func() {
		p.mu.Lock()
		p.idle.Broadcast()
		p.mu.Unlock()
	})
	defer stop()

	for p.count.Val() != 0 || (!p.discard.Val() && p.list.Size() != 0) {
		if err := ctx.Err(); err != nil {
			return err
		}
		if p.count.Val() == 0 {
			// The supervisor has stopped and no worker remains to drain the queue.
			p.count.Add(1)
			go p.asynchronousWorker()
		}
		p.idle.Wait()
	}
	return nil
}

// checkAndForkNewGoroutineWorker prevents a supervisor already running at shutdown
// from starting a worker after Shutdown returns.
func (p *Pool) checkAndForkNewGoroutineWorker() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.closed.Val() {
		p.forkWorkerLocked()
	}
}

// forkWorkerLocked starts a worker if the open pool has capacity.
func (p *Pool) forkWorkerLocked() {
	if p.paused.Load() {
		return
	}
	if limit := p.limit.Load(); limit != -1 && int64(p.count.Val()) >= limit {
		return
	}
	p.count.Add(1)
	go p.asynchronousWorker()
}

// nextJob makes checking the discard flag and taking a job atomic with respect to Close.
func (p *Pool) nextJob() *localPoolItem {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.discard.Val() || (p.paused.Load() && !p.closed.Val()) {
		return nil
	}
	return p.list.PopBack()
}

// asynchronousWorker runs jobs outside the pool lock and wakes waiters on exit.
func (p *Pool) asynchronousWorker() {
	var (
		n      int
		addVal = -1
	)
	defer func() {
		p.mu.Lock()
		p.count.Add(addVal)
		p.idle.Broadcast()
		p.mu.Unlock()
	}()
	for {
		listItem := p.nextJob()
		if listItem == nil {
			return
		}
		listItem.Func(listItem.Ctx)
		// Check whether need reduce worker.
		n = p.count.Val()
		if limit := p.limit.Load(); limit > 0 && int64(n) > limit && p.count.Cas(n, n-1) {
			addVal = 0
			return
		}
	}
}
