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

package requestcontrol

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/utils/ptr"

	"github.com/llm-d/llm-d-router/apix/v1alpha2"
	"github.com/llm-d/llm-d-router/pkg/common/hosting"
	"github.com/llm-d/llm-d-router/pkg/epp/datalayer"
	fwkplugin "github.com/llm-d/llm-d-router/pkg/epp/framework/interface/plugin"
	fwkrh "github.com/llm-d/llm-d-router/pkg/epp/framework/interface/requesthandling"
	fwksched "github.com/llm-d/llm-d-router/pkg/epp/framework/interface/scheduling"
)

// lastRand always draws n-1 and counts its draws by stream.
type lastRand struct {
	mu    sync.Mutex
	draws map[string]int
}

func (r *lastRand) Float64() float64            { return 0 }
func (r *lastRand) Shuffle(int, func(i, j int)) {}
func (r *lastRand) IntN(n int) int              { return n - 1 }
func (r *lastRand) stream(name string) hosting.Rand {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.draws[name]++
	return r
}

// randRuntime is a hosted runtime whose random streams are a lastRand.
type randRuntime struct {
	hosting.Runtime
	rand *lastRand
}

func (r randRuntime) Hosted() bool                    { return true }
func (r randRuntime) Rand(stream string) hosting.Rand { return r.rand.stream(stream) }

// TestSelectWeightedModel_HostedDrawsFromTheRuntime: a hosted router draws the model-rewrite split
// from the runtime's "model-rewrite" stream, both for weighted and for unweighted targets.
func TestSelectWeightedModel_HostedDrawsFromTheRuntime(t *testing.T) {
	t.Parallel()
	r := &lastRand{draws: map[string]int{}}
	ctx := hosting.Into(context.Background(), randRuntime{Runtime: hosting.Real, rand: r})
	d := &Director{}
	weighted := []v1alpha2.TargetModel{
		{ModelRewrite: "a", Weight: ptr.To[int32](50)}, {ModelRewrite: "b", Weight: ptr.To[int32](50)}}
	unweighted := []v1alpha2.TargetModel{{ModelRewrite: "a"}, {ModelRewrite: "b"}, {ModelRewrite: "c"}}
	for range 20 {
		assert.Equal(t, "b", d.selectWeightedModel(ctx, weighted), "the draw is the runtime's: n-1 lands on the last weight")
		assert.Equal(t, "c", d.selectWeightedModel(ctx, unweighted), "the draw is the runtime's: n-1 is the last target")
	}
	assert.Equal(t, map[string]int{"model-rewrite": 40}, r.draws)
}

// TestHandleResponseBody_HostedScopesOncePerRequest: a hosted router runs the streamed chunks
// inline and hands every chunk of one response, the last included, the same scoped request, as
// upstream's per-request queue does.
func TestHandleResponseBody_HostedScopesOncePerRequest(t *testing.T) {
	t.Parallel()
	var seen []*fwksched.InferenceRequest
	plugin := &declaringPlugin{
		name:     "hosted-scope",
		consumes: map[fwkplugin.DataKey]any{scopeDeclaredKey: nil},
		visit:    func(request *fwksched.InferenceRequest, _ []fwksched.Endpoint) { seen = append(seen, request) },
	}
	datalayer.RegisterScopeSpecs([]fwkplugin.Plugin{plugin})
	director := &Director{requestControlPlugins: *NewConfig().WithResponseStreamingPlugins(plugin)}
	ctx := hosting.Into(context.Background(), randRuntime{Runtime: hosting.Real, rand: &lastRand{draws: map[string]int{}}})
	reqCtx := newResponseBodyTestRequestContext("hosted-scope")
	reqCtx.SchedulingRequest = &fwksched.InferenceRequest{RequestID: "hosted-scope"}

	director.HandleResponseBody(ctx, reqCtx, false)
	require.Len(t, seen, 1, "a hosted chunk runs before HandleResponseBody returns")
	val, ok := director.responseBodyQueues.Load(reqCtx)
	require.True(t, ok, "the request's queue holds its scope")
	select {
	case <-val.(*responseBodyQueue).done:
	default:
		t.Fatal("a hosted queue has no worker goroutine, so its done is closed from the start")
	}
	director.HandleResponseBody(ctx, reqCtx, false)
	director.HandleResponseBody(ctx, reqCtx, true)

	require.Len(t, seen, 3)
	assert.Same(t, seen[0], seen[1], "every chunk reads the request's one scope")
	assert.Same(t, seen[0], seen[2], "the last chunk reads the request's one scope")
	_, queued := director.responseBodyQueues.Load(reqCtx)
	assert.False(t, queued, "the end of the stream removes the request's queue")
}

// frozenTimeRuntime is a hosted runtime whose clock does not move on its own: a timeout from it
// never fires while the test runs. It counts its WithTimeout, Go and Park calls.
type frozenTimeRuntime struct {
	hosting.Runtime
	timeouts, goCalls, parks *atomic.Int32
}

func (r frozenTimeRuntime) Hosted() bool { return true }
func (r frozenTimeRuntime) WithTimeout(parent context.Context, _ time.Duration) (context.Context, context.CancelFunc) {
	r.timeouts.Add(1)
	return context.WithCancel(parent)
}
func (r frozenTimeRuntime) Go(fn func()) {
	r.goCalls.Add(1)
	go fn()
}
func (r frozenTimeRuntime) Park(func() bool) { r.parks.Add(1) }

// TestDataProducerPluginsWithTimeout_HostedUsesTheRuntime: the producer timeout is on the runtime
// clock, so a producer that takes wall time but no simulated time is not timed out, and the
// producer goroutine starts with Runtime.Go and the caller parks before it waits.
func TestDataProducerPluginsWithTimeout_HostedUsesTheRuntime(t *testing.T) {
	t.Parallel()
	rt := frozenTimeRuntime{Runtime: hosting.Real, timeouts: &atomic.Int32{}, goCalls: &atomic.Int32{}, parks: &atomic.Int32{}}
	ctx := hosting.Into(context.Background(), rt)
	plugin := &executorMockDataProducerPlugin{name: "slow-on-the-wall", delay: 50 * time.Millisecond}

	err := dataProducerPluginsWithTimeout(ctx, fwkrh.DataProducerExtensionPoint, time.Millisecond,
		[]fwkrh.DataProducer{plugin}, &fwksched.InferenceRequest{}, nil)

	require.NoError(t, err, "a wall-clock delay must not time out a hosted producer")
	assert.Equal(t, int32(1), rt.timeouts.Load(), "the timeout must come from Runtime.WithTimeout")
	assert.Equal(t, int32(1), rt.goCalls.Load(), "the producer goroutine must start with Runtime.Go")
	assert.Equal(t, int32(1), rt.parks.Load(), "the caller must park before it waits on the producer")
}
