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
package approximateprefix

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	k8stypes "k8s.io/apimachinery/pkg/types"

	fwkdl "github.com/llm-d/llm-d-router/pkg/epp/framework/interface/datalayer"
	"github.com/llm-d/llm-d-router/pkg/epp/framework/interface/plugin"
	fwksched "github.com/llm-d/llm-d-router/pkg/epp/framework/interface/scheduling"
)

// IndexShape restates the factory's parameter mapping and makeserver's capacity fallback. Each
// parameter set is built through ApproxPrefixCacheFactory and the plugin's own answers compared:
// the block size GetBlockSize gives for an endpoint that publishes no metrics, and the capacity
// makeserver gives an endpoint that states no CacheNumBlocks. An upstream change to either shows
// here at the next release merge.
func TestIndexShapeIsWhatTheFactoryBuilds(t *testing.T) {
	for name, params := range map[string]string{
		"defaults":           "",
		"explicit":           `{"autoTune": false, "lruCapacityPerServer": 1000, "blockSizeTokens": 128}`,
		"capacity, autoTune": `{"lruCapacityPerServer": 500}`,
		"floored":            `{"blockSizeTokens": 16}`,
		"deprecated":         `{"blockSize": 256}`,
		"both spellings":     `{"blockSize": 256, "blockSizeTokens": 96}`,
	} {
		t.Run(name, func(t *testing.T) {
			var dec *json.Decoder
			if params != "" {
				dec = plugin.StrictDecoder(json.RawMessage(params))
			}
			handle := plugin.NewEppHandle(context.Background(), nil, plugin.WithMetricsRecorder(prometheus.NewRegistry()))
			built, err := ApproxPrefixCacheFactory("p", dec, handle)
			if err != nil {
				t.Fatal(err)
			}
			p := built.(*dataProducer)
			follows, entries, block, floor, err := IndexShape([]byte(params))
			if err != nil {
				t.Fatal(err)
			}
			ep := fwksched.NewEndpoint(&fwkdl.EndpointMetadata{ID: k8stypes.NamespacedName{Name: "e"}}, fwkdl.NewMetrics(), fwkdl.NewAttributes())
			if follows != p.config.AutoTune {
				t.Errorf("followsEndpoint = %v, the plugin's AutoTune %v", follows, p.config.AutoTune)
			}
			if got := p.makeserver(ep).NumOfGPUBlocks; entries != got {
				t.Errorf("entriesPerEndpoint = %d, makeserver gives %d", entries, got)
			}
			if got := p.GetBlockSize([]fwksched.Endpoint{ep}); block != got {
				t.Errorf("blockTokens = %d, GetBlockSize gives %d", block, got)
			}
			if floor != minBlockSizeTokens {
				t.Errorf("minBlockTokens = %d, the plugin's floor %d", floor, minBlockSizeTokens)
			}
		})
	}
}

// A field the factory's strict decoder refuses is an error from IndexShape too.
func TestIndexShapeRefusesWhatTheFactoryDecoderRefuses(t *testing.T) {
	const params = `{"unknownField": 1}`
	handle := plugin.NewEppHandle(context.Background(), nil, plugin.WithMetricsRecorder(prometheus.NewRegistry()))
	if _, err := ApproxPrefixCacheFactory("p", plugin.StrictDecoder(json.RawMessage(params)), handle); err == nil {
		t.Fatal("the factory accepted an unknown field")
	}
	if _, _, _, _, err := IndexShape([]byte(params)); err == nil {
		t.Error("IndexShape accepted an unknown field")
	}
}

// IndexCapacityTiers is the factory's tier choice: an endpoint that reports both tiers is sized from
// the tiers IndexCapacityTiers names, as makeserver sizes it.
func TestIndexCapacityTiersIsWhatTheFactoryBuilds(t *testing.T) {
	for name, params := range map[string]string{
		"defaults": "",
		"hbm":      `{"capacityTiers": ["hbm"]}`,
		"cpu":      `{"capacityTiers": ["cpu"]}`,
		"both":     `{"capacityTiers": ["hbm", "cpu"]}`,
	} {
		t.Run(name, func(t *testing.T) {
			var dec *json.Decoder
			if params != "" {
				dec = plugin.StrictDecoder(json.RawMessage(params))
			}
			handle := plugin.NewEppHandle(context.Background(), nil, plugin.WithMetricsRecorder(prometheus.NewRegistry()))
			built, err := ApproxPrefixCacheFactory("p", dec, handle)
			if err != nil {
				t.Fatal(err)
			}
			p := built.(*dataProducer)
			hbm, cpu, err := IndexCapacityTiers([]byte(params))
			if err != nil {
				t.Fatal(err)
			}
			m := fwkdl.NewMetrics()
			m.CacheNumBlocks, m.CacheBlockSize = 100, 64 // 100 router blocks
			m.KvCacheMaxTokenCapacity = 64 * 300         // 300 router blocks
			ep := fwksched.NewEndpoint(&fwkdl.EndpointMetadata{ID: k8stypes.NamespacedName{Name: "e"}}, m, fwkdl.NewAttributes())
			want := p.config.LRUCapacityPerServer
			switch {
			case cpu:
				want = 300
			case hbm:
				want = 100
			}
			if got := p.makeserver(ep).NumOfGPUBlocks; got != want {
				t.Errorf("hbm=%v cpu=%v gives %d entries, makeserver gives %d", hbm, cpu, want, got)
			}
		})
	}
	if _, _, err := IndexCapacityTiers([]byte(`{"unknownField": 1}`)); err == nil {
		t.Error("IndexCapacityTiers accepted an unknown field")
	}
}
