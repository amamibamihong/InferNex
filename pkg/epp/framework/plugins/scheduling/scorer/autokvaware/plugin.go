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

package autokvaware

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"sync"
	"time"

	fwkplugin "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/plugin"
	fwkscheduling "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/scheduling"

	"hermes-router/pkg/epp/internal/score"
	"hermes-router/pkg/epp/internal/utils"
)

const (
	PluginType                     = "auto-kvcache-aware-scorer"
	defaultKVCacheNotHitRateWeight = 1.0
	defaultXPUCacheUsageWeight     = 1.0
	defaultWaitingRequestWeight    = 1.0
	defaultInflightWeight          = 1.0
	defaultWeight                  = 1.0
	defaultGroupWeight             = 0.5
)

type pluginParameters struct {
	KVCacheNotHitRateWeight       *float64 `json:"kvCacheNotHitRateWeight,omitempty"`
	LegacyKVCacheHitNotRateWeight *float64 `json:"kvCacheHitNotRateWeight,omitempty"`
	XPUCacheUsageWeight           *float64 `json:"xpuCacheUsageWeight,omitempty"`
	WaitingRequestWeight          *float64 `json:"waitingRequestWeight,omitempty"`
	InflightWeight                *float64 `json:"inflightWeight,omitempty"`
	PrefillKVWeight               *float64 `json:"prefillKVWeight,omitempty"`
	PrefillPrefixWeight           *float64 `json:"prefillPrefixWeight,omitempty"`
	PrefillQueueWeight            *float64 `json:"prefillQueueWeight,omitempty"`
	PrefillInflightWeight         *float64 `json:"prefillInflightWeight,omitempty"`
	DecodeRunningWeight           *float64 `json:"decodeRunningWeight,omitempty"`
	DecodeKVWeight                *float64 `json:"decodeKVWeight,omitempty"`
	DecodeQueueWeight             *float64 `json:"decodeQueueWeight,omitempty"`
	DecodeInflightWeight          *float64 `json:"decodeInflightWeight,omitempty"`
	PrefillScoreWeight            *float64 `json:"prefillScoreWeight,omitempty"`
	DecodeScoreWeight             *float64 `json:"decodeScoreWeight,omitempty"`

	DeprecatedPrefillWaitingRequestWeight *float64 `json:"prefillWaitingRequestWeight,omitempty"`
	DeprecatedDecodeWaitingRequestWeight  *float64 `json:"decodeWaitingRequestWeight,omitempty"`
	DeprecatedPrefillPodScoreWeight       *float64 `json:"prefillPodScoreWeight,omitempty"`
	DeprecatedDecodePodScoreWeight        *float64 `json:"decodePodScoreWeight,omitempty"`
	DeprecatedKVCacheManagerTimeout       *float64 `json:"kvCacheManagerTimeout,omitempty"`
	DeprecatedKVCacheManagerIP            string   `json:"kvCacheManagerIP,omitempty"`
	DeprecatedKVCacheManagerPath          string   `json:"kvCacheManagerPath,omitempty"`
	DeprecatedKVCacheManagerPort          int      `json:"kvCacheManagerPort,omitempty"`
}

type Config struct {
	KVCacheNotHitRateWeight float64
	XPUCacheUsageWeight     float64
	WaitingRequestWeight    float64
	InflightWeight          float64
	PrefillKVWeight         float64
	PrefillPrefixWeight     float64
	PrefillQueueWeight      float64
	PrefillInflightWeight   float64
	DecodeRunningWeight     float64
	DecodeKVWeight          float64
	DecodeQueueWeight       float64
	DecodeInflightWeight    float64
	PrefillScoreWeight      float64
	DecodeScoreWeight       float64
}

type AutoKVCacheAwareScorer struct {
	typedName fwkplugin.TypedName
	config    Config
	rng       *rand.Rand
	randMu    sync.Mutex
}

var _ fwkscheduling.Scorer = (*AutoKVCacheAwareScorer)(nil)

func Factory(name string, raw json.RawMessage, _ fwkplugin.Handle) (fwkplugin.Plugin, error) {
	config, err := parseAndValidateParameters(raw)
	if err != nil {
		return nil, fmt.Errorf("auto kv-aware scorer %q: %w", name, err)
	}
	return New(name, config), nil
}

func New(name string, config Config) *AutoKVCacheAwareScorer {
	return &AutoKVCacheAwareScorer{
		typedName: fwkplugin.TypedName{Type: PluginType, Name: name},
		config:    resolveConfig(config),
		rng:       rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

func (s *AutoKVCacheAwareScorer) TypedName() fwkplugin.TypedName {
	return s.typedName
}

func (s *AutoKVCacheAwareScorer) Category() fwkscheduling.ScorerCategory {
	return fwkscheduling.Balance
}

func (s *AutoKVCacheAwareScorer) Score(
	ctx context.Context,
	state *fwkscheduling.CycleState,
	request *fwkscheduling.LLMRequest,
	pods []fwkscheduling.Endpoint,
) map[fwkscheduling.Endpoint]float64 {
	_ = ctx
	_ = state
	_ = request
	scores := make(map[fwkscheduling.Endpoint]float64, len(pods))
	aggregatePods := aggregateEndpoints(pods)
	maxAggregateQueue := score.MaxWaitingQueue(aggregatePods)
	maxAggregateInflight := score.MaxInflightTokens(aggregatePods)

	for _, endpoint := range pods {
		if info, ok := utils.GetDirect(endpoint); ok {
			groupScore, updated, ok := score.ScorePDGroup(info, s.prefillWeights(), s.decodeWeights(), s.groupWeights(), s.nextRandIntn)
			if !ok {
				continue
			}
			utils.SetOwned(endpoint, updated)
			if endpoint != nil {
				scores[endpoint] = groupScore
			}
			continue
		}
		if endpoint == nil {
			continue
		}
		scores[endpoint] = score.ScoreAggregate(endpoint, maxAggregateQueue, maxAggregateInflight, s.aggregateWeights())
	}

	return scores
}

func (s *AutoKVCacheAwareScorer) nextRandIntn(count int) int {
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

func (s *AutoKVCacheAwareScorer) aggregateWeights() score.AggregateWeights {
	return score.AggregateWeights{
		KVCacheNotHitRateWeight: s.config.KVCacheNotHitRateWeight,
		XPUCacheUsageWeight:     s.config.XPUCacheUsageWeight,
		WaitingRequestWeight:    s.config.WaitingRequestWeight,
		InflightWeight:          s.config.InflightWeight,
	}
}

func (s *AutoKVCacheAwareScorer) prefillWeights() score.PrefillWeights {
	return score.PrefillWeights{
		KVWeight:       s.config.PrefillKVWeight,
		PrefixWeight:   s.config.PrefillPrefixWeight,
		QueueWeight:    s.config.PrefillQueueWeight,
		InflightWeight: s.config.PrefillInflightWeight,
	}
}

func (s *AutoKVCacheAwareScorer) decodeWeights() score.DecodeWeights {
	return score.DecodeWeights{
		RunningWeight:  s.config.DecodeRunningWeight,
		KVWeight:       s.config.DecodeKVWeight,
		QueueWeight:    s.config.DecodeQueueWeight,
		InflightWeight: s.config.DecodeInflightWeight,
	}
}

func (s *AutoKVCacheAwareScorer) groupWeights() score.GroupWeights {
	return score.GroupWeights{
		PrefillScoreWeight: s.config.PrefillScoreWeight,
		DecodeScoreWeight:  s.config.DecodeScoreWeight,
	}
}

func parseAndValidateParameters(raw json.RawMessage) (Config, error) {
	params := pluginParameters{}
	if len(raw) > 0 {
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&params); err != nil {
			return Config{}, fmt.Errorf("invalid parameters: %w", err)
		}
	}
	config := resolveConfig(Config{})
	if params.KVCacheNotHitRateWeight != nil {
		config.KVCacheNotHitRateWeight = *params.KVCacheNotHitRateWeight
	} else if params.LegacyKVCacheHitNotRateWeight != nil {
		config.KVCacheNotHitRateWeight = *params.LegacyKVCacheHitNotRateWeight
	}
	if params.XPUCacheUsageWeight != nil {
		config.XPUCacheUsageWeight = *params.XPUCacheUsageWeight
	}
	if params.WaitingRequestWeight != nil {
		config.WaitingRequestWeight = *params.WaitingRequestWeight
	}
	if params.InflightWeight != nil {
		config.InflightWeight = *params.InflightWeight
	}
	if params.PrefillKVWeight != nil {
		config.PrefillKVWeight = *params.PrefillKVWeight
	}
	if params.PrefillPrefixWeight != nil {
		config.PrefillPrefixWeight = *params.PrefillPrefixWeight
	}
	if params.PrefillQueueWeight != nil {
		config.PrefillQueueWeight = *params.PrefillQueueWeight
	}
	if params.PrefillInflightWeight != nil {
		config.PrefillInflightWeight = *params.PrefillInflightWeight
	}
	if params.DecodeRunningWeight != nil {
		config.DecodeRunningWeight = *params.DecodeRunningWeight
	}
	if params.DecodeKVWeight != nil {
		config.DecodeKVWeight = *params.DecodeKVWeight
	}
	if params.DecodeQueueWeight != nil {
		config.DecodeQueueWeight = *params.DecodeQueueWeight
	}
	if params.DecodeInflightWeight != nil {
		config.DecodeInflightWeight = *params.DecodeInflightWeight
	}
	if params.PrefillScoreWeight != nil {
		config.PrefillScoreWeight = *params.PrefillScoreWeight
	}
	if params.DecodeScoreWeight != nil {
		config.DecodeScoreWeight = *params.DecodeScoreWeight
	}
	if !validWeights(config) {
		return Config{}, fmt.Errorf("weights must be non-negative and each scoring path must have a positive total weight")
	}
	return config, nil
}

func resolveConfig(config Config) Config {
	resolved := config
	if aggregateBadnessSum(resolved) <= 0 {
		resolved.KVCacheNotHitRateWeight = defaultKVCacheNotHitRateWeight
		resolved.XPUCacheUsageWeight = defaultXPUCacheUsageWeight
		resolved.WaitingRequestWeight = defaultWaitingRequestWeight
		resolved.InflightWeight = defaultInflightWeight
	}
	if prefillBadnessSum(resolved) <= 0 {
		resolved.PrefillKVWeight = defaultWeight
		resolved.PrefillPrefixWeight = defaultWeight
		resolved.PrefillQueueWeight = defaultWeight
		resolved.PrefillInflightWeight = defaultWeight
	}
	if decodeBadnessSum(resolved) <= 0 {
		resolved.DecodeRunningWeight = defaultWeight
		resolved.DecodeKVWeight = defaultWeight
		resolved.DecodeQueueWeight = defaultWeight
		resolved.DecodeInflightWeight = defaultWeight
	}
	if resolved.PrefillScoreWeight+resolved.DecodeScoreWeight <= 0 {
		resolved.PrefillScoreWeight = defaultGroupWeight
		resolved.DecodeScoreWeight = defaultGroupWeight
	}
	return resolved
}

func aggregateBadnessSum(config Config) float64 {
	return config.KVCacheNotHitRateWeight + config.XPUCacheUsageWeight + config.WaitingRequestWeight + config.InflightWeight
}

func prefillBadnessSum(config Config) float64 {
	return config.PrefillKVWeight + config.PrefillPrefixWeight + config.PrefillQueueWeight + config.PrefillInflightWeight
}

func decodeBadnessSum(config Config) float64 {
	return config.DecodeRunningWeight + config.DecodeKVWeight + config.DecodeQueueWeight + config.DecodeInflightWeight
}

func validWeights(config Config) bool {
	if config.KVCacheNotHitRateWeight < 0 || config.XPUCacheUsageWeight < 0 || config.WaitingRequestWeight < 0 || config.InflightWeight < 0 ||
		config.PrefillKVWeight < 0 || config.PrefillPrefixWeight < 0 || config.PrefillQueueWeight < 0 || config.PrefillInflightWeight < 0 ||
		config.DecodeRunningWeight < 0 || config.DecodeKVWeight < 0 || config.DecodeQueueWeight < 0 || config.DecodeInflightWeight < 0 ||
		config.PrefillScoreWeight < 0 || config.DecodeScoreWeight < 0 {
		return false
	}
	return aggregateBadnessSum(config) > 0 &&
		prefillBadnessSum(config) > 0 &&
		decodeBadnessSum(config) > 0 &&
		config.PrefillScoreWeight+config.DecodeScoreWeight > 0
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
