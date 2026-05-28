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

package prediction

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"strings"
	"sync"
	"time"

	"github.com/go-logr/logr"
	"sigs.k8s.io/controller-runtime/pkg/log"
	logutil "sigs.k8s.io/gateway-api-inference-extension/pkg/common/observability/logging"
	fwkdl "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/datalayer"
	fwkplugin "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/plugin"
	fwkscheduling "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/scheduling"
	latencyattr "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/plugins/datalayer/attribute/latency"
	prefixattr "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/plugins/datalayer/attribute/prefix"

	"hermes-router/pkg/epp/internal/score"
	"hermes-router/pkg/epp/internal/utils"
)

const (
	PluginType            = "prediction-scorer"
	defaultTTFTWeight     = 0.6
	defaultTPOTWeight     = 0.4
	defaultKVWeight       = 1.0
	defaultQueueWeight    = 1.0
	defaultPrefixWeight   = 1.0
	defaultInflightWeight = 1.0
	maxMissingBadness     = 1.0
)

type pluginParameters struct {
	PredictorAddress string          `json:"predictorAddress,omitempty"`
	Timeout          *utils.Duration `json:"timeout,omitempty"`
	MaxBatchSize     int             `json:"maxBatchSize,omitempty"`
	TTFTWeight       *float64        `json:"ttftWeight,omitempty"`
	TPOTWeight       *float64        `json:"tpotWeight,omitempty"`
	KVWeight         *float64        `json:"kvWeight,omitempty"`
	QueueWeight      *float64        `json:"queueWeight,omitempty"`
	PrefixWeight     *float64        `json:"prefixWeight,omitempty"`
	InflightWeight   *float64        `json:"inflightWeight,omitempty"`
}

// PredictionScorerConfig configures prediction-mode and fallback-mode weights.
// InflightWeight only contributes on the fallback path; the predicted path
// already encodes load via the latency model.
type PredictionScorerConfig struct {
	PredictorAddress string
	Timeout          time.Duration
	MaxBatchSize     int
	PredictorClient  PredictorClient
	TTFTWeight       float64
	TPOTWeight       float64
	KVWeight         float64
	QueueWeight      float64
	PrefixWeight     float64
	InflightWeight   float64
}

// PredictionScorer ranks endpoints by predicted latency when available, otherwise by local snapshots.
type PredictionScorer struct {
	typedName      fwkplugin.TypedName
	client         PredictorClient
	timeout        time.Duration
	maxBatchSize   int
	ttftWeight     float64
	tpotWeight     float64
	kvWeight       float64
	queueWeight    float64
	prefixWeight   float64
	inflightWeight float64
	rng            *rand.Rand
	randMu         sync.Mutex
}

var _ fwkscheduling.Scorer = (*PredictionScorer)(nil)

// Factory constructs a scorer from user parameters.
func Factory(name string, raw json.RawMessage, handle fwkplugin.Handle) (fwkplugin.Plugin, error) {
	config, err := parseAndValidateParameters(raw)
	if err != nil {
		return nil, fmt.Errorf("prediction scorer %q: %w", name, err)
	}
	scorer, err := newPredictionScorer(name, config)
	if err != nil {
		return nil, fmt.Errorf("prediction scorer %q: %w", name, err)
	}
	registerShutdownClose(handle, scorer.client)
	return scorer, nil
}

// NewPredictionScorer creates a scorer from already-resolved configuration.
func NewPredictionScorer(name string, config PredictionScorerConfig) *PredictionScorer {
	scorer, err := newPredictionScorer(name, config)
	if err != nil {
		panic(fmt.Sprintf("prediction scorer %q: %v", name, err))
	}
	return scorer
}

func newPredictionScorer(name string, config PredictionScorerConfig) (*PredictionScorer, error) {
	resolved := resolveConfig(config)
	if resolved.PredictorClient == nil && resolved.PredictorAddress != "" {
		client, err := NewGRPCPredictorClient(GRPCPredictorConfig{
			Address:        resolved.PredictorAddress,
			Timeout:        resolved.Timeout,
			MaxMessageSize: defaultMaxMessageSize,
		})
		if err != nil {
			return nil, err
		}
		resolved.PredictorClient = client
	}
	return &PredictionScorer{
		typedName:      fwkplugin.TypedName{Type: PluginType, Name: name},
		client:         resolved.PredictorClient,
		timeout:        resolved.Timeout,
		maxBatchSize:   resolved.MaxBatchSize,
		ttftWeight:     resolved.TTFTWeight,
		tpotWeight:     resolved.TPOTWeight,
		kvWeight:       resolved.KVWeight,
		queueWeight:    resolved.QueueWeight,
		prefixWeight:   resolved.PrefixWeight,
		inflightWeight: resolved.InflightWeight,
		rng:            rand.New(rand.NewSource(time.Now().UnixNano())),
	}, nil
}

func (s *PredictionScorer) TypedName() fwkplugin.TypedName {
	return s.typedName
}

func (s *PredictionScorer) Category() fwkscheduling.ScorerCategory {
	return fwkscheduling.Balance
}

func (s *PredictionScorer) Score(
	ctx context.Context,
	state *fwkscheduling.CycleState,
	request *fwkscheduling.LLMRequest,
	pods []fwkscheduling.Endpoint,
) map[fwkscheduling.Endpoint]float64 {
	_ = state
	logger := log.FromContext(nonNilContext(ctx)).WithName("PredictionScorer.Score")
	s.dispatchPredictions(ctx, request, pods)
	scores := make(map[fwkscheduling.Endpoint]float64, len(pods))
	aggregatePods := aggregateEndpoints(pods)
	aggregateMaxQueue := maxWaitingQueue(aggregatePods)
	aggregateMaxInflight := score.MaxInflightTokens(aggregatePods)
	missingAggregatePredictions := countMissingAggregatePredictions(aggregatePods)
	aggregateUsePredictions := missingAggregatePredictions == 0
	if missingAggregatePredictions > 0 {
		logger.V(logutil.DEFAULT).Info(
			"Prediction scorer fell back to snapshot scoring because some aggregate endpoints are missing valid predictions",
			"aggregateEndpoints", len(aggregatePods),
			"missingPredictions", missingAggregatePredictions,
		)
	}

	for _, endpoint := range pods {
		if info, ok := utils.GetDirect(endpoint); ok {
			groupScore, updated := s.scoreGroup(logger, info)
			utils.SetOwned(endpoint, updated)
			if endpoint != nil {
				scores[endpoint] = groupScore
			}
			continue
		}
		if !aggregateUsePredictions && !hasMetrics(endpoint) {
			logger.V(logutil.DEFAULT).Info(
				"Prediction scorer used zero-value metrics because endpoint metrics are missing",
				"endpoint", endpointLogValue(endpoint),
			)
		}
		scores[endpoint] = s.scoreAggregate(endpoint, aggregateMaxQueue, aggregateMaxInflight, aggregateUsePredictions)
	}
	return scores
}

func (s *PredictionScorer) scoreGroup(logger logr.Logger, info *utils.PDGroupInfo) (float64, *utils.PDGroupInfo) {
	updated := utils.Clone(info)
	if err := utils.Validate(updated); err != nil {
		logger.V(logutil.DEFAULT).Info(
			"Prediction scorer failed open for PD group because group metadata is invalid",
			"groupID", groupIDLogValue(updated),
			"error", err.Error(),
		)
		return 0, updated
	}
	groupID := groupIDLogValue(updated)
	inspection := utils.InspectPDGroupMembers(
		updated,
		func(endpoint fwkscheduling.Endpoint) bool {
			_, ok := ttftPrediction(endpoint)
			return ok
		},
		func(endpoint fwkscheduling.Endpoint) bool {
			_, ok := tpotPrediction(endpoint)
			return ok
		},
		hasMetrics,
	)
	if inspection.PredictionsAvailable() {
		return s.scorePredictedGroup(updated)
	}
	if inspection.HasMissingPredictions() {
		logger.V(logutil.DEFAULT).Info(
			"Prediction scorer fell back to snapshot scoring because PD group members are missing valid predictions",
			"groupID", groupID,
			"missingPrefillPredictions", inspection.MissingPrefillPredictions,
			"missingDecodePredictions", inspection.MissingDecodePredictions,
		)
	}
	if inspection.HasMissingMetrics() {
		logger.V(logutil.DEFAULT).Info(
			"Prediction scorer used zero-value metrics for PD group members because metrics are missing",
			"groupID", groupID,
			"missingPrefillMetrics", inspection.MissingPrefillMetrics,
			"missingDecodeMetrics", inspection.MissingDecodeMetrics,
		)
	}
	return s.scoreFallbackGroup(updated)
}

func (s *PredictionScorer) scorePredictedGroup(info *utils.PDGroupInfo) (float64, *utils.PDGroupInfo) {
	bestPrefill, bestPrefillBadness := s.bestByPredictedTTFT(info.PrefillPods)
	bestDecode, bestDecodeBadness := s.bestByPredictedTPOT(info.DecodePods)
	if bestPrefill == nil || bestDecode == nil {
		return s.scoreFallbackGroup(info)
	}
	info.SelectedPrefillPod = bestPrefill
	info.SelectedDecodePod = bestDecode

	groupBadness, _ := score.WeightedBadness([]score.Signal{
		{Name: "ttft", Weight: s.ttftWeight, Badness: bestPrefillBadness},
		{Name: "tpot", Weight: s.tpotWeight, Badness: bestDecodeBadness},
	})
	return score.ScoreFromBadness(groupBadness), info
}

func (s *PredictionScorer) scoreFallbackGroup(info *utils.PDGroupInfo) (float64, *utils.PDGroupInfo) {
	maxPrefillQueue := maxWaitingQueueFromScored(info.PrefillPods)
	maxPrefillInflight := score.MaxInflightTokensFromScored(info.PrefillPods)
	bestPrefill, bestPrefillBadness := s.bestPrefillFallback(info.PrefillPods, maxPrefillQueue, maxPrefillInflight)
	info.SelectedPrefillPod = bestPrefill

	maxDecodeQueue := maxWaitingQueueFromScored(info.DecodePods)
	maxDecodeInflight := score.MaxInflightTokensFromScored(info.DecodePods)
	bestDecode, bestDecodeBadness := s.bestDecodeFallback(info.DecodePods, maxDecodeQueue, maxDecodeInflight)
	info.SelectedDecodePod = bestDecode

	groupBadness, _ := score.WeightedBadness([]score.Signal{
		{Name: "prefill", Weight: s.ttftWeight, Badness: bestPrefillBadness},
		{Name: "decode", Weight: s.tpotWeight, Badness: bestDecodeBadness},
	})
	return score.ScoreFromBadness(groupBadness), info
}

func (s *PredictionScorer) bestPrefillFallback(pods []fwkscheduling.ScoredEndpoint, maxQueue int, maxInflight float64) (*fwkscheduling.ScoredEndpoint, float64) {
	bestIndices := make([]int, 0, 1)
	bestBadness := 0.0
	for i := range pods {
		badness := s.prefillBadness(pods[i].Endpoint, maxQueue, maxInflight)
		pods[i].Score = score.ScoreFromBadness(badness)
		switch {
		case len(bestIndices) == 0 || badness < bestBadness:
			bestIndices = []int{i}
			bestBadness = badness
		case badness == bestBadness:
			bestIndices = append(bestIndices, i)
		}
	}
	if len(bestIndices) == 0 {
		return nil, maxMissingBadness
	}
	selected := pods[utils.PickTiedIndex(bestIndices, s.nextRandIntn)]
	return &selected, bestBadness
}

func (s *PredictionScorer) bestDecodeFallback(pods []fwkscheduling.ScoredEndpoint, maxQueue int, maxInflight float64) (*fwkscheduling.ScoredEndpoint, float64) {
	bestIndices := make([]int, 0, 1)
	bestBadness := 0.0
	for i := range pods {
		badness := s.decodeBadness(pods[i].Endpoint, maxQueue, maxInflight)
		pods[i].Score = score.ScoreFromBadness(badness)
		switch {
		case len(bestIndices) == 0 || badness < bestBadness:
			bestIndices = []int{i}
			bestBadness = badness
		case badness == bestBadness:
			bestIndices = append(bestIndices, i)
		}
	}
	if len(bestIndices) == 0 {
		return nil, maxMissingBadness
	}
	selected := pods[utils.PickTiedIndex(bestIndices, s.nextRandIntn)]
	return &selected, bestBadness
}

func (s *PredictionScorer) nextRandIntn(count int) int {
	if count <= 1 {
		return 0
	}
	s.randMu.Lock()
	defer s.randMu.Unlock()
	if s.rng == nil {
		s.rng = rand.New(rand.NewSource(time.Now().UnixNano()))
	}
	return s.rng.Intn(count)
}

func (s *PredictionScorer) prefillBadness(endpoint fwkscheduling.Endpoint, maxQueue int, maxInflight float64) float64 {
	metrics := zeroMetrics(endpoint)
	badness, _ := score.WeightedBadness([]score.Signal{
		{Name: "kv-cache-usage", Weight: s.kvWeight, Badness: metrics.KVCacheUsagePercent / 100.0},
		{Name: "waiting-queue", Weight: s.queueWeight, Badness: relativeValue(metrics.WaitingQueueSize, maxQueue)},
		{Name: "prefix-cache-miss", Weight: s.prefixWeight, Badness: 1 - prefixCacheScoreFromEndpoint(endpoint)},
		{Name: "inflight", Weight: s.inflightWeight, Badness: score.RelativeFloat(score.InflightTokens(endpoint), maxInflight)},
	})
	return badness
}

func (s *PredictionScorer) decodeBadness(endpoint fwkscheduling.Endpoint, maxQueue int, maxInflight float64) float64 {
	metrics := zeroMetrics(endpoint)
	badness, _ := score.WeightedBadness([]score.Signal{
		{Name: "kv-cache-usage", Weight: s.kvWeight, Badness: metrics.KVCacheUsagePercent / 100.0},
		{Name: "waiting-queue", Weight: s.queueWeight, Badness: relativeValue(metrics.WaitingQueueSize, maxQueue)},
		{Name: "inflight", Weight: s.inflightWeight, Badness: score.RelativeFloat(score.InflightTokens(endpoint), maxInflight)},
	})
	return badness
}

func (s *PredictionScorer) scoreAggregate(
	endpoint fwkscheduling.Endpoint,
	maxQueue int,
	maxInflight float64,
	usePredictions bool,
) float64 {
	if usePredictions {
		prediction, _ := aggregatePrediction(endpoint)
		badness, _ := score.WeightedBadness([]score.Signal{
			{Name: "ttft", Weight: s.ttftWeight, Badness: score.LatencyBadnessFromMillis(prediction.TTFT())},
			{Name: "tpot", Weight: s.tpotWeight, Badness: score.LatencyBadnessFromMillis(prediction.TPOT())},
		})
		return score.ScoreFromBadness(badness)
	}
	metrics := zeroMetrics(endpoint)
	badness, _ := score.WeightedBadness([]score.Signal{
		{Name: "kv-cache-usage", Weight: s.kvWeight, Badness: metrics.KVCacheUsagePercent / 100.0},
		{Name: "waiting-queue", Weight: s.queueWeight, Badness: relativeValue(metrics.WaitingQueueSize, maxQueue)},
		{Name: "prefix-cache-miss", Weight: s.prefixWeight, Badness: 1 - prefixCacheScoreFromEndpoint(endpoint)},
		{Name: "inflight", Weight: s.inflightWeight, Badness: score.RelativeFloat(score.InflightTokens(endpoint), maxInflight)},
	})
	return score.ScoreFromBadness(badness)
}

func aggregateEndpoints(pods []fwkscheduling.Endpoint) []fwkscheduling.Endpoint {
	aggregate := make([]fwkscheduling.Endpoint, 0, len(pods))
	for _, endpoint := range pods {
		if _, ok := utils.GetDirect(endpoint); ok {
			continue
		}
		aggregate = append(aggregate, endpoint)
	}
	return aggregate
}

func countMissingAggregatePredictions(pods []fwkscheduling.Endpoint) int {
	missing := 0
	for _, endpoint := range pods {
		if _, ok := aggregatePrediction(endpoint); !ok {
			missing++
		}
	}
	return missing
}

// bestByPredictedTTFT picks the prefill pod whose predicted TTFT yields the
// lowest saturating badness. Skips pods missing a TTFT prediction. Per-pod
// Score is set to the linear-flipped badness so downstream readers see "higher
// is better" semantics. The absolute saturating mapping (latency/(latency+1s))
// keeps single-pod groups comparable to multi-pod groups without depending on
// pool composition.
func (s *PredictionScorer) bestByPredictedTTFT(pods []fwkscheduling.ScoredEndpoint) (*fwkscheduling.ScoredEndpoint, float64) {
	bestIndices := make([]int, 0, 1)
	bestBadness := 0.0
	for i := range pods {
		ttft, ok := ttftPrediction(pods[i].Endpoint)
		if !ok {
			continue
		}
		badness := score.LatencyBadnessFromMillis(ttft)
		pods[i].Score = score.ScoreFromBadness(badness)
		switch {
		case len(bestIndices) == 0 || badness < bestBadness:
			bestIndices = []int{i}
			bestBadness = badness
		case badness == bestBadness:
			bestIndices = append(bestIndices, i)
		}
	}
	if len(bestIndices) == 0 {
		return nil, 0
	}
	selected := pods[utils.PickTiedIndex(bestIndices, s.nextRandIntn)]
	return &selected, bestBadness
}

// bestByPredictedTPOT is the decode-pool counterpart to bestByPredictedTTFT.
func (s *PredictionScorer) bestByPredictedTPOT(pods []fwkscheduling.ScoredEndpoint) (*fwkscheduling.ScoredEndpoint, float64) {
	bestIndices := make([]int, 0, 1)
	bestBadness := 0.0
	for i := range pods {
		tpot, ok := tpotPrediction(pods[i].Endpoint)
		if !ok {
			continue
		}
		badness := score.LatencyBadnessFromMillis(tpot)
		pods[i].Score = score.ScoreFromBadness(badness)
		switch {
		case len(bestIndices) == 0 || badness < bestBadness:
			bestIndices = []int{i}
			bestBadness = badness
		case badness == bestBadness:
			bestIndices = append(bestIndices, i)
		}
	}
	if len(bestIndices) == 0 {
		return nil, 0
	}
	selected := pods[utils.PickTiedIndex(bestIndices, s.nextRandIntn)]
	return &selected, bestBadness
}

func aggregatePrediction(endpoint fwkscheduling.Endpoint) (*latencyattr.LatencyPredictionInfo, bool) {
	if endpoint == nil {
		return nil, false
	}
	value, ok := endpoint.Get(latencyattr.LatencyPredictionInfoKey)
	if !ok {
		return nil, false
	}
	prediction, ok := value.(*latencyattr.LatencyPredictionInfo)
	if !ok || prediction == nil || !prediction.TTFTValid() || !prediction.TPOTValid() {
		return nil, false
	}
	return prediction, true
}

func ttftPrediction(endpoint fwkscheduling.Endpoint) (float64, bool) {
	prediction, ok := predictionInfo(endpoint)
	if !ok || !prediction.TTFTValid() {
		return 0, false
	}
	return prediction.TTFT(), true
}

func tpotPrediction(endpoint fwkscheduling.Endpoint) (float64, bool) {
	prediction, ok := predictionInfo(endpoint)
	if !ok || !prediction.TPOTValid() {
		return 0, false
	}
	return prediction.TPOT(), true
}

func predictionInfo(endpoint fwkscheduling.Endpoint) (*latencyattr.LatencyPredictionInfo, bool) {
	if endpoint == nil {
		return nil, false
	}
	value, ok := endpoint.Get(latencyattr.LatencyPredictionInfoKey)
	if !ok {
		return nil, false
	}
	prediction, ok := value.(*latencyattr.LatencyPredictionInfo)
	if !ok || prediction == nil {
		return nil, false
	}
	return prediction, true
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

func hasMetrics(endpoint fwkscheduling.Endpoint) bool {
	_, ok := endpointMetrics(endpoint)
	return ok
}

func maxWaitingQueue(pods []fwkscheduling.Endpoint) int {
	maxQueue := 0
	for _, endpoint := range pods {
		metrics := endpoint.GetMetrics()
		if metrics != nil && metrics.WaitingQueueSize > maxQueue {
			maxQueue = metrics.WaitingQueueSize
		}
	}
	return maxQueue
}

func maxWaitingQueueFromScored(pods []fwkscheduling.ScoredEndpoint) int {
	maxQueue := 0
	for _, pod := range pods {
		metrics := zeroMetrics(pod.Endpoint)
		if metrics.WaitingQueueSize > maxQueue {
			maxQueue = metrics.WaitingQueueSize
		}
	}
	return maxQueue
}

func groupIDLogValue(info *utils.PDGroupInfo) string {
	if info == nil || strings.TrimSpace(info.GroupID) == "" {
		return "<unknown>"
	}
	return info.GroupID
}

func endpointLogValue(endpoint fwkscheduling.Endpoint) string {
	if endpoint == nil {
		return "<nil>"
	}
	metadata := endpoint.GetMetadata()
	if metadata == nil {
		return endpoint.String()
	}
	if metadata.PodName != "" {
		return metadata.PodName
	}
	if metadata.NamespacedName.Name != "" {
		return metadata.NamespacedName.String()
	}
	if metadata.Address != "" {
		return metadata.Address
	}
	return endpoint.String()
}

func relativeValue(value, max int) float64 {
	if max <= 0 {
		return 0
	}
	return float64(value) / float64(max)
}

func parseAndValidateParameters(raw json.RawMessage) (PredictionScorerConfig, error) {
	params := pluginParameters{}
	if len(raw) > 0 {
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&params); err != nil {
			return PredictionScorerConfig{}, fmt.Errorf("invalid parameters: %w", err)
		}
	}
	config := resolveConfig(PredictionScorerConfig{})
	config.PredictorAddress = strings.TrimSpace(params.PredictorAddress)
	if params.Timeout != nil {
		if params.Timeout.Std() <= 0 {
			return PredictionScorerConfig{}, fmt.Errorf("timeout must be greater than 0")
		}
		config.Timeout = params.Timeout.Std()
	}
	if params.MaxBatchSize < 0 {
		return PredictionScorerConfig{}, fmt.Errorf("maxBatchSize must be greater than or equal to 0")
	}
	if params.MaxBatchSize > 0 {
		config.MaxBatchSize = params.MaxBatchSize
	}
	if params.TTFTWeight != nil {
		config.TTFTWeight = *params.TTFTWeight
	}
	if params.TPOTWeight != nil {
		config.TPOTWeight = *params.TPOTWeight
	}
	if params.KVWeight != nil {
		config.KVWeight = *params.KVWeight
	}
	if params.QueueWeight != nil {
		config.QueueWeight = *params.QueueWeight
	}
	if params.PrefixWeight != nil {
		config.PrefixWeight = *params.PrefixWeight
	}
	if params.InflightWeight != nil {
		config.InflightWeight = *params.InflightWeight
	}
	if config.PredictorAddress != "" && !strings.HasPrefix(config.PredictorAddress, "unix://") {
		return PredictionScorerConfig{}, fmt.Errorf("predictorAddress must use unix://")
	}
	if config.TTFTWeight < 0 || config.TPOTWeight < 0 || config.KVWeight < 0 || config.QueueWeight < 0 || config.PrefixWeight < 0 || config.InflightWeight < 0 {
		return PredictionScorerConfig{}, fmt.Errorf("weights must be greater than or equal to 0")
	}
	if config.TTFTWeight+config.TPOTWeight <= 0 {
		return PredictionScorerConfig{}, fmt.Errorf("ttftWeight and tpotWeight must sum to greater than 0")
	}
	if fallbackBadnessSum(config) <= 0 {
		return PredictionScorerConfig{}, fmt.Errorf("kvWeight, queueWeight, prefixWeight, and inflightWeight must sum to greater than 0")
	}
	return config, nil
}

func resolveConfig(config PredictionScorerConfig) PredictionScorerConfig {
	resolved := config
	if resolved.Timeout <= 0 {
		resolved.Timeout = defaultTimeout
	}
	if resolved.MaxBatchSize <= 0 {
		resolved.MaxBatchSize = defaultMaxBatchSize
	}
	if resolved.TTFTWeight+resolved.TPOTWeight <= 0 {
		resolved.TTFTWeight = defaultTTFTWeight
		resolved.TPOTWeight = defaultTPOTWeight
	}
	if fallbackBadnessSum(resolved) <= 0 {
		resolved.KVWeight = defaultKVWeight
		resolved.QueueWeight = defaultQueueWeight
		resolved.PrefixWeight = defaultPrefixWeight
		resolved.InflightWeight = defaultInflightWeight
	}
	return resolved
}

func fallbackBadnessSum(config PredictionScorerConfig) float64 {
	return config.KVWeight + config.QueueWeight + config.PrefixWeight + config.InflightWeight
}

func prefixCacheScoreFromEndpoint(endpoint fwkscheduling.Endpoint) float64 {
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

type closeablePredictorClient interface {
	Close() error
}

func registerShutdownClose(handle fwkplugin.Handle, client PredictorClient) {
	closer, ok := client.(closeablePredictorClient)
	if !ok || closer == nil || handle == nil {
		return
	}
	ctx := handle.Context()
	if ctx == nil {
		return
	}
	go func() {
		<-ctx.Done()
		_ = closer.Close()
	}()
}
