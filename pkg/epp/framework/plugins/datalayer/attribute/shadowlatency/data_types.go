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

// Package shadowlatency exposes a separate endpoint attribute key for latency
// predictions produced in shadow mode. Shadow predictions intentionally bypass
// the scoring pipeline so they can be persisted for offline accuracy evaluation
// without influencing live routing decisions.
package shadowlatency

import (
	latencyattr "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/plugins/datalayer/attribute/latency"
)

// Key is the endpoint attribute key under which shadow-mode latency predictions
// are published. The active-mode equivalent lives in the upstream latency
// attribute package; readers that want to observe shadow predictions must look
// up this key explicitly.
const Key = "shadow_latency_prediction"

// Info is the payload type stored under Key. It aliases the upstream prediction
// type so producers and consumers share one struct definition; only the key
// distinguishes shadow from active.
type Info = latencyattr.LatencyPredictionInfo

// NewInfo re-exports the upstream constructor so callers can build shadow
// payloads without importing both packages.
var NewInfo = latencyattr.NewLatencyPredictionInfo
