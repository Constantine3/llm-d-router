/*
Copyright 2026 The llm-d Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package hosting

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

// goRuntime is a hosted runtime that runs Go on a goroutine and counts its Go and Park calls.
type goRuntime struct {
	fakeRuntime
	goCalls, parks *atomic.Int32
}

func (r goRuntime) Go(fn func()) {
	r.goCalls.Add(1)
	go fn()
}
func (r goRuntime) Park(func() bool) { r.parks.Add(1) }

func waitFor(t *testing.T, cond func() bool, what string) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !cond(); {
		if time.Now().After(deadline) {
			t.Fatal(what)
		}
		time.Sleep(time.Millisecond)
	}
}

// TestAfterFunc covers both runtimes: f runs once the context is done, stop before that prevents
// it and reports true, and stop after it reports false. A hosted runtime starts the wait with Go
// and parks before it blocks.
func TestAfterFunc(t *testing.T) {
	for _, hosted := range []bool{false, true} {
		goCalls, parks := &atomic.Int32{}, &atomic.Int32{}
		base := context.Background()
		if hosted {
			base = Into(base, goRuntime{goCalls: goCalls, parks: parks})
		}

		ctx, cancel := context.WithCancel(base)
		var ran atomic.Int32
		stop := AfterFunc(ctx, func() { ran.Add(1) })
		cancel()
		waitFor(t, func() bool { return ran.Load() == 1 }, "f did not run after the context was done")
		if stop() {
			t.Fatalf("hosted=%v: stop after f ran must report false", hosted)
		}

		ctx, cancel = context.WithCancel(base)
		stop = AfterFunc(ctx, func() { ran.Add(1) })
		if !stop() {
			t.Fatalf("hosted=%v: stop before the context is done must report true", hosted)
		}
		cancel()
		time.Sleep(10 * time.Millisecond)
		if ran.Load() != 1 {
			t.Fatalf("hosted=%v: a stopped f ran", hosted)
		}

		if hosted && (goCalls.Load() != 2 || parks.Load() < 2) {
			t.Fatalf("hosted: Go calls %d, parks %d; want 2 and at least 2", goCalls.Load(), parks.Load())
		}
		if !hosted && goCalls.Load() != 0 {
			t.Fatal("Real must use context.AfterFunc")
		}
	}
}

// heldRuntime is a hosted runtime whose Go holds fn until the test runs it.
type heldRuntime struct {
	fakeRuntime
	held *[]func()
}

func (r heldRuntime) Go(fn func())     { *r.held = append(*r.held, fn) }
func (r heldRuntime) Park(func() bool) {}

// TestAfterFuncStopAfterDone: once the context is done, stop reports false and f still runs, as
// context.AfterFunc documents, even when the hosted wait has not yet run.
func TestAfterFuncStopAfterDone(t *testing.T) {
	var held []func()
	for _, base := range []context.Context{context.Background(), Into(context.Background(), heldRuntime{held: &held})} {
		ctx, cancel := context.WithCancel(base)
		var ran atomic.Int32
		stop := AfterFunc(ctx, func() { ran.Add(1) })
		cancel()
		if stop() {
			t.Fatalf("hosted=%v: stop after the context is done must report false", From(base).Hosted())
		}
		for _, fn := range held {
			fn()
		}
		held = nil
		waitFor(t, func() bool { return ran.Load() == 1 }, "f did not run after a stop that reported false")
	}
}
