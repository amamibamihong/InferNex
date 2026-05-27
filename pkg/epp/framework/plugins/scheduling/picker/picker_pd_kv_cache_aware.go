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
	logutil "sigs.k8s.io/gateway-api-inference-extension/pkg/common/observability/logging"
	fwkplugin "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/plugin"
	fwkscheduling "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/scheduling"

	pluginlogging "hermes-router/pkg/epp/internal/logging"
	"hermes-router/pkg/epp/internal/pd"
)

const (
	// PDKVCacheAwareType 是PD KV缓存感知选择器的插件类型标识。
	PDKVCacheAwareType = "picker-pd-kv-cache-aware"
)

// PDKVCacheAware is the plugin struct that implements the framework.Picker interface.
type PDKVCacheAware struct {
	typedName fwkplugin.TypedName
	rng       *rand.Rand
}

var _ fwkscheduling.Picker = &PDKVCacheAware{}

// PDKVCacheAwareFactory creates plugin based on parameters in EPP configuration files.
func PDKVCacheAwareFactory(name string, rawParameters json.RawMessage,
	handle fwkplugin.Handle) (fwkplugin.Plugin, error) {
	_ = rawParameters
	return NewPDKVCacheAware(name, handle.Context()), nil
}

// NewPDKVCacheAware creates a plugin instance based on parameters
// specified by users in EPP configuration files.
func NewPDKVCacheAware(name string, ctx context.Context) *PDKVCacheAware {
	_ = ctx
	return &PDKVCacheAware{
		typedName: fwkplugin.TypedName{Type: PDKVCacheAwareType, Name: name},
		rng:       rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

// TypedName returns the plugin's type name.
func (p *PDKVCacheAware) TypedName() fwkplugin.TypedName {
	return p.typedName
}

// WithName sets the plugin's name.
func (p *PDKVCacheAware) WithName(name string) *PDKVCacheAware {
	p.typedName.Name = name
	return p
}

// Pick selects the PodGroup with the lowest score from podGroupList
// as the routing target and writes its leader, prefill, and decode pods to ProfileRunResult.
func (p *PDKVCacheAware) Pick(
	ctx context.Context,
	cycleState *fwkscheduling.CycleState,
	scoredPods []*fwkscheduling.ScoredEndpoint,
) *fwkscheduling.ProfileRunResult {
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

func (p *PDKVCacheAware) readPDGroupList(ctx context.Context, cycleState *fwkscheduling.CycleState) *pd.PDGroupList {
	logger := log.FromContext(ctx)
	pdGroupList, err := fwkscheduling.ReadCycleStateKey[*pd.PDGroupList](cycleState, pd.PDGroupsCycleStateKey)
	if err != nil {
		logger.V(logutil.DEFAULT).Error(err, "failed to read pd group list from state")
		return nil
	}
	if pdGroupList == nil || len(pdGroupList.Groups) == 0 {
		logger.V(logutil.DEFAULT).Error(errors.New("pd group list is empty"), "pd group list", pdGroupList)
		return nil
	}
	return pdGroupList
}

func (p *PDKVCacheAware) logCandidatePDGroups(ctx context.Context, list *pd.PDGroupList) {
	pluginlogging.LogCandidatePDGroupsSummary(pluginlogging.CandidatePDGroupsSummaryLogArgs{
		LogArgs: pluginlogging.LogArgs{Ctx: ctx, Msg: "PDKVCacheAware candidate PDGroups summary"},
		List:    list,
	})
}

func (p *PDKVCacheAware) pickBestPDGroup(pdGroupList *pd.PDGroupList) *pd.PDGroup {
	if p.rng == nil {
		p.rng = rand.New(rand.NewSource(time.Now().UnixNano()))
	}

	minScore := pdGroupList.Groups[0].LeaderPod.Score
	candidates := []*pd.PDGroup{&pdGroupList.Groups[0]}
	for i := range pdGroupList.Groups[1:] {
		pdGroup := &pdGroupList.Groups[i+1]
		switch {
		case pdGroup.LeaderPod.Score < minScore:
			minScore = pdGroup.LeaderPod.Score
			candidates = []*pd.PDGroup{pdGroup}
		case pdGroup.LeaderPod.Score == minScore:
			candidates = append(candidates, pdGroup)
		default:
		}
	}
	return candidates[p.rng.Intn(len(candidates))]
}

func (p *PDKVCacheAware) logFinalSelection(ctx context.Context, bestPDGroup *pd.PDGroup, totalGroups int) {
	pluginlogging.LogPDGroupFinalSelection(pluginlogging.PDGroupFinalSelectionLogArgs{
		LogArgs:         pluginlogging.LogArgs{Ctx: ctx, Msg: "PDKVCacheAware final selection detail"},
		Group:           bestPDGroup,
		SelectedPrefill: bestPDGroup.SelectedPrefillPod,
		SelectedDecode:  bestPDGroup.SelectedDecodePod,
		TotalGroups:     totalGroups,
	})
}

func (p *PDKVCacheAware) buildResult(bestPDGroup *pd.PDGroup) *fwkscheduling.ProfileRunResult {
	return &fwkscheduling.ProfileRunResult{
		TargetEndpoints: []fwkscheduling.Endpoint{
			bestPDGroup.LeaderPod.Endpoint,
			bestPDGroup.SelectedPrefillPod.Endpoint,
			bestPDGroup.SelectedDecodePod.Endpoint,
		},
	}
}
