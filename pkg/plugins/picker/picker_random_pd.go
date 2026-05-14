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
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/plugins"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/framework"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/types"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/util/logging"

	"hermes-router/pkg/plugins/common"
)

const (
	// RandomPDType 是随机 PD 选择器的插件类型标识。
	RandomPDType = "picker-random-pd"
)

// RandomPD is the plugin struct that implements the framework.Picker interface.
type RandomPD struct {
	typedName plugins.TypedName
	rng       *rand.Rand
}

var _ framework.Picker = &RandomPD{}

// RandomPDFactory 创建基于用户 EPP 配置参数的插件实例。
func RandomPDFactory(
	name string,
	rawParameters json.RawMessage,
	handle plugins.Handle,
) (plugins.Plugin, error) {
	return NewRandomPD(name, handle.Context()), nil
}

// NewRandomPD creates a plugin instance based on parameters specified by users in EPP configuration files.
func NewRandomPD(name string, ctx context.Context) *RandomPD {
	return &RandomPD{
		typedName: plugins.TypedName{Type: RandomPDType, Name: name},
		rng:       rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

// TypedName returns the plugin's type name.
func (p *RandomPD) TypedName() plugins.TypedName {
	return p.typedName
}

// WithName sets the plugin's name.
func (p *RandomPD) WithName(name string) *RandomPD {
	p.typedName.Name = name
	return p
}

// Pick 随机选择一个 PDGroup，然后返回 leader 作为 Envoy 目标，
// 同时将 prefill/decode 作为 PD 路由元数据附着到 leader 上。
func (p *RandomPD) Pick(
	ctx context.Context,
	cycleState *types.CycleState,
	scoredPods []*types.ScoredPod,
) *types.ProfileRunResult {
	logger := log.FromContext(ctx).WithName("RandomPD.Pick")

	pdGroupList := p.readPDGroupList(ctx, cycleState)
	if pdGroupList == nil {
		return &types.ProfileRunResult{}
	}
	p.logCandidatePDGroups(ctx, pdGroupList)

	selectedGroup, ok := p.selectValidPDGroup(ctx, pdGroupList)
	if !ok {
		return &types.ProfileRunResult{}
	}
	selectedPrefill, selectedDecode, ok := p.selectPrefillAndDecode(ctx, selectedGroup)
	if !ok {
		return &types.ProfileRunResult{}
	}
	p.logFinalSelection(ctx, selectedGroup, selectedPrefill, selectedDecode, len(pdGroupList.Groups))

	logger.V(logging.DEFAULT).Info("RandomPD selected",
		"groupID", selectedGroup.ID,
		"leader", selectedGroup.LeaderPod.GetPod().PodName,
		"prefill", selectedPrefill.GetPod().PodName,
		"decode", selectedDecode.GetPod().PodName,
	)
	return common.NewPDProfileRunResult(
		selectedGroup.LeaderPod.Pod,
		selectedPrefill.Pod,
		selectedDecode.Pod,
	)
}

func (p *RandomPD) readPDGroupList(ctx context.Context, cycleState *types.CycleState) *common.PDGroupList {
	logger := log.FromContext(ctx).WithName("RandomPD.Pick")
	pdGroupList, err := types.ReadCycleStateKey[*common.PDGroupList](cycleState, common.PDGroupsCycleStateKey)
	if err != nil {
		logger.V(logging.DEFAULT).Error(err, "failed to read PDGroupList from cycleState")
		return nil
	}
	if pdGroupList == nil || len(pdGroupList.Groups) == 0 {
		logger.V(logging.DEFAULT).Info("PDGroupList is empty")
		return nil
	}
	return pdGroupList
}

func (p *RandomPD) logCandidatePDGroups(ctx context.Context, list *common.PDGroupList) {
	common.LogCandidatePDGroupsSummary(common.CandidatePDGroupsSummaryLogArgs{
		LogArgs: common.LogArgs{Ctx: ctx, LoggerName: "RandomPD.Pick", Msg: "RandomPD candidate PDGroups summary"},
		List:    list,
	})
}

func (p *RandomPD) selectValidPDGroup(
	ctx context.Context,
	pdGroupList *common.PDGroupList,
) (*common.PDGroup, bool) {
	logger := log.FromContext(ctx).WithName("RandomPD.Pick")
	p.ensureRNG()

	selectedGroup := p.selectRandomGroup(pdGroupList)
	if !validPDGroup(selectedGroup) {
		logger.V(logging.DEFAULT).Info("selected PDGroup is invalid", "groupID", selectedGroup.ID)
		return nil, false
	}
	return selectedGroup, true
}

func (p *RandomPD) selectPrefillAndDecode(
	ctx context.Context,
	group *common.PDGroup,
) (types.ScoredPod, types.ScoredPod, bool) {
	logger := log.FromContext(ctx).WithName("RandomPD.Pick")

	selectedPrefill, ok := p.selectRandomPrefill(group)
	if !ok {
		logger.V(logging.DEFAULT).Info("selected PDGroup has no valid prefill pods", "groupID", group.ID)
		return types.ScoredPod{}, types.ScoredPod{}, false
	}
	selectedDecode, ok := p.selectRandomDecode(group)
	if !ok {
		logger.V(logging.DEFAULT).Info("selected PDGroup has no valid decode pods", "groupID", group.ID)
		return types.ScoredPod{}, types.ScoredPod{}, false
	}
	return selectedPrefill, selectedDecode, true
}

func (p *RandomPD) logFinalSelection(
	ctx context.Context,
	selectedGroup *common.PDGroup,
	selectedPrefill types.ScoredPod,
	selectedDecode types.ScoredPod,
	totalGroups int,
) {
	common.LogPDGroupFinalSelection(common.PDGroupFinalSelectionLogArgs{
		LogArgs:         common.LogArgs{Ctx: ctx, LoggerName: "RandomPD.Pick", Msg: "RandomPD final selection detail"},
		Group:           selectedGroup,
		SelectedPrefill: selectedPrefill,
		SelectedDecode:  selectedDecode,
		TotalGroups:     totalGroups,
	})
}

func validPDGroup(group *common.PDGroup) bool {
	if group == nil {
		return false
	}
	if group.LeaderPod.Pod == nil {
		return false
	}
	if len(group.PrefillPods) == 0 || len(group.DecodePods) == 0 {
		return false
	}
	prefillValid := false
	for _, pod := range group.PrefillPods {
		if pod.Pod != nil {
			prefillValid = true
			break
		}
	}
	if !prefillValid {
		return false
	}
	decodeValid := false
	for _, pod := range group.DecodePods {
		if pod.Pod != nil {
			decodeValid = true
			break
		}
	}
	return decodeValid
}

func (p *RandomPD) ensureRNG() {
	if p.rng == nil {
		p.rng = rand.New(rand.NewSource(time.Now().UnixNano()))
	}
}

func (p *RandomPD) selectRandomGroup(list *common.PDGroupList) *common.PDGroup {
	return &list.Groups[p.rng.Intn(len(list.Groups))]
}

func (p *RandomPD) selectRandomPrefill(group *common.PDGroup) (types.ScoredPod, bool) {
	if len(group.PrefillPods) == 0 {
		return types.ScoredPod{}, false
	}
	pod := group.PrefillPods[p.rng.Intn(len(group.PrefillPods))]
	if pod.Pod == nil {
		return types.ScoredPod{}, false
	}
	return pod, true
}

func (p *RandomPD) selectRandomDecode(group *common.PDGroup) (types.ScoredPod, bool) {
	if len(group.DecodePods) == 0 {
		return types.ScoredPod{}, false
	}
	pod := group.DecodePods[p.rng.Intn(len(group.DecodePods))]
	if pod.Pod == nil {
		return types.ScoredPod{}, false
	}
	return pod, true
}
