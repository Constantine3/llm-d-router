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

package approximateprefix

import (
	"context"
	"math/rand/v2"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	k8stypes "k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/clock"
	testingclock "k8s.io/utils/clock/testing"

	"github.com/llm-d/llm-d-router/pkg/common/hosting"
	fwkrh "github.com/llm-d/llm-d-router/pkg/epp/framework/interface/requesthandling"
	fwksched "github.com/llm-d/llm-d-router/pkg/epp/framework/interface/scheduling"
)

// fakeHostedRuntime is a hosted runtime on a fake clock: Go counts each goroutine and starts it,
// Park returns at once (the fake clock wakes the tickers).
type fakeHostedRuntime struct {
	clk  *testingclock.FakeClock
	mu   sync.Mutex
	goes int
}

func (r *fakeHostedRuntime) Now() time.Time          { return r.clk.Now() }
func (r *fakeHostedRuntime) Clock() clock.WithTicker { return r.clk }
func (r *fakeHostedRuntime) Park(func() bool)        {}
func (r *fakeHostedRuntime) Hosted() bool            { return true }
func (r *fakeHostedRuntime) Rand(string) hosting.Rand {
	return rand.New(rand.NewPCG(1, 2)) //nolint:gosec // test
}
func (r *fakeHostedRuntime) Local(_ any, init func() any) any { return init() }
func (r *fakeHostedRuntime) Every(context.Context, string, time.Duration, func(context.Context)) {
}

func (r *fakeHostedRuntime) WithTimeout(parent context.Context, _ time.Duration) (context.Context, context.CancelFunc) {
	return context.WithCancel(parent)
}

func (r *fakeHostedRuntime) WithDeadlineCause(parent context.Context, _ time.Time, _ error) (context.Context, context.CancelFunc) {
	return context.WithCancel(parent)
}

func (r *fakeHostedRuntime) Go(fn func()) {
	r.mu.Lock()
	r.goes++
	r.mu.Unlock()
	go fn()
}

func (r *fakeHostedRuntime) started() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.goes
}

func hostedContext(t *testing.T) (context.Context, *fakeHostedRuntime) {
	t.Helper()
	rt := &fakeHostedRuntime{clk: testingclock.NewFakeClock(time.Unix(1_000, 0))}
	ctx, cancel := context.WithCancel(hosting.Into(context.Background(), rt))
	t.Cleanup(cancel)
	return ctx, rt
}

// Built hosted, the producer starts its loops (the LRU-size report and the inactive-pod cleanup)
// through the runtime, and both tick on the runtime clock: a pod the pod list does not hold is
// removed when the runtime clock passes the check interval.
func TestHostedDataProducer_LoopsRunOnTheRuntime(t *testing.T) {
	ctx, rt := hostedContext(t)
	p, err := newDataProducer(ctx, ApproxPrefixCachePluginType, defaultConfig, testHandle())
	require.NoError(t, err)
	assert.Equal(t, 2, rt.started())
	require.Eventually(t, func() bool { return rt.clk.Waiters() == 2 }, 10*time.Second, time.Millisecond,
		"both loops tick on the runtime clock")

	gone := ServerID(k8stypes.NamespacedName{Name: "gone", Namespace: "default"})
	p.indexerInst.Add([]blockHash{1}, server{ServerID: gone, NumOfGPUBlocks: 10})
	require.Contains(t, p.indexerInst.Pods(), gone)
	rt.clk.Step(podActiveCheckInterval)
	require.Eventually(t, func() bool { return len(p.indexerInst.Pods()) == 0 }, 10*time.Second, time.Millisecond)
}

// Under a hosted runtime the index update of PreRequest and the continuation update of
// ResponseBody start through the runtime, and the continuation is indexed as in a process.
func TestHostedDataProducer_UpdatesRunOnTheRuntime(t *testing.T) {
	ctx, rt := hostedContext(t)
	f := newContinuationFixture(t, estimateTokenProducer)
	req := completionsRequest(contPrompt)

	require.NoError(t, f.p.Produce(ctx, req, []fwksched.Endpoint{f.decode, f.prefill}))
	require.NoError(t, f.p.PreRequest(ctx, req, &fwksched.SchedulingResult{
		PrimaryProfileName: "decode",
		PrefillProfileName: "prefill",
		ProfileResults: map[string]*fwksched.ProfileRunResult{
			"decode":  {TargetEndpoints: []fwksched.Endpoint{f.decode}},
			"prefill": {TargetEndpoints: []fwksched.Endpoint{f.prefill}},
		},
	}))
	assert.Equal(t, 1, rt.started(), "PreRequest's index update")
	f.p.ResponseBody(ctx, req, &fwkrh.Response{
		RequestID:        req.RequestID,
		EndOfStream:      true,
		TerminationCause: fwkrh.TerminationCauseNatural,
		Completion:       &fwkrh.Completion{Text: contCompletion, FinishReason: "stop"},
	}, f.decode.GetMetadata())
	assert.Equal(t, 2, rt.started(), "ResponseBody's continuation update")
	f.p.wg.Wait()

	decode, prefill := f.nextTurn(t)
	assert.Equal(t, nextTurnBlocks(), decode)
	assert.Equal(t, fullPromptBlocks, prefill)
}
