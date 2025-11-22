package scorer

import (
	"context"
	"encoding/json"
	"fmt"

	"hermes-router/pkg/plugins/common"

	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/plugins"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/framework"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/types"
	logutil "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/util/logging"
)

const (
	AggKVCacheAwareType = "scorer-aggregate-kv-cache-aware"
)

// 编译期接口校验
var _ framework.Scorer = &AggKVCacheAware{}

// AggKVCacheAwareFactory 是kv cache aware scorer的工厂函数,根据json参数创建kv cache aware scorer实例
func AggKVCacheAwareFactory(name string, rawParameters json.RawMessage, handle plugins.Handle) (plugins.Plugin, error) {
	params := common.KVCacheAwareParameters{
		KVCacheHitNotRateWeight: common.DefaultKVCacheNotHitRateWeight,
		XPUCacheUsageWeight:     common.DefaultXPUCacheUsageWeight,
		WaitingRequestWeight:    common.DefaultWaitingRequestWeight,
		KVCacheManagerTimeout:   common.DefaultKVCacheManagerTimeout,
	}
	if rawParameters != nil {
		if err := json.Unmarshal(rawParameters, &params); err != nil {
			return nil, fmt.Errorf("failed to parse the parameters of the '%s' scorer - %w", AggKVCacheAwareType, err)
		}
	}

	return NewAggKVCacheAware(handle.Context(), params).WithName(name), nil
}

func NewAggKVCacheAware(ctx context.Context, params common.KVCacheAwareParameters) *AggKVCacheAware {
	logger := log.FromContext(ctx)
	logger.V(logutil.DEFAULT).Info("Initializing KV cache aware aggregate scorer", "params", params)

	kvCacheAware := common.NewKVCacheAware(common.KVCacheAwareConfig{
		ManagerIP:   params.KVCacheManagerIP,
		ManagerPort: params.KVCacheManagerPort,
		ManagerPath: params.KVCacheManagerPath,
		Timeout:     params.KVCacheManagerTimeout,
	})

	return &AggKVCacheAware{
		typedName:    plugins.TypedName{Type: AggKVCacheAwareType},
		params:       params,
		kvCacheAware: kvCacheAware,
	}
}

type AggKVCacheAware struct {
	typedName    plugins.TypedName
	params       common.KVCacheAwareParameters
	kvCacheAware *common.KVCacheAware
}

func (s *AggKVCacheAware) TypedName() plugins.TypedName {
	return s.typedName
}

func (s *AggKVCacheAware) WithName(name string) *AggKVCacheAware {
	s.typedName.Name = name
	return s
}

func (s *AggKVCacheAware) Score(ctx context.Context, state *types.CycleState, request *types.LLMRequest, pods []types.Pod) map[types.Pod]float64 {
	// 0. 初始化返回结果map[types.Pod]float64
	podScoreMap := make(map[types.Pod]float64, len(pods))
	// 1. 初始化scoredPods列表
	scoredPods := make([]types.ScoredPod, len(pods))
	for i, pod := range pods {
		scoredPods[i] = types.ScoredPod{
			Pod:   pod,
			Score: 0.0,
		}
	}
	// 2. 调用/kvcache接口获取pods列表中每个pod的kv cache命中率
	hitRateMap, err := s.kvCacheAware.GetKVCacheHitRate(ctx, pods, request)
	if err != nil {
		log.FromContext(ctx).Error(err, "failed to get kv cache hit rate")
		return podScoreMap
	}
	// 3. 根据指标以及得分函数权重计算每个pod的得分，直接输出到scoredPods
	common.CalculatePodKVScore(ctx, common.KVCacheScoreWeights{
		KVCacheHitNotRateWeight: s.params.KVCacheHitNotRateWeight,
		XPUCacheUsageWeight:     s.params.XPUCacheUsageWeight,
		WaitingRequestWeight:    s.params.WaitingRequestWeight,
	}, hitRateMap, scoredPods)

	// 4. 将scoredPods中的得分转换到podScoreMap
	for _, scoredPod := range scoredPods {
		podScoreMap[scoredPod.Pod] = scoredPod.Score
	}

	return podScoreMap
}
