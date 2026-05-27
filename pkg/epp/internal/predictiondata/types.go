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

package predictiondata

const (
	PodTypeAggregate = "aggregate"
	PodTypePrefill   = "prefill"
	PodTypeDecode    = "decode"

	RoleLeader  = "leader"
	RolePrefill = "prefill"
	RoleDecode  = "decode"
)

// Input is the normalized prediction feature row shared by online prediction,
// lifecycle persistence, and offline training.
type Input struct {
	InputID              int     `json:"inputId"`
	PodType              string  `json:"podType"`
	InputTokenLength     int     `json:"inputTokenLength"`
	PrefixCacheScore     float64 `json:"prefixCacheScore"`
	NumRequestWaiting    int     `json:"numRequestWaiting"`
	NumRequestRunning    int     `json:"numRequestRunning"`
	KVCacheUsage         float64 `json:"kvCacheUsage"`
	InflightTokens       int     `json:"inflightTokens"`
	HBMUtilization       float64 `json:"hbmUtilization"`
	AICoreUtilization    float64 `json:"aiCoreUtilization"`
	BandwidthUtilization float64 `json:"bandwidthUtilization"`
	ServerIP             string  `json:"serverIP"`
}

// Output is the sidecar prediction row correlated back to Input by InputID.
type Output struct {
	InputID             int     `json:"inputId"`
	ServerIP            string  `json:"serverIP"`
	PredictedTTFTMillis float64 `json:"predictedTTFTMillis"`
	PredictedTPOTMillis float64 `json:"predictedTPOTMillis"`
}
