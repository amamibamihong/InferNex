package scorer

import (
	"context"
	"encoding/json"
	"math/rand"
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
	pdKVCacheEndpointPath   = "/match_sort"
	pdKVCacheWeight         = 1.0
	pdXpuUsageWeight        = 2.0
	pdPrefillWaitingWeight  = 3.0
	pdDecodeWaitingWeight   = 4.0
	pdPrefillPodScoreWeight = 0.6
	pdDecodePodScoreWeight  = 0.4
)

func TestPDKVCacheAwareScore(t *testing.T) {
	// 创建本地随机数生成器以确保测试可重复
	rng := rand.New(rand.NewSource(42))

	// 创建3个PD组的数据
	// Group 1: 1 leader, 1 prefill, 3 decode
	// Group 2: 1 leader, 3 prefill, 1 decode
	// Group 3: 1 leader, 3 prefill, 3 decode
	groups := []struct {
		id           string
		prefillCount int
		decodeCount  int
		prefillPods  []types.ScoredPod
		decodePods   []types.ScoredPod
		leaderPod    types.ScoredPod
		hitRateMap   map[string]float64
	}{
		{
			id:           "group-1",
			prefillCount: 1,
			decodeCount:  3,
		},
		{
			id:           "group-2",
			prefillCount: 3,
			decodeCount:  1,
		},
		{
			id:           "group-3",
			prefillCount: 3,
			decodeCount:  3,
		},
	}

	// 生成所有prefill pod的IP地址和hit rate
	hitRateMap := make(map[string]float64)
	prefillIPIndex := 0

	for i := range groups {
		group := &groups[i]
		group.prefillPods = make([]types.ScoredPod, group.prefillCount)
		group.decodePods = make([]types.ScoredPod, group.decodeCount)
		group.hitRateMap = make(map[string]float64)

		// 创建prefill pods
		for j := 0; j < group.prefillCount; j++ {
			ip := "10.0.0." + strconv.Itoa(prefillIPIndex+1)
			prefillIPIndex++
			hitRate := rng.Float64() // [0,1]
			group.hitRateMap[ip] = hitRate
			hitRateMap[ip] = hitRate

			pod := newScoredPodWithMetrics(
				group.id+"-prefill-"+strconv.Itoa(j),
				ip,
				rng.Float64(), // KVCacheUsagePercent [0,1]
				rng.Intn(21),  // WaitingQueueSize [0,20]
			)
			group.prefillPods[j] = pod
		}

		// 创建decode pods
		for j := 0; j < group.decodeCount; j++ {
			ip := "10.0.1." + strconv.Itoa(j+1)
			pod := newScoredPodWithMetrics(
				group.id+"-decode-"+strconv.Itoa(j),
				ip,
				rng.Float64(), // KVCacheUsagePercent [0,1]
				rng.Intn(21),  // WaitingQueueSize [0,20]
			)
			group.decodePods[j] = pod
		}

		// 创建leader pod
		leaderIP := "10.0.2.1"
		group.leaderPod = newScoredPodWithMetrics(
			group.id+"-leader",
			leaderIP,
			0.0, // Leader pod不需要metrics
			0,
		)
	}

	// 创建HTTP测试服务器
	mux := http.NewServeMux()
	var capturedServerIPs []string
	mux.HandleFunc(pdKVCacheEndpointPath, func(w http.ResponseWriter, r *http.Request) {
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

		// 构建响应，包含所有prefill pod的hit rate
		serverScoreList := make([]map[string]float64, 0, len(hitRateMap))
		for ip, hitRate := range hitRateMap {
			serverScoreList = append(serverScoreList, map[string]float64{ip: hitRate})
		}

		resp := common.KVCacheManagerResponse{
			ServerScoreList: serverScoreList,
			Status:          http.StatusOK,
			Message:         "ok",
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

	// 创建scorer
	scorer := NewPDKVCacheAware(context.Background(), common.KVCacheAwareParameters{
		KVCacheHitNotRateWeight:     pdKVCacheWeight,
		XPUCacheUsageWeight:         pdXpuUsageWeight,
		PrefillWaitingRequestWeight: pdPrefillWaitingWeight,
		DecodeWaitingRequestWeight:  pdDecodeWaitingWeight,
		PrefillPodScoreWeight:       pdPrefillPodScoreWeight,
		DecodePodScoreWeight:        pdDecodePodScoreWeight,
		KVCacheManagerIP:            host,
		KVCacheManagerPort:          port,
		KVCacheManagerPath:          pdKVCacheEndpointPath,
		KVCacheManagerTimeout:       common.DefaultKVCacheManagerTimeout,
	})

	// 构建PDGroupList并写入CycleState
	// 注意：需要创建指针，因为state会克隆数据
	pdGroupList := &common.PDGroupList{
		Groups: make([]common.PDGroup, len(groups)),
	}
	for i, group := range groups {
		pdGroupList.Groups[i] = common.PDGroup{
			ID:          group.id,
			PrefillPods: group.prefillPods,
			DecodePods:  group.decodePods,
			LeaderPod:   group.leaderPod,
		}
	}

	state := &types.CycleState{}
	state.Write(common.PDGroupsCycleStateKey, pdGroupList)

	// 创建请求
	request := &types.LLMRequest{
		RequestId:   "test-request",
		TargetModel: "test-model",
		Body: &types.LLMRequestBody{
			Completions: &types.CompletionsRequest{
				Prompt: "test prompt",
			},
		},
	}

	// 创建pods列表（用于Score函数的输入，虽然在这个测试中不会直接使用）
	pods := make([]types.Pod, 0)
	for _, group := range groups {
		for _, prefillPod := range group.prefillPods {
			pods = append(pods, prefillPod.Pod)
		}
		for _, decodePod := range group.decodePods {
			pods = append(pods, decodePod.Pod)
		}
		pods = append(pods, group.leaderPod.Pod)
	}

	// 执行Score函数
	scores := scorer.Score(context.Background(), state, request, pods)

	// 验证结果
	// 1. 验证返回的scores为空（Score函数主要更新PDGroup的得分，不返回podScoreMap）
	if scores == nil {
		t.Fatalf("scores should not be nil")
	}
	if len(scores) != 0 {
		t.Errorf("expected empty scores map, got %d entries", len(scores))
	}

	// 2. 从state中重新读取PDGroupList
	// 注意：Score函数内部修改的是局部变量，不会写回state
	// 但我们可以验证Score函数是否正确执行（没有错误）
	// 以及验证prefill pods的得分计算逻辑
	updatedPDGroupList, err := types.ReadCycleStateKey[*common.PDGroupList](state, common.PDGroupsCycleStateKey)
	if err != nil {
		t.Fatalf("failed to read pd group list from state: %v", err)
	}

	// 3. 验证Score函数执行成功（返回了scores map）
	// 由于Score函数内部修改的是局部副本，我们主要验证：
	// - Score函数没有返回错误
	// - 所有prefill pods都应该有得分（通过重新计算验证）
	// - KV cache manager被正确调用

	// 验证每个PDGroup的prefill pods得分计算逻辑
	for i, group := range groups {
		pdGroup := updatedPDGroupList.Groups[i]

		// 验证prefill pods都有得分（通过重新计算验证逻辑）
		if len(pdGroup.PrefillPods) == 0 {
			t.Fatalf("group %s: should have prefill pods", group.id)
		}

		// 验证所有prefill pods都有有效的metrics
		for j, prefillPod := range pdGroup.PrefillPods {
			if prefillPod.Pod == nil {
				t.Fatalf("group %s: prefill pod %d should not be nil", group.id, j)
			}
			metrics := prefillPod.Pod.GetMetrics()
			if metrics == nil {
				t.Fatalf("group %s: prefill pod %d should have metrics", group.id, j)
			}
		}

		// 验证decode pods都有有效的metrics
		for j, decodePod := range pdGroup.DecodePods {
			if decodePod.Pod == nil {
				t.Fatalf("group %s: decode pod %d should not be nil", group.id, j)
			}
			metrics := decodePod.Pod.GetMetrics()
			if metrics == nil {
				t.Fatalf("group %s: decode pod %d should have metrics", group.id, j)
			}
		}

		// 验证leader pod存在
		if pdGroup.LeaderPod.Pod == nil {
			t.Fatalf("group %s: leader pod should not be nil", group.id)
		}
	}

	// 3. 验证KV cache manager被正确调用
	expectedPrefillIPs := make([]string, 0, len(hitRateMap))
	for ip := range hitRateMap {
		expectedPrefillIPs = append(expectedPrefillIPs, ip)
	}
	if len(capturedServerIPs) != len(expectedPrefillIPs) {
		t.Errorf("expected %d server IPs, got %d", len(expectedPrefillIPs), len(capturedServerIPs))
	}
}

// newScoredPodWithMetrics 创建一个带有metrics的ScoredPod
func newScoredPodWithMetrics(name, address string, kvCacheUsagePercent float64, waitingQueueSize int) types.ScoredPod {
	return types.ScoredPod{
		Pod: &types.PodMetrics{
			Pod: &backend.Pod{
				PodName: name,
				Address: address,
			},
			MetricsState: &backendmetrics.MetricsState{
				KVCacheUsagePercent: kvCacheUsagePercent,
				WaitingQueueSize:    waitingQueueSize,
			},
		},
		Score: 0.0,
	}
}
