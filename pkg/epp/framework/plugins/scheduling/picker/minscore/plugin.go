/*
 * Copyright (c) 2024 Huawei Technologies Co., Ltd.
 * openFuyao is licensed under Mulan PSL v2.
 * You can use this software according to the terms and conditions of the Mulan PSL v2.
 * You may obtain a copy of Mulan PSL v2 at:
 *          http://license.coscl.org.cn/MulanPSL2
 * THIS SOFTWARE IS PROVIDED ON AN "AS IS" BASIS, WITHOUT WARRANTIES OF ANY KIND,
 * EITHER EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO NON-INFRINGEMENT,
 * MERCHANTABILITY OR FIT FOR A PARTICULAR PURPOSE.
 * See the Mulan PSL v2 for more details.
 */

package minscore

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"time"

	fwkplugin "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/plugin"
	fwkscheduling "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/scheduling"

	"hermes-router/pkg/epp/internal/utils"
)

const PluginType = "min-score-picker"

type MinScorePicker struct {
	typedName fwkplugin.TypedName
	rng       *rand.Rand
}

var _ fwkscheduling.Picker = (*MinScorePicker)(nil)

func Factory(name string, raw json.RawMessage, _ fwkplugin.Handle) (fwkplugin.Plugin, error) {
	if err := parseParameters(raw); err != nil {
		return nil, fmt.Errorf("min-score picker %q: %w", name, err)
	}
	return New(name), nil
}

func New(name string) *MinScorePicker {
	return &MinScorePicker{
		typedName: fwkplugin.TypedName{Type: PluginType, Name: name},
		rng:       rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

func (p *MinScorePicker) TypedName() fwkplugin.TypedName {
	return p.typedName
}

func (p *MinScorePicker) Pick(
	ctx context.Context,
	cycleState *fwkscheduling.CycleState,
	scoredPods []*fwkscheduling.ScoredEndpoint,
) *fwkscheduling.ProfileRunResult {
	_ = ctx
	_ = cycleState
	if len(scoredPods) == 0 {
		return &fwkscheduling.ProfileRunResult{}
	}

	p.ensureRNG()
	candidates := scoredPods
	if utils.IsScoredPDMode(scoredPods) {
		candidates = utils.PreparePDCandidates(scoredPods, p.rng)
	}
	if len(candidates) == 0 {
		return &fwkscheduling.ProfileRunResult{}
	}

	winners := minScoreCandidates(candidates)
	selected := winners[p.rng.Intn(len(winners))]
	if selected == nil || selected.Endpoint == nil {
		return &fwkscheduling.ProfileRunResult{}
	}
	return &fwkscheduling.ProfileRunResult{TargetEndpoints: []fwkscheduling.Endpoint{selected.Endpoint}}
}

func (p *MinScorePicker) ensureRNG() {
	if p.rng == nil {
		p.rng = rand.New(rand.NewSource(time.Now().UnixNano()))
	}
}

func minScoreCandidates(scoredPods []*fwkscheduling.ScoredEndpoint) []*fwkscheduling.ScoredEndpoint {
	minScore := scoredPods[0].Score
	winners := []*fwkscheduling.ScoredEndpoint{scoredPods[0]}

	for _, scoredPod := range scoredPods[1:] {
		switch {
		case scoredPod.Score < minScore:
			minScore = scoredPod.Score
			winners = []*fwkscheduling.ScoredEndpoint{scoredPod}
		case scoredPod.Score == minScore:
			winners = append(winners, scoredPod)
		}
	}

	return winners
}

func parseParameters(raw json.RawMessage) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil
	}
	if bytes.Equal(trimmed, []byte("null")) {
		return fmt.Errorf("invalid parameters: explicit null is not allowed")
	}
	var params struct{}
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&params); err != nil {
		return fmt.Errorf("invalid parameters: %w", err)
	}
	return nil
}
