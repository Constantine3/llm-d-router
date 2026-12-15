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

package tokenizer

import (
	"context"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/utils/clock"
	testingclock "k8s.io/utils/clock/testing"

	"github.com/llm-d/llm-d-router/pkg/common/hosting"
)

// clockOnlyRuntime is a hosted runtime whose clock the test sets; Go starts nothing.
type clockOnlyRuntime struct{ clk *testingclock.FakeClock }

func (r clockOnlyRuntime) Now() time.Time                   { return r.clk.Now() }
func (r clockOnlyRuntime) Clock() clock.WithTicker          { return r.clk }
func (r clockOnlyRuntime) Go(func())                        {}
func (r clockOnlyRuntime) Park(func() bool)                 {}
func (r clockOnlyRuntime) Hosted() bool                     { return true }
func (r clockOnlyRuntime) Local(_ any, init func() any) any { return init() }
func (r clockOnlyRuntime) Rand(string) hosting.Rand {
	return rand.New(rand.NewPCG(1, 2)) //nolint:gosec // test
}
func (r clockOnlyRuntime) Every(context.Context, string, time.Duration, func(context.Context)) {}
func (r clockOnlyRuntime) WithTimeout(parent context.Context, _ time.Duration) (context.Context, context.CancelFunc) {
	return context.WithCancel(parent)
}
func (r clockOnlyRuntime) WithDeadlineCause(parent context.Context, _ time.Time, _ error) (context.Context, context.CancelFunc) {
	return context.WithCancel(parent)
}

// Under a hosted runtime the render circuit breakers read the runtime clock, so a circuit opens
// and closes in the host's time.
func TestHostedRenderCircuitBreakersReadTheRuntimeClock(t *testing.T) {
	rt := clockOnlyRuntime{clk: testingclock.NewFakeClock(time.Unix(1_000, 0))}
	ctx := hosting.Into(context.Background(), rt)
	p, err := NewPlugin(ctx, "tok", &tokenizerPluginConfig{
		ModelName: "m",
		VLLM:      &vllmConfig{URL: "http://render.test:8000", CircuitBreaker: &circuitBreakerConfig{}},
	})
	require.NoError(t, err)
	renderer := p.backend.(renderBackend).tk.(*vllmHTTPRenderer)
	require.NotEmpty(t, renderer.breakers)
	for path, b := range renderer.breakers {
		assert.Equal(t, time.Unix(1_000, 0), b.now(), path)
	}
}
