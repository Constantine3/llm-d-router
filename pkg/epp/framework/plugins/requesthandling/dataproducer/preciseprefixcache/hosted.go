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

package preciseprefixcache

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"iter"
	"maps"
	"slices"
	"sync"

	"github.com/llm-d/llm-d-router/pkg/common/hosting"
	"github.com/llm-d/llm-d-router/pkg/kvcache/kvblock"
	"github.com/llm-d/llm-d-router/pkg/kvevents"
)

// Under a hosted runtime (hosting.From(ctx).Hosted()) New builds the producer as it does for
// kvEventsSourceRef: its index consumes batches through upstream's kvevents.NewIndexConsumer, with
// no queues, no workers and no ZMQ subscriber, and endpoint discovery subscribes nothing. The host
// delivers the KV events with HostedIngest and HostedClearPod. Pods are identified as the
// producer then matches them: srckvevents.PodIdentifier ("address:port", plus "/rank-N" for an
// endpoint with RankByHeader). The indexer and speculative-index loops run on the runtime (Go,
// Park, its clock), so speculative hints expire in the host's time, judged by
// kvcache.SpeculativeIndex.Match; nothing needs sweeping before an index read.

// hostedEngineKeys maps the index's engine keys (namespaced by model, kvevents.EngineKey) back to
// the block hashes the engines published, so HostedPodBlocks reports what the host delivered. An
// entry is dropped once the index no longer maps its key.
type hostedEngineKeys struct {
	mu  sync.Mutex
	raw map[kvblock.BlockHash]uint64
}

// errNotHosted is returned by the Hosted* methods of a producer built without a hosted runtime.
var errNotHosted = errors.New("precise-prefix-cache-producer: not built under a hosted runtime")

// hostedPool returns the pool a hosted producer applies events to, or nil for a process producer.
func (p *Producer) hostedPool() *kvevents.Pool {
	if p.sharedEvents != nil && hosting.From(p.subscriberCtx).Hosted() {
		return p.sharedEvents
	}
	return nil
}

// HostedIngest applies one batch of KV events that the engine serving podIdentifier (the
// srckvevents.PodIdentifier of the endpoint) published for modelName. Batches of one pod must
// arrive in emission order. It returns an error on a nil batch, a done ctx, or a producer not
// built under a hosted runtime.
func (p *Producer) HostedIngest(ctx context.Context, podIdentifier, modelName string, batch *kvevents.EventBatch) error {
	pool := p.hostedPool()
	if pool == nil {
		return errNotHosted
	}
	if batch == nil {
		return errors.New("precise-prefix-cache-producer: nil event batch")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := pool.ProcessEvents(ctx, kvevents.EventSource{Endpoint: podIdentifier, ModelName: modelName}, *batch); err != nil {
		return err
	}
	p.hostedKeys.mu.Lock()
	defer p.hostedKeys.mu.Unlock()
	if p.hostedKeys.raw == nil {
		p.hostedKeys.raw = map[kvblock.BlockHash]uint64{}
	}
	for _, event := range batch.Events {
		switch ev := event.(type) {
		case *kvevents.BlockStoredEvent:
			for _, hash := range ev.BlockHashes {
				p.hostedKeys.raw[kvevents.EngineKey(modelName, hash)] = hash
			}
		case *kvevents.BlockRemovedEvent:
			for _, hash := range ev.BlockHashes {
				p.forgetUnheldLocked(kvevents.EngineKey(modelName, hash))
			}
		case *kvevents.AllBlocksClearedEvent:
			p.forgetAllUnheldLocked()
		}
	}
	return nil
}

// forgetUnheldLocked drops key's raw hash once the index maps key for no pod. The caller holds
// p.hostedKeys.mu.
func (p *Producer) forgetUnheldLocked(key kvblock.BlockHash) {
	if held, err := kvblock.HoldsEngineKey(p.kvCacheIndexer.KVBlockIndex(), key); err == nil && !held {
		delete(p.hostedKeys.raw, key)
	}
}

// forgetAllUnheldLocked is forgetUnheldLocked for every recorded key. The caller holds
// p.hostedKeys.mu.
func (p *Producer) forgetAllUnheldLocked() {
	for key := range p.hostedKeys.raw { //blis:wallclock-ok each key is judged on its own
		p.forgetUnheldLocked(key)
	}
}

// HostedClearPod drops every index entry of podIdentifier across all device tiers, as an
// AllBlocksCleared event from that pod does; a host calls it when the pod's engine resets its cache
// or the pod goes away. It returns an error on a done ctx or a producer not built under a hosted
// runtime.
func (p *Producer) HostedClearPod(ctx context.Context, podIdentifier string) error {
	pool := p.hostedPool()
	if pool == nil {
		return errNotHosted
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := pool.Reset(ctx, kvevents.EventSource{Endpoint: podIdentifier}); err != nil {
		return err
	}
	p.hostedKeys.mu.Lock()
	defer p.hostedKeys.mu.Unlock()
	p.forgetAllUnheldLocked()
	return nil
}

// HostedPodBlocks returns the engine block keys (the BlockHashes of ingested BlockStored events)
// the index holds for podIdentifier on any device tier. Speculative hints are held outside the
// index and are not included. It reads without refreshing index recency, so it does not perturb
// later decisions. It returns an error on a producer not built under a hosted runtime or whose
// index cannot be enumerated.
func (p *Producer) HostedPodBlocks(podIdentifier string) (map[uint64]bool, error) {
	return p.HostedPodTierBlocks(podIdentifier, "")
}

// HostedPodTierBlocks is HostedPodBlocks restricted to one device tier ("gpu", "cpu", ...); ""
// is any tier.
func (p *Producer) HostedPodTierBlocks(podIdentifier, deviceTier string) (map[uint64]bool, error) {
	if p.hostedPool() == nil {
		return nil, errNotHosted
	}
	keys, err := kvblock.PodTierEngineKeys(p.kvCacheIndexer.KVBlockIndex(), podIdentifier, deviceTier)
	if err != nil {
		return nil, err
	}
	p.hostedKeys.mu.Lock()
	defer p.hostedKeys.mu.Unlock()
	out := make(map[uint64]bool, len(keys))
	for key := range keys { //blis:wallclock-ok builds a set
		raw, ok := p.hostedKeys.raw[kvblock.BlockHash(key)]
		if !ok {
			return nil, fmt.Errorf("precise-prefix-cache-producer: index engine key %d was not ingested through HostedIngest", key)
		}
		out[raw] = true
	}
	return out, nil
}

// formatGroups yields groups by cache format for Produce. Outside a host it is upstream's range
// over the map, in Go's random map order. A hosted run must repeat, so under a host it yields the
// formats in sortedFormats' fixed order.
func formatGroups(ctx context.Context, groups map[kvblock.CacheFormat][]endpointWithPodID) iter.Seq2[kvblock.CacheFormat, []endpointWithPodID] {
	if !hosting.From(ctx).Hosted() {
		return maps.All(groups) //blis:wallclock-ok upstream map order, outside a host only
	}
	return func(yield func(kvblock.CacheFormat, []endpointWithPodID) bool) {
		for _, format := range sortedFormats(groups) {
			if !yield(format, groups[format]) {
				return
			}
		}
	}
}

// sortedFormats returns the formats of groups in a fixed order: by block size, plain before bigram.
func sortedFormats(groups map[kvblock.CacheFormat][]endpointWithPodID) []kvblock.CacheFormat {
	formats := make([]kvblock.CacheFormat, 0, len(groups))
	for format := range groups { //blis:wallclock-ok collected, then sorted below
		formats = append(formats, format)
	}
	slices.SortFunc(formats, compareFormats)
	return formats
}

// compareFormats orders formats by block size, plain before bigram.
func compareFormats(a, b kvblock.CacheFormat) int {
	if c := cmp.Compare(a.BlockSize, b.BlockSize); c != 0 {
		return c
	}
	switch {
	case a.Bigram == b.Bigram:
		return 0
	case !a.Bigram:
		return -1
	default:
		return 1
	}
}
