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

package metrics

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/llm-d/llm-d-router/pkg/common/hosting"
	fwkdl "github.com/llm-d/llm-d-router/pkg/epp/framework/interface/datalayer"
	sourcemetrics "github.com/llm-d/llm-d-router/pkg/epp/framework/plugins/datalayer/source/metrics"
)

// fixedClockRuntime is the real runtime with a clock that stands still.
type fixedClockRuntime struct {
	hosting.Runtime
	now time.Time
}

func (r fixedClockRuntime) Now() time.Time { return r.now }
func (fixedClockRuntime) Hosted() bool     { return true }

// TestExtractorStampsTheRuntimeClock: a scrape's UpdateTime and every sample it records read the
// runtime clock on the context, so a hosted router's samples age in the host's time.
func TestExtractorStampsTheRuntimeClock(t *testing.T) {
	now := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
	ctx := hosting.Into(t.Context(), fixedClockRuntime{Runtime: hosting.Real, now: now})
	extractor := newSampleExtractor(t)
	ep := fwkdl.NewEndpoint(nil, nil)
	require.NoError(t, extractor.Extract(ctx, fwkdl.PollInput[sourcemetrics.PrometheusMetricMap]{
		Payload: sourcemetrics.PrometheusMetricMap{
			defaultTotalQueuedRequestsMetric:    gaugeFamily(5),
			defaultTotalRunningRequestsMetric:   gaugeFamily(2),
			defaultKvCacheUsagePercentageMetric: gaugeFamily(0.4),
			sampleCustomMetric:                  gaugeFamily(9),
		},
		Endpoint: ep,
	}))
	assert.Equal(t, now, ep.GetMetrics().UpdateTime)
	assert.Equal(t, fwkdl.ScalarSample{Value: 5, ScrapeTime: now}, scalarSample(t, ep, fwkdl.ScalarFieldWaitingQueueSize))
	assert.Equal(t, fwkdl.ScalarSample{Value: 9, ScrapeTime: now}, customSample(t, ep, sampleCustomKey))
}
