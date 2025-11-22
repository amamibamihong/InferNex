package scorer

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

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

// KVCacheAwareParameters 是kv cache aware scorer的参数结构体,来自epp配置文件
type KVCacheAwareParameters struct {
	// 得分公式中KV Cache未命中率的权重，默认为1.0;
	KVCacheHitNotRateWeight float64 `json:"kvCacheHitNotRateWeight"`
	// 得分公式中XPU Cache使用率的权重，默认为1.0;
	XPUCacheUsageWeight float64 `json:"xpuCacheUsageWeight"`
	// 得分公式中等待请求数的权重，默认为1.0;
	WaitingRequestWeight float64 `json:"waitingRequestWeight"`
	// PD架构下得分公式中Prefill等待请求数的权重，默认为1.0;
	PrefillWaitingRequestWeight float64 `json:"prefillWaitingRequestWeight"`
	// PD架构下得分公式中Decode等待请求数的权重，默认为1.0;
	DecodeWaitingRequestWeight float64 `json:"decodeWaitingRequestWeight"`

	KVCacheManagerIP   string `json:"kvCacheManagerIP"`
	KVCacheManagerPort int    `json:"kvCacheManagerPort"`
	KVCacheManagerPath string `json:"kvCacheManagerPath"`
	// kv cache manager请求超时时间，默认为5秒;支持格式: 5s, 5m, 5h,etc.
	KVCacheManagerTimeout time.Duration `json:"kvCacheManagerTimeout"`
}

// 编译期接口校验
var _ framework.Scorer = &AggKVCacheAware{}

// AggKVCacheAwareFactory 是kv cache aware scorer的工厂函数,根据json参数创建kv cache aware scorer实例
func AggKVCacheAwareFactory(name string, rawParameters json.RawMessage, handle plugins.Handle) (plugins.Plugin, error) {
	params := KVCacheAwareParameters{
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

func NewAggKVCacheAware(ctx context.Context, params KVCacheAwareParameters) *AggKVCacheAware {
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
	params       KVCacheAwareParameters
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
	// 1. 调用/kvcache接口获取pods列表中每个pod的kv cache命中率
	hitRateMap, err := s.kvCacheAware.GetKVCacheHitRate(ctx, pods, request)
	if err != nil {
		log.FromContext(ctx).Error(err, "failed to get kv cache hit rate")
		return podScoreMap
	}
	// 2. 根据指标以及得分函数权重计算每个pod的得分，直接输出到podScoreMap
	s.calculatePodKVScore(ctx, hitRateMap, pods, podScoreMap)

	return podScoreMap
}

func (s *AggKVCacheAware) calculatePodKVScore(ctx context.Context, hitRateMap map[string]float64, pods []types.Pod, podScoreMap map[types.Pod]float64) {
	// 获取权重参数
	alpha := s.params.KVCacheHitNotRateWeight
	beta := s.params.XPUCacheUsageWeight
	gamma := s.params.WaitingRequestWeight

	// 计算最大等待请求数
	maxWaitingRequest := 0
	for _, pod := range pods {
		metrics := pod.GetMetrics()
		if metrics != nil && metrics.WaitingQueueSize > maxWaitingRequest {
			maxWaitingRequest = metrics.WaitingQueueSize
		}
	}

	// 计算每个pod的得分
	for _, pod := range pods {
		backendPod := pod.GetPod()
		if backendPod == nil {
			continue
		}

		// 获取kv cache命中率，如果没有则默认为0
		hitRate := hitRateMap[backendPod.Address]

		metrics := pod.GetMetrics()
		var kvCacheUsagePercent float64
		var waitingQueueSize int
		if metrics != nil {
			kvCacheUsagePercent = metrics.KVCacheUsagePercent
			waitingQueueSize = metrics.WaitingQueueSize
		}

		// 处理等待队列权重项：当maxWaitingRequest为0时，所有pod都没有等待请求，权重项为0
		var waitingRequestWeight float64
		if maxWaitingRequest > 0 {
			waitingRequestWeight = gamma * float64(waitingQueueSize) / float64(maxWaitingRequest)
		} else {
			waitingRequestWeight = 0
		}

		score := alpha*(1.0-hitRate) + beta*kvCacheUsagePercent + waitingRequestWeight
		podScoreMap[pod] = score

		// 记录每个pod的得分（DEBUG级别）
		log.FromContext(ctx).V(logutil.DEBUG).Info("Calculated pod score",
			"podAddress", backendPod.Address,
			"score", score,
			"kvCacheHitRate", hitRate,
			"kvCacheUsagePercent", kvCacheUsagePercent,
			"waitingQueueSize", waitingQueueSize,
			"maxWaitingRequest", maxWaitingRequest)
	}
}
