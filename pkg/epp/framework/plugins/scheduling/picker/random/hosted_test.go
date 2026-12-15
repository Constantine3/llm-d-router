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

package random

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

// picks runs n picks of one endpoint out of eight under a hosted runtime of the given seed.
func picks(seed uint64, n int) ([]string, *streamRuntime) {
	rt := newStreamRuntime(seed)
	ctx := hosting.Into(context.Background(), rt)
	eps := testEndpoints(8)
	p := NewRandomPicker(1)
	out := make([]string, n)
	for i := range out {
		scored := make([]*fwksched.ScoredEndpoint, len(eps))
		for j := range scored {
			scored[j] = &fwksched.ScoredEndpoint{Endpoint: eps[j]}
		}
		out[i] = p.Pick(ctx, scored).TargetEndpoints[0].GetMetadata().ID.Name
	}
	return out, rt
}

// TestHostedShuffleIsTheRuntimes: under a hosted runtime the shuffle draws from the runtime's
// "picker" stream (picker.RandFor), so one seed reproduces the picks and another changes them.
func TestHostedShuffleIsTheRuntimes(t *testing.T) {
	a, rt := picks(1, 64)
	b, _ := picks(1, 64)
	c, _ := picks(2, 64)
	if len(rt.streams) != 1 || rt.streams["picker"] == nil {
		t.Fatalf("drew from streams %v, want only \"picker\"", rt.streams)
	}
	same := true
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("pick %d differs between two runtimes with the same seed: %s, %s", i, a[i], b[i])
		}
		same = same && a[i] == c[i]
	}
	if same {
		t.Error("two seeds made the same 64 picks: the shuffle does not come from the runtime")
	}
}
