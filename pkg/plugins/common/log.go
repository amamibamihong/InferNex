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

package common

import (
	"context"

	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/types"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/util/logging"
)

// LogArgs 是日志 helper 的通用参数（ctx + loggerName + msg）。
type LogArgs struct {
	Ctx        context.Context
	LoggerName string
	Msg        string
}

// PDGroupFinalSelectionLogArgs 是 LogPDGroupFinalSelection 的参数结构体。
type PDGroupFinalSelectionLogArgs struct {
	LogArgs

	Group           *PDGroup
	SelectedPrefill types.ScoredPod
	SelectedDecode  types.ScoredPod
	TotalGroups     int
}

// CandidatePDGroupsSummaryLogArgs 是 LogCandidatePDGroupsSummary 的参数结构体。
type CandidatePDGroupsSummaryLogArgs struct {
	LogArgs

	List *PDGroupList
}

// CandidatePodsSummaryLogArgs 是 LogCandidatePodsSummary 的参数结构体。
type CandidatePodsSummaryLogArgs struct {
	LogArgs

	ScoredPods []*types.ScoredPod
}

// LogPDGroupFinalSelection 统一输出 PDGroup 相关选择结果的 DEBUG 日志，避免多个 picker 中重复代码。
func LogPDGroupFinalSelection(a PDGroupFinalSelectionLogArgs) {
	if a.Group == nil {
		return
	}

	logger := log.FromContext(a.Ctx)
	if a.LoggerName != "" {
		logger = logger.WithName(a.LoggerName)
	}

	logger.V(logging.DEBUG).Info(a.Msg,
		"groupID", a.Group.ID,
		"leaderName", a.Group.LeaderPod.GetPod().PodName,
		"leaderIP", a.Group.LeaderPod.GetPod().Address,
		"prefillName", a.SelectedPrefill.GetPod().PodName,
		"prefillIP", a.SelectedPrefill.GetPod().Address,
		"decodeName", a.SelectedDecode.GetPod().PodName,
		"decodeIP", a.SelectedDecode.GetPod().Address,
		"pdGroupCount", a.TotalGroups,
		"prefillCount", len(a.Group.PrefillPods),
		"decodeCount", len(a.Group.DecodePods),
	)
}

// LogCandidatePDGroupsSummary 输出所有候选 PDGroup 的摘要，用于调试。
func LogCandidatePDGroupsSummary(a CandidatePDGroupsSummaryLogArgs) {
	if a.List == nil || len(a.List.Groups) == 0 {
		return
	}

	logger := log.FromContext(a.Ctx)
	if a.LoggerName != "" {
		logger = logger.WithName(a.LoggerName)
	}

	logger.V(logging.DEBUG).Info(a.Msg,
		"pdGroupCount", len(a.List.Groups),
		"pdGroups", func() []map[string]any {
			groupsInfo := make([]map[string]any, 0, len(a.List.Groups))
			for _, g := range a.List.Groups {
				info := map[string]any{
					"id":            g.ID,
					"prefillCount":  len(g.PrefillPods),
					"decodeCount":   len(g.DecodePods),
					"leaderPresent": g.LeaderPod.Pod != nil,
				}
				groupsInfo = append(groupsInfo, info)
			}
			return groupsInfo
		}(),
	)
}

// LogCandidatePodsSummary 输出所有候选 Pod 的摘要（用于非 PDGroup 场景，例如 MinRandom）。
func LogCandidatePodsSummary(a CandidatePodsSummaryLogArgs) {
	if len(a.ScoredPods) == 0 {
		return
	}

	logger := log.FromContext(a.Ctx)
	if a.LoggerName != "" {
		logger = logger.WithName(a.LoggerName)
	}

	logger.V(logging.DEBUG).Info(a.Msg,
		"podCount", len(a.ScoredPods),
		"pods", func() []map[string]any {
			podsInfo := make([]map[string]any, 0, len(a.ScoredPods))
			for _, sp := range a.ScoredPods {
				podInfo := map[string]any{
					"score": sp.Score,
				}
				if pm := sp.GetPod(); pm != nil {
					podInfo["name"] = pm.PodName
					podInfo["ip"] = pm.Address
				}
				podsInfo = append(podsInfo, podInfo)
			}
			return podsInfo
		}(),
	)
}
