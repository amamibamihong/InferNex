package common

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/types"
	logutil "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/util/logging"
)

const (
	// DefaultKVCacheNotHitRateWeight 默认KV Cache未命中率权重
	DefaultKVCacheNotHitRateWeight = 1.0
	// DefaultXPUCacheUsageWeight 默认XPU Cache使用率权重
	DefaultXPUCacheUsageWeight = 1.0
	// DefaultWaitingRequestWeight 默认等待请求数权重
	DefaultWaitingRequestWeight = 1.0
	// DefaultPrefillWaitingRequestWeight 默认Prefill等待请求数权重（PD架构）
	DefaultPrefillWaitingRequestWeight = 1.0
	// DefaultDecodeWaitingRequestWeight 默认Decode等待请求数权重（PD架构）
	DefaultDecodeWaitingRequestWeight = 1.0
	// DefaultPrefillPodScoreWeight 默认Prefill Pod得分权重（PD架构）
	DefaultPrefillPodScoreWeight = 1.0
	// DefaultDecodePodScoreWeight 默认Decode Pod得分权重（PD架构）
	DefaultDecodePodScoreWeight = 1.0
	// DefaultKVCacheManagerTimeout 默认KV cache manager请求超时时间
	DefaultKVCacheManagerTimeout = 5 * time.Second
)

// PodWithKVCache 是pod的扩展结构体,包含pod的kv cache命中率
type PodWithKVCache struct {
	types.Pod
	KVCacheHitRate float64
	Score          float64
}

// KVCacheAware 用于获取KV cache命中率的通用结构体
type KVCacheAware struct {
	managerIP   string
	managerPort int
	managerPath string
	timeout     time.Duration
}

// KVCacheAwareConfig 是KVCacheAware的配置参数
type KVCacheAwareConfig struct {
	ManagerIP   string
	ManagerPort int
	ManagerPath string
	Timeout     time.Duration
}

// NewKVCacheAware 创建新的KVCacheAware实例
func NewKVCacheAware(config KVCacheAwareConfig) *KVCacheAware {
	return &KVCacheAware{
		managerIP:   config.ManagerIP,
		managerPort: config.ManagerPort,
		managerPath: config.ManagerPath,
		timeout:     config.Timeout,
	}
}

// GetKVCacheHitRate 获取pods列表中每个pod的kv cache命中率
// 返回map[string]float64，key为pod的IP地址，value为kv cache命中率
func (k *KVCacheAware) GetKVCacheHitRate(ctx context.Context, pods []types.Pod, request *types.LLMRequest) (map[string]float64, error) {
	if len(pods) == 0 {
		return nil, errors.New("pods list is empty")
	}
	// 构建请求体
	requestData, err := k.buildRequestBody(pods, request)
	if err != nil {
		return nil, err
	}
	// 发送请求并获取响应
	response, err := k.sendRequest(ctx, requestData)
	if err != nil {
		return nil, err
	}
	// 将响应转换为map并返回
	hitRateMap := k.parseResponse(response)
	return hitRateMap, nil
}

// KVCacheManagerRequestBody 是发送给KV cache manager的请求体
type KVCacheManagerRequestBody struct {
	Model    string      `json:"model"`
	Messages interface{} `json:"messages"`
}

// KVCacheManagerResponse 是KV cache manager返回的响应
type KVCacheManagerResponse struct {
	ServerScoreList []map[string]float64 `json:"server_score_list"`
	Message         string               `json:"message"`
	Status          int                  `json:"status"`
}

func (k *KVCacheAware) buildRequestBody(pods []types.Pod, request *types.LLMRequest) (map[string]interface{}, error) {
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

	// 检查request.Body是否为nil
	if request.Body == nil {
		return nil, errors.New("request body is nil")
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

func (k *KVCacheAware) sendRequest(ctx context.Context, requestData map[string]interface{}) (KVCacheManagerResponse, error) {
	// 序列化请求体
	requestBody, err := json.Marshal(requestData)
	if err != nil {
		return KVCacheManagerResponse{}, fmt.Errorf("failed to marshal request body: %w", err)
	}
	// 构建请求URL
	requestURL := fmt.Sprintf("http://%s:%d%s", k.managerIP, k.managerPort, k.managerPath)
	// 初始化http客户端
	client := &http.Client{
		Timeout: k.timeout,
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

func (k *KVCacheAware) parseResponse(response KVCacheManagerResponse) map[string]float64 {
	scoreMap := make(map[string]float64, len(response.ServerScoreList))
	for _, serverScore := range response.ServerScoreList {
		for serverIP, hitRate := range serverScore {
			scoreMap[serverIP] = hitRate
		}
	}
	return scoreMap
}

// KVCacheAwareParameters 是kv cache aware scorer的参数结构体,来自epp配置文件
type KVCacheAwareParameters struct {
	// 得分公式中KV Cache未命中率的权重，默认为1.0;
	KVCacheHitNotRateWeight float64 `json:"kvCacheHitNotRateWeight"`
	// 得分公式中XPU Cache使用率的权重，默认为1.0;
	XPUCacheUsageWeight float64 `json:"xpuCacheUsageWeight"`
	// 得分公式中等待请求数的权重，默认为1.0;用于aggregate
	WaitingRequestWeight float64 `json:"waitingRequestWeight"`
	// PD架构下得分公式中Prefill等待请求数的权重，默认为1.0;
	PrefillWaitingRequestWeight float64 `json:"prefillWaitingRequestWeight"`
	// PD架构下得分公式中Decode等待请求数的权重，默认为1.0;
	DecodeWaitingRequestWeight float64 `json:"decodeWaitingRequestWeight"`
	// PD架构下得分公式中Prefill Pod得分权重，默认为1.0;
	PrefillPodScoreWeight float64 `json:"prefillPodScoreWeight"`
	// PD架构下得分公式中Decode Pod得分权重，默认为1.0;
	DecodePodScoreWeight float64 `json:"decodePodScoreWeight"`

	KVCacheManagerIP   string `json:"kvCacheManagerIP"`
	KVCacheManagerPort int    `json:"kvCacheManagerPort"`
	KVCacheManagerPath string `json:"kvCacheManagerPath"`
	// kv cache manager请求超时时间，默认为5秒;支持格式: 5s, 5m, 5h,etc.
	KVCacheManagerTimeout time.Duration `json:"kvCacheManagerTimeout"`
}

// KVCacheScoreWeights 是KV cache得分计算的权重参数
type KVCacheScoreWeights struct {
	// KVCacheHitNotRateWeight KV Cache未命中率的权重
	KVCacheHitNotRateWeight float64
	// XPUCacheUsageWeight XPU Cache使用率的权重
	XPUCacheUsageWeight float64
	// WaitingRequestWeight 等待请求数的权重
	WaitingRequestWeight float64
}

// calculateMaxWaitingRequest 计算所有pod中的最大等待请求数
// scoredPods: pod列表
// 返回值: 所有pod中的最大等待请求数
func CalculateMaxWaitingRequest(scoredPods []types.ScoredPod) int {
	maxWaitingRequest := 0
	for _, scoredPod := range scoredPods {
		pod := scoredPod.Pod
		metrics := pod.GetMetrics()
		if metrics != nil && metrics.WaitingQueueSize > maxWaitingRequest {
			maxWaitingRequest = metrics.WaitingQueueSize
		}
	}
	return maxWaitingRequest
}

// CalculateWaitingRequestWeight 计算等待队列权重项得分
// gamma: 等待请求数的权重
// waitingQueueSize: 当前pod的等待队列大小
// maxWaitingRequest: 所有pod中的最大等待请求数
// 返回值: 等待队列权重项得分，当maxWaitingRequest为0时返回0
func CalculateWaitingRequestWeight(gamma float64, waitingQueueSize int, maxWaitingRequest int) float64 {
	if maxWaitingRequest > 0 {
		return gamma * float64(waitingQueueSize) / float64(maxWaitingRequest)
	}
	return 0
}

// CalculatePodKVScore 根据指标和权重计算每个pod的KV cache得分
// hitRateMap: 每个pod IP地址对应的kv cache命中率
// scoredPods: 待计算得分的pods列表，得分将写入每个scoredPod.Score中
func CalculatePodKVScore(ctx context.Context, weights KVCacheScoreWeights, hitRateMap map[string]float64, scoredPods []types.ScoredPod) {
	alpha := weights.KVCacheHitNotRateWeight
	beta := weights.XPUCacheUsageWeight
	gamma := weights.WaitingRequestWeight

	// 计算最大等待请求数
	maxWaitingRequest := CalculateMaxWaitingRequest(scoredPods)

	// 计算每个pod的得分
	for i := range scoredPods {
		scoredPod := &scoredPods[i]
		pod := scoredPod.Pod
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

		// 计算等待队列权重项得分
		waitingRequestWeight := CalculateWaitingRequestWeight(gamma, waitingQueueSize, maxWaitingRequest)

		score := alpha*(1.0-hitRate) + beta*kvCacheUsagePercent + waitingRequestWeight
		scoredPod.Score = score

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
