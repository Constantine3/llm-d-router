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

package handlers

import (
	"context"
	"net/http"
	"testing"
	"time"

	extProcPb "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"github.com/stretchr/testify/assert"

	errcommon "github.com/llm-d/llm-d-router/pkg/common/error"
	"github.com/llm-d/llm-d-router/pkg/common/hosting"
	"github.com/llm-d/llm-d-router/pkg/epp/framework/interface/datalayer"
)

// fixedHostedRuntime is a hosted runtime whose clock stands still.
type fixedHostedRuntime struct {
	hosting.Runtime
	now time.Time
}

func (r fixedHostedRuntime) Hosted() bool   { return true }
func (r fixedHostedRuntime) Now() time.Time { return r.now }

// countingDirector counts the random picks, which draw from the process-wide source.
type countingDirector struct {
	mockDirectorRequest
	picks int
}

func (d *countingDirector) GetRandomEndpoint() *datalayer.EndpointMetadata {
	d.picks++
	return d.mockDirectorRequest.GetRandomEndpoint()
}

func (d *countingDirector) GetRandomDecodeEndpoint() *datalayer.EndpointMetadata {
	d.picks++
	return d.mockDirectorRequest.GetRandomDecodeEndpoint()
}

func newHostedRequest(t *testing.T) (context.Context, *RequestContext, fixedHostedRuntime) {
	t.Helper()
	rt := fixedHostedRuntime{Runtime: hosting.Real, now: time.Unix(1000, 0)}
	reqCtx := &RequestContext{
		Request:  &Request{Headers: make(map[string]string)},
		Response: &Response{Headers: make(map[string]string)},
	}
	return hosting.Into(context.Background(), rt), reqCtx, rt
}

// TestHostedRequestHeaders_RefuseTheRandomPicks: a hosted router takes the request's arrival time
// from the runtime, and refuses the requests that upstream routes by a draw from the process-wide
// random source (a bodyless request and a WebSocket upgrade) instead of making the draw.
func TestHostedRequestHeaders_RefuseTheRandomPicks(t *testing.T) {
	t.Parallel()
	frames := map[string]*extProcPb.ProcessingRequest_RequestHeaders{
		"bodyless": {RequestHeaders: &extProcPb.HttpHeaders{
			Headers: headersFrame(map[string]string{":method": http.MethodGet}).RequestHeaders.Headers, EndOfStream: true}},
		"websocket_upgrade": headersFrame(map[string]string{
			":method": http.MethodGet, "connection": "Upgrade", "upgrade": "websocket"}),
	}
	for name, frame := range frames {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx, reqCtx, rt := newHostedRequest(t)
			director := &countingDirector{}
			server := &StreamingServer{director: director}

			err := server.HandleRequestHeaders(ctx, reqCtx, frame)

			assert.Equal(t, errcommon.Internal, errcommon.CanonicalCode(err), "err %v", err)
			assert.Zero(t, director.picks, "a hosted router must not draw a random endpoint")
			assert.Empty(t, reqCtx.TargetEndpoint)
			assert.True(t, reqCtx.RequestReceivedTimestamp.Equal(rt.now),
				"RequestReceivedTimestamp %v, want the runtime's %v", reqCtx.RequestReceivedTimestamp, rt.now)
		})
	}
}
