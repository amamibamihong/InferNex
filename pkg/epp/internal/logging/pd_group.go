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

package logging

import (
	"context"

	"sigs.k8s.io/controller-runtime/pkg/log"
	logutil "sigs.k8s.io/gateway-api-inference-extension/pkg/common/observability/logging"
	fwkscheduling "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/scheduling"

	"hermes-router/pkg/epp/internal/endpointmeta"
	"hermes-router/pkg/epp/internal/pd"
)

// LogArgs contains shared structured logging parameters.
type LogArgs struct {
	Ctx        context.Context
	LoggerName string
	Msg        string
}

// PDGroupFinalSelectionLogArgs contains the arguments for LogPDGroupFinalSelection.
type PDGroupFinalSelectionLogArgs struct {
	LogArgs

	Group           *pd.PDGroup
	SelectedPrefill fwkscheduling.ScoredEndpoint
	SelectedDecode  fwkscheduling.ScoredEndpoint
	TotalGroups     int
}

// CandidatePDGroupsSummaryLogArgs contains the arguments for LogCandidatePDGroupsSummary.
type CandidatePDGroupsSummaryLogArgs struct {
	LogArgs

	List *pd.PDGroupList
}

// CandidatePodsSummaryLogArgs contains the arguments for LogCandidatePodsSummary.
type CandidatePodsSummaryLogArgs struct {
	LogArgs

	ScoredPods []*fwkscheduling.ScoredEndpoint
}

// LogPDGroupFinalSelection emits structured debug logs for PD-group selection results.
func LogPDGroupFinalSelection(args PDGroupFinalSelectionLogArgs) {
	if args.Group == nil {
		return
	}

	logger := log.FromContext(args.Ctx)
	if args.LoggerName != "" {
		logger = logger.WithName(args.LoggerName)
	}

	logger.V(logutil.DEBUG).Info(args.Msg,
		"groupID", args.Group.ID,
		"leaderName", endpointmeta.EndpointPodName(args.Group.LeaderPod.Endpoint),
		"leaderIP", endpointmeta.EndpointAddress(args.Group.LeaderPod.Endpoint),
		"prefillName", endpointmeta.EndpointPodName(args.SelectedPrefill.Endpoint),
		"prefillIP", endpointmeta.EndpointAddress(args.SelectedPrefill.Endpoint),
		"decodeName", endpointmeta.EndpointPodName(args.SelectedDecode.Endpoint),
		"decodeIP", endpointmeta.EndpointAddress(args.SelectedDecode.Endpoint),
		"pdGroupCount", args.TotalGroups,
		"prefillCount", len(args.Group.PrefillPods),
		"decodeCount", len(args.Group.DecodePods),
	)
}

// LogCandidatePDGroupsSummary emits a summary of all candidate PD groups.
func LogCandidatePDGroupsSummary(args CandidatePDGroupsSummaryLogArgs) {
	if args.List == nil || len(args.List.Groups) == 0 {
		return
	}

	logger := log.FromContext(args.Ctx)
	if args.LoggerName != "" {
		logger = logger.WithName(args.LoggerName)
	}

	logger.V(logutil.DEBUG).Info(args.Msg,
		"pdGroupCount", len(args.List.Groups),
		"pdGroups", func() []map[string]any {
			groupsInfo := make([]map[string]any, 0, len(args.List.Groups))
			for _, group := range args.List.Groups {
				info := map[string]any{
					"id":            group.ID,
					"prefillCount":  len(group.PrefillPods),
					"decodeCount":   len(group.DecodePods),
					"leaderPresent": group.LeaderPod.Endpoint != nil,
				}
				groupsInfo = append(groupsInfo, info)
			}
			return groupsInfo
		}(),
	)
}

// LogCandidatePodsSummary emits a summary of scored candidate pods for non-PD-group flows.
// Nil scored-pod entries are tolerated so diagnostic logging never panics while
// summarizing a partially built candidate list.
func LogCandidatePodsSummary(args CandidatePodsSummaryLogArgs) {
	if len(args.ScoredPods) == 0 {
		return
	}

	logger := log.FromContext(args.Ctx)
	if args.LoggerName != "" {
		logger = logger.WithName(args.LoggerName)
	}

	logger.V(logutil.DEBUG).Info(args.Msg,
		"podCount", len(args.ScoredPods),
		"pods", func() []map[string]any {
			podsInfo := make([]map[string]any, 0, len(args.ScoredPods))
			for _, scoredPod := range args.ScoredPods {
				podInfo := map[string]any{}
				if scoredPod != nil {
					podInfo["score"] = scoredPod.Score
				}
				if scoredPod != nil && scoredPod.Endpoint != nil {
					podInfo["name"] = endpointmeta.EndpointPodName(scoredPod.Endpoint)
					podInfo["ip"] = endpointmeta.EndpointAddress(scoredPod.Endpoint)
				}
				podsInfo = append(podsInfo, podInfo)
			}
			return podsInfo
		}(),
	)
}
