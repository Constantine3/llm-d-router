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

package datalayer

import (
	"context"
	"time"

	"github.com/llm-d/llm-d-router/pkg/common/hosting"
	fwkdl "github.com/llm-d/llm-d-router/pkg/epp/framework/interface/datalayer"
)

// hostedSchedule is the Ticker a hosted runtime's collector gets: Start hands the polls to the
// runtime's Every instead of running a goroutine of its own. It never ticks.
type hostedSchedule struct {
	rt       hosting.Runtime
	interval time.Duration
}

func (hostedSchedule) Channel() <-chan time.Time { return nil }
func (hostedSchedule) Stop()                     {}

// collectorTicker returns the collector's Ticker for a poll every interval: a hostedSchedule
// under a hosted runtime, a time.Ticker otherwise.
func collectorTicker(ctx context.Context, interval time.Duration) Ticker {
	if rt := hosting.From(ctx); rt.Hosted() {
		return hostedSchedule{rt: rt, interval: interval}
	}
	return NewTimeTicker(interval)
}

// startHosted runs poll on the runtime's Every until ctx is done. The loop name is
// "datalayer-collector/<endpoint ID>": a host recognizes collector loops by it (scrape jitter,
// warm start, idle fast-forward). No goroutine runs, so Stop has nothing to wait for. c.mu is held.
func (c *Collector) startHosted(ctx context.Context, s hostedSchedule, ep fwkdl.Endpoint, poll func(context.Context) bool) {
	close(c.done)
	s.rt.Every(ctx, "datalayer-collector/"+ep.GetMetadata().GetID().String(), s.interval, func(ctx context.Context) {
		poll(ctx)
	})
}
