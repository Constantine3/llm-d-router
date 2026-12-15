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

package kvevents

import (
	"github.com/cespare/xxhash/v2"

	"github.com/llm-d/llm-d-router/pkg/kvcache/kvblock"
)

// EngineKey returns the index key under which the pool stores the engine block hash of a batch
// delivered for modelName (the topic model, as processEventBatch seeds it). A host that embeds the
// router uses it to map the index's engine keys back to the hashes its engines published.
func EngineKey(modelName string, hash uint64) kvblock.BlockHash {
	return namespacedEngineKey(xxhash.Sum64String(modelName), hash)
}

// CheckConfig refuses a configuration NewPool refuses. A router hosted by a simulator builds no
// pool (it indexes the events its host delivers, NewIndexConsumer), so it runs the same checks to
// refuse what the deployment's router refuses.
func CheckConfig(cfg *Config) error {
	if cfg == nil {
		cfg = DefaultConfig()
	}
	return checkConfig(cfg)
}
