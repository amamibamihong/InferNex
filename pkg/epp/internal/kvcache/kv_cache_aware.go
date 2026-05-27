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

package kvcache

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/log"
	logutil "sigs.k8s.io/gateway-api-inference-extension/pkg/common/observability/logging"
	fwkscheduling "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/scheduling"

	"hermes-router/pkg/epp/internal/endpointmeta"
)

const (
	// DefaultKVCacheNotHitRateWeight is the default weight for KV cache not hit rate.
	DefaultKVCacheNotHitRateWeight = 1.0
	// DefaultXPUCacheUsageWeight is the default weight for XPU cache usage metric.
	DefaultXPUCacheUsageWeight = 1.0
	// DefaultWaitingRequestWeight is the default weight for waiting request metric,
	// used for aggregate architecture inference backends.
	DefaultWaitingRequestWeight = 1.0
	// DefaultPrefillWaitingRequestWeight is the default weight for Prefill pod waiting request metric,
	// used for PD architecture inference backends.
	DefaultPrefillWaitingRequestWeight = 1.0
	// DefaultDecodeWaitingRequestWeight is the default weight for Decode pod waiting request metric,
	// used for PD architecture inference backends.
	DefaultDecodeWaitingRequestWeight = 1.0
	// DefaultPrefillPodScoreWeight is the default weight for Prefill pod final score,
	// used for PD architecture inference backends.
	DefaultPrefillPodScoreWeight = 1.0
	// DefaultDecodePodScoreWeight is the default weight for Decode pod final score,
	// used for PD architecture inference backends.
	DefaultDecodePodScoreWeight = 1.0
	// DefaultKVCacheManagerTimeout is the default timeout for KV cache manager requests.
	DefaultKVCacheManagerTimeout = 5 * time.Second
)

// DurationInSeconds unmarshals JSON numbers as seconds and converts them to time.Duration.
// JSON value should be in seconds (for example, 15 for 15 seconds).
type DurationInSeconds time.Duration

// UnmarshalJSON implements json.Unmarshaler.
func (duration *DurationInSeconds) UnmarshalJSON(data []byte) error {
	var seconds float64
	if err := json.Unmarshal(data, &seconds); err != nil {
		return err
	}
	*duration = DurationInSeconds(time.Duration(seconds * float64(time.Second)))
	return nil
}

// Duration returns the time.Duration value.
func (duration DurationInSeconds) Duration() time.Duration {
	return time.Duration(duration)
}

// KVCacheAwareParameters is the parameter struct for KV cache aware scorer.
type KVCacheAwareParameters struct {
	KVCacheNotHitRateWeight     float64 `json:"kvCacheHitNotRateWeight"`
	XPUCacheUsageWeight         float64 `json:"xpuCacheUsageWeight"`
	WaitingRequestWeight        float64 `json:"waitingRequestWeight"`
	PrefillWaitingRequestWeight float64 `json:"prefillWaitingRequestWeight"`
	DecodeWaitingRequestWeight  float64 `json:"decodeWaitingRequestWeight"`
	PrefillPodScoreWeight       float64 `json:"prefillPodScoreWeight"`
	DecodePodScoreWeight        float64 `json:"decodePodScoreWeight"`

	KVCacheManagerIP   string `json:"kvCacheManagerIP"`
	KVCacheManagerPort int    `json:"kvCacheManagerPort"`
	KVCacheManagerPath string `json:"kvCacheManagerPath"`

	// KVCacheManagerTimeout is the timeout for KV cache manager requests in seconds.
	KVCacheManagerTimeout DurationInSeconds `json:"kvCacheManagerTimeout"`
}

// KVCacheAware gets KV-cache hit rates via the external KV-cache manager.
type KVCacheAware struct {
	managerIP   string
	managerPort int
	managerPath string
	timeout     time.Duration
	client      *http.Client
}

// NewKVCacheAware creates a new KVCacheAware instance.
func NewKVCacheAware(managerIP string, managerPort int, managerPath string, timeout time.Duration) *KVCacheAware {
	return &KVCacheAware{
		managerIP:   managerIP,
		managerPort: managerPort,
		managerPath: managerPath,
		timeout:     timeout,
		client:      &http.Client{Timeout: timeout},
	}
}

// GetKVCacheHitRate gets the KV-cache hit rate for each pod in the list.
func (kvCacheAware *KVCacheAware) GetKVCacheHitRate(
	ctx context.Context,
	pods []fwkscheduling.Endpoint,
	request *fwkscheduling.LLMRequest,
) (map[string]float64, error) {
	hitRateMap := make(map[string]float64)
	if len(pods) == 0 {
		return hitRateMap, fmt.Errorf("pods list is empty")
	}

	requestData, err := kvCacheAware.buildRequestBody(pods, request)
	if err != nil {
		return hitRateMap, err
	}

	response, err := kvCacheAware.sendRequest(ctx, requestData)
	if err != nil {
		return hitRateMap, err
	}

	return kvCacheAware.parseResponse(response), nil
}

// KVCacheManagerRequestBody is the request body sent to the KV-cache manager.
type KVCacheManagerRequestBody struct {
	Model string `json:"model"`
	// Messages contains the inference content from LLMRequest,
	// supporting both Completions and ChatCompletions request types.
	Messages interface{} `json:"messages"`
}

// KVCacheManagerResponse is the response body from the KV-cache manager.
type KVCacheManagerResponse struct {
	// ServerScoreList is the list of hit rates keyed by pod IP.
	ServerScoreList []map[string]float64 `json:"server_score_list"`
	Message         string               `json:"message"`
	Status          int                  `json:"status"`
}

// buildRequestBody builds the request body for the KV-cache manager.
func (kvCacheAware *KVCacheAware) buildRequestBody(
	pods []fwkscheduling.Endpoint,
	request *fwkscheduling.LLMRequest,
) (map[string]interface{}, error) {
	if request == nil {
		return nil, fmt.Errorf("llm request is nil")
	}
	if len(pods) == 0 {
		return nil, fmt.Errorf("pods list is empty")
	}

	serverIPs := make([]string, 0, len(pods))
	for _, pod := range pods {
		address := endpointmeta.EndpointAddress(pod)
		if address == "" {
			return nil, fmt.Errorf("endpoint address is empty")
		}
		serverIPs = append(serverIPs, address)
	}

	if request.Body == nil {
		return nil, fmt.Errorf("request body is nil")
	}

	var messages interface{}
	if request.Body.ChatCompletions != nil {
		messages = request.Body.ChatCompletions.Messages
	} else if request.Body.Completions != nil {
		messages = request.Body.Completions.Prompt.PlainText()
	} else {
		return nil, fmt.Errorf("unsupported request body type: neither Completions nor ChatCompletions")
	}

	requestBody := KVCacheManagerRequestBody{
		Model:    request.TargetModel,
		Messages: messages,
	}

	return map[string]interface{}{
		"server_ip": serverIPs,
		"body":      requestBody,
	}, nil
}

// sendRequest sends the request to the KV-cache manager and returns the response body.
func (kvCacheAware *KVCacheAware) sendRequest(
	ctx context.Context,
	requestData map[string]interface{},
) (KVCacheManagerResponse, error) {
	requestBody, err := json.Marshal(requestData)
	if err != nil {
		return KVCacheManagerResponse{}, fmt.Errorf("failed to marshal request body: %w", err)
	}

	requestURL := fmt.Sprintf("http://%s:%d%s", kvCacheAware.managerIP, kvCacheAware.managerPort, kvCacheAware.managerPath)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, requestURL, bytes.NewBuffer(requestBody))
	if err != nil {
		return KVCacheManagerResponse{}, fmt.Errorf("failed to create request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")

	client := kvCacheAware.client
	if client == nil {
		client = &http.Client{Timeout: kvCacheAware.timeout}
		kvCacheAware.client = client
	}

	response, err := client.Do(request)
	if err != nil {
		return KVCacheManagerResponse{}, fmt.Errorf("request failed: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return KVCacheManagerResponse{}, fmt.Errorf("response status is not OK: %s", response.Status)
	}

	var responseBody KVCacheManagerResponse
	if err := json.NewDecoder(response.Body).Decode(&responseBody); err != nil {
		return KVCacheManagerResponse{}, fmt.Errorf("failed to decode response body: %w", err)
	}

	serverScoreListJSON, err := json.Marshal(responseBody.ServerScoreList)
	if err != nil {
		return KVCacheManagerResponse{}, fmt.Errorf("failed to marshal server score list: %w", err)
	}

	log.FromContext(ctx).V(logutil.DEBUG).Info("Successfully received response from KV cache manager",
		"url", requestURL,
		"status", responseBody.Status,
		"message", responseBody.Message,
		"serverCount", len(responseBody.ServerScoreList),
		"serverScoreList", string(serverScoreListJSON),
	)

	return responseBody, nil
}

// parseResponse parses the response body into a pod-IP keyed hit-rate map.
func (kvCacheAware *KVCacheAware) parseResponse(response KVCacheManagerResponse) map[string]float64 {
	scoreMap := make(map[string]float64, len(response.ServerScoreList))
	for _, serverScore := range response.ServerScoreList {
		for serverIP, hitRate := range serverScore {
			scoreMap[serverIP] = hitRate
		}
	}
	return scoreMap
}

// CalculateMaxWaitingRequest returns the maximum waiting request count among all pods.
func CalculateMaxWaitingRequest(scoredPods []fwkscheduling.ScoredEndpoint) int {
	maxWaitingRequest := 0
	for _, scoredPod := range scoredPods {
		if scoredPod.Endpoint == nil {
			continue
		}
		metrics := scoredPod.Endpoint.GetMetrics()
		if metrics != nil && metrics.WaitingQueueSize > maxWaitingRequest {
			maxWaitingRequest = metrics.WaitingQueueSize
		}
	}
	return maxWaitingRequest
}

// CalculateWaitingRequestWeight calculates the waiting queue weight score.
func CalculateWaitingRequestWeight(gamma float64, waitingQueueSize int, maxWaitingRequest int) float64 {
	if maxWaitingRequest > 0 {
		return gamma * float64(waitingQueueSize) / float64(maxWaitingRequest)
	}
	return 0
}

// KVCacheScoreWeights contains weights for calculating KV-cache scores.
type KVCacheScoreWeights struct {
	KVCacheNotHitRateWeight float64
	XPUCacheUsageWeight     float64
	WaitingRequestWeight    float64
}

// CalculatePodKVScore calculates KV-cache scores for each pod based on metrics and weights.
func CalculatePodKVScore(
	ctx context.Context,
	weights KVCacheScoreWeights,
	hitRateMap map[string]float64,
	scoredPods []fwkscheduling.ScoredEndpoint,
) {
	alpha := weights.KVCacheNotHitRateWeight
	beta := weights.XPUCacheUsageWeight
	gamma := weights.WaitingRequestWeight

	maxWaitingRequest := CalculateMaxWaitingRequest(scoredPods)

	for index := range scoredPods {
		scoredPod := &scoredPods[index]
		if scoredPod.Endpoint == nil {
			continue
		}

		address := endpointmeta.EndpointAddress(scoredPod.Endpoint)
		hitRate := hitRateMap[address]

		metrics := scoredPod.Endpoint.GetMetrics()
		var kvCacheUsagePercent float64
		var waitingQueueSize int
		if metrics != nil {
			kvCacheUsagePercent = metrics.KVCacheUsagePercent
			waitingQueueSize = metrics.WaitingQueueSize
		}

		waitingRequestWeight := CalculateWaitingRequestWeight(gamma, waitingQueueSize, maxWaitingRequest)
		score := alpha*(1.0-hitRate) + beta*kvCacheUsagePercent + waitingRequestWeight
		scoredPod.Score = score

		log.FromContext(ctx).V(logutil.DEBUG).Info("Calculated pod score",
			"podAddress", address,
			"score", score,
			"kvCacheHitRate", hitRate,
			"kvCacheUsagePercent", kvCacheUsagePercent,
			"waitingQueueSize", waitingQueueSize,
			"maxWaitingRequest", maxWaitingRequest,
		)
	}
}
