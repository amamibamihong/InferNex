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

// Package pdkvaware provides the PD KV-cache-aware scorer plugin.
package pdkvaware

import (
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
	// PluginType is the registered plugin type identifier.
	PluginType         = "pd-kvcache-aware-scorer"
	defaultWeight      = 1.0
	defaultGroupWeight = 0.5
)

type pluginParameters struct {
	PrefillKVUsageWeight  *float64 `json:"prefillKVUsageWeight,omitempty"`
	LegacyPrefillKVWeight *float64 `json:"prefillKVWeight,omitempty"`
	PrefillPrefixWeight   *float64 `json:"prefillPrefixWeight,omitempty"`
	PrefillQueueWeight    *float64 `json:"prefillQueueWeight,omitempty"`
	PrefillInflightWeight *float64 `json:"prefillInflightWeight,omitempty"`
	DecodeRunningWeight   *float64 `json:"decodeRunningWeight,omitempty"`
	DecodeKVUsageWeight   *float64 `json:"decodeKVUsageWeight,omitempty"`
	LegacyDecodeKVWeight  *float64 `json:"decodeKVWeight,omitempty"`
	DecodeQueueWeight     *float64 `json:"decodeQueueWeight,omitempty"`
	DecodeInflightWeight  *float64 `json:"decodeInflightWeight,omitempty"`
	PrefillScoreWeight    *float64 `json:"prefillScoreWeight,omitempty"`
	DecodeScoreWeight     *float64 `json:"decodeScoreWeight,omitempty"`
}

// Config describes Config data used by Hermes Router.
type Config struct {
	// PrefillKVUsageWeight stores the PrefillKVUsageWeight value.
	PrefillKVUsageWeight float64
	// PrefillPrefixWeight stores the PrefillPrefixWeight value.
	PrefillPrefixWeight float64
	// PrefillQueueWeight stores the PrefillQueueWeight value.
	PrefillQueueWeight float64
	// PrefillInflightWeight stores the PrefillInflightWeight value.
	PrefillInflightWeight float64
	// DecodeRunningWeight stores the DecodeRunningWeight value.
	DecodeRunningWeight float64
	// DecodeKVUsageWeight stores the DecodeKVUsageWeight value.
	DecodeKVUsageWeight float64
	// DecodeQueueWeight stores the DecodeQueueWeight value.
	DecodeQueueWeight float64
	// DecodeInflightWeight stores the DecodeInflightWeight value.
	DecodeInflightWeight float64
	// PrefillScoreWeight stores the PrefillScoreWeight value.
	PrefillScoreWeight float64
	// DecodeScoreWeight stores the DecodeScoreWeight value.
	DecodeScoreWeight float64
}

// PDKVCacheAwareScorer describes PDKVCacheAwareScorer data used by Hermes Router.
type PDKVCacheAwareScorer struct {
	typedName fwkplugin.TypedName
	config    Config
	rng       *rand.Rand
	randMu    sync.Mutex
}

var _ fwkscheduling.Scorer = (*PDKVCacheAwareScorer)(nil)

// Factory constructs a plugin instance from raw parameters.
func Factory(name string, raw json.RawMessage, _ fwkplugin.Handle) (fwkplugin.Plugin, error) {
	config, err := parseAndValidateParameters(raw)
	if err != nil {
		return nil, fmt.Errorf("pd kv-aware scorer %q: %w", name, err)
	}
	return New(name, config), nil
}

// New constructs a plugin instance with validated configuration.
func New(name string, config Config) *PDKVCacheAwareScorer {
	return &PDKVCacheAwareScorer{
		typedName: fwkplugin.TypedName{Type: PluginType, Name: name},
		config:    resolveConfig(config),
		rng:       rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

// TypedName returns the framework plugin type and instance name.
func (s *PDKVCacheAwareScorer) TypedName() fwkplugin.TypedName {
	return s.typedName
}

// Category returns the scheduling scorer category.
func (s *PDKVCacheAwareScorer) Category() fwkscheduling.ScorerCategory {
	return fwkscheduling.Balance
}

// Score assigns scheduling scores to candidate endpoints.
func (s *PDKVCacheAwareScorer) Score(
	ctx context.Context,
	state *fwkscheduling.CycleState,
	request *fwkscheduling.LLMRequest,
	pods []fwkscheduling.Endpoint,
) map[fwkscheduling.Endpoint]float64 {
	_ = ctx
	_ = state
	_ = request
	scores := make(map[fwkscheduling.Endpoint]float64, len(pods))

	for _, endpoint := range pods {
		info, ok := utils.GetDirect(endpoint)
		if !ok {
			continue
		}
		groupScore, updated, ok := score.PDGroup(
			info,
			s.prefillWeights(),
			s.decodeWeights(),
			s.groupWeights(),
			s.nextRandIntn,
		)
		if !ok {
			continue
		}
		utils.SetOwned(endpoint, updated)
		if endpoint != nil {
			scores[endpoint] = groupScore
		}
	}
	return scores
}

func (s *PDKVCacheAwareScorer) nextRandIntn(count int) int {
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

func (s *PDKVCacheAwareScorer) prefillWeights() score.PrefillWeights {
	return score.PrefillWeights{
		KVWeight:       s.config.PrefillKVUsageWeight,
		PrefixWeight:   s.config.PrefillPrefixWeight,
		QueueWeight:    s.config.PrefillQueueWeight,
		InflightWeight: s.config.PrefillInflightWeight,
	}
}

func (s *PDKVCacheAwareScorer) decodeWeights() score.DecodeWeights {
	return score.DecodeWeights{
		RunningWeight:  s.config.DecodeRunningWeight,
		KVWeight:       s.config.DecodeKVUsageWeight,
		QueueWeight:    s.config.DecodeQueueWeight,
		InflightWeight: s.config.DecodeInflightWeight,
	}
}

func (s *PDKVCacheAwareScorer) groupWeights() score.GroupWeights {
	return score.GroupWeights{
		PrefillScoreWeight: s.config.PrefillScoreWeight,
		DecodeScoreWeight:  s.config.DecodeScoreWeight,
	}
}

func parseAndValidateParameters(raw json.RawMessage) (Config, error) {
	params := pluginParameters{}
	if err := utils.DecodePluginParameters(raw, &params); err != nil {
		return Config{}, err
	}
	config := Config{}
	hasPrefillWeights := false
	if params.PrefillKVUsageWeight != nil {
		config.PrefillKVUsageWeight = *params.PrefillKVUsageWeight
		hasPrefillWeights = true
	} else if params.LegacyPrefillKVWeight != nil {
		config.PrefillKVUsageWeight = *params.LegacyPrefillKVWeight
		hasPrefillWeights = true
	}
	if params.PrefillPrefixWeight != nil {
		config.PrefillPrefixWeight = *params.PrefillPrefixWeight
		hasPrefillWeights = true
	}
	if params.PrefillQueueWeight != nil {
		config.PrefillQueueWeight = *params.PrefillQueueWeight
		hasPrefillWeights = true
	}
	if params.PrefillInflightWeight != nil {
		config.PrefillInflightWeight = *params.PrefillInflightWeight
		hasPrefillWeights = true
	}
	hasDecodeWeights := false
	if params.DecodeRunningWeight != nil {
		config.DecodeRunningWeight = *params.DecodeRunningWeight
		hasDecodeWeights = true
	}
	if params.DecodeKVUsageWeight != nil {
		config.DecodeKVUsageWeight = *params.DecodeKVUsageWeight
		hasDecodeWeights = true
	} else if params.LegacyDecodeKVWeight != nil {
		config.DecodeKVUsageWeight = *params.LegacyDecodeKVWeight
		hasDecodeWeights = true
	}
	if params.DecodeQueueWeight != nil {
		config.DecodeQueueWeight = *params.DecodeQueueWeight
		hasDecodeWeights = true
	}
	if params.DecodeInflightWeight != nil {
		config.DecodeInflightWeight = *params.DecodeInflightWeight
		hasDecodeWeights = true
	}
	hasGroupWeights := false
	if params.PrefillScoreWeight != nil {
		config.PrefillScoreWeight = *params.PrefillScoreWeight
		hasGroupWeights = true
	}
	if params.DecodeScoreWeight != nil {
		config.DecodeScoreWeight = *params.DecodeScoreWeight
		hasGroupWeights = true
	}
	if !hasPrefillWeights {
		config.PrefillKVUsageWeight = defaultWeight
		config.PrefillPrefixWeight = defaultWeight
		config.PrefillQueueWeight = defaultWeight
		config.PrefillInflightWeight = defaultWeight
	}
	if !hasDecodeWeights {
		config.DecodeRunningWeight = defaultWeight
		config.DecodeKVUsageWeight = defaultWeight
		config.DecodeQueueWeight = defaultWeight
		config.DecodeInflightWeight = defaultWeight
	}
	if !hasGroupWeights {
		config.PrefillScoreWeight = defaultGroupWeight
		config.DecodeScoreWeight = defaultGroupWeight
	}
	if !validWeights(config) {
		return Config{}, fmt.Errorf("weights must be non-negative and subgroup sums must be greater than 0")
	}
	return config, nil
}

func resolveConfig(config Config) Config {
	resolved := config
	if prefillBadnessSum(resolved) <= 0 {
		resolved.PrefillKVUsageWeight = defaultWeight
		resolved.PrefillPrefixWeight = defaultWeight
		resolved.PrefillQueueWeight = defaultWeight
		resolved.PrefillInflightWeight = defaultWeight
	}
	if decodeBadnessSum(resolved) <= 0 {
		resolved.DecodeRunningWeight = defaultWeight
		resolved.DecodeKVUsageWeight = defaultWeight
		resolved.DecodeQueueWeight = defaultWeight
		resolved.DecodeInflightWeight = defaultWeight
	}
	if resolved.PrefillScoreWeight+resolved.DecodeScoreWeight <= 0 {
		resolved.PrefillScoreWeight = defaultGroupWeight
		resolved.DecodeScoreWeight = defaultGroupWeight
	}
	return resolved
}

func prefillBadnessSum(config Config) float64 {
	return config.PrefillKVUsageWeight + config.PrefillPrefixWeight + config.PrefillQueueWeight + config.PrefillInflightWeight
}

func decodeBadnessSum(config Config) float64 {
	return config.DecodeRunningWeight + config.DecodeKVUsageWeight + config.DecodeQueueWeight + config.DecodeInflightWeight
}

func validWeights(config Config) bool {
	if hasNegativeWeight(pdkvWeights(config)...) {
		return false
	}
	return prefillBadnessSum(config) > 0 &&
		decodeBadnessSum(config) > 0 &&
		config.PrefillScoreWeight+config.DecodeScoreWeight > 0
}

func pdkvWeights(config Config) []float64 {
	return []float64{
		config.PrefillKVUsageWeight,
		config.PrefillPrefixWeight,
		config.PrefillQueueWeight,
		config.PrefillInflightWeight,
		config.DecodeRunningWeight,
		config.DecodeKVUsageWeight,
		config.DecodeQueueWeight,
		config.DecodeInflightWeight,
		config.PrefillScoreWeight,
		config.DecodeScoreWeight,
	}
}

func hasNegativeWeight(weights ...float64) bool {
	for _, weight := range weights {
		if weight < 0 {
			return true
		}
	}
	return false
}
