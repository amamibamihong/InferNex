package scorer

import (
	"context"
	"encoding/json"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"

	"hermes-router/pkg/plugins/common"

	backend "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/backend"
	backendmetrics "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/backend/metrics"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/types"
)

const (
	kvCacheEndpointPath = "/kvcache"
	kvCacheWeight       = 1.0
	xpuUsageWeight      = 2.0
	waitingWeight       = 3.0
	unitScoreValue      = 1.0
	scoreDelta          = 1e-6
)

const (
	primaryPodName         = "pod-1"
	primaryPodIP           = "10.0.0.1"
	primaryKVCacheHitRate  = 0.8
	primaryKVCacheUsage    = 0.1
	primaryWaitingRequests = 10

	secondaryPodName         = "pod-2"
	secondaryPodIP           = "10.0.0.2"
	secondaryKVCacheHitRate  = 0.5
	secondaryKVCacheUsage    = 0.2
	secondaryWaitingRequests = 20

	primaryRequestID  = "request-primary"
	okResponseMessage = "ok"
)

func TestAggKVCacheAwareScore(t *testing.T) {
	mux := http.NewServeMux()
	var capturedServerIPs []string
	mux.HandleFunc(kvCacheEndpointPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("expected POST method, got %s", r.Method)
		}

		var req struct {
			ServerIP []string        `json:"server_ip"`
			Body     json.RawMessage `json:"body"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("failed to decode request body: %v", err)
		}
		capturedServerIPs = req.ServerIP

		resp := common.KVCacheManagerResponse{
			ServerScoreList: []map[string]float64{
				{primaryPodIP: primaryKVCacheHitRate},
				{secondaryPodIP: secondaryKVCacheHitRate},
			},
			Status:  http.StatusOK,
			Message: okResponseMessage,
		}
		if err := json.NewEncoder(w).Encode(resp); err != nil {
			t.Fatalf("failed to encode response: %v", err)
		}
	})

	server := httptest.NewServer(mux)
	defer server.Close()

	serverURL, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("failed to parse test server url: %v", err)
	}
	host, portStr, err := net.SplitHostPort(serverURL.Host)
	if err != nil {
		t.Fatalf("failed to split host/port: %v", err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatalf("failed to convert port: %v", err)
	}

	scorer := NewAggKVCacheAware(context.Background(), common.KVCacheAwareParameters{
		KVCacheHitNotRateWeight: kvCacheWeight,
		XPUCacheUsageWeight:     xpuUsageWeight,
		WaitingRequestWeight:    waitingWeight,
		KVCacheManagerIP:        host,
		KVCacheManagerPort:      port,
		KVCacheManagerPath:      kvCacheEndpointPath,
		KVCacheManagerTimeout:   common.DefaultKVCacheManagerTimeout,
	})

	pod1 := &types.PodMetrics{
		Pod: &backend.Pod{
			PodName: primaryPodName,
			Address: primaryPodIP,
		},
		MetricsState: &backendmetrics.MetricsState{
			WaitingQueueSize:    primaryWaitingRequests,
			KVCacheUsagePercent: primaryKVCacheUsage,
		},
	}
	pod2 := &types.PodMetrics{
		Pod: &backend.Pod{
			PodName: secondaryPodName,
			Address: secondaryPodIP,
		},
		MetricsState: &backendmetrics.MetricsState{
			WaitingQueueSize:    secondaryWaitingRequests,
			KVCacheUsagePercent: secondaryKVCacheUsage,
		},
	}

	pods := []types.Pod{pod1, pod2}

	request := &types.LLMRequest{
		RequestId:   primaryRequestID,
		TargetModel: "test-model",
		Body: &types.LLMRequestBody{
			Completions: &types.CompletionsRequest{
				Prompt: "test prompt",
			},
		},
	}
	scores := scorer.Score(context.Background(), &types.CycleState{}, request, pods)

	if len(scores) != len(pods) {
		t.Fatalf("expected %d scores, got %d", len(pods), len(scores))
	}

	expectedIPs := []string{primaryPodIP, secondaryPodIP}
	if !sameStringSlice(capturedServerIPs, expectedIPs) {
		t.Fatalf("expected server IPs %v, got %v", expectedIPs, capturedServerIPs)
	}

	expectedScores := map[types.Pod]float64{
		pod1: kvCacheWeight*(unitScoreValue-primaryKVCacheHitRate) +
			xpuUsageWeight*primaryKVCacheUsage +
			waitingWeight*(float64(primaryWaitingRequests)/float64(secondaryWaitingRequests)),
		pod2: kvCacheWeight*(unitScoreValue-secondaryKVCacheHitRate) +
			xpuUsageWeight*secondaryKVCacheUsage +
			waitingWeight*(float64(secondaryWaitingRequests)/float64(secondaryWaitingRequests)),
	}

	for pod, want := range expectedScores {
		got, ok := scores[pod]
		if !ok {
			t.Fatalf("missing score for pod %v", pod)
		}
		if math.Abs(got-want) > scoreDelta {
			t.Fatalf("unexpected score for pod %v: want %.4f, got %.4f", pod, want, got)
		}
	}
}

const (
	errorPodIP        = "10.0.0.3"
	errorPodName      = "pod-error"
	errorRequestID    = "request-error"
	errorWaitingQueue = 5
	errorResponseBody = "error"
)

func TestAggKVCacheAwareScoreKVManagerError(t *testing.T) {
	errorServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, errorResponseBody, http.StatusInternalServerError)
	}))
	defer errorServer.Close()

	serverURL, err := url.Parse(errorServer.URL)
	if err != nil {
		t.Fatalf("failed to parse test server url: %v", err)
	}
	host, portStr, err := net.SplitHostPort(serverURL.Host)
	if err != nil {
		t.Fatalf("failed to split host/port: %v", err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatalf("failed to convert port: %v", err)
	}

	scorer := NewAggKVCacheAware(context.Background(), common.KVCacheAwareParameters{
		KVCacheHitNotRateWeight: kvCacheWeight,
		XPUCacheUsageWeight:     xpuUsageWeight,
		WaitingRequestWeight:    waitingWeight,
		KVCacheManagerIP:        host,
		KVCacheManagerPort:      port,
		KVCacheManagerPath:      "",
		KVCacheManagerTimeout:   common.DefaultKVCacheManagerTimeout,
	})

	pod := &types.PodMetrics{
		Pod: &backend.Pod{
			PodName: errorPodName,
			Address: errorPodIP,
		},
		MetricsState: &backendmetrics.MetricsState{
			WaitingQueueSize:    errorWaitingQueue,
			KVCacheUsagePercent: primaryKVCacheUsage,
		},
	}

	request := &types.LLMRequest{
		RequestId:   errorRequestID,
		TargetModel: "test-model",
		Body: &types.LLMRequestBody{
			Completions: &types.CompletionsRequest{
				Prompt: "test prompt",
			},
		},
	}
	scores := scorer.Score(context.Background(), &types.CycleState{}, request, []types.Pod{pod})

	if len(scores) != 0 {
		t.Fatalf("expected no scores due to kv manager error, got %d", len(scores))
	}
}

func sameStringSlice(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
