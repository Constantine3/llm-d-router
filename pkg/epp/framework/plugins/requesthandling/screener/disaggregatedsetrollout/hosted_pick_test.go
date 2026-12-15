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

package disaggregatedsetrollout

import (
	"context"
	"fmt"
	"math/rand/v2"
	"strconv"
	"testing"

	"github.com/llm-d/llm-d-router/pkg/common/hosting"
	fwksched "github.com/llm-d/llm-d-router/pkg/epp/framework/interface/scheduling"
)

func TestPickWeightedRevisionHosted(t *testing.T) {
	shares := map[string]float64{"v1": 0.75, "v2": 0.25}
	if got := pickWeightedRevision(shares, 0, true); got != "v1" {
		t.Fatalf("draw 0 selected %q, want v1", got)
	}
	if got := pickWeightedRevision(shares, 0.9, true); got != "v2" {
		t.Fatalf("draw 0.9 selected %q, want v2", got)
	}
}

// TestPickWeightedRevisionSumOrderFollowsTheRuntime: the order in which shares are summed can move
// a draw that lies on a cumulative boundary. The shares 0.1, 0.2 and 0.3 sum to 0.6000000000000001
// in sorted order and to 0.5999999999999999 when the map walk starts at v2, and the draw 1/6 puts
// x = draw * total on either side of the first cumulative share (0.1) accordingly. Not hosted,
// pickWeightedRevision keeps upstream's map-order sum, so both answers occur; hosted, the sum is
// in sorted order, so every run gives the sorted-sum answer.
func TestPickWeightedRevisionSumOrderFollowsTheRuntime(t *testing.T) {
	shares := map[string]float64{"v1": 0.1, "v2": 0.2, "v3": 0.3}
	const draw = 1.0 / 6

	sortedSum := (shares["v1"] + shares["v2"]) + shares["v3"]
	rotatedSum := (shares["v2"] + shares["v3"]) + shares["v1"]
	if (draw*sortedSum < shares["v1"]) == (draw*rotatedSum < shares["v1"]) {
		t.Fatalf("the vector does not exercise summation order: sums %v and %v", sortedSum, rotatedSum)
	}
	want := "v2"
	if draw*sortedSum < shares["v1"] {
		want = "v1"
	}

	const runs = 4000
	notHosted, hosted := map[string]int{}, map[string]int{}
	for i := 0; i < runs; i++ {
		notHosted[pickWeightedRevision(shares, draw, false)]++
		hosted[pickWeightedRevision(shares, draw, true)]++
	}
	if len(notHosted) != 2 || notHosted["v1"] == 0 || notHosted["v2"] == 0 {
		t.Errorf("not hosted must keep upstream's map-order sum and so give both v1 and v2; got %v", notHosted)
	}
	if hosted[want] != runs {
		t.Errorf("hosted runs must all give the sorted-sum answer %q; got %v", want, hosted)
	}
}

// TestDrawWithinSumOrderFollowsTheRuntime: drawWithin sums the shares as pickWeightedRevision
// does, and the order of that sum moves the rescaled draw in its last bits. Not hosted, it keeps
// upstream's map-order sum, so both rescaled values occur; hosted, the sum is in sorted order, so
// every run gives the same value.
func TestDrawWithinSumOrderFollowsTheRuntime(t *testing.T) {
	shares := map[string]float64{"v1": 0.1, "v2": 0.2, "v3": 0.3}
	const draw = 0.25

	const runs = 4000
	notHosted, hosted := map[float64]int{}, map[float64]int{}
	for i := 0; i < runs; i++ {
		notHosted[drawWithin(shares, "v2", draw, false)]++
		hosted[drawWithin(shares, "v2", draw, true)]++
	}
	if len(notHosted) != 2 {
		t.Fatalf("not hosted must keep upstream's map-order sum and so give two values on this vector; got %v", notHosted)
	}
	want := (draw*sortedTotal(shares, []string{"v1", "v2", "v3"}) - shares["v1"]) / shares["v2"]
	if len(hosted) != 1 || hosted[want] != runs {
		t.Errorf("hosted runs must all give the sorted-sum value %v; got %v", want, hosted)
	}
}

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

// revisionDraws makes n weighted revision draws under a hosted runtime of the given seed.
func revisionDraws(seed uint64, n int) ([]string, *streamRuntime) {
	rt := &streamRuntime{Runtime: hosting.Real, seed: seed, streams: map[string]*rand.Rand{}}
	ctx := hosting.Into(context.Background(), rt)
	screener := newTestScreener(validConfig())
	shares := map[string]float64{"v1": 0.5, "v2": 0.5}
	out := make([]string, n)
	for i := range out {
		request := &fwksched.InferenceRequest{RequestID: strconv.Itoa(i), Headers: map[string]string{}}
		drawn, _, source := screener.chooseRevision(ctx, request, nil, shares)
		if source != sourceRandom {
			panic(fmt.Sprintf("draw %d came from %v, want the weighted random draw", i, source))
		}
		out[i] = drawn
	}
	return out, rt
}

// TestHostedRevisionDrawIsTheRuntimes: under a hosted runtime the weighted revision draw comes
// from the runtime's stream named after the plugin type, so one seed reproduces the revisions and
// another changes them; process-wide randomness is never read.
func TestHostedRevisionDrawIsTheRuntimes(t *testing.T) {
	a, rt := revisionDraws(1, 64)
	b, _ := revisionDraws(1, 64)
	c, _ := revisionDraws(2, 64)
	if len(rt.streams) != 1 || rt.streams[PluginType] == nil {
		t.Fatalf("drew from streams %v, want only %q", rt.streams, PluginType)
	}
	same := true
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("draw %d differs between two runtimes with the same seed: %s, %s", i, a[i], b[i])
		}
		same = same && a[i] == c[i]
	}
	if same {
		t.Error("two seeds drew the same 64 revisions: the draw does not come from the runtime")
	}
}
