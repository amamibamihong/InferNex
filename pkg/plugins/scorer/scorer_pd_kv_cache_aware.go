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
	PDKvCacheAwareType = "scorer-pd-kv-cache-aware"
)

func PDKvCacheAwareFactory(name string, rawParameters json.RawMessage, handle plugins.Handle) (plugins.Plugin, error) {
	params := KVCacheAwareParameters{
		KVCacheHitNotRateWeight:     common.DefaultKVCacheNotHitRateWeight,
		XPUCacheUsageWeight:         common.DefaultXPUCacheUsageWeight,
		PrefillWaitingRequestWeight: common.DefaultPrefillWaitingRequestWeight,
		DecodeWaitingRequestWeight:  common.DefaultDecodeWaitingRequestWeight,
		KVCacheManagerTimeout:       common.DefaultKVCacheManagerTimeout,
		// 需要增加几个参数
	}
	if rawParameters != nil {
		if err := json.Unmarshal(rawParameters, &params); err != nil {
			return nil, fmt.Errorf("failed to parse the parameters of the '%s' scorer - %w", PDKvCacheAwareType, err)
		}
	}
	return NewPDKvCacheAware(handle.Context(), params).WithName(name), nil
}

var _ framework.Scorer = &PDKvCacheAware{}

func NewPDKvCacheAware(ctx context.Context, params KVCacheAwareParameters) *PDKvCacheAware {
	logger := log.FromContext(ctx)
	logger.V(logutil.DEFAULT).Info("Initializing PD KV cache aware scorer", "params", params)

	kvCacheAware := common.NewKVCacheAware(common.KVCacheAwareConfig{
		ManagerIP:   params.KVCacheManagerIP,
		ManagerPort: params.KVCacheManagerPort,
		ManagerPath: params.KVCacheManagerPath,
		Timeout:     params.KVCacheManagerTimeout,
	})

	return &PDKvCacheAware{
		typedName:    plugins.TypedName{Type: PDKvCacheAwareType},
		params:       params,
		kvCacheAware: kvCacheAware,
	}
}

type PDKvCacheAware struct {
	typedName    plugins.TypedName
	params       KVCacheAwareParameters
	kvCacheAware *common.KVCacheAware
}

func (s *PDKvCacheAware) TypedName() plugins.TypedName {
	return s.typedName
}

func (s *PDKvCacheAware) WithName(name string) *PDKvCacheAware {
	s.typedName.Name = name
	return s
}

func (s *PDKvCacheAware) Score(ctx context.Context, state *types.CycleState, request *types.LLMRequest, pods []types.Pod) map[types.Pod]float64 {
	// 0. 初始化返回结果map[types.Pod]float64
	podScoreMap := make(map[types.Pod]float64, len(pods))
	// 1. 从state中读取pd组列表
	pdGroupList, err := types.ReadCycleStateKey[*common.PDGroupList](state, common.PDGroupsCycleStateKey)
	if err != nil {
		log.FromContext(ctx).Error(err, "failed to read pd group list from state")
		return podScoreMap
	}
	// 2. 遍历pdGroupList，获取prefillPodList（浅拷贝）
	// 先计算总容量，避免多次内存分配
	totalPrefillPods := 0
	for _, group := range pdGroupList.Groups {
		totalPrefillPods += len(group.PrefillPods)
	}
	prefillPodList := make([]types.Pod, 0, totalPrefillPods)
	for _, group := range pdGroupList.Groups {
		prefillPodList = append(prefillPodList, group.PrefillPods...)
	}

	// 3. 将prefillPodList作为参数发送给kv cache manager并获取响应
	// hitRateMap包含每个prefill pod的IP地址和对应的kv cache命中率
	hitRateMap, err := s.kvCacheAware.GetKVCacheHitRate(ctx, prefillPodList, request)
	if err != nil {
		log.FromContext(ctx).Error(err, "failed to get kv cache hit rate for prefill pods")
		return podScoreMap
	}

	// 4.根据指标及得分函数计算每个PodGroup的得分

	// 比较每个PodGroup的得分，选择得分最低的PodGroup作为最终的PodGroup（这是Picker）

	return podScoreMap
}

func (s *PDKvCacheAware) calculatePodGroupScore(ctx context.Context, pdGroupList *common.PDGroupList) error {
	// TODO: 实现PD组得分计算逻辑
	// 1.根据hitmap计算每个prefill的得分并存入prefill.score中，将最低分的prefill记录到podGroup.bestPrefill
	// 2.计算每个decode得分，将最低分的decode记录到podGroup.bestDecode
	// 3.累加prefill和decode的得分，记录到LeaderPod.score

	return nil
}
