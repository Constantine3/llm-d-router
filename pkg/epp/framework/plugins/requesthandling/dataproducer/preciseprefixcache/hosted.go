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
	"context"
	"errors"
	"fmt"

	"k8s.io/apimachinery/pkg/labels"

	"github.com/llm-d/llm-d-router/pkg/epp/framework/interface/plugin"
	attrprefix "github.com/llm-d/llm-d-router/pkg/epp/framework/plugins/datalayer/attribute/prefix"
	"github.com/llm-d/llm-d-router/pkg/epp/framework/plugins/requesthandling/dataproducer/prefixmetrics"
	"github.com/llm-d/llm-d-router/pkg/kvcache"
	"github.com/llm-d/llm-d-router/pkg/kvcache/kvblock"
	"github.com/llm-d/llm-d-router/pkg/kvevents"
	"github.com/llm-d/llm-d-router/pkg/kvevents/engineadapter"
)

var (
	_ subscriberManager = (*hostedEvents)(nil)
)

// errNotHosted is returned by the Hosted* methods of a producer built without a hosted runtime.
var errNotHosted = errors.New("precise-prefix-cache-producer: not built under a hosted runtime")

// newHostedProducer is New under a hosted runtime (hosting.From(ctx).Hosted()). It builds the same
// index, token processor and event handling as New but starts nothing: no indexer goroutine, no
// metrics-logging loop, no event workers or queues, and no ZMQ subscriber. The host delivers KV
// events with HostedIngest and HostedClearPod; endpoint discovery (Extract) subscribes nothing.
// Speculative entries expire on the runtime clock, swept before each index read.
//
// Index backends that run their own goroutines or reach the network (Redis, cost-aware memory)
// are refused.
func newHostedProducer(ctx context.Context, name string, config PluginConfig) (*Producer, error) {
	if config.TokenProcessorConfig == nil {
		config.TokenProcessorConfig = kvblock.DefaultTokenProcessorConfig()
	}
	if config.KVEventsConfig == nil {
		config.KVEventsConfig = kvevents.DefaultConfig()
	}
	if config.KVEventsConfig.Concurrency <= 0 {
		// Refused as NewPool refuses it, so a configuration is accepted hosted iff it is accepted
		// in a process, although no worker runs.
		return nil, fmt.Errorf("failed to create KV-events pool: kvEventsConfig.concurrency must be positive, got %d",
			config.KVEventsConfig.Concurrency)
	}

	var podSelector labels.Selector
	if kc := config.KVEventsConfig; kc.DiscoverPods && kc.PodDiscoveryConfig != nil && kc.PodDiscoveryConfig.PodLabelSelector != "" {
		sel, err := labels.Parse(kc.PodDiscoveryConfig.PodLabelSelector)
		if err != nil {
			return nil, fmt.Errorf("invalid kvEventsConfig.podDiscoveryConfig.podLabelSelector %q: %w",
				kc.PodDiscoveryConfig.PodLabelSelector, err)
		}
		podSelector = sel
	}

	indexerConfig, err := hostedIndexerConfig(config.IndexerConfig)
	if err != nil {
		return nil, err
	}

	tokenProcessor, err := kvblock.NewChunkedTokenDatabase(config.TokenProcessorConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create token processor: %w", err)
	}

	indexer, err := kvcache.NewKVCacheIndexer(ctx, indexerConfig, tokenProcessor)
	if err != nil {
		return nil, fmt.Errorf("failed to create kvcache.Indexer: %w", err)
	}
	// indexer.Run only waits for ctx; a hosted router does not start it.

	adapter, err := engineadapter.NewAdapter(config.KVEventsConfig.EngineType)
	if err != nil {
		return nil, fmt.Errorf("failed to create KV-events engine adapter: %w", err)
	}
	pool, err := kvevents.NewHostedPool(config.KVEventsConfig, indexer.KVBlockIndex(), tokenProcessor, adapter)
	if err != nil {
		return nil, fmt.Errorf("failed to create KV-events pool: %w", err)
	}

	// TODO(v1.1.0-hosting): v1.1.0 replaced the producer's ttlcache speculative entries with
	// kvcache.SpeculativeIndex (producer.go New: NewSpeculativeIndex, SetSpeculativeIndex and
	// `go speculative.Run(ctx)`). The hosted TTL store (v1.0.0-blis.7
	// preciseprefixcache/hosted.go:43-56,119-127,139-141,257-408) no longer fits and is removed;
	// host kvcache.SpeculativeIndex on the runtime clock, then accept speculativeIndexing here.
	// newHostedProducer is also a second copy of New, which the hosting rule forbids: fold it
	// into New as minimal in-place hooks.
	if config.SpeculativeIndexing {
		return nil, errors.New("a hosted precise-prefix-cache-producer does not yet support speculativeIndexing on v1.1.0")
	}

	prefixmetrics.Register()

	return &Producer{
		typedName:          plugin.TypedName{Type: PluginType, Name: name},
		kvCacheIndexer:     indexer,
		subscribersManager: &hostedEvents{pool: pool},
		kvEventsConfig:     config.KVEventsConfig,
		podSelector:        podSelector,
		dk:                 attrprefix.PrefixCacheMatchInfoDataKey.WithNonEmptyProducerName(name),
		pluginState:        plugin.NewPluginState(ctx),
		blockSizeTokens:    tokenProcessor.BlockSize(),
		subscriberCtx:      ctx,
	}, nil
}

// hostedIndexerConfig returns a copy of cfg fit for a hosted router: the metrics-logging loop is
// switched off (metrics are still recorded when enabled), and backends that run their own
// goroutines or reach the network are refused.
func hostedIndexerConfig(cfg *kvcache.Config) (*kvcache.Config, error) {
	if cfg == nil {
		return nil, errors.New("failed to create kvcache.Indexer: config cannot be nil")
	}
	out := *cfg
	if kb := cfg.KVBlockIndexConfig; kb != nil {
		switch {
		case kb.CostAwareMemoryConfig != nil:
			return nil, errors.New("a hosted precise-prefix-cache-producer supports only the in-memory index; " +
				"costAwareMemoryConfig is set")
		case kb.RedisConfig != nil:
			return nil, errors.New("a hosted precise-prefix-cache-producer supports only the in-memory index; " +
				"redisConfig is set")
		}
		indexConfig := *kb
		indexConfig.MetricsLoggingInterval = 0
		out.KVBlockIndexConfig = &indexConfig
	}
	return &out, nil
}

// hostedEvents is the hosted producer's subscriberManager. It subscribes nothing: the host
// delivers KV events through the producer's Hosted* methods, which apply them to pool.
type hostedEvents struct {
	pool *kvevents.Pool
}

func (*hostedEvents) EnsureSubscriber(context.Context, string, string, string, string, string, string, bool) error {
	return nil
}

func (*hostedEvents) RemoveSubscriber(context.Context, string) bool { return false }

func (*hostedEvents) GetActiveSubscribers() ([]string, []string) { return nil, nil }

func (*hostedEvents) Shutdown(context.Context) {}

// hostedPool returns the pool a hosted producer applies events to, or nil for a process producer.
func (p *Producer) hostedPool() *kvevents.Pool {
	if events, ok := p.subscribersManager.(*hostedEvents); ok {
		return events.pool
	}
	return nil
}

// HostedIngest applies one batch of KV events that the engine serving podIdentifier
// ("address:port", the identity Produce matches endpoints by) published for modelName. Batches of
// one pod must arrive in emission order. Speculative entries due to expire by the runtime clock are
// evicted first. It returns an error on a producer not built under a hosted runtime.
func (p *Producer) HostedIngest(ctx context.Context, podIdentifier, modelName string, batch *kvevents.EventBatch) error {
	pool := p.hostedPool()
	if pool == nil {
		return errNotHosted
	}
	p.expireSpeculative()
	return pool.ProcessEventBatch(ctx, batch, podIdentifier, modelName)
}

// HostedClearPod drops every index entry of podIdentifier across all device tiers, as an
// AllBlocksCleared event from that pod does; a host calls it when the pod's engine resets its cache
// or the pod goes away. It returns an error on a producer not built under a hosted runtime.
func (p *Producer) HostedClearPod(ctx context.Context, podIdentifier string) error {
	pool := p.hostedPool()
	if pool == nil {
		return errNotHosted
	}
	p.expireSpeculative()
	return pool.ClearPod(ctx, podIdentifier)
}

// HostedPodBlocks returns the engine block keys (the BlockHashes of ingested BlockStored events)
// the index holds for podIdentifier on any device tier, after evicting speculative entries due to
// expire. Speculative entries are not included. It reads without refreshing index recency, so it
// does not perturb later decisions. It returns an error on a producer not built under a hosted
// runtime or whose index cannot be enumerated.
func (p *Producer) HostedPodBlocks(podIdentifier string) (map[uint64]bool, error) {
	if p.hostedPool() == nil {
		return nil, errNotHosted
	}
	p.expireSpeculative()
	return kvblock.PodEngineKeys(p.kvCacheIndexer.KVBlockIndex(), podIdentifier)
}

// HostedPodTierBlocks is HostedPodBlocks restricted to one device tier ("gpu", "cpu", ...).
func (p *Producer) HostedPodTierBlocks(podIdentifier, deviceTier string) (map[uint64]bool, error) {
	if p.hostedPool() == nil {
		return nil, errNotHosted
	}
	p.expireSpeculative()
	return kvblock.PodTierEngineKeys(p.kvCacheIndexer.KVBlockIndex(), podIdentifier, deviceTier)
}

// expireSpeculative evicts the hosted speculative entries whose TTL has passed.
//
// TODO(v1.1.0-hosting): a no-op until kvcache.SpeculativeIndex expires on the runtime clock; the
// v1.0.0-blis.7 body is preciseprefixcache/hosted.go:257-263.
func (p *Producer) expireSpeculative() {}
