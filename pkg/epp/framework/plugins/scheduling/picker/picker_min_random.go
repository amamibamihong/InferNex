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

// Package picker provides various picker plugins.
package picker

import (
	"context"
	"encoding/json"
	"math/rand"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/log"
	logutil "sigs.k8s.io/gateway-api-inference-extension/pkg/common/observability/logging"
	fwkplugin "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/plugin"
	fwkscheduling "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/scheduling"

	endpointmeta "hermes-router/pkg/epp/internal/endpointmeta"
	pluginlogging "hermes-router/pkg/epp/internal/logging"
)

const (
	// PickerMinRandomType 是 min-random 选择器的插件类型标识。
	PickerMinRandomType = "picker-min-random"
)

// MinRandom is the plugin struct that implements the framework.Picker interface.
type MinRandom struct {
	typedName fwkplugin.TypedName
	rng       *rand.Rand
}

var _ fwkscheduling.Picker = &MinRandom{}

// MinRandomFactory creates a plugin instance based on parameters specified
// by users in EPP configuration files.
func MinRandomFactory(name string, rawParameters json.RawMessage, handle fwkplugin.Handle) (fwkplugin.Plugin, error) {
	_ = rawParameters
	return NewMinRandom(name, handle.Context()), nil
}

// NewMinRandom creates a plugin instance based on parameters specified by users in EPP configuration files.
func NewMinRandom(name string, ctx context.Context) *MinRandom {
	_ = ctx
	return &MinRandom{
		typedName: fwkplugin.TypedName{Type: PickerMinRandomType, Name: name},
		rng:       rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

// TypedName returns the plugin's type name.
func (p *MinRandom) TypedName() fwkplugin.TypedName {
	return p.typedName
}

// WithName sets the plugin's name.
func (p *MinRandom) WithName(name string) *MinRandom {
	p.typedName.Name = name
	return p
}

// Pick selects the pod with the lowest score from the list of scored pods.
func (p *MinRandom) Pick(
	ctx context.Context,
	cycleState *fwkscheduling.CycleState,
	scoredPods []*fwkscheduling.ScoredEndpoint,
) *fwkscheduling.ProfileRunResult {
	_ = cycleState
	logger := log.FromContext(ctx).WithName("MinRandom.Pick")

	if len(scoredPods) == 0 {
		return &fwkscheduling.ProfileRunResult{}
	}

	if p.rng == nil {
		p.rng = rand.New(rand.NewSource(time.Now().UnixNano()))
	}

	pluginlogging.LogCandidatePodsSummary(pluginlogging.CandidatePodsSummaryLogArgs{
		LogArgs: pluginlogging.LogArgs{
			Ctx:        ctx,
			LoggerName: "MinRandom.Pick",
			Msg:        "MinRandom candidate pods summary",
		},
		ScoredPods: scoredPods,
	})

	minScore := scoredPods[0].Score
	candidates := []*fwkscheduling.ScoredEndpoint{scoredPods[0]}

	for _, scoredPod := range scoredPods[1:] {
		switch {
		case scoredPod.Score < minScore:
			minScore = scoredPod.Score
			candidates = []*fwkscheduling.ScoredEndpoint{scoredPod}
		case scoredPod.Score == minScore:
			candidates = append(candidates, scoredPod)
		default:
			continue
		}
	}

	selected := candidates[p.rng.Intn(len(candidates))]

	var selectedName, selectedIP string
	if selected != nil && selected.Endpoint != nil {
		selectedName = endpointmeta.EndpointPodName(selected.Endpoint)
		selectedIP = endpointmeta.EndpointAddress(selected.Endpoint)
	}
	logger.V(logutil.DEBUG).Info("MinRandom final selection detail",
		"podCount", len(scoredPods),
		"selectedName", selectedName,
		"selectedIP", selectedIP,
		"score", selected.Score,
	)

	return &fwkscheduling.ProfileRunResult{TargetEndpoints: []fwkscheduling.Endpoint{selected.Endpoint}}
}
