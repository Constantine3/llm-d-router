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

package picker

import (
	"context"

	"github.com/llm-d/llm-d-router/pkg/common/hosting"
)

type pickerRandKey struct{}

// Rand is the picker random source that RandFor returns: the methods of PickerRand's type that
// the pickers call.
type Rand interface {
	Float64() float64
	Shuffle(n int, swap func(i, j int))
	NextCounter(poolKey uint64) int
}

// RandFor returns the picker random source of the runtime on ctx: PickerRand for a process, or a
// per-runtime source for a hosted runtime. The hosted source draws from the runtime's "picker"
// stream and holds its own per-pool round-robin counters, so two hosted routers in one process
// never share a draw or a counter.
func RandFor(ctx context.Context) Rand {
	rt := hosting.From(ctx)
	if !rt.Hosted() {
		return PickerRand //blis:wallclock-ok process runtime: upstream's shared source
	}
	return rt.Local(pickerRandKey{}, func() any { return &lockedRand{rand: rt.Rand("picker")} }).(*lockedRand)
}
