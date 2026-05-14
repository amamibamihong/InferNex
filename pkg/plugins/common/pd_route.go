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
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/backend"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/backend/metrics"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/types"
)

// PDRoute keeps the leader/prefill/decode triplet for a PD request.
type PDRoute struct {
	Leader  *backend.Pod
	Prefill *backend.Pod
	Decode  *backend.Pod
}

// RoutedPod wraps the Envoy destination pod and carries PD routing metadata for prerequest plugins.
type RoutedPod struct {
	base  types.Pod
	route *PDRoute
}

var _ types.Pod = (*RoutedPod)(nil)

// GetPod returns the wrapped leader pod metadata.
func (p *RoutedPod) GetPod() *backend.Pod {
	if p == nil || p.base == nil {
		return nil
	}
	return p.base.GetPod()
}

// GetMetrics returns the wrapped leader metrics.
func (p *RoutedPod) GetMetrics() *metrics.MetricsState {
	if p == nil || p.base == nil {
		return nil
	}
	return p.base.GetMetrics()
}

// String delegates to the wrapped pod string representation.
func (p *RoutedPod) String() string {
	if p == nil || p.base == nil {
		return ""
	}
	return p.base.String()
}

// NewPDProfileRunResult returns a profile result that only exposes the Envoy leader target while
// keeping prefill/decode available through the wrapped leader for prerequest plugins.
func NewPDProfileRunResult(leader, prefill, decode types.Pod) *types.ProfileRunResult {
	if leader == nil {
		return &types.ProfileRunResult{}
	}
	return &types.ProfileRunResult{
		TargetPods: []types.Pod{&RoutedPod{
			base: leader,
			route: &PDRoute{
				Leader:  podMetadata(leader),
				Prefill: podMetadata(prefill),
				Decode:  podMetadata(decode),
			},
		}},
	}
}

// GetPDRoute returns a defensive copy of the wrapped PD route.
func (p *RoutedPod) GetPDRoute() *PDRoute {
	if p == nil || p.route == nil {
		return nil
	}
	return &PDRoute{
		Leader:  cloneBackendPod(p.route.Leader),
		Prefill: cloneBackendPod(p.route.Prefill),
		Decode:  cloneBackendPod(p.route.Decode),
	}
}

// ReadPDRoute reads the PD routing metadata from a wrapped leader pod.
func ReadPDRoute(target types.Pod) *PDRoute {
	carrier, ok := target.(interface{ GetPDRoute() *PDRoute })
	if !ok {
		return nil
	}
	return carrier.GetPDRoute()
}

func podMetadata(pod types.Pod) *backend.Pod {
	if pod == nil {
		return nil
	}
	return cloneBackendPod(pod.GetPod())
}

func cloneBackendPod(pod *backend.Pod) *backend.Pod {
	if pod == nil {
		return nil
	}
	return pod.Clone()
}
