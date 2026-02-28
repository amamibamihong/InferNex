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

// Package common provides common utilities and structures for plugins.
package common

import (
	"fmt"

	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/backend"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/backend/metrics"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/plugins"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/types"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/util/logging"
)

const (
	// PDGroupsCycleStateKey is the key name for the PDGroups struct in CycleState.
	PDGroupsCycleStateKey plugins.StateKey = "filter-by-pd-label/pd-groups"
)

// PDGroup represents a Pod group in PD (Prefill-Decode) architecture.
type PDGroup struct {
	ID          string
	PrefillPods []types.ScoredPod
	DecodePods  []types.ScoredPod
	// LeaderPod.Score is the score of the entire PDGroup.
	LeaderPod          types.ScoredPod
	SelectedPrefillPod types.ScoredPod
	SelectedDecodePod  types.ScoredPod
}

// Validate validates the PDGroup structure.
// It checks that ID is not empty, PrefillPods is not empty, DecodePods is not empty, and LeaderPod is set.
func (g *PDGroup) Validate() error {
	logger := log.Log.WithName("PDGroup.Validate")

	if g.ID == "" {
		err := fmt.Errorf("PDGroup ID cannot be empty")
		logger.V(logging.DEFAULT).Error(err, "PDGroup validation failed")
		return err
	}
	if len(g.PrefillPods) == 0 {
		err := fmt.Errorf("PDGroup %s: PrefillPods cannot be empty", g.ID)
		logger.V(logging.DEFAULT).Error(err, "PDGroup validation failed")
		return err
	}
	if len(g.DecodePods) == 0 {
		err := fmt.Errorf("PDGroup %s: DecodePods cannot be empty", g.ID)
		logger.V(logging.DEFAULT).Error(err, "PDGroup validation failed")
		return err
	}
	if g.LeaderPod.Pod == nil {
		err := fmt.Errorf("PDGroup %s: LeaderPod cannot be empty", g.ID)
		logger.V(logging.DEFAULT).Error(err, "PDGroup validation failed")
		return err
	}
	return nil
}

// PDGroupList represents a list of multiple PD groups.
type PDGroupList struct {
	Groups []PDGroup
}

// Validate validates all PDGroups in the PDGroupList.
// It checks each PDGroup by calling its Validate() method.
func (p *PDGroupList) Validate() error {
	logger := log.Log.WithName("PDGroupList.Validate")

	if p == nil {
		err := fmt.Errorf("PDGroupList cannot be nil")
		logger.V(logging.DEFAULT).Error(err, "PDGroupList validation failed")
		return err
	}
	for i := range p.Groups {
		if err := p.Groups[i].Validate(); err != nil {
			wrappedErr := fmt.Errorf("PDGroupList validation failed at index %d: %w", i, err)
			logger.V(logging.DEFAULT).Error(wrappedErr, "PDGroupList validation failed", "index", i)
			return wrappedErr
		}
	}
	return nil
}

// Clone implements the plugins.StateData interface, creating a deep copy of PDGroupList.
func (p *PDGroupList) Clone() plugins.StateData {
	if p == nil {
		return &PDGroupList{Groups: []PDGroup{}}
	}

	cloned := make([]PDGroup, len(p.Groups))
	for i, group := range p.Groups {
		clonedPrefillPods := make([]types.ScoredPod, len(group.PrefillPods))
		for j, pod := range group.PrefillPods {
			clonedPrefillPods[j] = types.ScoredPod{
				Pod:   pod.Pod,
				Score: pod.Score,
			}
		}
		clonedDecodePods := make([]types.ScoredPod, len(group.DecodePods))
		for j, pod := range group.DecodePods {
			clonedDecodePods[j] = types.ScoredPod{
				Pod:   pod.Pod,
				Score: pod.Score,
			}
		}
		cloned[i] = PDGroup{
			ID:          group.ID,
			PrefillPods: clonedPrefillPods,
			DecodePods:  clonedDecodePods,
			LeaderPod: types.ScoredPod{
				Pod:   group.LeaderPod.Pod,
				Score: group.LeaderPod.Score,
			},
			SelectedPrefillPod: types.ScoredPod{
				Pod:   group.SelectedPrefillPod.Pod,
				Score: group.SelectedPrefillPod.Score,
			},
			SelectedDecodePod: types.ScoredPod{
				Pod:   group.SelectedDecodePod.Pod,
				Score: group.SelectedDecodePod.Score,
			},
		}
	}
	return &PDGroupList{Groups: cloned}
}

// NewTestScoredPod 创建测试用 ScoredPod，避免各测试重复构造。
func NewTestScoredPod(name, address string, score float64) types.ScoredPod {
	return types.ScoredPod{
		Pod: &types.PodMetrics{
			Pod: &backend.Pod{
				PodName: name,
				Address: address,
			},
			MetricsState: &metrics.MetricsState{},
		},
		Score: score,
	}
}
