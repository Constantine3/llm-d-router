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

package inflightload

import (
	"time"

	"github.com/llm-d/llm-d-router/pkg/common/hosting"
)

// now is the time on the producer's runtime clock. The completion rate it feeds is read by the
// scorers and filters (prefix-cache affinity among them), so it must follow a hosted clock. A
// producer built without the factory has no runtime and reads the real clock, as upstream does.
func (p *InFlightLoadProducer) now() time.Time {
	if p.rt == nil {
		return hosting.Real.Now()
	}
	return p.rt.Now()
}
