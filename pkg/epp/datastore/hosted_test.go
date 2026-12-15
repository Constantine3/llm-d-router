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

package datastore

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/types"

	"github.com/llm-d/llm-d-router/pkg/common/hosting"
	fwkdl "github.com/llm-d/llm-d-router/pkg/epp/framework/interface/datalayer"
)

// hostedRuntime is the real runtime reporting itself hosted.
type hostedRuntime struct{ hosting.Runtime }

func (hostedRuntime) Hosted() bool { return true }

func listedIDs(ds Datastore) []string {
	eps := ds.PodList(func(fwkdl.Endpoint) bool { return true })
	ids := make([]string, 0, len(eps))
	for _, ep := range eps {
		ids = append(ids, ep.GetMetadata().ID.String())
	}
	return ids
}

// TestHostedPodListIsInIDOrder: a hosted runtime lists endpoints in ID order, not sync.Map order,
// both from a rebuilt snapshot and from the cached one, and after a later upsert.
func TestHostedPodListIsInIDOrder(t *testing.T) {
	ctx := hosting.Into(context.Background(), hostedRuntime{hosting.Real})
	ds := NewDatastore(ctx, &mockEndpointFactory{})
	upsert := func(i int) {
		ds.EndpointUpsert(ctx, &fwkdl.EndpointMetadata{
			ID:      types.NamespacedName{Namespace: "default", Name: fmt.Sprintf("pod-%03d", i)},
			Address: fmt.Sprintf("10.0.0.%d", i),
		})
	}
	for i := 64; i > 0; i-- {
		upsert(i)
	}
	ids := listedIDs(ds)
	require.Len(t, ids, 64)
	assert.True(t, slices.IsSorted(ids), "listed in ID order: %v", ids)
	assert.Equal(t, ids, listedIDs(ds), "the cached snapshot keeps the order")

	upsert(0)
	ids = listedIDs(ds)
	require.Len(t, ids, 65)
	assert.True(t, slices.IsSorted(ids), "a rebuilt snapshot is in ID order: %v", ids)
}
