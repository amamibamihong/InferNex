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

package utils

import (
	"fmt"

	fwkdl "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/datalayer"
	fwkscheduling "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/scheduling"

	"hermes-router/pkg/epp/internal/endpointmeta"
)

const AttributeKey = "pd-group/info"

type PDGroupInfo struct {
	GroupID            string
	PrefillPods        []fwkscheduling.ScoredEndpoint
	DecodePods         []fwkscheduling.ScoredEndpoint
	SelectedPrefillPod *fwkscheduling.ScoredEndpoint
	SelectedDecodePod  *fwkscheduling.ScoredEndpoint
}

type PDGroupMemberInspection struct {
	MissingPrefillPredictions int
	MissingDecodePredictions  int
	MissingPrefillMetrics     int
	MissingDecodeMetrics      int
}

func (info *PDGroupInfo) Clone() fwkdl.Cloneable {
	if info == nil {
		return (*PDGroupInfo)(nil)
	}
	return Clone(info)
}

func Validate(info *PDGroupInfo) error {
	if info == nil {
		return fmt.Errorf("PDGroupInfo cannot be nil")
	}
	if info.GroupID == "" {
		return fmt.Errorf("PDGroupInfo groupID cannot be empty")
	}
	if len(info.PrefillPods) == 0 {
		return fmt.Errorf("PDGroupInfo %s: prefill pods cannot be empty", info.GroupID)
	}
	if len(info.DecodePods) == 0 {
		return fmt.Errorf("PDGroupInfo %s: decode pods cannot be empty", info.GroupID)
	}
	return nil
}

func InspectPDGroupMembers(
	info *PDGroupInfo,
	hasPrefillPrediction func(fwkscheduling.Endpoint) bool,
	hasDecodePrediction func(fwkscheduling.Endpoint) bool,
	hasMetrics func(fwkscheduling.Endpoint) bool,
) PDGroupMemberInspection {
	inspection := PDGroupMemberInspection{}
	if hasPrefillPrediction == nil {
		hasPrefillPrediction = func(fwkscheduling.Endpoint) bool { return false }
	}
	if hasDecodePrediction == nil {
		hasDecodePrediction = func(fwkscheduling.Endpoint) bool { return false }
	}
	if hasMetrics == nil {
		hasMetrics = func(fwkscheduling.Endpoint) bool { return false }
	}
	if info == nil {
		return inspection
	}
	for _, prefill := range info.PrefillPods {
		if !hasPrefillPrediction(prefill.Endpoint) {
			inspection.MissingPrefillPredictions++
		}
		if !hasMetrics(prefill.Endpoint) {
			inspection.MissingPrefillMetrics++
		}
	}
	for _, decode := range info.DecodePods {
		if !hasDecodePrediction(decode.Endpoint) {
			inspection.MissingDecodePredictions++
		}
		if !hasMetrics(decode.Endpoint) {
			inspection.MissingDecodeMetrics++
		}
	}
	return inspection
}

func (inspection PDGroupMemberInspection) PredictionsAvailable() bool {
	return inspection.MissingPrefillPredictions == 0 && inspection.MissingDecodePredictions == 0
}

func (inspection PDGroupMemberInspection) HasMissingPredictions() bool {
	return inspection.MissingPrefillPredictions > 0 || inspection.MissingDecodePredictions > 0
}

func (inspection PDGroupMemberInspection) HasMissingMetrics() bool {
	return inspection.MissingPrefillMetrics > 0 || inspection.MissingDecodeMetrics > 0
}

func Clone(info *PDGroupInfo) *PDGroupInfo {
	if info == nil {
		return nil
	}
	cloned := &PDGroupInfo{
		GroupID:     info.GroupID,
		PrefillPods: cloneScoredEndpoints(info.PrefillPods),
		DecodePods:  cloneScoredEndpoints(info.DecodePods),
	}
	if info.SelectedPrefillPod != nil {
		selected := endpointmeta.CloneScoredEndpoint(*info.SelectedPrefillPod)
		cloned.SelectedPrefillPod = &selected
	}
	if info.SelectedDecodePod != nil {
		selected := endpointmeta.CloneScoredEndpoint(*info.SelectedDecodePod)
		cloned.SelectedDecodePod = &selected
	}
	return cloned
}

func Set(endpoint fwkscheduling.Endpoint, info *PDGroupInfo) {
	if endpoint == nil {
		return
	}
	endpoint.Put(AttributeKey, Clone(info))
}

// SetOwned stores info without cloning it first.
// Callers must pass an owned instance that will not be mutated afterwards.
func SetOwned(endpoint fwkscheduling.Endpoint, info *PDGroupInfo) {
	if endpoint == nil {
		return
	}
	endpoint.Put(AttributeKey, info)
}

func Get(endpoint fwkscheduling.Endpoint) (*PDGroupInfo, bool) {
	info, ok := GetDirect(endpoint)
	if !ok {
		return nil, false
	}
	return Clone(info), true
}

// GetDirect returns the PDGroupInfo value from the endpoint without applying
// the extra repository-level Clone used by Get. The framework's Endpoint.Get
// may already have cloned the stored attribute.
// Callers must treat the returned object as read-only unless they write it
// back with SetOwned.
func GetDirect(endpoint fwkscheduling.Endpoint) (*PDGroupInfo, bool) {
	if endpoint == nil {
		return nil, false
	}
	value, ok := endpoint.Get(AttributeKey)
	if !ok {
		return nil, false
	}
	info, ok := value.(*PDGroupInfo)
	if !ok || info == nil {
		return nil, false
	}
	return info, true
}

// ContainsMember reports whether endpoint belongs to the group's original
// prefill/decode member lists. It does not check selected pods separately.
func ContainsMember(info *PDGroupInfo, endpoint fwkscheduling.Endpoint) bool {
	if info == nil || endpoint == nil {
		return false
	}
	for _, member := range info.PrefillPods {
		if fwkscheduling.EndpointComparer(member.Endpoint, endpoint) {
			return true
		}
	}
	for _, member := range info.DecodePods {
		if fwkscheduling.EndpointComparer(member.Endpoint, endpoint) {
			return true
		}
	}
	return false
}

func cloneScoredEndpoints(pods []fwkscheduling.ScoredEndpoint) []fwkscheduling.ScoredEndpoint {
	if len(pods) == 0 {
		return nil
	}
	cloned := make([]fwkscheduling.ScoredEndpoint, len(pods))
	for i, pod := range pods {
		cloned[i] = endpointmeta.CloneScoredEndpoint(pod)
	}
	return cloned
}
