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

package inflight

import "time"

type SelectedRoute struct {
	Leader  *RouteEndpointSnapshot `json:"leader,omitempty"`
	Prefill *RouteEndpointSnapshot `json:"prefill,omitempty"`
	Decode  *RouteEndpointSnapshot `json:"decode,omitempty"`
}

func (r *SelectedRoute) Clone() *SelectedRoute {
	if r == nil {
		return nil
	}
	return &SelectedRoute{
		Leader:  r.Leader.Clone(),
		Prefill: r.Prefill.Clone(),
		Decode:  r.Decode.Clone(),
	}
}

type RouteEndpointSnapshot struct {
	ID       string                   `json:"id,omitempty"`
	Metrics  *EndpointMetricsSnapshot `json:"metrics,omitempty"`
	Inflight *Load                    `json:"inflight,omitempty"`
	NPU      *NPUStateSnapshot        `json:"npu,omitempty"`
}

func (s *RouteEndpointSnapshot) Clone() *RouteEndpointSnapshot {
	if s == nil {
		return nil
	}
	cloned := &RouteEndpointSnapshot{
		ID:      s.ID,
		Metrics: s.Metrics.Clone(),
		NPU:     s.NPU.Clone(),
	}
	if s.Inflight != nil {
		load := *s.Inflight
		cloned.Inflight = &load
	}
	return cloned
}

type EndpointMetricsSnapshot struct {
	ActiveModels            map[string]int `json:"activeModels,omitempty"`
	WaitingModels           map[string]int `json:"waitingModels,omitempty"`
	MaxActiveModels         int            `json:"maxActiveModels,omitempty"`
	RunningRequestsSize     int            `json:"runningRequestsSize,omitempty"`
	WaitingQueueSize        int            `json:"waitingQueueSize,omitempty"`
	KVCacheUsagePercent     float64        `json:"kvCacheUsagePercent,omitempty"`
	KVCacheMaxTokenCapacity int            `json:"kvCacheMaxTokenCapacity,omitempty"`
	CacheBlockSize          int            `json:"cacheBlockSize,omitempty"`
	CacheNumBlocks          int            `json:"cacheNumBlocks,omitempty"`
	UpdateTime              time.Time      `json:"updateTime,omitempty"`
}

func (s *EndpointMetricsSnapshot) Clone() *EndpointMetricsSnapshot {
	if s == nil {
		return nil
	}
	cloned := *s
	cloned.ActiveModels = cloneIntMap(s.ActiveModels)
	cloned.WaitingModels = cloneIntMap(s.WaitingModels)
	return &cloned
}

type NPUStateSnapshot struct {
	ObservationTime            time.Time           `json:"observationTime,omitempty"`
	DataStatus                 string              `json:"dataStatus,omitempty"`
	DeviceCount                int                 `json:"deviceCount,omitempty"`
	AICoreUtilizationAvg       float64             `json:"aiCoreUtilizationAvg,omitempty"`
	AICoreUtilizationMax       float64             `json:"aiCoreUtilizationMax,omitempty"`
	HBMUtilizationAvg          float64             `json:"hbmUtilizationAvg,omitempty"`
	HBMUtilizationMax          float64             `json:"hbmUtilizationMax,omitempty"`
	HBMBandwidthUtilizationAvg float64             `json:"hbmBandwidthUtilizationAvg,omitempty"`
	HBMBandwidthUtilizationMax float64             `json:"hbmBandwidthUtilizationMax,omitempty"`
	Devices                    []NPUDeviceSnapshot `json:"devices,omitempty"`
}

func (s *NPUStateSnapshot) Clone() *NPUStateSnapshot {
	if s == nil {
		return nil
	}
	cloned := *s
	if s.Devices != nil {
		cloned.Devices = make([]NPUDeviceSnapshot, len(s.Devices))
		copy(cloned.Devices, s.Devices)
	}
	return &cloned
}

type NPUDeviceSnapshot struct {
	Target                  string  `json:"target,omitempty"`
	DeviceID                string  `json:"deviceID,omitempty"`
	AICoreUtilization       float64 `json:"aiCoreUtilization,omitempty"`
	HBMUtilization          float64 `json:"hbmUtilization,omitempty"`
	HBMBandwidthUtilization float64 `json:"hbmBandwidthUtilization,omitempty"`
}

func ensureSelectedRoute(route *SelectedRoute, leaderID string) *SelectedRoute {
	cloned := route.Clone()
	if cloned == nil {
		cloned = &SelectedRoute{}
	}
	if cloned.Leader == nil {
		cloned.Leader = &RouteEndpointSnapshot{}
	}
	if cloned.Leader.ID == "" {
		cloned.Leader.ID = leaderID
	}
	return cloned
}

func cloneIntMap(source map[string]int) map[string]int {
	if source == nil {
		return nil
	}
	cloned := make(map[string]int, len(source))
	for key, value := range source {
		cloned[key] = value
	}
	return cloned
}
