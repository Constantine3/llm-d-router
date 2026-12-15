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

package loader

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	configapiv1 "github.com/llm-d/llm-d-router/apix/config/v1"
	"github.com/llm-d/llm-d-router/pkg/common/hosting"
	fwkplugin "github.com/llm-d/llm-d-router/pkg/epp/framework/interface/plugin"
	testutils "github.com/llm-d/llm-d-router/test/utils"
)

type hostedRuntime struct{ hosting.Runtime }

func (hostedRuntime) Hosted() bool { return true }

// TestHostedDefaultProfileIsInNameOrder: under a hosted runtime, a configuration with no
// scheduling profiles gets a default profile whose plugins are in name order, every time. The
// order is the order in which the scheduler sums the weighted scores.
func TestHostedDefaultProfileIsInNameOrder(t *testing.T) {
	want := []string{"picker", "scorer-a", "scorer-b", "scorer-c", "scorer-d", "scorer-e", "scorer-f"}
	registerTestPlugins(t)
	ctx := hosting.Into(context.Background(), hostedRuntime{hosting.Real})
	for i := 0; i < 50; i++ {
		handle := testutils.NewTestHandle(ctx)
		plugins := map[string]fwkplugin.Plugin{"picker": &mockPicker{mockPlugin{t: fwkplugin.TypedName{Type: "p", Name: "picker"}}}}
		for _, s := range want[1:] {
			plugins[s] = &mockScorer{mockPlugin{t: fwkplugin.TypedName{Type: "s", Name: s}}}
		}
		for name, p := range plugins {
			handle.AddPlugin(name, p)
		}
		cfg := &configapiv1.EndpointPickerConfig{}
		require.NoError(t, ensureSchedulingLayer(cfg, handle, plugins))
		got := make([]string, 0, len(cfg.SchedulingProfiles[0].Plugins))
		for _, ref := range cfg.SchedulingProfiles[0].Plugins {
			got = append(got, ref.PluginRef)
		}
		require.Equal(t, want, got, fmt.Sprintf("run %d", i))
	}
}
