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

package scheduling

import (
	"context"
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"

	k8stypes "k8s.io/apimachinery/pkg/types"

	"github.com/llm-d/llm-d-router/pkg/common/hosting"
	"github.com/llm-d/llm-d-router/pkg/epp/datalayer"
	fwkdl "github.com/llm-d/llm-d-router/pkg/epp/framework/interface/datalayer"
	fwkplugin "github.com/llm-d/llm-d-router/pkg/epp/framework/interface/plugin"
	fwksched "github.com/llm-d/llm-d-router/pkg/epp/framework/interface/scheduling"
)

// streamRuntime is a hosted runtime whose only behaviour is its named random streams, seeded by
// the runtime's seed.
type streamRuntime struct {
	hosting.Runtime
	seed    uint64
	streams map[string]*rand.Rand
}

func (r *streamRuntime) Hosted() bool { return true }
func (r *streamRuntime) Rand(name string) hosting.Rand {
	if r.streams[name] == nil {
		r.streams[name] = rand.New(rand.NewPCG(r.seed, 7)) //nolint:gosec // test
	}
	return r.streams[name]
}

// orderPicker records the order in which it is offered the candidates and picks the first.
type orderPicker struct{ orders []string }

func (p *orderPicker) TypedName() fwkplugin.TypedName {
	return fwkplugin.TypedName{Type: "order-picker", Name: "order-picker"}
}

func (p *orderPicker) Pick(_ context.Context, scored []*fwksched.ScoredEndpoint) *fwksched.ProfileRunResult {
	names := make([]string, len(scored))
	for i, s := range scored {
		names[i] = s.GetMetadata().ID.Name
	}
	p.orders = append(p.orders, strings.Join(names, ","))
	return &fwksched.ProfileRunResult{TargetEndpoints: []fwksched.Endpoint{scored[0].Endpoint}}
}

// pickerOrders runs pickerRequests requests over twelve equal-score endpoints through one profile and returns
// the candidate orders its picker saw. A nil runtime runs as a process.
func pickerOrders(t *testing.T, rt hosting.Runtime) []string {
	t.Helper()
	ctx := context.Background()
	if rt != nil {
		ctx = hosting.Into(ctx, rt)
	}
	scorer := &testPlugin{TypeRes: "test", ScoreRes: 1}
	picker := &orderPicker{}
	profile := NewSchedulerProfile().WithScorers(NewWeightedScorer(scorer, 1)).WithPicker(picker)
	eps := make([]fwksched.Endpoint, 12)
	for i := range eps {
		eps[i] = fwksched.NewEndpoint(&fwkdl.EndpointMetadata{ID: k8stypes.NamespacedName{Name: fmt.Sprintf("pod%02d", i)}}, nil, nil)
	}
	for i := range pickerRequests {
		res, err := profile.Run(ctx, &fwksched.InferenceRequest{TargetModel: "m", RequestID: strconv.Itoa(i)}, eps)
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		if len(res.ScoredCandidates) != len(eps) {
			t.Fatalf("got %d scored candidates, want %d", len(res.ScoredCandidates), len(eps))
		}
		for j, c := range res.ScoredCandidates {
			if _, scoped := c.Endpoint.(*datalayer.ScopedEndpoint); scoped {
				t.Fatalf("scored candidate %d is still scoped", j)
			}
		}
	}
	return picker.orders
}

// TestHostedPickerOrderIsTheRuntimes: the candidates reach the picker in Go map order, which is
// the tie order of every picker. Under a hosted runtime the order is a shuffle of the ID order
// drawn from the runtime's "scheduler-map-order" stream, so one seed reproduces it and another
// changes it. Not hosted, the order stays Go map order and so varies between requests.
// pickerRequests is the number of requests pickerOrders runs.
const pickerRequests = 16

func TestHostedPickerOrderIsTheRuntimes(t *testing.T) {
	rtA := &streamRuntime{Runtime: hosting.Real, seed: 1, streams: map[string]*rand.Rand{}}
	a := pickerOrders(t, rtA)
	b := pickerOrders(t, &streamRuntime{Runtime: hosting.Real, seed: 1, streams: map[string]*rand.Rand{}})
	c := pickerOrders(t, &streamRuntime{Runtime: hosting.Real, seed: 2, streams: map[string]*rand.Rand{}})
	if len(rtA.streams) != 1 || rtA.streams["scheduler-map-order"] == nil {
		t.Fatalf("drew from streams %v, want only \"scheduler-map-order\"", rtA.streams)
	}
	same := true
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("request %d: the picker saw %s and %s under two runtimes with the same seed", i, a[i], b[i])
		}
		same = same && a[i] == c[i]
	}
	if same {
		t.Error("two seeds gave the picker the same 16 orders: the order does not come from the runtime")
	}
	distinct := map[string]bool{}
	for _, o := range pickerOrders(t, nil) {
		distinct[o] = true
	}
	if len(distinct) < 2 {
		t.Errorf("not hosted, the picker saw one order in %d requests; want Go map order, which varies", pickerRequests)
	}
}
