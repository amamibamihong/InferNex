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

package pd

import (
	"fmt"

	"sigs.k8s.io/controller-runtime/pkg/log"
	logutil "sigs.k8s.io/gateway-api-inference-extension/pkg/common/observability/logging"
	fwkplugin "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/plugin"
	fwkscheduling "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/scheduling"

	"hermes-router/pkg/epp/internal/endpointmeta"
)

const (
	// PDGroupsCycleStateKey is the key name for the PDGroups struct in CycleState.
	PDGroupsCycleStateKey fwkplugin.StateKey = "filter-by-pd-label/pd-groups"
)

// PDGroup represents a Pod group in PD (Prefill-Decode) architecture.
type PDGroup struct {
	ID          string
	PrefillPods []fwkscheduling.ScoredEndpoint
	DecodePods  []fwkscheduling.ScoredEndpoint
	// LeaderPod.Score is the score of the entire PDGroup.
	LeaderPod          fwkscheduling.ScoredEndpoint
	SelectedPrefillPod fwkscheduling.ScoredEndpoint
	SelectedDecodePod  fwkscheduling.ScoredEndpoint
}

// Validate validates the PDGroup structure.
func (g *PDGroup) Validate() error {
	logger := log.Log.WithName("PDGroup.Validate")

	if g.ID == "" {
		err := fmt.Errorf("PDGroup ID cannot be empty")
		logger.V(logutil.DEFAULT).Error(err, "PDGroup validation failed")
		return err
	}
	if len(g.PrefillPods) == 0 {
		err := fmt.Errorf("PDGroup %s: PrefillPods cannot be empty", g.ID)
		logger.V(logutil.DEFAULT).Error(err, "PDGroup validation failed")
		return err
	}
	if len(g.DecodePods) == 0 {
		err := fmt.Errorf("PDGroup %s: DecodePods cannot be empty", g.ID)
		logger.V(logutil.DEFAULT).Error(err, "PDGroup validation failed")
		return err
	}
	if g.LeaderPod.Endpoint == nil {
		err := fmt.Errorf("PDGroup %s: LeaderPod cannot be empty", g.ID)
		logger.V(logutil.DEFAULT).Error(err, "PDGroup validation failed")
		return err
	}
	return nil
}

// PDGroupList represents a list of multiple PD groups.
type PDGroupList struct {
	Groups []PDGroup
}

// Validate validates all PDGroups in the PDGroupList.
//
// Contract:
//   - a nil PDGroupList is invalid and returns an error
//   - when a child group fails validation, the returned error wraps the child
//     validation error and includes the failing group index for debugging
func (p *PDGroupList) Validate() error {
	logger := log.Log.WithName("PDGroupList.Validate")

	if p == nil {
		err := fmt.Errorf("PDGroupList cannot be nil")
		logger.V(logutil.DEFAULT).Error(err, "PDGroupList validation failed")
		return err
	}
	for i := range p.Groups {
		if err := p.Groups[i].Validate(); err != nil {
			wrappedErr := fmt.Errorf("PDGroupList validation failed at index %d: %w", i, err)
			logger.V(logutil.DEFAULT).Error(wrappedErr, "PDGroupList validation failed", "index", i)
			return wrappedErr
		}
	}
	return nil
}

// Clone implements the plugin.StateData interface, creating a deep copy of PDGroupList.
//
// Contract:
//   - a nil receiver clones to a non-nil empty PDGroupList so framework state-copy
//     paths can continue safely
//   - nested scored endpoints are deep-cloned so mutations to the clone never
//     mutate the original list
func (p *PDGroupList) Clone() fwkplugin.StateData {
	if p == nil {
		return &PDGroupList{Groups: []PDGroup{}}
	}

	cloned := make([]PDGroup, len(p.Groups))
	for i, group := range p.Groups {
		clonedPrefillPods := make([]fwkscheduling.ScoredEndpoint, len(group.PrefillPods))
		for j, pod := range group.PrefillPods {
			clonedPrefillPods[j] = endpointmeta.CloneScoredEndpoint(pod)
		}
		clonedDecodePods := make([]fwkscheduling.ScoredEndpoint, len(group.DecodePods))
		for j, pod := range group.DecodePods {
			clonedDecodePods[j] = endpointmeta.CloneScoredEndpoint(pod)
		}
		cloned[i] = PDGroup{
			ID:                 group.ID,
			PrefillPods:        clonedPrefillPods,
			DecodePods:         clonedDecodePods,
			LeaderPod:          endpointmeta.CloneScoredEndpoint(group.LeaderPod),
			SelectedPrefillPod: endpointmeta.CloneScoredEndpoint(group.SelectedPrefillPod),
			SelectedDecodePod:  endpointmeta.CloneScoredEndpoint(group.SelectedDecodePod),
		}
	}
	return &PDGroupList{Groups: cloned}
}
