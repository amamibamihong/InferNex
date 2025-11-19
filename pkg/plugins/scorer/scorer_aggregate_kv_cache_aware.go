package scorer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/plugins"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/framework"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/types"
	logutil "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/util/logging"
)

const (
	AggKVCacheAwareType = "scorer-aggregate-kv-cache-aware"

	defaultKVCacheNotHitRateWeight = 1.0
	defaultXPUCacheUsageWeight     = 1.0
	defaultWaitingRequestWeight    = 1.0

	defaultPrefillWaitingRequestWeight = 1.0
	defaultDecodeWaitingRequestWeight  = 1.0

	defaultKVCacheManagerTimeout = 5 * time.Second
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
		KVCacheHitNotRateWeight: defaultKVCacheNotHitRateWeight,
		XPUCacheUsageWeight:     defaultXPUCacheUsageWeight,
		WaitingRequestWeight:    defaultWaitingRequestWeight,
		KVCacheManagerTimeout:   defaultKVCacheManagerTimeout,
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

	return &AggKVCacheAware{
		typedName: plugins.TypedName{Type: AggKVCacheAwareType},
		params:    params,
	}
}

type AggKVCacheAware struct {
	typedName plugins.TypedName
	params    KVCacheAwareParameters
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
	// 1. 初始化扩展结构体podWithKVCache列表
	podKVList := make([]podWithKVCache, len(pods))
	for i, pod := range pods {
		podKVList[i] = podWithKVCache{
			Pod:            pod,
			KVCacheHitRate: 0.0,
		}
	}
	// 2. 调用/kvcache接口获取pods列表中每个pod的kv cache命中率
	if err := s.getKVCacheHitRate(ctx, podKVList, request); err != nil {
		log.FromContext(ctx).Error(err, "failed to get kv cache hit rate")
		return podScoreMap
	}
	// 3. 根据指标以及得分函数权重计算每个pod的得分
	if err := s.calculatePodKVScore(ctx, podKVList); err != nil {
		//TODO: 当前仅打印日志,不返回错误,因为即使计算得分失败,也不会影响后续的调度流程
		log.FromContext(ctx).Error(err, "failed to calculate pod kv score")
		return podScoreMap
	}
	// 4. 返回podList
	for _, podKV := range podKVList {
		podScoreMap[podKV.Pod] = podKV.Score
	}

	return podScoreMap
}

func (s *AggKVCacheAware) getKVCacheHitRate(ctx context.Context, podKVList []podWithKVCache, request *types.LLMRequest) error {
	if len(podKVList) == 0 {
		return errors.New("pods list is empty")
	}
	// 构建请求体
	requestData, err := s.buildRequestBody(podKVList, request)
	if err != nil {
		return err
	}
	// 发送请求并获取响应
	response, err := s.sendRequest(ctx, requestData)
	if err != nil {
		return err
	}
	// 更新每个pod的KVCacheHitRate
	if err := s.updatePodKVCacheHitRate(podKVList, response); err != nil {
		return err
	}

	return nil
}

type KVCacheManagerRequestBody struct {
	Model    string      `json:"model"`
	Messages interface{} `json:"messages"`
}

func (s *AggKVCacheAware) buildRequestBody(pods []podWithKVCache, request *types.LLMRequest) (map[string]interface{}, error) {
	// 参数合法性校验
	if request == nil {
		return nil, errors.New("llm request is nil")
	}

	if len(pods) == 0 {
		return nil, errors.New("pods list is empty")
	}

	// 构建请求体
	serverIPs := make([]string, 0, len(pods))
	for _, pod := range pods {
		k8sPod := pod.GetPod()
		if k8sPod == nil {
			return nil, fmt.Errorf("underlying kubernetes pod is nil")
		}

		serverIPs = append(serverIPs, k8sPod.Address)
	}

	// 根据请求类型（Completions 或 ChatCompletions）设置 Messages
	var messages interface{}
	if request.Body.ChatCompletions != nil {
		// ChatCompletions 请求，使用 Messages 列表
		messages = request.Body.ChatCompletions.Messages
	} else if request.Body.Completions != nil {
		// Completions 请求，vllm 直接对 prompt 进行 tokenize，不使用 chat template
		// 将 prompt 作为字符串传递，cache-indexer 需要支持直接 tokenize prompt
		messages = request.Body.Completions.Prompt
	} else {
		return nil, errors.New("unsupported request body type: neither Completions nor ChatCompletions")
	}

	requestBody := KVCacheManagerRequestBody{
		Model:    request.TargetModel,
		Messages: messages,
	}

	requestData := map[string]interface{}{
		"server_ip": serverIPs,
		"body":      requestBody,
	}

	return requestData, nil
}

func (s *AggKVCacheAware) sendRequest(ctx context.Context, requestData map[string]interface{}) (KVCacheManagerResponse, error) {
	// 序列化请求体
	requestBody, err := json.Marshal(requestData)
	if err != nil {
		return KVCacheManagerResponse{}, fmt.Errorf("failed to marshal request body: %w", err)
	}
	// 构建请求URL
	requestURL := fmt.Sprintf("http://%s:%d%s", s.params.KVCacheManagerIP, s.params.KVCacheManagerPort, s.params.KVCacheManagerPath)
	// 初始化http客户端
	client := &http.Client{
		Timeout: s.params.KVCacheManagerTimeout,
	}
	// 发送POST请求并获取响应
	response, err := client.Post(requestURL, "application/json", bytes.NewBuffer(requestBody))
	if err != nil {
		return KVCacheManagerResponse{}, fmt.Errorf("failed to send request, error is: %w", err)
	}

	// 检查响应状态码
	if response.StatusCode != http.StatusOK {
		return KVCacheManagerResponse{}, fmt.Errorf("failed to send request, status is: %s", response.Status)
	}
	defer response.Body.Close()
	// 反序列化响应体
	var responseBody KVCacheManagerResponse
	if err := json.NewDecoder(response.Body).Decode(&responseBody); err != nil {
		return KVCacheManagerResponse{}, fmt.Errorf("failed to decode response body: %w", err)
	}
	// 将ServerScoreList序列化为JSON字符串以便日志打印
	serverScoreListJSON, _ := json.Marshal(responseBody.ServerScoreList)
	// 记录成功响应的日志
	log.FromContext(ctx).V(logutil.DEBUG).Info("Successfully received response from KV cache manager",
		"url", requestURL,
		"status", responseBody.Status,
		"message", responseBody.Message,
		"serverCount", len(responseBody.ServerScoreList),
		"serverScoreList", string(serverScoreListJSON))
	return responseBody, nil
}

func (s *AggKVCacheAware) updatePodKVCacheHitRate(podKVList []podWithKVCache, response KVCacheManagerResponse) error {
	scoreMap := make(map[string]float64, len(response.ServerScoreList))
	for _, serverScore := range response.ServerScoreList {
		for serverIP, hitRate := range serverScore {
			scoreMap[serverIP] = hitRate
		}
	}

	for idx, podKV := range podKVList {
		backendPod := podKV.GetPod()
		if hitRate, ok := scoreMap[backendPod.Address]; ok {
			podKVList[idx].KVCacheHitRate = hitRate
		}
	}
	return nil
}

func (s *AggKVCacheAware) calculatePodKVScore(ctx context.Context, podKVList []podWithKVCache) error {
	// 获取权重参数
	alpha := s.params.KVCacheHitNotRateWeight
	beta := s.params.XPUCacheUsageWeight
	gamma := s.params.WaitingRequestWeight

	// 计算最大等待请求数
	maxWaitingRequest := 0
	for _, podKV := range podKVList {
		if podKV.GetMetrics().WaitingQueueSize > maxWaitingRequest {
			maxWaitingRequest = podKV.GetMetrics().WaitingQueueSize
		}
	}
	// 计算每个pod的得分
	for i, podKV := range podKVList {
		// 处理等待队列权重项：当maxWaitingRequest为0时，所有pod都没有等待请求，权重项为0
		var waitingRequestWeight float64
		if maxWaitingRequest > 0 {
			waitingRequestWeight = gamma * float64(podKV.GetMetrics().WaitingQueueSize) / float64(maxWaitingRequest)
		} else {
			waitingRequestWeight = 0
		}

		podKVList[i].Score = alpha*(1.0-podKV.KVCacheHitRate) +
			beta*podKV.GetMetrics().KVCacheUsagePercent +
			waitingRequestWeight

		// 记录每个pod的得分（DEBUG级别）
		backendPod := podKV.GetPod()
		log.FromContext(ctx).V(logutil.DEBUG).Info("Calculated pod score",
			"podAddress", backendPod.Address,
			"score", podKVList[i].Score,
			"kvCacheHitRate", podKV.KVCacheHitRate,
			"kvCacheUsagePercent", podKV.GetMetrics().KVCacheUsagePercent,
			"waitingQueueSize", podKV.GetMetrics().WaitingQueueSize,
			"maxWaitingRequest", maxWaitingRequest)
	}

	return nil
}

// podWithKVCache 是pod的扩展结构体,包含pod的kv cache命中率,仅用于Score函数内部
type podWithKVCache struct {
	types.Pod
	KVCacheHitRate float64
	Score          float64
}

type KVCacheManagerResponse struct {
	ServerScoreList []map[string]float64 `json:"server_score_list"`
	Message         string               `json:"message"`
	Status          int                  `json:"status"`
}
