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

package pdkvaware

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
	PluginType         = "pd-kvcache-aware-scorer"
	defaultWeight      = 1.0
	defaultGroupWeight = 0.5
)

type pluginParameters struct {
	PrefillKVWeight       *float64 `json:"prefillKVWeight,omitempty"`
	PrefillPrefixWeight   *float64 `json:"prefillPrefixWeight,omitempty"`
	PrefillQueueWeight    *float64 `json:"prefillQueueWeight,omitempty"`
	PrefillInflightWeight *float64 `json:"prefillInflightWeight,omitempty"`
	DecodeRunningWeight   *float64 `json:"decodeRunningWeight,omitempty"`
	DecodeKVWeight        *float64 `json:"decodeKVWeight,omitempty"`
	DecodeQueueWeight     *float64 `json:"decodeQueueWeight,omitempty"`
	DecodeInflightWeight  *float64 `json:"decodeInflightWeight,omitempty"`
	PrefillScoreWeight    *float64 `json:"prefillScoreWeight,omitempty"`
	DecodeScoreWeight     *float64 `json:"decodeScoreWeight,omitempty"`
}

type Config struct {
	PrefillKVWeight       float64
	PrefillPrefixWeight   float64
	PrefillQueueWeight    float64
	PrefillInflightWeight float64
	DecodeRunningWeight   float64
	DecodeKVWeight        float64
	DecodeQueueWeight     float64
	DecodeInflightWeight  float64
	PrefillScoreWeight    float64
	DecodeScoreWeight     float64
}

type PDKVCacheAwareScorer struct {
	typedName fwkplugin.TypedName
	config    Config
	rng       *rand.Rand
	randMu    sync.Mutex
}

var _ fwkscheduling.Scorer = (*PDKVCacheAwareScorer)(nil)

func Factory(name string, raw json.RawMessage, _ fwkplugin.Handle) (fwkplugin.Plugin, error) {
	config, err := parseAndValidateParameters(raw)
	if err != nil {
		return nil, fmt.Errorf("pd kv-aware scorer %q: %w", name, err)
	}
	return New(name, config), nil
}

func New(name string, config Config) *PDKVCacheAwareScorer {
	return &PDKVCacheAwareScorer{
		typedName: fwkplugin.TypedName{Type: PluginType, Name: name},
		config:    resolveConfig(config),
		rng:       rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

func (s *PDKVCacheAwareScorer) TypedName() fwkplugin.TypedName {
	return s.typedName
}

func (s *PDKVCacheAwareScorer) Category() fwkscheduling.ScorerCategory {
	return fwkscheduling.Balance
}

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
		groupScore, updated, ok := score.ScorePDGroup(info, s.prefillWeights(), s.decodeWeights(), s.groupWeights(), s.nextRandIntn)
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
		KVWeight:       s.config.PrefillKVWeight,
		PrefixWeight:   s.config.PrefillPrefixWeight,
		QueueWeight:    s.config.PrefillQueueWeight,
		InflightWeight: s.config.PrefillInflightWeight,
	}
}

func (s *PDKVCacheAwareScorer) decodeWeights() score.DecodeWeights {
	return score.DecodeWeights{
		RunningWeight:  s.config.DecodeRunningWeight,
		KVWeight:       s.config.DecodeKVWeight,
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
	if len(raw) > 0 {
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&params); err != nil {
			return Config{}, fmt.Errorf("invalid parameters: %w", err)
		}
	}
	config := resolveConfig(Config{})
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
		return Config{}, fmt.Errorf("weights must be non-negative and subgroup sums must be greater than 0")
	}
	return config, nil
}

func resolveConfig(config Config) Config {
	resolved := config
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

func prefillBadnessSum(config Config) float64 {
	return config.PrefillKVWeight + config.PrefillPrefixWeight + config.PrefillQueueWeight + config.PrefillInflightWeight
}

func decodeBadnessSum(config Config) float64 {
	return config.DecodeRunningWeight + config.DecodeKVWeight + config.DecodeQueueWeight + config.DecodeInflightWeight
}

func validWeights(config Config) bool {
	if config.PrefillKVWeight < 0 || config.PrefillPrefixWeight < 0 || config.PrefillQueueWeight < 0 || config.PrefillInflightWeight < 0 ||
		config.DecodeRunningWeight < 0 || config.DecodeKVWeight < 0 || config.DecodeQueueWeight < 0 || config.DecodeInflightWeight < 0 ||
		config.PrefillScoreWeight < 0 || config.DecodeScoreWeight < 0 {
		return false
	}
	return prefillBadnessSum(config) > 0 &&
		decodeBadnessSum(config) > 0 &&
		config.PrefillScoreWeight+config.DecodeScoreWeight > 0
}
