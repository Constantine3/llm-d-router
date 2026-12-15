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
	"slices"
	"strings"

	"github.com/llm-d/llm-d-router/pkg/common/hosting"
	fwksched "github.com/llm-d/llm-d-router/pkg/epp/framework/interface/scheduling"
)

// hostedPickOrder replaces the Go map order in which runPickerPlugin lists the candidates, which
// is the tie order pickers see, with a seeded shuffle of the ID order under a hosted runtime: a
// uniformly random order that one seed reproduces. Not hosted, the order is upstream's.
//
// Only the pointer slice the picker reads is permuted. The storage array and the endpoints it
// was scoped from stay index-aligned, so runPickerPlugin restores storage after Pick as upstream
// does; the storage order reaches ScoredCandidates, whose readers take maxima.
func hostedPickOrder(ctx context.Context, scoredEndpoints []*fwksched.ScoredEndpoint) {
	rt := hosting.From(ctx)
	if !rt.Hosted() {
		return
	}
	slices.SortFunc(scoredEndpoints, func(a, b *fwksched.ScoredEndpoint) int {
		return strings.Compare(a.GetMetadata().ID.String(), b.GetMetadata().ID.String())
	})
	rt.Rand("scheduler-map-order").Shuffle(len(scoredEndpoints), func(a, b int) {
		scoredEndpoints[a], scoredEndpoints[b] = scoredEndpoints[b], scoredEndpoints[a]
	})
}
