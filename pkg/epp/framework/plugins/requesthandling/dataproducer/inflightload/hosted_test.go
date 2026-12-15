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

package inflightload

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/llm-d/llm-d-router/pkg/common/hosting"
	"github.com/llm-d/llm-d-router/pkg/epp/framework/interface/datalayer"
	fwkrh "github.com/llm-d/llm-d-router/pkg/epp/framework/interface/requesthandling"
	fwksched "github.com/llm-d/llm-d-router/pkg/epp/framework/interface/scheduling"
	attrconcurrency "github.com/llm-d/llm-d-router/pkg/epp/framework/plugins/datalayer/attribute/concurrency"
	testutils "github.com/llm-d/llm-d-router/test/utils"
)

// steppedRuntime is a hosted runtime whose clock moves only when the test moves it.
type steppedRuntime struct {
	hosting.Runtime
	unix atomic.Int64
}

func (r *steppedRuntime) Hosted() bool   { return true }
func (r *steppedRuntime) Now() time.Time { return time.Unix(r.unix.Load(), 0) }

// TestInFlightLoadProducer_HostedCompletionRateFollowsTheRuntimeClock: the completion rate the
// scorers read (prefix-cache affinity among them) is recorded and read on the runtime clock, at
// the prefill handoff and at the end of the stream, through the endpoint attribute and the
// cross-replica state. On the wall clock a completion recorded at simulated time is out of the
// window at wall time, and the other way round.
func TestInFlightLoadProducer_HostedCompletionRateFollowsTheRuntimeClock(t *testing.T) {
	t.Parallel()
	rt := &steppedRuntime{Runtime: hosting.Real}
	rt.unix.Store(1_000_000)
	ctx, cancel := context.WithCancel(hosting.Into(context.Background(), rt))
	t.Cleanup(cancel)
	p, err := InFlightLoadProducerFactory("inflight-load-producer", nil, testutils.NewTestHandle(ctx))
	require.NoError(t, err)
	producer := p.(*InFlightLoadProducer)

	prefill, decode := newStubSchedulingEndpoint("prefill-endpoint"), newStubSchedulingEndpoint("decode-endpoint")
	for _, ep := range []*stubSchedulingEndpoint{prefill, decode} {
		require.NoError(t, producer.Extract(ctx, datalayer.EndpointEvent{Type: datalayer.EventAddOrUpdate, Endpoint: ep}))
	}
	rate := func(ep *stubSchedulingEndpoint) float64 {
		val, ok := ep.Get(producer.dk)
		require.True(t, ok)
		return val.(*attrconcurrency.InFlightLoad).CompletionsPerSecond
	}
	spec := producer.CrossReplicaState()

	res := &fwksched.SchedulingResult{
		PrefillProfileName: "prefill",
		PrimaryProfileName: "decode",
		ProfileResults: map[string]*fwksched.ProfileRunResult{
			"prefill": {TargetEndpoints: []fwksched.Endpoint{prefill}},
			"decode":  {TargetEndpoints: []fwksched.Endpoint{decode}},
		},
	}
	req := makeTokenRequest("hosted-rate", 4)
	require.NoError(t, producer.PreRequest(ctx, req, res))
	req.SchedulingResult = res
	producer.ResponseBody(ctx, req, &fwkrh.Response{StartOfStream: true}, nil)
	producer.ResponseBody(ctx, req, &fwkrh.Response{EndOfStream: true}, nil)

	rt.unix.Add(1)
	want := 1.0 / completionFallbackWindowSeconds
	require.InDelta(t, want, rate(prefill), 1e-9, "prefill completion at the handoff, on the runtime clock")
	require.InDelta(t, want, rate(decode), 1e-9, "decode completion at the end of the stream, on the runtime clock")
	require.InDelta(t, want, spec.Read(fullEndpointName("decode-endpoint")).(*attrconcurrency.InFlightLoad).CompletionsPerSecond, 1e-9,
		"cross-replica state reads the runtime clock")

	rt.unix.Add(completionFallbackWindowSeconds)
	require.Zero(t, rate(decode), "the completion leaves the window when the runtime clock passes it")
}
