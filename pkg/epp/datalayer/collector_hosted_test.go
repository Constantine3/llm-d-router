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

package datalayer

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/clock"
	clocktesting "k8s.io/utils/clock/testing"

	"github.com/llm-d/llm-d-router/pkg/common/hosting"
	fwkdl "github.com/llm-d/llm-d-router/pkg/epp/framework/interface/datalayer"
	fwkplugin "github.com/llm-d/llm-d-router/pkg/epp/framework/interface/plugin"
)

// everyHost is a hosted runtime whose clock moves only when the test steps it. It records the
// loops the router hands to Every; the test runs them.
type everyHost struct {
	hosting.Runtime
	clk     *clocktesting.FakeClock
	mu      sync.Mutex
	loops   []everyLoop
	started atomic.Int32 // goroutines started with Go
}

type everyLoop struct {
	ctx      context.Context
	name     string
	interval time.Duration
	fn       func(context.Context)
}

func newEveryHost(now time.Time) *everyHost {
	return &everyHost{Runtime: hosting.Real, clk: clocktesting.NewFakeClock(now)}
}

func (h *everyHost) Hosted() bool            { return true }
func (h *everyHost) Now() time.Time          { return h.clk.Now() }
func (h *everyHost) Clock() clock.WithTicker { return h.clk }
func (h *everyHost) Go(fn func())            { h.started.Add(1); go fn() }

func (h *everyHost) Every(ctx context.Context, name string, interval time.Duration, fn func(context.Context)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.loops = append(h.loops, everyLoop{ctx: ctx, name: name, interval: interval, fn: fn})
}

func (h *everyHost) WithTimeout(parent context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(parent)
	return deadlineOnly{Context: ctx, deadline: h.clk.Now().Add(d)}, cancel
}

func (h *everyHost) recorded() []everyLoop {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]everyLoop(nil), h.loops...)
}

// deadlineOnly reports a deadline on the host's clock; it ends only when cancelled.
type deadlineOnly struct {
	context.Context
	deadline time.Time
}

func (c deadlineOnly) Deadline() (time.Time, bool) { return c.deadline, true }

// hostedSource fails every poll and records the deadline of each poll's context.
type hostedSource struct {
	mu        sync.Mutex
	deadlines []time.Time
}

func (s *hostedSource) TypedName() fwkplugin.TypedName {
	return fwkplugin.TypedName{Type: "hosted-source", Name: "hosted-source"}
}

func (s *hostedSource) Dispatch(ctx context.Context, _ fwkdl.Endpoint) error {
	deadline, _ := ctx.Deadline()
	s.mu.Lock()
	s.deadlines = append(s.deadlines, deadline)
	s.mu.Unlock()
	return errors.New("engine unreachable")
}

func (s *hostedSource) polls() []time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]time.Time(nil), s.deadlines...)
}

func (s *hostedSource) AppendExtractor(_ fwkplugin.Plugin) error { return nil }
func (s *hostedSource) Interval() time.Duration                  { return 0 }

// TestHostedCollectorPollsOnTheRuntime: under a hosted runtime, an endpoint's collector hands its
// polls to the runtime's Every, under the loop name a host recognizes, and starts no goroutine;
// each poll's timeout and PollStatus read the runtime's clock, the PollStatus failure run carries
// across polls, and releasing the endpoint returns at once and ends the loop.
func TestHostedCollectorPollsOnTheRuntime(t *testing.T) {
	const interval = time.Hour
	t0 := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
	host := newEveryHost(t0)
	ctx, cancel := context.WithCancel(hosting.Into(context.Background(), host))
	defer cancel()

	src := &hostedSource{}
	r := NewRuntime(interval)
	require.NoError(t, r.Configure(&Config{Sources: []DataSourceConfig{{Plugin: src}}}, newTestLogger(t)))

	ep := r.NewEndpoint(ctx, &fwkdl.EndpointMetadata{
		ID:      types.NamespacedName{Name: "pod1", Namespace: "default"},
		Address: "1.2.3.4:5678",
	})
	require.NotNil(t, ep)
	loops := host.recorded()
	require.Len(t, loops, 1, "the collector polls on the runtime's Every")
	assert.Equal(t, "datalayer-collector/default/pod1", loops[0].name)
	assert.Equal(t, interval, loops[0].interval)
	assert.Zero(t, host.started.Load(), "a hosted collector starts no goroutine")

	readStatus := func() *fwkdl.PollStatus {
		status, ok := fwkdl.ReadAttribute[*fwkdl.PollStatus](ep.GetAttributes(), fwkdl.PollStatusDataKey("hosted-source"))
		require.True(t, ok, "a failed poll records a PollStatus")
		return status
	}
	firstPoll := t0.Add(interval)
	host.clk.SetTime(firstPoll)
	loops[0].fn(loops[0].ctx)
	require.Len(t, src.polls(), 1)
	assert.Equal(t, firstPoll.Add(defaultCollectionTimeout), src.polls()[0], "the poll's timeout is on the runtime clock")
	status := readStatus()
	assert.Equal(t, firstPoll, status.FailingSince, "PollStatus records the runtime's time")
	assert.Equal(t, 1, status.ConsecutiveFailures)

	host.clk.SetTime(firstPoll.Add(interval))
	loops[0].fn(loops[0].ctx)
	status = readStatus()
	assert.Equal(t, firstPoll, status.FailingSince, "the failure run carries across polls")
	assert.Equal(t, 2, status.ConsecutiveFailures)

	released := make(chan struct{})
	go func() { defer close(released); r.ReleaseEndpoint(ep) }()
	select {
	case <-released:
	case <-time.After(5 * time.Second): //blis:wallclock-ok a test's hang guard
		t.Fatal("ReleaseEndpoint did not return: Stop waits for a goroutine a hosted collector never starts")
	}
	assert.Error(t, loops[0].ctx.Err(), "releasing the endpoint ends its loop")
}
