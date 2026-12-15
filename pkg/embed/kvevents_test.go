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
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	contract "github.com/llm-d/llm-d-router/blisembed"
	"github.com/llm-d/llm-d-router/blisembed/embedtest"

	"github.com/llm-d/llm-d-router/pkg/kvevents"
)

// TestEventBatch: each contract event becomes vLLM's event of the same content, in order, with
// the batch time in float seconds; a CPU-tier store carries no tokens.
func TestEventBatch(t *testing.T) {
	at := embedtest.Epoch.Add(1500 * time.Millisecond)
	got, err := eventBatch(contract.KVBatch{Timestamp: at, Events: []contract.KVEvent{
		contract.BlockStored{Hashes: []uint64{1, 2}, Parent: 9, Tokens: []uint32{1, 2, 3, 4}, BlockSize: 2},
		contract.BlockStored{Hashes: []uint64{3}, BlockSize: 2, Tier: "cpu"},
		&contract.BlockRemoved{Hashes: []uint64{1}, Tier: "cpu"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	want := &kvevents.EventBatch{Timestamp: float64(at.UnixNano()) / 1e9, Events: []kvevents.GenericEvent{
		&kvevents.BlockStoredEvent{BlockHashes: []uint64{1, 2}, ParentHash: 9, Tokens: []uint32{1, 2, 3, 4}, BlockSize: 2},
		&kvevents.BlockStoredEvent{BlockHashes: []uint64{3}, BlockSize: 2, DeviceTier: "cpu"},
		&kvevents.BlockRemovedEvent{BlockHashes: []uint64{1}, DeviceTier: "cpu"},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("eventBatch =\n  %#v\nwant\n  %#v", got, want)
	}
}

// TestKVIndexFollowsEveryTier: the index the precise producer keeps per tier follows the
// batches ingested for it, and a clear drops every tier; a router without the producer neither
// wants events nor reports an index.
func TestKVIndexFollowsEveryTier(t *testing.T) {
	r, err := build(t, poolConfig(kvConfig))
	if err != nil {
		t.Fatal(err)
	}
	if !r.WantsKVEvents() {
		t.Fatal("WantsKVEvents is false with a precise-prefix-cache-producer")
	}
	in := r.(contract.KVIndexInspector)
	const ep = "10.0.0.1:8000"
	tokens := make([]uint32, 32)
	for i := range tokens {
		tokens[i] = uint32(i + 1)
	}
	ingest := func(ev ...contract.KVEvent) {
		t.Helper()
		if err := r.IngestKVEvents(context.Background(), ep, "test-model", contract.KVBatch{Timestamp: embedtest.Epoch, Events: ev}); err != nil {
			t.Fatal(err)
		}
	}
	tier := func(name string) map[uint64]bool {
		t.Helper()
		got, err := in.KVBlocks(ep, name)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	ingest(contract.BlockStored{Hashes: []uint64{11, 12}, Tokens: tokens, BlockSize: 16},
		contract.BlockStored{Hashes: []uint64{11}, BlockSize: 16, Tier: "cpu"})
	if got := tier(""); !reflect.DeepEqual(got, map[uint64]bool{11: true, 12: true}) {
		t.Errorf("every tier: %v", got)
	}
	if got := tier("cpu"); !reflect.DeepEqual(got, map[uint64]bool{11: true}) {
		t.Errorf("cpu tier: %v", got)
	}
	ingest(contract.BlockRemoved{Hashes: []uint64{12}})
	if got := tier("gpu"); !reflect.DeepEqual(got, map[uint64]bool{11: true}) {
		t.Errorf("gpu tier after removing 12: %v", got)
	}
	if err := r.ClearKVEvents(context.Background(), ep); err != nil {
		t.Fatal(err)
	}
	if got := tier(""); len(got) != 0 {
		t.Errorf("after the clear: %v", got)
	}

	plain, err := build(t, poolConfig(routeConfig))
	if err != nil {
		t.Fatal(err)
	}
	if plain.WantsKVEvents() {
		t.Error("WantsKVEvents without a precise-prefix-cache-producer")
	}
	if _, err := plain.(contract.KVIndexInspector).KVBlocks(ep, ""); err == nil {
		t.Error("KVBlocks without a precise-prefix-cache-producer: want an error")
	}
}

// TestKVEventsReachAnIPv6EndpointsDecision: the index stores an endpoint's blocks under
// srckvevents.PodIdentifier ("address:port", the address unbracketed), the key the producer's
// lookups use, so blocks ingested for an IPv6 endpoint's Endpoint.Address ("[ip]:port") win
// that endpoint the prefix score.
func TestKVEventsReachAnIPv6EndpointsDecision(t *testing.T) {
	rt := embedtest.NewRuntime(1)
	rt.Engines = func(r *http.Request) (*http.Response, error) {
		return embedtest.Respond(r, http.StatusOK, "text/plain", "# TYPE vllm:num_requests_waiting gauge\nvllm:num_requests_waiting{model_name=\"test-model\"} 0\n"), nil
	}
	r, err := New(context.Background(), rt, contract.Config{Flags: defaultFlags, Config: []byte(kvConfig)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Stop)
	eps := []contract.Endpoint{{Name: "a", IP: "fd00::1", Port: 8000}, {Name: "b", IP: "fd00::2", Port: 8000}}
	for _, ep := range eps {
		ep.Labels = map[string]string{"llm-d.ai/inference-serving": "true"}
		if err := r.SetEndpoint(ep, true); err != nil {
			t.Fatal(err)
		}
	}
	p := &refPool{t: t, rt: rt, r: r, model: "test-model"}
	p.settle()
	prompt := longPrompt(6, 256)
	tokens := make([]uint32, len(prompt))
	for i, tok := range prompt {
		tokens[i] = uint32(tok)
	}
	hashes := make([]uint64, len(prompt)/16)
	for i := range hashes {
		hashes[i] = uint64(9000 + i)
	}
	cached := eps[1].Address()
	if err := r.IngestKVEvents(context.Background(), cached, "test-model", contract.KVBatch{Timestamp: embedtest.Epoch,
		Events: []contract.KVEvent{contract.BlockStored{Hashes: hashes, Tokens: tokens, BlockSize: 16}}}); err != nil {
		t.Fatal(err)
	}
	p.settle()
	if got, err := r.(contract.KVIndexInspector).KVBlocks(cached, ""); err != nil || len(got) != len(hashes) {
		t.Fatalf("KVBlocks(%s) = %d blocks, %v; want %d", cached, len(got), err, len(hashes))
	}
	d, _ := p.route(prompt, false)
	other := eps[0].Address()
	if d.Scores[cached] <= d.Scores[other] {
		t.Errorf("scores %v: want %s, which holds the prompt's blocks, above %s", d.Scores, cached, other)
	}
	if d.Endpoint != cached {
		t.Errorf("routed to %q, want %q", d.Endpoint, cached)
	}
}

// TestNonLoopbackZMQEndpointIsRefusedAsTheRouterRefusesIt: kvevents.NewPool refuses a
// kvEventsConfig.zmqEndpoint that binds a non-loopback address unless allowUntrustedPublishers
// is set. The hosted producer builds no pool, so the hosted router applies the same check: the
// configuration loads where the deployment's does, and fails where it fails.
func TestNonLoopbackZMQEndpointIsRefusedAsTheRouterRefusesIt(t *testing.T) {
	const allow = "      allowUntrustedPublishers: true\n"
	if !strings.Contains(kvConfig, allow) {
		t.Fatal("kvConfig no longer sets allowUntrustedPublishers")
	}
	untrusted := strings.Replace(kvConfig, allow, "", 1)
	if _, err := build(t, poolConfig(untrusted)); err == nil || !strings.Contains(err.Error(), "binds a non-loopback address") {
		t.Errorf("zmqEndpoint tcp://0.0.0.0:5557 without allowUntrustedPublishers: want the router's refusal, got %v", err)
	}
	for _, ok := range []string{kvConfig, strings.Replace(untrusted, "tcp://0.0.0.0:5557", "tcp://127.0.0.1:5557", 1)} {
		if _, err := build(t, poolConfig(ok)); err != nil {
			t.Errorf("want the configuration accepted: %v", err)
		}
	}
}
