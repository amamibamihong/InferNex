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
	"errors"
	"math/rand"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/plugins"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/framework"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/types"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/util/logging"

	"hermes-router/pkg/plugins/common"
)

// PDKVCacheAwareType 是PD KV缓存感知选择器的插件类型标识。
const (
	PDKVCacheAwareType = "picker-pd-kv-cache-aware"
)

// PDKVCacheAware is the plugin struct that implements the framework.Picker interface.
type PDKVCacheAware struct {
	typedName plugins.TypedName
	rng       *rand.Rand
}

var _ framework.Picker = &PDKVCacheAware{}

// PDKVCacheAwareFactory creates plugin based on parameters in EPP configuration files.
func PDKVCacheAwareFactory(name string, rawParameters json.RawMessage,
	handle plugins.Handle) (plugins.Plugin, error) {
	return NewPDKVCacheAware(name, handle.Context()), nil
}

// NewPDKVCacheAware creates a plugin instance based on parameters
// specified by users in EPP configuration files.
func NewPDKVCacheAware(name string, ctx context.Context) *PDKVCacheAware {
	return &PDKVCacheAware{
		typedName: plugins.TypedName{Type: PDKVCacheAwareType, Name: name},
		rng:       rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

// TypedName returns the plugin's type name.
func (p *PDKVCacheAware) TypedName() plugins.TypedName {
	return p.typedName
}

// WithName sets the plugin's name.
func (p *PDKVCacheAware) WithName(name string) *PDKVCacheAware {
	p.typedName.Name = name
	return p
}

// Pick selects the PodGroup with the lowest score from podGroupList
// and only returns the leader as the Envoy target. Prefill/decode are attached as
// PD routing metadata on the leader for prerequest hooks.
func (p *PDKVCacheAware) Pick(
	ctx context.Context,
	cycleState *types.CycleState,
	scoredPods []*types.ScoredPod,
) *types.ProfileRunResult {
	_ = scoredPods
	pdGroupList := p.readPDGroupList(ctx, cycleState)
	if pdGroupList == nil {
		return nil
	}
	p.logCandidatePDGroups(ctx, pdGroupList)

	bestPDGroup := p.pickBestPDGroup(pdGroupList)
	p.logFinalSelection(ctx, bestPDGroup, len(pdGroupList.Groups))

	return p.buildResult(bestPDGroup)
}

func (p *PDKVCacheAware) readPDGroupList(ctx context.Context, cycleState *types.CycleState) *common.PDGroupList {
	logger := log.FromContext(ctx)
	pdGroupList, err := types.ReadCycleStateKey[*common.PDGroupList](cycleState, common.PDGroupsCycleStateKey)
	if err != nil {
		logger.V(logging.DEFAULT).Error(err, "failed to read pd group list from state")
		return nil
	}
	if pdGroupList == nil || len(pdGroupList.Groups) == 0 {
		logger.V(logging.DEFAULT).Error(errors.New("pd group list is empty"), "pd group list", pdGroupList)
		return nil
	}
	return pdGroupList
}

func (p *PDKVCacheAware) logCandidatePDGroups(ctx context.Context, list *common.PDGroupList) {
	common.LogCandidatePDGroupsSummary(common.CandidatePDGroupsSummaryLogArgs{
		LogArgs: common.LogArgs{Ctx: ctx, Msg: "PDKVCacheAware candidate PDGroups summary"},
		List:    list,
	})
}

func (p *PDKVCacheAware) pickBestPDGroup(pdGroupList *common.PDGroupList) *common.PDGroup {
	if p.rng == nil {
		p.rng = rand.New(rand.NewSource(time.Now().UnixNano()))
	}

	minScore := pdGroupList.Groups[0].LeaderPod.Score
	candidates := []*common.PDGroup{&pdGroupList.Groups[0]}
	for i := range pdGroupList.Groups[1:] {
		pdGroup := &pdGroupList.Groups[i+1]
		switch {
		case pdGroup.LeaderPod.Score < minScore:
			minScore = pdGroup.LeaderPod.Score
			candidates = []*common.PDGroup{pdGroup}
		case pdGroup.LeaderPod.Score == minScore:
			candidates = append(candidates, pdGroup)
		default:
		}
	}
	return candidates[p.rng.Intn(len(candidates))]
}

func (p *PDKVCacheAware) logFinalSelection(ctx context.Context, bestPDGroup *common.PDGroup, totalGroups int) {
	common.LogPDGroupFinalSelection(common.PDGroupFinalSelectionLogArgs{
		LogArgs:         common.LogArgs{Ctx: ctx, Msg: "PDKVCacheAware final selection detail"},
		Group:           bestPDGroup,
		SelectedPrefill: bestPDGroup.SelectedPrefillPod,
		SelectedDecode:  bestPDGroup.SelectedDecodePod,
		TotalGroups:     totalGroups,
	})
}

func (p *PDKVCacheAware) buildResult(bestPDGroup *common.PDGroup) *types.ProfileRunResult {
	return common.NewPDProfileRunResult(
		bestPDGroup.LeaderPod.Pod,
		bestPDGroup.SelectedPrefillPod.Pod,
		bestPDGroup.SelectedDecodePod.Pod,
	)
}
