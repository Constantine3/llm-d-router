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

package embed

import (
	"context"
	"encoding/json"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/types"

	fwkplugin "github.com/llm-d/llm-d-router/pkg/epp/framework/interface/plugin"
	"github.com/llm-d/llm-d-router/pkg/epp/framework/plugins/requesthandling/dataproducer/tokenizer"
)

// TestTokenProducerRefusalTracksThePlugin ties hostingRefusal's copy of the token-producer config
// to the plugin: the parameters that make the real plugin start its model-limit probe loop are
// the ones refused, and the ones that do not are admitted. A renamed field or json tag on either
// side fails it.
func TestTokenProducerRefusalTracksThePlugin(t *testing.T) {
	for _, on := range []bool{false, true} {
		params := fmt.Sprintf(`{"modelName":"m","vllm":{"endpointDiscovery":{"discoverModelLimits":%v}}}`, on)

		ctx, cancel := context.WithCancel(context.Background())
		before := probeLoops()
		handle := fwkplugin.NewEppHandle(ctx, func() []types.NamespacedName { return nil })
		if _, err := tokenizer.PluginFactory(tokenizer.PluginType, fwkplugin.StrictDecoder([]byte(params)), handle); err != nil {
			cancel()
			t.Fatalf("%s: the real plugin does not build: %v", params, err)
		}
		// The go statement registers the goroutine before PluginFactory returns, so a new probe
		// loop is in this dump; probeLoops also counts it before it has started to run.
		started := newLoops(before, probeLoops()) > 0
		cancel()
		if started != on {
			t.Fatalf("%s: the real plugin started its probe loop = %v, want %v", params, started, on)
		}
		for deadline := time.Now().Add(5 * time.Second); newLoops(before, probeLoops()) > 0; time.Sleep(time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatal("the probe loop did not stop")
			}
		}

		var m map[string]any
		if err := json.Unmarshal([]byte(params), &m); err != nil {
			t.Fatal(err)
		}
		err := hostingRefusal(configDoc{plugins: []pluginSpec{{Type: "token-producer", Parameters: m}}, pluginsOK: true})
		if refused := err != nil && strings.Contains(err.Error(), "discoverModelLimits"); refused != started {
			t.Fatalf("%s: refused = %v (%v), but the real plugin started its probe loop = %v", params, refused, err, started)
		}
	}
}

// probeLoops returns the IDs of the goroutines that run the token-producer's model-limit probe
// loop. A goroutine that has not run yet shows only the wrapper of NewPlugin's go statement, so
// that frame counts too; it is NewPlugin's only go statement.
func probeLoops() map[string]bool {
	buf := make([]byte, 1<<20)
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) {
			buf = buf[:n]
			break
		}
		buf = make([]byte, 2*len(buf))
	}
	ids := map[string]bool{}
	for _, g := range strings.Split(string(buf), "\n\n") {
		if !strings.Contains(g, "tokenizer.(*discoveredEndpointPicker).watchModelLimits(") &&
			!strings.Contains(g, "tokenizer.NewPlugin.gowrap") {
			continue
		}
		if id, _, ok := strings.Cut(strings.TrimPrefix(g, "goroutine "), " "); ok {
			ids[id] = true
		}
	}
	return ids
}

// newLoops counts the probe loops in now that are not in before.
func newLoops(before, now map[string]bool) int {
	n := 0
	for id := range now {
		if !before[id] {
			n++
		}
	}
	return n
}
