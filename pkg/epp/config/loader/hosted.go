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
	"maps"
	"slices"

	"github.com/llm-d/llm-d-router/pkg/common/hosting"
	fwkplugin "github.com/llm-d/llm-d-router/pkg/epp/framework/interface/plugin"
)

// pluginNames returns the names of plugins in Go map order, or sorted under a hosted runtime
// (the runtime of handle's context). The order of the default profile's plugins is the order
// in which the scheduler sums the scorers' weighted scores, so it can change a tie.
func pluginNames(handle fwkplugin.Handle, plugins map[string]fwkplugin.Plugin) []string {
	names := slices.Collect(maps.Keys(plugins)) //blis:wallclock-ok sorted below when hosted; map order is upstream's outside a host
	if handle != nil && hosting.From(handle.Context()).Hosted() {
		slices.Sort(names)
	}
	return names
}
