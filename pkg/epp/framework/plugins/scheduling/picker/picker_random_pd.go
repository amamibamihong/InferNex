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

	"hermes-router/pkg/epp/internal/endpointmeta"
	pluginlogging "hermes-router/pkg/epp/internal/logging"
	"hermes-router/pkg/epp/internal/pd"
)

const (
	// RandomPDType 是随机 PD 选择器的插件类型标识。
	RandomPDType = "picker-random-pd"
)

// RandomPD is the plugin struct that implements the framework.Picker interface.
type RandomPD struct {
	typedName fwkplugin.TypedName
	rng       *rand.Rand
}

var _ fwkscheduling.Picker = &RandomPD{}

// RandomPDFactory 创建基于用户 EPP 配置参数的插件实例。
func RandomPDFactory(
	name string,
	rawParameters json.RawMessage,
	handle fwkplugin.Handle,
) (fwkplugin.Plugin, error) {
	_ = rawParameters
	return NewRandomPD(name, handle.Context()), nil
}

// NewRandomPD creates a plugin instance based on parameters specified by users in EPP configuration files.
func NewRandomPD(name string, ctx context.Context) *RandomPD {
	_ = ctx
	return &RandomPD{
		typedName: fwkplugin.TypedName{Type: RandomPDType, Name: name},
		rng:       rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

// TypedName returns the plugin's type name.
func (p *RandomPD) TypedName() fwkplugin.TypedName {
	return p.typedName
}

// WithName sets the plugin's name.
func (p *RandomPD) WithName(name string) *RandomPD {
	p.typedName.Name = name
	return p
}

// Pick 随机选择一个 PDGroup，然后从该组中随机选择 prefill pod 和 decode pod。
func (p *RandomPD) Pick(
	ctx context.Context,
	cycleState *fwkscheduling.CycleState,
	scoredPods []*fwkscheduling.ScoredEndpoint,
) *fwkscheduling.ProfileRunResult {
	_ = scoredPods
	logger := log.FromContext(ctx).WithName("RandomPD.Pick")

	pdGroupList := p.readPDGroupList(ctx, cycleState)
	if pdGroupList == nil {
		return &fwkscheduling.ProfileRunResult{}
	}
	p.logCandidatePDGroups(ctx, pdGroupList)

	selectedGroup, ok := p.selectValidPDGroup(ctx, pdGroupList)
	if !ok {
		return &fwkscheduling.ProfileRunResult{}
	}
	selectedPrefill, selectedDecode, ok := p.selectPrefillAndDecode(ctx, selectedGroup)
	if !ok {
		return &fwkscheduling.ProfileRunResult{}
	}
	p.logFinalSelection(ctx, selectedGroup, selectedPrefill, selectedDecode, len(pdGroupList.Groups))

	logger.V(logutil.DEFAULT).Info("RandomPD selected",
		"groupID", selectedGroup.ID,
		"leader", endpointmeta.EndpointPodName(selectedGroup.LeaderPod.Endpoint),
		"prefill", endpointmeta.EndpointPodName(selectedPrefill.Endpoint),
		"decode", endpointmeta.EndpointPodName(selectedDecode.Endpoint),
	)
	return &fwkscheduling.ProfileRunResult{
		TargetEndpoints: []fwkscheduling.Endpoint{
			selectedGroup.LeaderPod.Endpoint,
			selectedPrefill.Endpoint,
			selectedDecode.Endpoint,
		},
	}
}

func (p *RandomPD) readPDGroupList(ctx context.Context, cycleState *fwkscheduling.CycleState) *pd.PDGroupList {
	logger := log.FromContext(ctx).WithName("RandomPD.Pick")
	pdGroupList, err := fwkscheduling.ReadCycleStateKey[*pd.PDGroupList](cycleState, pd.PDGroupsCycleStateKey)
	if err != nil {
		logger.V(logutil.DEFAULT).Error(err, "failed to read PDGroupList from cycleState")
		return nil
	}
	if pdGroupList == nil || len(pdGroupList.Groups) == 0 {
		logger.V(logutil.DEFAULT).Info("PDGroupList is empty")
		return nil
	}
	return pdGroupList
}

func (p *RandomPD) logCandidatePDGroups(ctx context.Context, list *pd.PDGroupList) {
	pluginlogging.LogCandidatePDGroupsSummary(pluginlogging.CandidatePDGroupsSummaryLogArgs{
		LogArgs: pluginlogging.LogArgs{Ctx: ctx, LoggerName: "RandomPD.Pick", Msg: "RandomPD candidate PDGroups summary"},
		List:    list,
	})
}

func (p *RandomPD) selectValidPDGroup(
	ctx context.Context,
	pdGroupList *pd.PDGroupList,
) (*pd.PDGroup, bool) {
	logger := log.FromContext(ctx).WithName("RandomPD.Pick")
	p.ensureRNG()

	selectedGroup := p.selectRandomGroup(pdGroupList)
	if !validPDGroup(selectedGroup) {
		logger.V(logutil.DEFAULT).Info("selected PDGroup is invalid", "groupID", selectedGroup.ID)
		return nil, false
	}
	return selectedGroup, true
}

func (p *RandomPD) selectPrefillAndDecode(
	ctx context.Context,
	group *pd.PDGroup,
) (fwkscheduling.ScoredEndpoint, fwkscheduling.ScoredEndpoint, bool) {
	logger := log.FromContext(ctx).WithName("RandomPD.Pick")

	selectedPrefill, ok := p.selectRandomPrefill(group)
	if !ok {
		logger.V(logutil.DEFAULT).Info("selected PDGroup has no valid prefill pods", "groupID", group.ID)
		return fwkscheduling.ScoredEndpoint{}, fwkscheduling.ScoredEndpoint{}, false
	}
	selectedDecode, ok := p.selectRandomDecode(group)
	if !ok {
		logger.V(logutil.DEFAULT).Info("selected PDGroup has no valid decode pods", "groupID", group.ID)
		return fwkscheduling.ScoredEndpoint{}, fwkscheduling.ScoredEndpoint{}, false
	}
	return selectedPrefill, selectedDecode, true
}

func (p *RandomPD) logFinalSelection(
	ctx context.Context,
	selectedGroup *pd.PDGroup,
	selectedPrefill fwkscheduling.ScoredEndpoint,
	selectedDecode fwkscheduling.ScoredEndpoint,
	totalGroups int,
) {
	pluginlogging.LogPDGroupFinalSelection(pluginlogging.PDGroupFinalSelectionLogArgs{
		LogArgs:         pluginlogging.LogArgs{Ctx: ctx, LoggerName: "RandomPD.Pick", Msg: "RandomPD final selection detail"},
		Group:           selectedGroup,
		SelectedPrefill: selectedPrefill,
		SelectedDecode:  selectedDecode,
		TotalGroups:     totalGroups,
	})
}

func validPDGroup(group *pd.PDGroup) bool {
	if group == nil {
		return false
	}
	if group.LeaderPod.Endpoint == nil {
		return false
	}
	if len(group.PrefillPods) == 0 || len(group.DecodePods) == 0 {
		return false
	}
	prefillValid := false
	for _, pod := range group.PrefillPods {
		if pod.Endpoint != nil {
			prefillValid = true
			break
		}
	}
	if !prefillValid {
		return false
	}
	decodeValid := false
	for _, pod := range group.DecodePods {
		if pod.Endpoint != nil {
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

func (p *RandomPD) selectRandomGroup(list *pd.PDGroupList) *pd.PDGroup {
	return &list.Groups[p.rng.Intn(len(list.Groups))]
}

func (p *RandomPD) selectRandomPrefill(group *pd.PDGroup) (fwkscheduling.ScoredEndpoint, bool) {
	if len(group.PrefillPods) == 0 {
		return fwkscheduling.ScoredEndpoint{}, false
	}
	pod := group.PrefillPods[p.rng.Intn(len(group.PrefillPods))]
	if pod.Endpoint == nil {
		return fwkscheduling.ScoredEndpoint{}, false
	}
	return pod, true
}

func (p *RandomPD) selectRandomDecode(group *pd.PDGroup) (fwkscheduling.ScoredEndpoint, bool) {
	if len(group.DecodePods) == 0 {
		return fwkscheduling.ScoredEndpoint{}, false
	}
	pod := group.DecodePods[p.rng.Intn(len(group.DecodePods))]
	if pod.Endpoint == nil {
		return fwkscheduling.ScoredEndpoint{}, false
	}
	return pod, true
}
