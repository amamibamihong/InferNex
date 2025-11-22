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
	PDKVCacheAwareType = "scorer-pd-kv-cache-aware"
)

func PDKVCacheAwareFactory(name string, rawParameters json.RawMessage, handle plugins.Handle) (plugins.Plugin, error) {
	params := common.KVCacheAwareParameters{
		KVCacheHitNotRateWeight:     common.DefaultKVCacheNotHitRateWeight,
		XPUCacheUsageWeight:         common.DefaultXPUCacheUsageWeight,
		PrefillWaitingRequestWeight: common.DefaultPrefillWaitingRequestWeight,
		DecodeWaitingRequestWeight:  common.DefaultDecodeWaitingRequestWeight,
		KVCacheManagerTimeout:       common.DefaultKVCacheManagerTimeout,
		PrefillPodScoreWeight:       common.DefaultPrefillPodScoreWeight,
		DecodePodScoreWeight:        common.DefaultDecodePodScoreWeight,
	}
	if rawParameters != nil {
		if err := json.Unmarshal(rawParameters, &params); err != nil {
			return nil, fmt.Errorf("failed to parse the parameters of the '%s' scorer - %w", PDKVCacheAwareType, err)
		}
	}
	return NewPDKVCacheAware(handle.Context(), params).WithName(name), nil
}

var _ framework.Scorer = &PDKVCacheAware{}

func NewPDKVCacheAware(ctx context.Context, params common.KVCacheAwareParameters) *PDKVCacheAware {
	logger := log.FromContext(ctx)
	logger.V(logutil.DEFAULT).Info("Initializing PD KV cache aware scorer", "params", params)

	kvCacheAware := common.NewKVCacheAware(common.KVCacheAwareConfig{
		ManagerIP:   params.KVCacheManagerIP,
		ManagerPort: params.KVCacheManagerPort,
		ManagerPath: params.KVCacheManagerPath,
		Timeout:     params.KVCacheManagerTimeout,
	})

	return &PDKVCacheAware{
		typedName:    plugins.TypedName{Type: PDKVCacheAwareType},
		params:       params,
		kvCacheAware: kvCacheAware,
	}
}

type PDKVCacheAware struct {
	typedName    plugins.TypedName
	params       common.KVCacheAwareParameters
	kvCacheAware *common.KVCacheAware
}

func (s *PDKVCacheAware) TypedName() plugins.TypedName {
	return s.typedName
}

func (s *PDKVCacheAware) WithName(name string) *PDKVCacheAware {
	s.typedName.Name = name
	return s
}

func (s *PDKVCacheAware) Score(ctx context.Context, state *types.CycleState, request *types.LLMRequest, pods []types.Pod) map[types.Pod]float64 {

	logger := log.FromContext(ctx)
	logger.V(logutil.DEBUG).Info("Score: starting")

	// 0. 初始化返回结果map[types.Pod]float64，全称不参与计算，仅用于返回结果
	podScoreMap := make(map[types.Pod]float64, len(pods))
	// 1. 从state中读取pd组列表
	pdGroupList, err := types.ReadCycleStateKey[*common.PDGroupList](state, common.PDGroupsCycleStateKey)
	if err != nil {
		log.FromContext(ctx).Error(err, "failed to read pd group list from state")
		return podScoreMap
	}
	logger.V(logutil.DEBUG).Info("Score: Read pd group list from state successfully")
	// 2. 遍历pdGroupList，获取prefillPodList（浅拷贝）先计算总容量，避免多次内存分配
	totalPrefillPods := 0
	for _, group := range pdGroupList.Groups {
		totalPrefillPods += len(group.PrefillPods)
	}
	// 这里prefillPod类型为pod，因为GetKVCacheHitRate的参数类型为types.Pod
	prefillPodList := make([]types.Pod, 0, totalPrefillPods)
	for _, group := range pdGroupList.Groups {
		for _, scoredPod := range group.PrefillPods {
			prefillPodList = append(prefillPodList, scoredPod.Pod)
		}
	}

	// 3. 将prefillPodList作为参数发送给kv cache manager并获取响应
	// hitRateMap包含每个prefill pod的IP地址和对应的kv cache命中率
	hitRateMap, err := s.kvCacheAware.GetKVCacheHitRate(ctx, prefillPodList, request)
	if err != nil {
		log.FromContext(ctx).Error(err, "failed to get kv cache hit rate for prefill pods")
		return podScoreMap
	}

	logger.V(logutil.DEBUG).Info("Score: Get kv cache hit rate for prefill pods successfully")
	// 4.根据指标及得分函数计算每个PodGroup的得分
	for i := range pdGroupList.Groups {
		if err := s.calculatePodGroupScore(ctx, &pdGroupList.Groups[i], hitRateMap); err != nil {
			log.FromContext(ctx).Error(err, "failed to calculate pod group score")
			return podScoreMap
		}
	}

	// 5. 将更新后的pdGroupList写回state，供Picker使用
	state.Write(common.PDGroupsCycleStateKey, pdGroupList)

	logger.V(logutil.DEBUG).Info("Score: Calculate pod group score successfully length")

	return podScoreMap
}

func (s *PDKVCacheAware) calculatePodGroupScore(ctx context.Context, pdGroup *common.PDGroup, hitRateMap map[string]float64) error {
	// TODO: 实现PD组得分计算逻辑
	// 1.根据hitmap计算每个prefill的得分并存入prefill.score中，
	common.CalculatePodKVScore(ctx, common.KVCacheScoreWeights{
		KVCacheHitNotRateWeight: s.params.KVCacheHitNotRateWeight,
		XPUCacheUsageWeight:     s.params.XPUCacheUsageWeight,
		WaitingRequestWeight:    s.params.PrefillWaitingRequestWeight,
	}, hitRateMap, pdGroup.PrefillPods)
	// 将prefill得分最低的pod记录到podGroup.bestPrefill
	bestPrefill := pdGroup.PrefillPods[0]
	for _, scoredPod := range pdGroup.PrefillPods {
		if scoredPod.Score < bestPrefill.Score {
			bestPrefill = scoredPod
		}
	}
	pdGroup.SelectedPrefillPod = bestPrefill
	// 2.计算每个decode得分
	if err := s.calculateDecodeScore(ctx, pdGroup.DecodePods); err != nil {
		log.FromContext(ctx).Error(err, "failed to calculate decode score")
		return err
	}
	// 2.1 将最低分的decode记录到podGroup.bestDecode
	bestDecode := pdGroup.DecodePods[0]
	for _, scoredPod := range pdGroup.DecodePods {
		if scoredPod.Score < bestDecode.Score {
			bestDecode = scoredPod
		}
	}
	pdGroup.SelectedDecodePod = bestDecode
	// 3.累加prefill和decode的得分，记录到LeaderPod.score
	pdGroup.LeaderPod.Score = s.params.PrefillPodScoreWeight*pdGroup.SelectedPrefillPod.Score + s.params.DecodePodScoreWeight*pdGroup.SelectedDecodePod.Score

	return nil
}

func (s *PDKVCacheAware) calculateDecodeScore(ctx context.Context, scoredPods []types.ScoredPod) error {
	// TODO: 实现Decode得分计算逻辑
	maxWaitingRequest := common.CalculateMaxWaitingRequest(scoredPods)
	for i := range scoredPods {
		metrics := scoredPods[i].Pod.GetMetrics()
		if metrics == nil {
			continue
		}
		scoredPods[i].Score = common.CalculateWaitingRequestWeight(
			s.params.DecodeWaitingRequestWeight,
			metrics.WaitingQueueSize,
			maxWaitingRequest,
		)
		// 记录每个decode pod的得分（DEBUG级别）
		backendPod := scoredPods[i].Pod.GetPod()
		if backendPod != nil {
			log.FromContext(ctx).V(logutil.DEBUG).Info("Calculated decode pod score",
				"podAddress", backendPod.Address,
				"score", scoredPods[i].Score,
				"waitingQueueSize", metrics.WaitingQueueSize,
				"maxWaitingRequest", maxWaitingRequest)
		}
	}
	return nil
}
