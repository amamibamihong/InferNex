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

package npu

import (
	"time"

	fwkdl "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/datalayer"
)

// DefaultStateAttributeKey is the endpoint attribute key under which the
// extractor publishes the current NPU state for a pod.
const DefaultStateAttributeKey = "NPUStateKey"

// NPUDataStatus describes whether the published state is fresh enough to act on.
type NPUDataStatus string

const (
	NPUDataPresent NPUDataStatus = "Present"
	NPUDataStale   NPUDataStatus = "Stale"
)

// NPUState is the per-endpoint, pod-scoped NPU snapshot stored on
// Endpoint.GetAttributes(). All utilization values are percentages (0-100).
type NPUState struct {
	ObservationTime            time.Time
	DataStatus                 NPUDataStatus
	DeviceCount                int
	AICoreUtilizationAvg       float64
	AICoreUtilizationMax       float64
	HBMUtilizationAvg          float64
	HBMUtilizationMax          float64
	HBMBandwidthUtilizationAvg float64
	HBMBandwidthUtilizationMax float64
	Devices                    []NPUDeviceState
}

// NPUDeviceState mirrors a single device's per-poll utilization snapshot.
// (Target, DeviceID) is the device identity: DeviceID is exporter-local and
// the same value can legitimately appear under different Targets when a pod
// spans multiple nodes.
type NPUDeviceState struct {
	Target                  string
	DeviceID                string
	AICoreUtilization       float64
	HBMUtilization          float64
	HBMBandwidthUtilization float64
}

// Clone deep-copies the Devices slice so callers cannot mutate stored state
// through the cloned pointer.
func (s *NPUState) Clone() fwkdl.Cloneable {
	if s == nil {
		return (*NPUState)(nil)
	}
	cloned := *s
	if s.Devices != nil {
		cloned.Devices = make([]NPUDeviceState, len(s.Devices))
		copy(cloned.Devices, s.Devices)
	}
	return &cloned
}
