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

// Package filter provides various filter plugins.
package filter

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"sigs.k8s.io/controller-runtime/pkg/log"
	logutil "sigs.k8s.io/gateway-api-inference-extension/pkg/common/observability/logging"
	fwkplugin "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/plugin"
	fwkscheduling "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/scheduling"

	"hermes-router/pkg/epp/internal/endpointmeta"
	"hermes-router/pkg/epp/internal/pd"
)

const (
	// ByPDLabelType 是按 PD 标签过滤器的插件类型标识。
	ByPDLabelType = "filter-by-pd-label"
)

// ByPDLabelParameters 是用户需要在 EPP 配置文件中指定的插件参数。
type ByPDLabelParameters struct {
	PDLabelName string `json:"pdLabelName"`
	// PDGroupLabelName 是 pod 所属的 PD 组标签名称。
	PDGroupLabelName string `json:"pdGroupLabelName"`
	PrefillValue     string `json:"prefillValue"`
	DecodeValue      string `json:"decodeValue"`
	LeaderValue      string `json:"leaderValue"`
}

var _ fwkscheduling.Filter = &ByPDLabel{}

// ByPDLabel 是实现 framework.Filter 接口的插件结构体。
type ByPDLabel struct {
	typedName      fwkplugin.TypedName
	roleLabelName  string
	groupLabelName string
	prefillValue   string
	decodeValue    string
	leaderValue    string
}

// ByPDLabelFactory 创建基于用户 EPP 配置参数的插件实例。
func ByPDLabelFactory(
	name string,
	rawParameters json.RawMessage,
	handle fwkplugin.Handle,
) (fwkplugin.Plugin, error) {
	plugin, err := newByPDLabel(name, rawParameters)
	if err != nil {
		return nil, err
	}
	return plugin, nil
}

// NewByPDLabel 创建基于用户 EPP 配置参数的插件实例。
func NewByPDLabel(
	ctx context.Context,
	name string,
	rawParameters json.RawMessage,
) *ByPDLabel {
	plugin, err := newByPDLabel(name, rawParameters)
	if err != nil {
		logger := log.FromContext(ctx).WithName("ByPDLabel.NewByPDLabel")
		logger.V(logutil.DEFAULT).Error(
			err, "failed to unmarshal parameters of the '%s' filter", ByPDLabelType,
		)
		return nil
	}
	return plugin
}

func newByPDLabel(name string, rawParameters json.RawMessage) (*ByPDLabel, error) {
	params := ByPDLabelParameters{}
	if err := json.Unmarshal(rawParameters, &params); err != nil {
		return nil, fmt.Errorf("unmarshal %s filter parameters: %w", ByPDLabelType, err)
	}

	return &ByPDLabel{
		typedName:      fwkplugin.TypedName{Type: ByPDLabelType, Name: name},
		roleLabelName:  params.PDLabelName,
		groupLabelName: params.PDGroupLabelName,
		prefillValue:   params.PrefillValue,
		decodeValue:    params.DecodeValue,
		leaderValue:    params.LeaderValue,
	}, nil
}

// TypedName 返回插件的类型名称。
func (f *ByPDLabel) TypedName() fwkplugin.TypedName {
	return f.typedName
}

// WithName 设置插件的名称。
func (f *ByPDLabel) WithName(name string) *ByPDLabel {
	return &ByPDLabel{
		typedName:      fwkplugin.TypedName{Type: ByPDLabelType, Name: name},
		roleLabelName:  f.roleLabelName,
		groupLabelName: f.groupLabelName,
		prefillValue:   f.prefillValue,
		decodeValue:    f.decodeValue,
		leaderValue:    f.leaderValue,
	}
}

// Filter 按 PD 组标签对 pods 进行分组并保存到 state 中。
func (f *ByPDLabel) Filter(
	ctx context.Context,
	state *fwkscheduling.CycleState,
	request *fwkscheduling.LLMRequest,
	pods []fwkscheduling.Endpoint,
) []fwkscheduling.Endpoint {
	_ = request
	groupMap := f.groupPodsByPDLabels(ctx, pods)

	if len(groupMap) == 0 {
		state.Delete(pd.PDGroupsCycleStateKey)
		return pods
	}

	groupIDs := make([]string, 0, len(groupMap))
	for id := range groupMap {
		groupIDs = append(groupIDs, id)
	}
	sort.Strings(groupIDs)

	logger := log.FromContext(ctx)
	groups := make([]pd.PDGroup, 0, len(groupMap))
	for _, id := range groupIDs {
		group := groupMap[id]
		pdGroup := pd.PDGroup{
			ID:          id,
			PrefillPods: append([]fwkscheduling.ScoredEndpoint(nil), group.PrefillPods...),
			DecodePods:  append([]fwkscheduling.ScoredEndpoint(nil), group.DecodePods...),
			LeaderPod:   endpointmeta.CloneScoredEndpoint(group.LeaderPod),
		}
		if err := pdGroup.Validate(); err != nil {
			logger.V(logutil.DEFAULT).Error(err, "invalid PDGroup, skipping", "groupID", id)
			continue
		}
		groups = append(groups, pdGroup)
	}

	if len(groups) == 0 {
		state.Delete(pd.PDGroupsCycleStateKey)
		return pods
	}

	state.Write(pd.PDGroupsCycleStateKey, &pd.PDGroupList{Groups: groups})
	return pods
}

// groupPodsByPDLabels 按 PD 标签对 pods 进行分组，返回组 ID 到 PDGroup 的映射。
func (f *ByPDLabel) groupPodsByPDLabels(
	ctx context.Context,
	pods []fwkscheduling.Endpoint,
) map[string]*pd.PDGroup {
	logger := log.FromContext(ctx)
	groupMap := make(map[string]*pd.PDGroup)

	for _, pod := range pods {
		roleValue, roleExists := endpointmeta.EndpointLabelValue(pod, f.roleLabelName)
		groupID, groupExists := endpointmeta.EndpointLabelValue(pod, f.groupLabelName)
		if !roleExists || !groupExists || groupID == "" {
			logger.V(logutil.DEFAULT).Info("pod missing pd grouping labels, skip")
			continue
		}

		group := groupMap[groupID]
		if group == nil {
			group = &pd.PDGroup{}
			groupMap[groupID] = group
		}

		switch roleValue {
		case f.prefillValue:
			group.PrefillPods = append(group.PrefillPods, fwkscheduling.ScoredEndpoint{Endpoint: pod, Score: 0.0})
		case f.decodeValue:
			group.DecodePods = append(group.DecodePods, fwkscheduling.ScoredEndpoint{Endpoint: pod, Score: 0.0})
		case f.leaderValue:
			group.LeaderPod = fwkscheduling.ScoredEndpoint{Endpoint: pod, Score: 0.0}
		default:
			logger.V(logutil.DEFAULT).Info(
				"pod role does not match any pd role value, skip",
				"pod", endpointmeta.EndpointPodName(pod), "roleValue", roleValue,
			)
		}
	}

	return groupMap
}
