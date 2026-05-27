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

// Package scorer provides scoring plugins for various routing strategies.
package scorer

import (
	"context"
	"encoding/json"
	"fmt"

	"sigs.k8s.io/controller-runtime/pkg/log"
	logutil "sigs.k8s.io/gateway-api-inference-extension/pkg/common/observability/logging"
	fwkplugin "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/plugin"
	fwkscheduling "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/scheduling"

	"hermes-router/pkg/epp/internal/endpointmeta"
	"hermes-router/pkg/epp/internal/kvcache"
	"hermes-router/pkg/epp/internal/pd"
)

const (
	PDKVCacheAwareType = "scorer-pd-kv-cache-aware"
)

func PDKVCacheAwareFactory(name string, rawParameters json.RawMessage, handle fwkplugin.Handle) (fwkplugin.Plugin, error) {
	params := kvcache.KVCacheAwareParameters{
		KVCacheNotHitRateWeight:     kvcache.DefaultKVCacheNotHitRateWeight,
		XPUCacheUsageWeight:         kvcache.DefaultXPUCacheUsageWeight,
		PrefillWaitingRequestWeight: kvcache.DefaultPrefillWaitingRequestWeight,
		DecodeWaitingRequestWeight:  kvcache.DefaultDecodeWaitingRequestWeight,
		KVCacheManagerTimeout:       kvcache.DurationInSeconds(kvcache.DefaultKVCacheManagerTimeout),
		PrefillPodScoreWeight:       kvcache.DefaultPrefillPodScoreWeight,
		DecodePodScoreWeight:        kvcache.DefaultDecodePodScoreWeight,
	}
	if rawParameters != nil {
		if err := json.Unmarshal(rawParameters, &params); err != nil {
			return nil, fmt.Errorf("failed to parse the parameters of the '%s' scorer - %w", PDKVCacheAwareType, err)
		}
	}
	return NewPDKVCacheAware(handle.Context(), params).WithName(name), nil
}

var _ fwkscheduling.Scorer = &PDKVCacheAware{}

func NewPDKVCacheAware(ctx context.Context, params kvcache.KVCacheAwareParameters) *PDKVCacheAware {
	_ = ctx
	kvCacheAware := kvcache.NewKVCacheAware(
		params.KVCacheManagerIP,
		params.KVCacheManagerPort,
		params.KVCacheManagerPath,
		params.KVCacheManagerTimeout.Duration(),
	)

	return &PDKVCacheAware{
		typedName:    fwkplugin.TypedName{Type: PDKVCacheAwareType},
		params:       params,
		kvCacheAware: kvCacheAware,
	}
}

type PDKVCacheAware struct {
	typedName    fwkplugin.TypedName
	params       kvcache.KVCacheAwareParameters
	kvCacheAware *kvcache.KVCacheAware
}

func (s *PDKVCacheAware) TypedName() fwkplugin.TypedName {
	return s.typedName
}

func (s *PDKVCacheAware) Category() fwkscheduling.ScorerCategory {
	return fwkscheduling.Affinity
}

func (s *PDKVCacheAware) WithName(name string) *PDKVCacheAware {
	s.typedName.Name = name
	return s
}

func (s *PDKVCacheAware) Score(ctx context.Context, state *fwkscheduling.CycleState, request *fwkscheduling.LLMRequest, pods []fwkscheduling.Endpoint) map[fwkscheduling.Endpoint]float64 {
	_ = pods

	logger := log.FromContext(ctx)
	podScoreMap := make(map[fwkscheduling.Endpoint]float64)

	pdGroupList, err := fwkscheduling.ReadCycleStateKey[*pd.PDGroupList](state, pd.PDGroupsCycleStateKey)
	if err != nil {
		logger.V(logutil.DEFAULT).Error(err, "failed to read pd group list from state")
		return podScoreMap
	}

	if err := pdGroupList.Validate(); err != nil {
		logger.V(logutil.DEFAULT).Error(err, "failed to validate pd group list")
		return podScoreMap
	}

	totalPrefillPods := 0
	for _, group := range pdGroupList.Groups {
		totalPrefillPods += len(group.PrefillPods)
	}

	prefillPodList := make([]fwkscheduling.Endpoint, 0, totalPrefillPods)
	for _, group := range pdGroupList.Groups {
		for _, scoredPod := range group.PrefillPods {
			if scoredPod.Endpoint != nil {
				prefillPodList = append(prefillPodList, scoredPod.Endpoint)
			}
		}
	}

	hitRateMap := s.prefillHitRateMap(ctx, prefillPodList, request)

	for i := range pdGroupList.Groups {
		if err := s.calculatePodGroupScore(ctx, &pdGroupList.Groups[i], hitRateMap); err != nil {
			logger.V(logutil.DEFAULT).Error(err, "failed to calculate pod group score")
			return podScoreMap
		}
	}

	state.Write(pd.PDGroupsCycleStateKey, pdGroupList)

	return podScoreMap
}

func (s *PDKVCacheAware) prefillHitRateMap(
	ctx context.Context,
	prefillPods []fwkscheduling.Endpoint,
	request *fwkscheduling.LLMRequest,
) map[string]float64 {
	logger := log.FromContext(ctx)
	hitRateMap, err := s.kvCacheAware.GetKVCacheHitRate(ctx, prefillPods, request)
	if err != nil {
		logger.V(logutil.DEFAULT).Error(err, "failed to get kv cache hit rate for prefill pods; falling back to local metrics only")
		return map[string]float64{}
	}
	return hitRateMap
}

func (s *PDKVCacheAware) calculatePodGroupScore(ctx context.Context, pdGroup *pd.PDGroup, hitRateMap map[string]float64) error {
	logger := log.FromContext(ctx)
	if len(pdGroup.PrefillPods) == 0 || len(pdGroup.DecodePods) == 0 {
		return fmt.Errorf("pd group %s is missing prefill or decode pods", pdGroup.ID)
	}

	kvcache.CalculatePodKVScore(ctx, kvcache.KVCacheScoreWeights{
		KVCacheNotHitRateWeight: s.params.KVCacheNotHitRateWeight,
		XPUCacheUsageWeight:     s.params.XPUCacheUsageWeight,
		WaitingRequestWeight:    s.params.PrefillWaitingRequestWeight,
	}, hitRateMap, pdGroup.PrefillPods)

	bestPrefill := pdGroup.PrefillPods[0]
	for _, scoredPod := range pdGroup.PrefillPods {
		if scoredPod.Score < bestPrefill.Score {
			bestPrefill = scoredPod
		}
	}
	pdGroup.SelectedPrefillPod = bestPrefill

	if err := s.calculateDecodeScore(ctx, pdGroup.DecodePods); err != nil {
		logger.V(logutil.DEFAULT).Error(err, "failed to calculate decode score")
		return err
	}
	bestDecode := pdGroup.DecodePods[0]
	for _, scoredPod := range pdGroup.DecodePods {
		if scoredPod.Score < bestDecode.Score {
			bestDecode = scoredPod
		}
	}
	pdGroup.SelectedDecodePod = bestDecode

	pdGroup.LeaderPod.Score = s.params.PrefillPodScoreWeight*pdGroup.SelectedPrefillPod.Score +
		s.params.DecodePodScoreWeight*pdGroup.SelectedDecodePod.Score

	return nil
}

func (s *PDKVCacheAware) calculateDecodeScore(ctx context.Context, scoredPods []fwkscheduling.ScoredEndpoint) error {
	logger := log.FromContext(ctx)

	maxWaitingRequest := kvcache.CalculateMaxWaitingRequest(scoredPods)
	for i := range scoredPods {
		if scoredPods[i].Endpoint == nil {
			continue
		}
		metrics := scoredPods[i].Endpoint.GetMetrics()
		if metrics == nil {
			continue
		}
		scoredPods[i].Score = kvcache.CalculateWaitingRequestWeight(
			s.params.DecodeWaitingRequestWeight,
			metrics.WaitingQueueSize,
			maxWaitingRequest,
		)
		podAddress := endpointmeta.EndpointAddress(scoredPods[i].Endpoint)
		if podAddress != "" {
			logger.V(logutil.DEBUG).Info("Calculated decode pod score",
				"podAddress", podAddress,
				"score", scoredPods[i].Score,
				"waitingQueueSize", metrics.WaitingQueueSize,
				"maxWaitingRequest", maxWaitingRequest)
		}
	}
	return nil
}