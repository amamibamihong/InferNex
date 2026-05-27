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

	"hermes-router/pkg/epp/internal/kvcache"
)

const (
	AggKVCacheAwareType = "scorer-aggregate-kv-cache-aware"
)

type AggKVCacheAware struct {
	typedName    fwkplugin.TypedName
	params       kvcache.KVCacheAwareParameters
	kvCacheAware *kvcache.KVCacheAware
}

func (a *AggKVCacheAware) TypedName() fwkplugin.TypedName {
	return a.typedName
}

func (a *AggKVCacheAware) Category() fwkscheduling.ScorerCategory {
	return fwkscheduling.Affinity
}

func (a *AggKVCacheAware) WithName(n string) *AggKVCacheAware {
	a.typedName.Name = n
	return a
}

func (s *AggKVCacheAware) Score(
	ctx context.Context,
	state *fwkscheduling.CycleState,
	request *fwkscheduling.LLMRequest,
	pods []fwkscheduling.Endpoint,
) map[fwkscheduling.Endpoint]float64 {
	_ = state
	logger := log.FromContext(ctx)

	podScoreMap := make(map[fwkscheduling.Endpoint]float64, len(pods))
	scoredPods := make([]fwkscheduling.ScoredEndpoint, len(pods))
	for i, endpoint := range pods {
		scoredPods[i] = fwkscheduling.ScoredEndpoint{
			Endpoint: endpoint,
			Score:    0.0,
		}
	}

	hitRateMap, err := s.kvCacheAware.GetKVCacheHitRate(ctx, pods, request)
	if err != nil {
		logger.V(logutil.DEFAULT).Error(err, "failed to get kv cache hit rate")
		return podScoreMap
	}

	kvcache.CalculatePodKVScore(ctx, kvcache.KVCacheScoreWeights{
		KVCacheNotHitRateWeight: s.params.KVCacheNotHitRateWeight,
		XPUCacheUsageWeight:     s.params.XPUCacheUsageWeight,
		WaitingRequestWeight:    s.params.WaitingRequestWeight,
	}, hitRateMap, scoredPods)

	for _, scoredPod := range scoredPods {
		if scoredPod.Endpoint != nil {
			podScoreMap[scoredPod.Endpoint] = scoredPod.Score
		}
	}

	return podScoreMap
}

var _ fwkscheduling.Scorer = &AggKVCacheAware{}

func NewAggKVCacheAware(ctx context.Context, params kvcache.KVCacheAwareParameters) *AggKVCacheAware {
	_ = ctx
	kvCacheAware := kvcache.NewKVCacheAware(
		params.KVCacheManagerIP,
		params.KVCacheManagerPort,
		params.KVCacheManagerPath,
		params.KVCacheManagerTimeout.Duration(),
	)

	return &AggKVCacheAware{
		typedName:    fwkplugin.TypedName{Type: AggKVCacheAwareType},
		params:       params,
		kvCacheAware: kvCacheAware,
	}
}

func AggKVCacheAwareFactory(n string, jsonParam json.RawMessage, h fwkplugin.Handle) (fwkplugin.Plugin, error) {
	params := kvcache.KVCacheAwareParameters{
		KVCacheNotHitRateWeight: kvcache.DefaultKVCacheNotHitRateWeight,
		XPUCacheUsageWeight:     kvcache.DefaultXPUCacheUsageWeight,
		WaitingRequestWeight:    kvcache.DefaultWaitingRequestWeight,
		KVCacheManagerTimeout:   kvcache.DurationInSeconds(kvcache.DefaultKVCacheManagerTimeout),
	}
	if len(jsonParam) == 0 {
		return NewAggKVCacheAware(h.Context(), params).WithName(n), nil
	}
	if err := json.Unmarshal(jsonParam, &params); err != nil {
		return nil, fmt.Errorf("failed to parse the parameters of the '%s' scorer - %w", AggKVCacheAwareType, err)
	}

	return NewAggKVCacheAware(h.Context(), params).WithName(n), nil
}