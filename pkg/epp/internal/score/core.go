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

package score

import (
	"math"

	fwkdl "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/datalayer"
	fwkscheduling "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/scheduling"
	prefixattr "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/plugins/datalayer/attribute/prefix"

	internalinflight "hermes-router/pkg/epp/internal/inflight"
	"hermes-router/pkg/epp/internal/utils"
)

const MaxMissingBadness = 1.0

// baselineLatencyMillis anchors the saturating latency→badness mapping. A
// latency equal to the baseline yields badness = 0.5; 10× the baseline yields
// ~0.91. The 1-second choice gives useful resolution across the LLM serving
// range (TTFT/TPOT typically 10ms–10s).
const baselineLatencyMillis = 1000.0

type AggregateWeights struct {
	KVCacheNotHitRateWeight float64
	XPUCacheUsageWeight     float64
	WaitingRequestWeight    float64
	InflightWeight          float64
}

type PrefillWeights struct {
	KVWeight       float64
	PrefixWeight   float64
	QueueWeight    float64
	InflightWeight float64
}

type DecodeWeights struct {
	RunningWeight  float64
	KVWeight       float64
	QueueWeight    float64
	InflightWeight float64
}

type GroupWeights struct {
	PrefillScoreWeight float64
	DecodeScoreWeight  float64
}

func ScoreAggregate(endpoint fwkscheduling.Endpoint, maxQueue int, maxInflight float64, weights AggregateWeights) float64 {
	return ScoreFromBadness(AggregateBadness(endpoint, maxQueue, maxInflight, weights))
}

func AggregateBadness(endpoint fwkscheduling.Endpoint, maxQueue int, maxInflight float64, weights AggregateWeights) float64 {
	metrics := zeroMetrics(endpoint)
	badness, _ := WeightedBadness([]Signal{
		{Name: "kv-cache-not-hit", Weight: weights.KVCacheNotHitRateWeight, Badness: 1 - PrefixCacheScoreFromEndpoint(endpoint)},
		{Name: "xpu-cache-usage", Weight: weights.XPUCacheUsageWeight, Badness: normalizePercent(metrics.KVCacheUsagePercent)},
		{Name: "waiting-queue", Weight: weights.WaitingRequestWeight, Badness: RelativeValue(metrics.WaitingQueueSize, maxQueue)},
		{Name: "inflight", Weight: weights.InflightWeight, Badness: RelativeFloat(InflightTokens(endpoint), maxInflight)},
	})
	return badness
}

func ScorePDGroup(
	info *utils.PDGroupInfo,
	prefillWeights PrefillWeights,
	decodeWeights DecodeWeights,
	groupWeights GroupWeights,
	nextRandIntn func(int) int,
) (float64, *utils.PDGroupInfo, bool) {
	updated := utils.Clone(info)
	if err := utils.Validate(updated); err != nil {
		return 0, updated, false
	}

	maxPrefillQueue := MaxWaitingQueueFromScored(updated.PrefillPods)
	maxPrefillInflight := MaxInflightTokensFromScored(updated.PrefillPods)
	bestPrefill, bestPrefillBadness := SelectBestPrefill(updated.PrefillPods, maxPrefillQueue, maxPrefillInflight, prefillWeights, nextRandIntn)
	updated.SelectedPrefillPod = bestPrefill

	maxDecodeRunning := MaxRunningRequests(updated.DecodePods)
	maxDecodeQueue := MaxWaitingQueueFromScored(updated.DecodePods)
	maxDecodeInflight := MaxInflightTokensFromScored(updated.DecodePods)
	bestDecode, bestDecodeBadness := SelectBestDecode(updated.DecodePods, maxDecodeRunning, maxDecodeQueue, maxDecodeInflight, decodeWeights, nextRandIntn)
	updated.SelectedDecodePod = bestDecode

	groupBadness, _ := WeightedBadness([]Signal{
		{Name: "prefill", Weight: groupWeights.PrefillScoreWeight, Badness: bestPrefillBadness},
		{Name: "decode", Weight: groupWeights.DecodeScoreWeight, Badness: bestDecodeBadness},
	})
	return ScoreFromBadness(groupBadness), updated, true
}

func SelectBestPrefill(
	pods []fwkscheduling.ScoredEndpoint,
	maxQueue int,
	maxInflight float64,
	weights PrefillWeights,
	nextRandIntn func(int) int,
) (*fwkscheduling.ScoredEndpoint, float64) {
	return selectBestScoredEndpoint(pods, nextRandIntn, func(endpoint fwkscheduling.Endpoint) float64 {
		return PrefillBadness(endpoint, maxQueue, maxInflight, weights)
	})
}

func SelectBestDecode(
	pods []fwkscheduling.ScoredEndpoint,
	maxRunning int,
	maxQueue int,
	maxInflight float64,
	weights DecodeWeights,
	nextRandIntn func(int) int,
) (*fwkscheduling.ScoredEndpoint, float64) {
	return selectBestScoredEndpoint(pods, nextRandIntn, func(endpoint fwkscheduling.Endpoint) float64 {
		return DecodeBadness(endpoint, maxRunning, maxQueue, maxInflight, weights)
	})
}

func selectBestScoredEndpoint(
	pods []fwkscheduling.ScoredEndpoint,
	nextRandIntn func(int) int,
	badnessOf func(fwkscheduling.Endpoint) float64,
) (*fwkscheduling.ScoredEndpoint, float64) {
	bestIndices := make([]int, 0, 1)
	bestBadness := 0.0
	for i := range pods {
		badness := badnessOf(pods[i].Endpoint)
		pods[i].Score = ScoreFromBadness(badness)
		switch {
		case len(bestIndices) == 0 || badness < bestBadness:
			bestIndices = []int{i}
			bestBadness = badness
		case badness == bestBadness:
			bestIndices = append(bestIndices, i)
		}
	}
	if len(bestIndices) == 0 {
		return nil, MaxMissingBadness
	}
	selected := pods[utils.PickTiedIndex(bestIndices, nextRandIntn)]
	return &selected, bestBadness
}

func PrefillBadness(endpoint fwkscheduling.Endpoint, maxQueue int, maxInflight float64, weights PrefillWeights) float64 {
	metrics, ok := endpointMetrics(endpoint)
	if !ok {
		return MaxMissingBadness
	}
	badness, _ := WeightedBadness([]Signal{
		{Name: "kv-cache-usage", Weight: weights.KVWeight, Badness: normalizePercent(metrics.KVCacheUsagePercent)},
		{Name: "prefix-cache-miss", Weight: weights.PrefixWeight, Badness: 1 - PrefixCacheScoreFromEndpoint(endpoint)},
		{Name: "waiting-queue", Weight: weights.QueueWeight, Badness: RelativeValue(metrics.WaitingQueueSize, maxQueue)},
		{Name: "inflight", Weight: weights.InflightWeight, Badness: RelativeFloat(InflightTokens(endpoint), maxInflight)},
	})
	return badness
}

func DecodeBadness(endpoint fwkscheduling.Endpoint, maxRunning, maxQueue int, maxInflight float64, weights DecodeWeights) float64 {
	metrics, ok := endpointMetrics(endpoint)
	if !ok {
		return MaxMissingBadness
	}
	badness, _ := WeightedBadness([]Signal{
		{Name: "running-requests", Weight: weights.RunningWeight, Badness: RelativeValue(metrics.RunningRequestsSize, maxRunning)},
		{Name: "kv-cache-usage", Weight: weights.KVWeight, Badness: normalizePercent(metrics.KVCacheUsagePercent)},
		{Name: "waiting-queue", Weight: weights.QueueWeight, Badness: RelativeValue(metrics.WaitingQueueSize, maxQueue)},
		{Name: "inflight", Weight: weights.InflightWeight, Badness: RelativeFloat(InflightTokens(endpoint), maxInflight)},
	})
	return badness
}

func MaxWaitingQueue(pods []fwkscheduling.Endpoint) int {
	maxQueue := 0
	for _, endpoint := range pods {
		metrics := zeroMetrics(endpoint)
		if metrics.WaitingQueueSize > maxQueue {
			maxQueue = metrics.WaitingQueueSize
		}
	}
	return maxQueue
}

func MaxWaitingQueueFromScored(pods []fwkscheduling.ScoredEndpoint) int {
	maxQueue := 0
	for _, pod := range pods {
		metrics, ok := endpointMetrics(pod.Endpoint)
		if ok && metrics.WaitingQueueSize > maxQueue {
			maxQueue = metrics.WaitingQueueSize
		}
	}
	return maxQueue
}

func MaxRunningRequests(pods []fwkscheduling.ScoredEndpoint) int {
	maxRunning := 0
	for _, pod := range pods {
		metrics, ok := endpointMetrics(pod.Endpoint)
		if ok && metrics.RunningRequestsSize > maxRunning {
			maxRunning = metrics.RunningRequestsSize
		}
	}
	return maxRunning
}

func RelativeValue(value, max int) float64 {
	if max <= 0 {
		return 0
	}
	return float64(value) / float64(max)
}

// RelativeFloat normalizes a float-valued signal against the max observed in
// the candidate pool. Returns 0 when the pool max is non-positive.
func RelativeFloat(value, max float64) float64 {
	if max <= 0 {
		return 0
	}
	return value / max
}

// LatencyBadnessFromMillis maps a latency in milliseconds to badness in [0, 1)
// via a saturating function: latency / (latency + 1000ms). The 1-second
// baseline gives a useful resolution curve across typical LLM serving
// latencies. Non-positive, NaN, or zero inputs return 0 (most favorable),
// matching the project-wide "missing data is best" convention; +Inf returns 1.
func LatencyBadnessFromMillis(latencyMillis float64) float64 {
	if math.IsNaN(latencyMillis) || latencyMillis <= 0 {
		return 0
	}
	if math.IsInf(latencyMillis, 1) {
		return 1
	}
	return latencyMillis / (latencyMillis + baselineLatencyMillis)
}

// InflightTokens returns the EPP-tracked inflight token count for an endpoint.
// Inflight load is the router's own bookkeeping of requests dispatched but not
// yet reflected in scraped backend metrics — it closes the staleness window
// between StartRequest and the next metrics poll.
func InflightTokens(endpoint fwkscheduling.Endpoint) float64 {
	if endpoint == nil {
		return 0
	}
	value, ok := endpoint.Get(internalinflight.DefaultAttributeKey)
	if !ok {
		return 0
	}
	load, ok := value.(*internalinflight.Load)
	if !ok || load == nil || load.Tokens <= 0 {
		return 0
	}
	return float64(load.Tokens)
}

// MaxInflightTokens returns the largest inflight token count across the
// candidate pool. Used as the normalization denominator for inflight badness.
func MaxInflightTokens(pods []fwkscheduling.Endpoint) float64 {
	maxLoad := 0.0
	for _, endpoint := range pods {
		if tokens := InflightTokens(endpoint); tokens > maxLoad {
			maxLoad = tokens
		}
	}
	return maxLoad
}

// MaxInflightTokensFromScored is the ScoredEndpoint variant used by PD scorers.
func MaxInflightTokensFromScored(pods []fwkscheduling.ScoredEndpoint) float64 {
	maxLoad := 0.0
	for _, pod := range pods {
		if tokens := InflightTokens(pod.Endpoint); tokens > maxLoad {
			maxLoad = tokens
		}
	}
	return maxLoad
}

// ScoreFromBadness converts a badness value in [0, 1] (where higher means
// worse) into a score in [0, 1] (where higher means better) via a linear flip.
// The mapping is `1 - badness`, which preserves the linear influence of each
// weighted signal — unlike a sigmoid such as `1/(1+x)` that would compress
// score differences at high badness and absorb weight scaling.
func ScoreFromBadness(badness float64) float64 {
	return 1.0 - Clamp01(badness)
}

// Clamp01 forces a value into the [0, 1] interval, treating NaN and negative
// infinity as 0 and positive infinity as 1. Values outside [0, 1] are clamped
// to the nearest bound.
func Clamp01(value float64) float64 {
	if math.IsNaN(value) {
		return 0
	}
	if value <= 0 {
		return 0
	}
	if value >= 1 {
		return 1
	}
	return value
}

// Signal is one weighted contribution to a weighted-average badness. Callers
// supply a slice of Signals already populated with the per-endpoint badness
// values; the helper handles weight zero/negative skipping and divides by the
// total active weight so the result stays in [0, 1].
type Signal struct {
	Name    string
	Weight  float64
	Badness float64
}

// WeightedBadness returns Σ(wᵢ · clamp01(bᵢ)) / Σwᵢ across signals whose weight
// is positive. Signals with non-positive weight are skipped entirely (they do
// not contribute to either numerator or denominator). Returns (0, false) when
// no signal carries a positive weight — callers should treat that as "no
// scoring signal applicable" rather than "best possible".
func WeightedBadness(signals []Signal) (float64, bool) {
	totalWeight := 0.0
	totalBadness := 0.0
	for _, signal := range signals {
		if signal.Weight <= 0 {
			continue
		}
		totalBadness += signal.Weight * Clamp01(signal.Badness)
		totalWeight += signal.Weight
	}
	if totalWeight <= 0 {
		return 0, false
	}
	return Clamp01(totalBadness / totalWeight), true
}

func PrefixCacheScoreFromEndpoint(endpoint fwkscheduling.Endpoint) float64 {
	if endpoint == nil {
		return 0
	}
	value, ok := endpoint.Get(prefixattr.PrefixCacheMatchInfoKey)
	if !ok {
		return 0
	}
	matchInfo, ok := value.(*prefixattr.PrefixCacheMatchInfo)
	if !ok || matchInfo == nil {
		return 0
	}
	return utils.ComputePrefixCacheScore(matchInfo.MatchBlocks(), matchInfo.TotalBlocks())
}

func endpointMetrics(endpoint fwkscheduling.Endpoint) (*fwkdl.Metrics, bool) {
	if endpoint == nil {
		return nil, false
	}
	metrics := endpoint.GetMetrics()
	if metrics == nil {
		return nil, false
	}
	return metrics, true
}

func zeroMetrics(endpoint fwkscheduling.Endpoint) *fwkdl.Metrics {
	if metrics, ok := endpointMetrics(endpoint); ok {
		return metrics
	}
	return fwkdl.NewMetrics()
}

func normalizePercent(value float64) float64 {
	if value <= 0 {
		return 0
	}
	if value >= 100 {
		return 1
	}
	return value / 100.0
}
