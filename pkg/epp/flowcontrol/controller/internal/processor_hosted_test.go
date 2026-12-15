/*
Copyright 2025 The Kubernetes Authors.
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
package internal

import (
	"context"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/utils/clock"
	testclock "k8s.io/utils/clock/testing"

	"github.com/llm-d/llm-d-router/pkg/common/hosting"
	"github.com/llm-d/llm-d-router/pkg/epp/flowcontrol/contracts"
	"github.com/llm-d/llm-d-router/pkg/epp/framework/interface/flowcontrol"
	fwkfcmocks "github.com/llm-d/llm-d-router/pkg/epp/framework/interface/flowcontrol/mocks"
	"github.com/llm-d/llm-d-router/pkg/epp/framework/plugins/flowcontrol/bandselection"
	"github.com/llm-d/llm-d-router/pkg/epp/framework/plugins/flowcontrol/usagelimits"
)

// batonRuntime hosts goroutines as a one-at-a-time simulator does (RTR-7): a goroutine runs only
// while it holds the baton, and gives it up only in Park. Everything else is the real runtime's.
//
// A goroutine started with Go resumes after a longer pause than the one that started it, as a host
// that resumes the oldest parked goroutine first does: the parent is back before its child.
type batonRuntime struct {
	hosting.Runtime
	baton    sync.Mutex
	children sync.Map // goroutine ids started with Go
}

// gid is the calling goroutine's id, read from its stack header.
func gid() string {
	var buf [64]byte
	f := strings.Fields(string(buf[:runtime.Stack(buf[:], false)]))
	return f[1]
}

func (r *batonRuntime) Hosted() bool { return true }

func (r *batonRuntime) Go(fn func()) {
	go func() {
		r.children.Store(gid(), true)
		r.baton.Lock()
		defer r.baton.Unlock()
		fn()
	}()
}

func (r *batonRuntime) Park(ready func() bool) {
	pause := time.Millisecond
	if _, child := r.children.Load(gid()); child {
		pause = 25 * time.Millisecond
	}
	for !ready() {
		r.baton.Unlock()
		time.Sleep(pause) //blis:wallclock-ok a test host yielding the baton
		r.baton.Lock()
	}
}

// TestRun_ShutdownCompletesWhenTheHostRunsOneGoroutineAtATime: when the processor's loop stops, it
// must wait for its cleanup sweep in a way a one-goroutine-at-a-time host can see. A bare
// WaitGroup.Wait keeps the baton while the sweep, which needs it to return, never runs.
func TestRun_ShutdownCompletesWhenTheHostRunsOneGoroutineAtATime(t *testing.T) {
	t.Parallel()
	h := newTestHarness(t, testCleanupTick)
	rt := &batonRuntime{Runtime: hosting.Real}
	ctx, cancel := context.WithCancel(hosting.Into(context.Background(), rt))
	done := make(chan struct{})
	rt.baton.Lock()
	go func() {
		defer close(done)
		rt.baton.Lock()
		defer rt.baton.Unlock()
		h.processor.Run(ctx)
	}()
	rt.baton.Unlock()
	time.Sleep(20 * time.Millisecond) //blis:wallclock-ok let the loop reach its first Park
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second): //blis:wallclock-ok a test's hang guard
		t.Fatal("the processor did not stop: it waits for its cleanup sweep without parking")
	}
}

// recordingRuntime is a hosted runtime that runs goroutines as the real one does and records which
// goroutines it started and which goroutines parked.
type recordingRuntime struct {
	hosting.Runtime
	goCalls     atomic.Int32
	children    sync.Map // goroutine ids started with Go
	parentParks atomic.Int32
	childParks  atomic.Int32
}

func (r *recordingRuntime) Hosted() bool { return true }

func (r *recordingRuntime) Go(fn func()) {
	r.goCalls.Add(1)
	go func() {
		r.children.Store(gid(), true)
		fn()
	}()
}

func (r *recordingRuntime) Park(func() bool) {
	if _, child := r.children.Load(gid()); child {
		r.childParks.Add(1)
	} else {
		r.parentParks.Add(1)
	}
}

// newHostedProcessor is the harness's processor built on a context that carries rt.
func newHostedProcessor(ctx context.Context, h *testHarness) *Processor {
	return NewProcessor(ctx, "test-pool", h, nil, h.saturationDetector, h.endpointCandidates,
		usagelimits.DefaultPolicy(), bandselection.DefaultPolicy(), h.clock, testNoEndpointTTL, testCleanupTick, 100,
		h.logger, nil)
}

// TestRun_StartsTheSweepOnTheRuntimeAndParksBeforeEachSelect: a host sees the cleanup sweep only if
// the processor starts it with Runtime.Go, and sees each loop block only if it parks first.
func TestRun_StartsTheSweepOnTheRuntimeAndParksBeforeEachSelect(t *testing.T) {
	t.Parallel()
	h := newTestHarness(t, testCleanupTick)
	rt := &recordingRuntime{Runtime: hosting.Real}
	ctx, cancel := context.WithCancel(hosting.Into(context.Background(), rt))
	p := newHostedProcessor(ctx, h)
	done := make(chan struct{})
	go func() {
		defer close(done)
		p.Run(ctx)
	}()
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		assert.Equal(c, int32(1), rt.goCalls.Load(), "the sweep must start with Runtime.Go")
		assert.Positive(c, rt.parentParks.Load(), "the Run loop must park before its select")
		assert.Positive(c, rt.childParks.Load(), "the sweep must park before its select")
	}, 5*time.Second, time.Millisecond)
	cancel()
	<-done
	assert.True(t, p.cleanupDone.Load(), "the sweep must mark its return for waitForCleanup")
}

// TestProcessAllQueues_HostedRunsInlineInIterationOrder: under a hosted runtime the queues are
// processed on the calling goroutine in the registry's iteration order, not by a worker pool whose
// interleaving the host cannot order.
func TestProcessAllQueues_HostedRunsInlineInIterationOrder(t *testing.T) {
	t.Parallel()
	h := newTestHarness(t, testCleanupTick)
	want := make([]string, 0, maxCleanupWorkers+5)
	for i := range maxCleanupWorkers + 5 {
		key := flowcontrol.FlowKey{ID: fmt.Sprintf("flow-%02d", i), Priority: testFlow.Priority}
		h.addQueue(key)
		want = append(want, key.ID)
	}
	p := newHostedProcessor(hosting.Into(context.Background(), &recordingRuntime{Runtime: hosting.Real}), h)
	caller := gid()
	var got []string
	var mu sync.Mutex
	offCaller := false
	p.processAllQueuesConcurrently("test-hosted", func(mq contracts.ManagedQueue, _ logr.Logger) {
		mu.Lock()
		defer mu.Unlock()
		offCaller = offCaller || gid() != caller
		got = append(got, mq.FlowQueueAccessor().FlowKey().ID)
	})
	assert.False(t, offCaller, "a hosted processor must not start cleanup workers")
	assert.True(t, slices.Equal(want, got), "queues in iteration order: want %v, got %v", want, got)
}

// clockRuntime is a hosted runtime whose clock is a fake clock.
type clockRuntime struct {
	hosting.Runtime
	clk *testclock.FakeClock
}

func (r clockRuntime) Clock() clock.WithTicker { return r.clk }

// TestNewItem_DefaultsToTheRuntimeClock: an item built without a clock measures its queue time on
// the runtime clock of its context.
func TestNewItem_DefaultsToTheRuntimeClock(t *testing.T) {
	t.Parallel()
	rt := clockRuntime{Runtime: hosting.Real, clk: testclock.NewFakeClock(time.Unix(1000, 0))}
	req := fwkfcmocks.NewMockFlowControlRequest(100, "req-1", flowcontrol.FlowKey{})
	item := NewItem(hosting.Into(context.Background(), rt), req, time.Minute, rt.clk.Now(), nil, logr.Discard())
	assert.Same(t, rt.clk, item.clock, "a nil clk must default to the runtime clock")
}
