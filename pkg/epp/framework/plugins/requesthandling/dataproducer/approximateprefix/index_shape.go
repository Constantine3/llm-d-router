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
	"bytes"
	"encoding/json"
)

// IndexShape is what an approximate prefix index configured with parameters can remember, with this
// plugin's defaults and its block-size floor applied, for a host that embeds the router and must
// remember prompts for at least as long (pkg/embed). It returns whether the index follows the
// endpoint (AutoTune); the entries per endpoint and the block in tokens, which apply when the
// endpoint states no block count or block size, and always when followsEndpoint is false; and the
// floor applied to any block size. When the index follows the endpoint, the block size is read per
// request from the first candidate endpoint, so it is one endpoint's for the whole request.
//
// Parameters are decoded as strictly as ApproxPrefixCacheFactory decodes them, so a field the
// factory's decoder refuses is an error here too. The factory's other refusals (AutoTune off with
// no block size, negative caps) are not repeated: the router's loader reports those itself.
func IndexShape(parameters []byte) (followsEndpoint bool, entriesPerEndpoint, blockTokens, minBlockTokens int, err error) {
	c := defaultConfig
	if len(parameters) > 0 {
		dec := json.NewDecoder(bytes.NewReader(parameters))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&c); err != nil {
			return false, 0, 0, 0, err
		}
	}
	if c.BlockSize > 0 && c.BlockSizeTokens == defaultBlockSizeTokens {
		c.BlockSizeTokens = c.BlockSize // the deprecated spelling, as ApproxPrefixCacheFactory maps it
	}
	entries := defaultLRUCapacityPerServer
	if c.LRUCapacityPerServer > 0 {
		entries = c.LRUCapacityPerServer
	}
	return c.AutoTune, entries, max(c.BlockSizeTokens, minBlockSizeTokens), minBlockSizeTokens, nil
}

// IndexCapacityTiers reports which endpoint capacities an index configured with parameters sizes
// itself from when it follows the endpoint (IndexShape): the HBM tier (CacheNumBlocks blocks of
// CacheBlockSize tokens) and the offload-extended tier (KvCacheMaxTokenCapacity tokens). The
// entries for an endpoint are then the larger covered tier in router blocks (makeserver), so a host
// that remembers prompts for at least as long must size by the same tiers. Parameters are decoded
// as IndexShape decodes them.
func IndexCapacityTiers(parameters []byte) (hbm, cpu bool, err error) {
	c := defaultConfig
	if len(parameters) > 0 {
		dec := json.NewDecoder(bytes.NewReader(parameters))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&c); err != nil {
			return false, false, err
		}
	}
	p := dataProducer{config: c}
	return p.coversTier(capacityTierHBM), p.coversTier(capacityTierCPU), nil
}
