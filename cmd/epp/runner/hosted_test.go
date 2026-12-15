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

package runner

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"k8s.io/utils/clock"
	testclock "k8s.io/utils/clock/testing"

	"github.com/llm-d/llm-d-router/pkg/common/hosting"
	"github.com/llm-d/llm-d-router/pkg/epp/datastore"
	"github.com/llm-d/llm-d-router/pkg/epp/flowcontrol/contracts"
	fcregistry "github.com/llm-d/llm-d-router/pkg/epp/flowcontrol/registry"
	"github.com/llm-d/llm-d-router/pkg/epp/framework/interface/flowcontrol"
	runserver "github.com/llm-d/llm-d-router/pkg/epp/server"
)

// clockRuntime is the real runtime with its clock replaced.
type clockRuntime struct {
	hosting.Runtime
	clk clock.WithTicker
}

func (r clockRuntime) Clock() clock.WithTicker { return r.clk }

// TestFlowRegistryRunsOnTheContextsRuntimeClock: the flow registry initAdmissionControl builds
// ages idle flows on the clock of the context's hosting runtime. An idle flow is collected once
// that clock passes the GC timeout, while the wall clock has not moved that far.
func TestFlowRegistryRunsOnTheContextsRuntimeClock(t *testing.T) {
	fake := testclock.NewFakeClock(time.Unix(0, 0))
	ctx, cancel := context.WithCancel(hosting.Into(context.Background(), clockRuntime{Runtime: hosting.Real, clk: fake}))
	defer cancel()
	opts := runserver.NewOptions()
	opts.PoolName = testPoolName
	opts.ConfigText = `apiVersion: llm-d.ai/v1
kind: EndpointPickerConfig
featureGates:
- flowControl
flowControl:
  priorityBands:
  - priority: 0
`
	r := NewRunner()
	rawConfig, err := r.parseConfigurationPhaseOne(ctx, opts)
	require.NoError(t, err)
	ds := datastore.NewDatastore(ctx, r.setupMetricsCollection(opts))
	eppConfig, err := r.parseConfigurationPhaseTwo(ctx, rawConfig, ds, opts.RefreshMetricsInterval)
	require.NoError(t, err)

	_, _, plane, _ := r.initAdmissionControl(ctx, opts, eppConfig, &drainEndpointCandidates{}, "test-ns/"+testPoolName)
	registry, ok := plane.(*fcregistry.FlowRegistry)
	require.True(t, ok, "control plane is %T", plane)

	key := flowcontrol.FlowKey{ID: "idle-flow", Priority: 0}
	require.NoError(t, registry.WithConnection(key, func(contracts.ActiveFlowConnection) error { return nil }))
	_, err = registry.ManagedQueue(key)
	require.NoError(t, err)

	registry.ExecuteGCCycle() // marks the flow idle at the runtime clock's time
	fake.Step(registry.FlowGCTimeout() + time.Second)
	registry.ExecuteGCCycle()
	_, err = registry.ManagedQueue(key)
	require.True(t, errors.Is(err, contracts.ErrFlowInstanceNotFound), "the idle flow survived the runtime clock's GC timeout: %v", err)
}
