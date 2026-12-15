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

package eviction

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/llm-d/llm-d-router/pkg/common/hosting"
)

// hostedRuntime is a hosted runtime with a fixed clock that records its Go and Park calls.
type hostedRuntime struct {
	hosting.Runtime
	now     time.Time
	goCalls atomic.Int32
	parks   atomic.Int32
}

func (r *hostedRuntime) Hosted() bool   { return true }
func (r *hostedRuntime) Now() time.Time { return r.now }
func (r *hostedRuntime) Go(fn func()) {
	r.goCalls.Add(1)
	go fn()
}
func (r *hostedRuntime) Park(func() bool) { r.parks.Add(1) }

// TestRequestEvictor_HostedPreRequestUsesTheRuntime: the dispatch time that orders eviction is the
// runtime's, and the cleanup bound to the request context waits on the runtime, not on a goroutine
// that context.AfterFunc starts out of the host's sight.
func TestRequestEvictor_HostedPreRequestUsesTheRuntime(t *testing.T) {
	t.Parallel()
	rt := &hostedRuntime{Runtime: hosting.Real, now: time.Unix(1000, 0)}
	re := NewRequestEvictor(&testOrdering{}, &acceptAllFilter{}, &NoOpEvictor{})
	ctx, cancel := context.WithCancel(hosting.Into(context.Background(), rt))

	require.NoError(t, re.PreRequest(ctx, makeInferenceRequest("req-1", -1), makeSchedulingResult()))
	item := re.queue.Peek()
	require.NotNil(t, item)
	assert.True(t, item.DispatchTime.Equal(rt.now), "DispatchTime %v, want the runtime's %v", item.DispatchTime, rt.now)
	assert.Equal(t, int32(1), rt.goCalls.Load(), "the context-bound cleanup must start with Runtime.Go")

	cancel()
	require.Eventually(t, func() bool { return re.queue.InFlightLen() == 0 }, 5*time.Second, time.Millisecond)
	assert.Positive(t, rt.parks.Load(), "the cleanup must park before it waits on the context")
}
