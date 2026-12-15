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

package maxscore

import (
	"context"
	"fmt"
	"math/rand/v2"
	"testing"

	k8stypes "k8s.io/apimachinery/pkg/types"

	"github.com/llm-d/llm-d-router/pkg/common/hosting"
	fwkdl "github.com/llm-d/llm-d-router/pkg/epp/framework/interface/datalayer"
	fwksched "github.com/llm-d/llm-d-router/pkg/epp/framework/interface/scheduling"
)

// streamRuntime is a hosted runtime whose only behaviour is its named random streams, seeded by
// the runtime's seed, and its per-runtime Local store.
type streamRuntime struct {
	hosting.Runtime
	seed    uint64
	streams map[string]*rand.Rand
	locals  map[any]any
}

func newStreamRuntime(seed uint64) *streamRuntime {
	return &streamRuntime{Runtime: hosting.Real, seed: seed, streams: map[string]*rand.Rand{}, locals: map[any]any{}}
}

func (r *streamRuntime) Hosted() bool { return true }
func (r *streamRuntime) Rand(name string) hosting.Rand {
	if r.streams[name] == nil {
		r.streams[name] = rand.New(rand.NewPCG(r.seed, 7)) //nolint:gosec // test
	}
	return r.streams[name]
}
func (r *streamRuntime) Local(key any, init func() any) any {
	if _, ok := r.locals[key]; !ok {
		r.locals[key] = init()
	}
	return r.locals[key]
}

func testEndpoints(n int) []fwksched.Endpoint {
	eps := make([]fwksched.Endpoint, n)
	for i := range eps {
		eps[i] = fwksched.NewEndpoint(&fwkdl.EndpointMetadata{ID: k8stypes.NamespacedName{Name: fmt.Sprintf("pod%d", i)}}, nil, nil)
	}
	return eps
}

// TestHostedRoundRobinIsTheRuntimes: under a hosted runtime the tie-break counter is the
// runtime's own (picker.RandFor), so two hosted routers picking from the same pool in one process
// each rotate through the pool from its first endpoint by name, in name order, however their
// picks interleave. With the process-wide counter they would share one rotation.
func TestHostedRoundRobinIsTheRuntimes(t *testing.T) {
	const n = 4
	eps := testEndpoints(n)
	p := NewMaxScorePicker(1)
	ctxs := []context.Context{
		hosting.Into(context.Background(), newStreamRuntime(1)),
		hosting.Into(context.Background(), newStreamRuntime(1)),
	}
	for i := 0; i < 3*n; i++ {
		for r, ctx := range ctxs {
			scored := make([]*fwksched.ScoredEndpoint, n)
			for j := range scored {
				scored[j] = &fwksched.ScoredEndpoint{Endpoint: eps[(j+i)%n], Score: 1}
			}
			got := p.Pick(ctx, scored).TargetEndpoints[0].GetMetadata().ID.Name
			if want := fmt.Sprintf("pod%d", i%n); got != want {
				t.Fatalf("runtime %d pick %d chose %s, want %s", r, i, got, want)
			}
		}
	}
}
