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
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	metav1types "k8s.io/apimachinery/pkg/types"
	fwkdl "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/datalayer"
	fwkscheduling "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/scheduling"
)

const (
	testManagerIP   = "127.0.0.1"
	testManagerPort = 8080
	testManagerPath = "/kvcache"
	testTimeout     = 5 * time.Second

	testNamespace          = "default"
	testInferencePort      = "8080"
	testMetricsPort        = "9090"
	testPod1Name           = "pod-1"
	testPod1IP             = "10.0.0.1"
	testPod2Name           = "pod-2"
	testPod2IP             = "10.0.0.2"
	testHitRate1           = 0.8
	testHitRate2           = 0.5
	testModelName          = "test-model"
	testPrompt             = "test prompt"
	testRequestID          = "test-request-id"
	testResponseStatus     = 200
	testResponseMessage    = "success"
	testHTTPMethodPost     = "POST"
	expectedHitRate        = 2
	expectedServerIPs      = 2
	testWaitingQueueSize1  = 10
	testWaitingQueueSize2  = 20
	testWaitingQueueSize3  = 15
	testWeightGamma        = 1.0
	testWaitingQueueSize   = 10
	testMaxWaitingRequest  = 20
	testExpectedWeight     = 0.5
	testWeightTolerance    = 1e-6
	testZeroMax            = 0
	testKVCacheHitWeight   = 1.0
	testXPUCacheWeight     = 2.0
	testWaitingWeight      = 3.0
	testKVCacheUsagePct    = 0.3
	testHitRate            = 0.7
	testErrorStatus        = 500
	testChatMessageRole    = "user"
	testChatMessageContent = "hello"
)

func TestDurationInSecondsUnmarshalJSON(t *testing.T) {
	var duration DurationInSeconds
	if err := duration.UnmarshalJSON([]byte("2.5")); err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if duration.Duration() != 2500*time.Millisecond {
		t.Fatalf("expected 2.5 seconds, got %v", duration.Duration())
	}
}

func TestNewKVCacheAware(t *testing.T) {
	kvCacheAware := NewKVCacheAware(testManagerIP, testManagerPort, testManagerPath, testTimeout)

	if kvCacheAware == nil {
		t.Fatal("NewKVCacheAware returned nil")
	}
	if kvCacheAware.managerIP != testManagerIP {
		t.Errorf("expected managerIP %s, got %s", testManagerIP, kvCacheAware.managerIP)
	}
	if kvCacheAware.managerPort != testManagerPort {
		t.Errorf("expected managerPort %d, got %d", testManagerPort, kvCacheAware.managerPort)
	}
	if kvCacheAware.managerPath != testManagerPath {
		t.Errorf("expected managerPath %s, got %s", testManagerPath, kvCacheAware.managerPath)
	}
	if kvCacheAware.timeout != testTimeout {
		t.Errorf("expected timeout %v, got %v", testTimeout, kvCacheAware.timeout)
	}
	if kvCacheAware.client == nil {
		t.Fatal("expected reusable HTTP client to be initialized")
	}
}

func TestGetKVCacheHitRateEmptyPods(t *testing.T) {
	kvCacheAware := NewKVCacheAware(testManagerIP, testManagerPort, testManagerPath, testTimeout)
	ctx := context.Background()
	request := &fwkscheduling.LLMRequest{RequestId: "test-request"}

	_, err := kvCacheAware.GetKVCacheHitRate(ctx, []fwkscheduling.Endpoint{}, request)
	if err == nil {
		t.Fatal("expected error for empty pods list, got nil")
	}
}

func TestGetKVCacheHitRateSuccess(t *testing.T) {
	server, capturedServerIPs := setupMockKVCacheServer(t)
	defer server.Close()

	host, port := parseServerURL(t, server.URL)
	kvCacheAware := NewKVCacheAware(host, port, testManagerPath, testTimeout)
	pod1 := newTestEndpoint(testPod1Name, testPod1IP)
	pod2 := newTestEndpoint(testPod2Name, testPod2IP)
	request := &fwkscheduling.LLMRequest{
		RequestId:   testRequestID,
		TargetModel: testModelName,
		Body: &fwkscheduling.LLMRequestBody{
			Completions: &fwkscheduling.CompletionsRequest{Prompt: fwkscheduling.Prompt{Raw: testPrompt}},
		},
	}

	hitRateMap, err := kvCacheAware.GetKVCacheHitRate(context.Background(), []fwkscheduling.Endpoint{pod1, pod2}, request)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(hitRateMap) != expectedHitRate {
		t.Fatalf("expected 2 hit rates, got %d", len(hitRateMap))
	}
	if hitRateMap[testPod1IP] != testHitRate1 {
		t.Errorf("expected hit rate %f for pod1, got %f", testHitRate1, hitRateMap[testPod1IP])
	}
	if hitRateMap[testPod2IP] != testHitRate2 {
		t.Errorf("expected hit rate %f for pod2, got %f", testHitRate2, hitRateMap[testPod2IP])
	}
	if len(*capturedServerIPs) != expectedServerIPs {
		t.Fatalf("expected 2 server IPs, got %d", len(*capturedServerIPs))
	}
}

func TestBuildRequestBodyNilRequest(t *testing.T) {
	kvCacheAware := NewKVCacheAware(testManagerIP, testManagerPort, testManagerPath, testTimeout)
	pod := newTestEndpoint(testPod1Name, testPod1IP)

	_, err := kvCacheAware.buildRequestBody([]fwkscheduling.Endpoint{pod}, nil)
	if err == nil {
		t.Fatal("expected error for nil request, got nil")
	}
}

func TestBuildRequestBodyEmptyPods(t *testing.T) {
	kvCacheAware := NewKVCacheAware(testManagerIP, testManagerPort, testManagerPath, testTimeout)
	request := &fwkscheduling.LLMRequest{RequestId: testRequestID}

	_, err := kvCacheAware.buildRequestBody([]fwkscheduling.Endpoint{}, request)
	if err == nil {
		t.Fatal("expected error for empty pods, got nil")
	}
}

func TestBuildRequestBodyNilPod(t *testing.T) {
	kvCacheAware := NewKVCacheAware(testManagerIP, testManagerPort, testManagerPath, testTimeout)
	request := &fwkscheduling.LLMRequest{RequestId: testRequestID}
	var pod fwkscheduling.Endpoint

	_, err := kvCacheAware.buildRequestBody([]fwkscheduling.Endpoint{pod}, request)
	if err == nil {
		t.Fatal("expected error for nil pod, got nil")
	}
}

func TestBuildRequestBodyNilBody(t *testing.T) {
	kvCacheAware := NewKVCacheAware(testManagerIP, testManagerPort, testManagerPath, testTimeout)
	request := &fwkscheduling.LLMRequest{RequestId: testRequestID}
	pod := newTestEndpoint(testPod1Name, testPod1IP)

	_, err := kvCacheAware.buildRequestBody([]fwkscheduling.Endpoint{pod}, request)
	if err == nil {
		t.Fatal("expected error for nil request body, got nil")
	}
}

func TestBuildRequestBodyCompletions(t *testing.T) {
	kvCacheAware := newTestKVCacheAware()
	pod := newTestEndpoint(testPod1Name, testPod1IP)
	request := newTestLLMRequest(&fwkscheduling.LLMRequestBody{
		Completions: &fwkscheduling.CompletionsRequest{Prompt: fwkscheduling.Prompt{Raw: testPrompt}},
	})

	requestData, err := kvCacheAware.buildRequestBody([]fwkscheduling.Endpoint{pod}, request)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	serverIPs, ok := requestData["server_ip"].([]string)
	if !ok || len(serverIPs) != 1 || serverIPs[0] != testPod1IP {
		t.Errorf("unexpected server IPs: %v", serverIPs)
	}
	body, ok := requestData["body"].(KVCacheManagerRequestBody)
	if !ok {
		t.Fatal("request body type assertion failed")
	}
	if body.Model != testModelName {
		t.Errorf("expected model %s, got %s", testModelName, body.Model)
	}
	if body.Messages != testPrompt {
		t.Errorf("expected prompt %q, got %#v", testPrompt, body.Messages)
	}
}

func TestBuildRequestBodyChatCompletions(t *testing.T) {
	kvCacheAware := NewKVCacheAware(testManagerIP, testManagerPort, testManagerPath, testTimeout)
	pod := newTestEndpoint(testPod1Name, testPod1IP)
	messages := []fwkscheduling.Message{{
		Role: testChatMessageRole,
		Content: fwkscheduling.Content{
			Raw: testChatMessageContent,
		},
	}}
	request := &fwkscheduling.LLMRequest{
		RequestId:   testRequestID,
		TargetModel: testModelName,
		Body: &fwkscheduling.LLMRequestBody{
			ChatCompletions: &fwkscheduling.ChatCompletionsRequest{Messages: messages},
		},
	}

	requestData, err := kvCacheAware.buildRequestBody([]fwkscheduling.Endpoint{pod}, request)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	body, ok := requestData["body"].(KVCacheManagerRequestBody)
	if !ok {
		t.Fatal("request body type assertion failed")
	}
	if body.Model != testModelName {
		t.Errorf("expected model %s, got %s", testModelName, body.Model)
	}
	decodedMessages, ok := body.Messages.([]fwkscheduling.Message)
	if !ok || len(decodedMessages) != 1 || decodedMessages[0].Content.PlainText() != testChatMessageContent {
		t.Fatalf("unexpected chat completion messages: %#v", body.Messages)
	}
}

func TestBuildRequestBodyUnsupportedType(t *testing.T) {
	kvCacheAware := newTestKVCacheAware()
	pod := newTestEndpoint(testPod1Name, testPod1IP)
	request := newTestLLMRequest(&fwkscheduling.LLMRequestBody{})

	_, err := kvCacheAware.buildRequestBody([]fwkscheduling.Endpoint{pod}, request)
	if err == nil {
		t.Fatal("expected error for unsupported request type, got nil")
	}
}

func TestSendRequestSuccess(t *testing.T) {
	host, port, closeFn := newTestKVCacheAwareServer(t, func(w http.ResponseWriter, r *http.Request) {
		resp := KVCacheManagerResponse{
			ServerScoreList: []map[string]float64{{testPod1IP: testHitRate1}},
			Status:          testResponseStatus,
			Message:         testResponseMessage,
		}
		if err := json.NewEncoder(w).Encode(resp); err != nil {
			t.Fatalf("failed to encode response: %v", err)
		}
	})
	defer closeFn()

	kvCacheAware := NewKVCacheAware(host, port, testManagerPath, testTimeout)
	requestData := map[string]interface{}{
		"server_ip": []string{testPod1IP},
		"body":      KVCacheManagerRequestBody{Model: testModelName, Messages: testPrompt},
	}
	response, err := kvCacheAware.sendRequest(context.Background(), requestData)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if response.Status != testResponseStatus {
		t.Errorf("expected status %d, got %d", testResponseStatus, response.Status)
	}
	if len(response.ServerScoreList) != 1 {
		t.Errorf("expected 1 server score, got %d", len(response.ServerScoreList))
	}
}

func TestSendRequestNonOKStatus(t *testing.T) {
	host, port, closeFn := newTestKVCacheAwareServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(testErrorStatus)
	})
	defer closeFn()

	kvCacheAware := NewKVCacheAware(host, port, testManagerPath, testTimeout)
	requestData := map[string]interface{}{
		"server_ip": []string{testPod1IP},
		"body":      map[string]interface{}{},
	}

	_, err := kvCacheAware.sendRequest(context.Background(), requestData)
	if err == nil {
		t.Fatal("expected error for non-OK status, got nil")
	}
}

func TestSendRequestHonorsCanceledContext(t *testing.T) {
	host, port, closeFn := newTestKVCacheAwareServer(t, func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("server should not receive a request from a canceled context")
	})
	defer closeFn()

	kvCacheAware := NewKVCacheAware(host, port, testManagerPath, testTimeout)
	requestData := map[string]interface{}{
		"server_ip": []string{testPod1IP},
		"body":      map[string]interface{}{},
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := kvCacheAware.sendRequest(ctx, requestData)
	if err == nil {
		t.Fatal("expected canceled context to abort request")
	}
}

func TestParseResponse(t *testing.T) {
	kvCacheAware := NewKVCacheAware(testManagerIP, testManagerPort, testManagerPath, testTimeout)
	response := KVCacheManagerResponse{
		ServerScoreList: []map[string]float64{{testPod1IP: testHitRate1}, {testPod2IP: testHitRate2}},
		Status:          testResponseStatus,
		Message:         testResponseMessage,
	}

	hitRateMap := kvCacheAware.parseResponse(response)
	if len(hitRateMap) != expectedHitRate {
		t.Fatalf("expected 2 hit rates, got %d", len(hitRateMap))
	}
	if hitRateMap[testPod1IP] != testHitRate1 {
		t.Errorf("expected hit rate %f for pod1, got %f", testHitRate1, hitRateMap[testPod1IP])
	}
	if hitRateMap[testPod2IP] != testHitRate2 {
		t.Errorf("expected hit rate %f for pod2, got %f", testHitRate2, hitRateMap[testPod2IP])
	}
}

func TestParseResponseEmpty(t *testing.T) {
	kvCacheAware := NewKVCacheAware(testManagerIP, testManagerPort, testManagerPath, testTimeout)
	response := KVCacheManagerResponse{ServerScoreList: []map[string]float64{}}

	hitRateMap := kvCacheAware.parseResponse(response)
	if len(hitRateMap) != 0 {
		t.Fatalf("expected 0 hit rates, got %d", len(hitRateMap))
	}
}

func TestCalculateMaxWaitingRequest(t *testing.T) {
	pod1 := newTestScoredEndpoint(testPod1Name, testPod1IP, 0)
	pod1.Endpoint.GetMetrics().WaitingQueueSize = testWaitingQueueSize1
	pod2 := newTestScoredEndpoint(testPod2Name, testPod2IP, 0)
	pod2.Endpoint.GetMetrics().WaitingQueueSize = testWaitingQueueSize2
	pod3 := newTestScoredEndpoint("pod-3", "10.0.0.3", 0)
	pod3.Endpoint.GetMetrics().WaitingQueueSize = testWaitingQueueSize3

	maxWaitingRequest := CalculateMaxWaitingRequest([]fwkscheduling.ScoredEndpoint{pod1, pod2, pod3})
	if maxWaitingRequest != testWaitingQueueSize2 {
		t.Errorf("expected max waiting request %d, got %d", testWaitingQueueSize2, maxWaitingRequest)
	}
}

func TestCalculateMaxWaitingRequestWithNilMetrics(t *testing.T) {
	pod1 := newTestScoredEndpoint(testPod1Name, testPod1IP, 0)
	pod1.Endpoint.GetMetrics().WaitingQueueSize = testWaitingQueueSize1
	pod2 := newTestScoredEndpoint(testPod2Name, testPod2IP, 0)
	pod2.Endpoint = fwkscheduling.NewEndpoint(pod2.Endpoint.GetMetadata(), nil, pod2.Endpoint.Clone())

	maxWaitingRequest := CalculateMaxWaitingRequest([]fwkscheduling.ScoredEndpoint{pod1, pod2})
	if maxWaitingRequest != testWaitingQueueSize1 {
		t.Errorf("expected max waiting request %d, got %d", testWaitingQueueSize1, maxWaitingRequest)
	}
}

func TestCalculateMaxWaitingRequestEmpty(t *testing.T) {
	var scoredPods []fwkscheduling.ScoredEndpoint

	maxWaitingRequest := CalculateMaxWaitingRequest(scoredPods)
	if maxWaitingRequest != 0 {
		t.Errorf("expected max waiting request 0, got %d", maxWaitingRequest)
	}
}

func TestCalculateWaitingRequestWeight(t *testing.T) {
	weight := CalculateWaitingRequestWeight(testWeightGamma, testWaitingQueueSize, testMaxWaitingRequest)
	if weight < testExpectedWeight-testWeightTolerance || weight > testExpectedWeight+testWeightTolerance {
		t.Errorf("expected weight %f, got %f", testExpectedWeight, weight)
	}
}

func TestCalculateWaitingRequestWeightZeroMax(t *testing.T) {
	weight := CalculateWaitingRequestWeight(testWeightGamma, testWaitingQueueSize, testZeroMax)
	if weight != testZeroMax {
		t.Errorf("expected weight %d, got %f", testZeroMax, weight)
	}
}

func TestCalculatePodKVScore(t *testing.T) {
	pod1 := newTestEndpoint(testPod1Name, testPod1IP)
	pod1.GetMetrics().KVCacheUsagePercent = testKVCacheUsagePct
	pod1.GetMetrics().WaitingQueueSize = testWaitingQueueSize
	hitRateMap := map[string]float64{testPod1IP: testHitRate}

	score := calcScoreForEndpoint(t, pod1, hitRateMap)
	expectedScore := testKVCacheHitWeight*(1.0-testHitRate) +
		testXPUCacheWeight*testKVCacheUsagePct +
		testWaitingWeight*1.0
	assertApproxScore(t, score, expectedScore)
}

func TestCalculatePodKVScoreNilPod(t *testing.T) {
	var pod fwkscheduling.Endpoint

	score := calcScoreForEndpoint(t, pod, map[string]float64{})
	assertApproxScore(t, score, 0.0)
}

func TestCalculatePodKVScoreNilMetrics(t *testing.T) {
	pod := newTestEndpoint(testPod1Name, testPod1IP)
	pod = fwkscheduling.NewEndpoint(pod.GetMetadata(), nil, pod.Clone())

	score := calcScoreForEndpoint(t, pod, map[string]float64{testPod1IP: testHitRate})
	expectedScore := testKVCacheHitWeight * (1.0 - testHitRate)
	assertApproxScore(t, score, expectedScore)
}

func newTestKVCacheAwareServer(t *testing.T, handler http.HandlerFunc) (string, int, func()) {
	t.Helper()
	server := httptest.NewServer(handler)
	host, port := parseServerURL(t, server.URL)
	return host, port, server.Close
}

func newTestKVCacheAware() *KVCacheAware {
	return NewKVCacheAware(testManagerIP, testManagerPort, testManagerPath, testTimeout)
}

func newTestEndpoint(name, addr string) fwkscheduling.Endpoint {
	return newTestScoredEndpoint(name, addr, 0).Endpoint
}

func newTestLLMRequest(body *fwkscheduling.LLMRequestBody) *fwkscheduling.LLMRequest {
	return &fwkscheduling.LLMRequest{
		RequestId:   testRequestID,
		TargetModel: testModelName,
		Body:        body,
	}
}

func defaultKVScoreWeights() KVCacheScoreWeights {
	return KVCacheScoreWeights{
		KVCacheNotHitRateWeight: testKVCacheHitWeight,
		XPUCacheUsageWeight:     testXPUCacheWeight,
		WaitingRequestWeight:    testWaitingWeight,
	}
}

func calcScoreForEndpoint(t *testing.T, endpoint fwkscheduling.Endpoint, hitRateMap map[string]float64) float64 {
	t.Helper()
	scoredPods := []fwkscheduling.ScoredEndpoint{{Endpoint: endpoint, Score: 0.0}}
	CalculatePodKVScore(context.Background(), defaultKVScoreWeights(), hitRateMap, scoredPods)
	return scoredPods[0].Score
}

func assertApproxScore(t *testing.T, got, expected float64) {
	t.Helper()
	if got < expected-testWeightTolerance || got > expected+testWeightTolerance {
		t.Errorf("expected score %f, got %f", expected, got)
	}
}

func setupMockKVCacheServer(t *testing.T) (*httptest.Server, *[]string) {
	mux := http.NewServeMux()
	var capturedServerIPs []string
	mux.HandleFunc(testManagerPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != testHTTPMethodPost {
			t.Fatalf("expected %s method, got %s", testHTTPMethodPost, r.Method)
		}
		var req struct {
			ServerIP []string        `json:"server_ip"`
			Body     json.RawMessage `json:"body"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("failed to decode request body: %v", err)
		}
		capturedServerIPs = req.ServerIP
		resp := KVCacheManagerResponse{
			ServerScoreList: []map[string]float64{{testPod1IP: testHitRate1}, {testPod2IP: testHitRate2}},
			Status:          testResponseStatus,
			Message:         testResponseMessage,
		}
		if err := json.NewEncoder(w).Encode(resp); err != nil {
			t.Fatalf("failed to encode response: %v", err)
		}
	})
	server := httptest.NewServer(mux)
	return server, &capturedServerIPs
}

func parseServerURL(t *testing.T, serverURL string) (string, int) {
	parsedURL, err := url.Parse(serverURL)
	if err != nil {
		t.Fatalf("failed to parse test server url: %v", err)
	}
	host, portStr, err := net.SplitHostPort(parsedURL.Host)
	if err != nil {
		t.Fatalf("failed to split host/port: %v", err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatalf("failed to convert port: %v", err)
	}
	return host, port
}

func newTestScoredEndpoint(name, address string, score float64) fwkscheduling.ScoredEndpoint {
	metrics := fwkdl.NewMetrics()
	metrics.WaitingQueueSize = 2
	metrics.KVCacheUsagePercent = 0.5

	metadata := &fwkdl.EndpointMetadata{
		NamespacedName: metav1types.NamespacedName{Namespace: testNamespace, Name: name},
		PodName:        name,
		Address:        address,
		Port:           testInferencePort,
		MetricsHost:    address + ":" + testMetricsPort,
	}

	return fwkscheduling.ScoredEndpoint{
		Endpoint: fwkscheduling.NewEndpoint(metadata, metrics, fwkdl.NewAttributes()),
		Score:    score,
	}
}
