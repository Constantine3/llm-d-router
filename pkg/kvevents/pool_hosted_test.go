// Copyright 2026 The llm-d Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package kvevents //nolint:testpackage // asserts the hosted pool has no queues

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/util/sets"

	"github.com/llm-d/llm-d-router/pkg/kvcache/kvblock"
)

// newTestHostedPool is the pool a hosted precise-prefix-cache-producer applies KV events to:
// upstream's index consumer (NewIndexConsumer), which the producer builds under a hosted runtime.
func newTestHostedPool(t *testing.T, blockSize int) (*Pool, kvblock.Index, kvblock.TokenProcessor) {
	t.Helper()
	idx, err := kvblock.NewInMemoryIndex(kvblock.DefaultInMemoryIndexConfig())
	require.NoError(t, err)
	tp, err := kvblock.NewChunkedTokenDatabase(&kvblock.TokenProcessorConfig{BlockSizeTokens: blockSize, HashSeed: "test"})
	require.NoError(t, err)
	return NewIndexConsumer(idx, tp), idx, tp
}

// A hosted pool has no queue shards and no workers, so nothing runs on the wall clock.
func TestNewHostedPool_NoQueuesNoWorkers(t *testing.T) {
	pool, _, _ := newTestHostedPool(t, 4)
	assert.Empty(t, pool.queues)
	assert.Zero(t, pool.concurrency)
	require.NotNil(t, pool.CacheFormats(), "the producer's indexer reads the pool's cache formats")
	pool.Shutdown(context.Background()) // nothing to stop; must not block
}

// ProcessEvents applies stores, removes and clears synchronously, with the worker path's
// semantics; Reset drops only the named pod.
func TestHostedPool_ProcessEventBatch(t *testing.T) {
	ctx := context.Background()
	pool, idx, tp := newTestHostedPool(t, 4)
	tokens := []uint32{1, 2, 3, 4, 5, 6, 7, 8}
	requestKeys, err := tp.TokensToKVBlockKeys(kvblock.EmptyBlockHash, tokens, "m", nil)
	require.NoError(t, err)
	require.Len(t, requestKeys, 2)

	lookup := func(pod string) int {
		got, err := idx.Lookup(ctx, requestKeys, sets.New(pod))
		require.NoError(t, err)
		return len(got)
	}
	process := func(pod string, batch EventBatch) {
		require.NoError(t, pool.ProcessEvents(ctx, EventSource{Endpoint: pod, ModelName: "m"}, batch))
	}

	store := EventBatch{Events: []GenericEvent{&BlockStoredEvent{BlockHashes: []uint64{11, 12}, Tokens: tokens, BlockSize: 4}}}
	process("pod-a:80", store)
	process("pod-b:80", store)
	assert.Equal(t, 2, lookup("pod-a:80"))
	assert.Equal(t, 2, lookup("pod-b:80"))

	process("pod-a:80", EventBatch{Events: []GenericEvent{&BlockRemovedEvent{BlockHashes: []uint64{12}}}})
	assert.Equal(t, 1, lookup("pod-a:80"))

	require.NoError(t, pool.Reset(ctx, EventSource{Endpoint: "pod-a:80"}))
	assert.Equal(t, 0, lookup("pod-a:80"))
	assert.Equal(t, 2, lookup("pod-b:80"))

	process("pod-b:80", EventBatch{Events: []GenericEvent{&AllBlocksClearedEvent{}}})
	assert.Equal(t, 0, lookup("pod-b:80"))
}
