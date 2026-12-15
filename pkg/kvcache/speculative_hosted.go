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

package kvcache

import (
	"k8s.io/utils/clock"

	"github.com/llm-d/llm-d-router/pkg/common/hosting"
)

// SetClock puts the index on clk: hint expiry (Add, Match) and the rotation timer (Run) read it.
// A router embedded by a host passes its runtime clock (pkg/common/hosting), so hints expire in
// the host's time. Call it before the index is shared.
func (s *SpeculativeIndex) SetClock(clk clock.WithTicker) {
	s.clk = clk
}

// clock returns the index's clock, the wall clock unless SetClock set one.
func (s *SpeculativeIndex) clock() clock.WithTicker {
	if s.clk == nil {
		return hosting.Real.Clock()
	}
	return s.clk
}
