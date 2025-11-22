package scorer

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"testing"

	"hermes-router/pkg/plugins/common"
	"hermes-router/pkg/plugins/filter"

	backend "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/backend"
	backendmetrics "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/backend/metrics"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/requestcontrol"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/types"
)

const (
	testPDLabelName      = "test/pdRole"
	testPDGroupLabelName = "test/pdGroupID"
	testTPLabelName      = "test/pdTP"
	testRolePrefill      = "prefill"
	testRoleDecode       = "decode"
	testRoleLeader       = "leader"
)

func assertFloatApproxEqual(t *testing.T, got, want float64) {
	t.Helper()
	tolerance := 1e-6 * math.Max(1.0, math.Abs(want))
	if math.Abs(got-want) > tolerance {
		t.Fatalf("got %f, want %f (tolerance=%f)", got, want, tolerance)
	}
}

func TestCalculateActiveFactors(t *testing.T) {
	t.Run("basic_distribution", func(t *testing.T) {
		// given
		pdb := &PDBucket{}
		groupLoads := []float64{2.0, 3.0, 5.0}

		// when
		activeFactors, minFactor, maxFactor := pdb.calculateActiveFactors(groupLoads)

		// then
		total := 10.0
		expected := []float64{
			2.0 / (total + 1e-6),
			3.0 / (total + 1e-6),
			5.0 / (total + 1e-6),
		}
		for i := range expected {
			assertFloatApproxEqual(t, activeFactors[i], expected[i])
		}
		assertFloatApproxEqual(t, minFactor, expected[0])
		assertFloatApproxEqual(t, maxFactor, expected[2])
	})

	t.Run("all_zero_loads", func(t *testing.T) {
		// given
		pdb := &PDBucket{}
		groupLoads := []float64{0, 0}

		// when
		activeFactors, minFactor, maxFactor := pdb.calculateActiveFactors(groupLoads)

		// then
		for _, factor := range activeFactors {
			if factor != 0 {
				t.Fatalf("expected zero active factor, got %f", factor)
			}
		}
		if minFactor != 0 || maxFactor != 0 {
			t.Fatalf("expected zero min/max active factor, got min=%f max=%f", minFactor, maxFactor)
		}
	})
}

func TestCalculateTPFactors(t *testing.T) {
	t.Run("tp_share_biases_scores", func(t *testing.T) {
		// given
		pdb := &PDBucket{
			alpha: 0.7,
			beta:  0.3,
		}
		groupPrefillTP := []float64{1, 4}
		totalPrefillTP := 5.0
		activeFactors := []float64{0.4, 0.6}
		requestLength := 100
		bucketSeperateLength := 1000.0

		// when
		tpFactors := pdb.calculateTPFactors(groupPrefillTP, totalPrefillTP, bucketSeperateLength, requestLength)
		finalScores := pdb.calculateFinalScores(activeFactors, tpFactors)

		// then
		assertFloatApproxEqual(t, finalScores[0], 0.199)
		assertFloatApproxEqual(t, finalScores[1], 0.501)
	})

	t.Run("larger_tp_share_gets_higher_score", func(t *testing.T) {
		// given
		pdb := &PDBucket{
			alpha: 0.5,
			beta:  0.5,
		}
		groupPrefillTP := []float64{1, 2}
		totalPrefillTP := 3.0
		activeFactors := []float64{0.5, 0.5}
		requestLength := 100
		bucketSeperateLength := 200.0

		// when
		tpFactors := pdb.calculateTPFactors(groupPrefillTP, totalPrefillTP, bucketSeperateLength, requestLength)
		finalScores := pdb.calculateFinalScores(activeFactors, tpFactors)

		// then
		if !(finalScores[1] > finalScores[0]) {
			t.Fatalf("expected second group to have higher score, got group1=%f group2=%f",
				finalScores[0], finalScores[1])
		}
	})
}

// 辅助函数：将 Pod 列表转换为 ScoredPod 列表
func toScoredPods(pods []types.Pod) []types.ScoredPod {
	scoredPods := make([]types.ScoredPod, len(pods))
	for i, pod := range pods {
		scoredPods[i] = types.ScoredPod{Pod: pod, Score: 0.0}
	}
	return scoredPods
}

func TestScorePDGroupList(t *testing.T) {
	t.Run("imbalanced_load_uses_active_factors", func(t *testing.T) {
		// given
		pdb := &PDBucket{
			alpha:                0.6,
			beta:                 0.4,
			bucketSeperateLength: 1000.0,
			activeTokens:         make(map[string]float64),
			prefillTPSize:        make(map[string]int),
		}
		group1, group2 := buildTwoPDGroupsPods(1, 4)
		pdGroupList := common.PDGroupList{
			Groups: []common.PDGroup{
				{
					ID:          group1.groupID,
					PrefillPods: toScoredPods(group1.prefillPods()),
					DecodePods:  toScoredPods([]types.Pod{group1.decodePod}),
					LeaderPod:   types.ScoredPod{Pod: group1.leaderPod, Score: 0.0},
				},
				{
					ID:          group2.groupID,
					PrefillPods: toScoredPods(group2.prefillPods()),
					DecodePods:  toScoredPods([]types.Pod{group2.decodePod}),
					LeaderPod:   types.ScoredPod{Pod: group2.leaderPod, Score: 0.0},
				},
			},
		}
		group1.applyPrefillTPSizeTo(pdb.prefillTPSize)
		group2.applyPrefillTPSizeTo(pdb.prefillTPSize)

		// 令 group-1 负载远高于 group-2，触发“直接使用 active factors”路径
		pdb.activeTokens[group1.prefillName] = 600
		pdb.activeTokens[group1.decodeName] = 0
		pdb.activeTokens[group2.prefillName] = 50
		pdb.activeTokens[group2.decodeName] = 50

		// when
		scored := pdb.scorePDGroupList(pdGroupList, 200)

		// then
		loadG1 := pdb.activeTokens[group1.prefillName] + pdb.activeTokens[group1.decodeName]
		loadG2 := pdb.activeTokens[group2.prefillName] + pdb.activeTokens[group2.decodeName]
		totalLoad := loadG1 + loadG2 + 1e-6
		expectedActive := []float64{
			loadG1 / totalLoad,
			loadG2 / totalLoad,
		}
		for i, want := range expectedActive {
			assertFloatApproxEqual(t, scored.Groups[i].LeaderPod.Score, want)
		}
	})

	t.Run("balanced_load_applies_tp_factors", func(t *testing.T) {
		// given
		alpha := 0.6
		beta := 0.4
		requestLength := 100
		bucketSeperateLength := 1000.0
		pdb := &PDBucket{
			alpha:                alpha,
			beta:                 beta,
			bucketSeperateLength: bucketSeperateLength,
			activeTokens:         make(map[string]float64),
			prefillTPSize:        make(map[string]int),
		}
		group1, group2 := buildTwoPDGroupsPods(1, 4)
		group1.applyPrefillTPSizeTo(pdb.prefillTPSize)
		group2.applyPrefillTPSizeTo(pdb.prefillTPSize)
		pdGroupList := common.PDGroupList{
			Groups: []common.PDGroup{
				{
					ID:          group1.groupID,
					PrefillPods: toScoredPods(group1.prefillPods()),
					DecodePods:  toScoredPods([]types.Pod{group1.decodePod}),
					LeaderPod:   types.ScoredPod{Pod: group1.leaderPod, Score: 0.0},
				},
				{
					ID:          group2.groupID,
					PrefillPods: toScoredPods(group2.prefillPods()),
					DecodePods:  toScoredPods([]types.Pod{group2.decodePod}),
					LeaderPod:   types.ScoredPod{Pod: group2.leaderPod, Score: 0.0},
				},
			},
		}
		// 令两个 PD 组的负载接近，触发需要 TP 因子加权的路径
		pdb.activeTokens[group1.prefillName] = 120
		pdb.activeTokens[group1.decodeName] = 80
		pdb.activeTokens[group2.prefillName] = 130
		pdb.activeTokens[group2.decodeName] = 70
		// when
		scored := pdb.scorePDGroupList(pdGroupList, requestLength)

		// then
		decodeCount := func(group common.PDGroup) float64 {
			if len(group.DecodePods) == 0 {
				return 1
			}
			return float64(len(group.DecodePods))
		}
		loadGroup1 := (pdb.activeTokens[group1.prefillName] + pdb.activeTokens[group1.decodeName]) / decodeCount(pdGroupList.Groups[0])
		loadGroup2 := (pdb.activeTokens[group2.prefillName] + pdb.activeTokens[group2.decodeName]) / decodeCount(pdGroupList.Groups[1])
		totalLoad := loadGroup1 + loadGroup2 + 1e-6

		activeFactors := []float64{
			loadGroup1 / totalLoad,
			loadGroup2 / totalLoad,
		}

		totalPrefillTP := float64(group1.totalPrefillTP() + group2.totalPrefillTP())
		avgTPShare := 1.0 / float64(len(pdGroupList.Groups))
		requestLengthFactor := 1.0 - float64(requestLength)/bucketSeperateLength
		tpFactors := []float64{
			(float64(group1.totalPrefillTP())/totalPrefillTP - avgTPShare) * requestLengthFactor,
			(float64(group2.totalPrefillTP())/totalPrefillTP - avgTPShare) * requestLengthFactor,
		}
		expectedScores := []float64{
			alpha*activeFactors[0] + beta*tpFactors[0],
			alpha*activeFactors[1] + beta*tpFactors[1],
		}

		for i, want := range expectedScores {
			assertFloatApproxEqual(t, scored.Groups[i].LeaderPod.Score, want)
		}
	})
}

func TestUpdateBucketSeperateLength(t *testing.T) {
	t.Run("moves_towards_request_length", func(t *testing.T) {
		// given
		pdb := &PDBucket{
			decayFactor:          0.8,
			bucketSeperateLength: 1000.0,
		}

		// when
		pdb.updateBucketSeperateLength(400)

		// then
		assertFloatApproxEqual(t, pdb.bucketSeperateLength, 880.0)

		// when: 连续更新
		pdb.updateBucketSeperateLength(1600)

		// then
		assertFloatApproxEqual(t, pdb.bucketSeperateLength, 1024.0)
	})
}

func TestPDBucketEndToEnd(t *testing.T) {
	t.Run("two_pd_groups_multiple_requests", func(t *testing.T) {
		// given
		ctx := context.Background()

		params := &scorerPDBucketParameters{
			Alpha:                0.6,
			Beta:                 0.4,
			DecayFactor:          0.9,
			BucketSeperateLength: 1000.0,
		}
		pdb := NewPDBucket(ctx, params)
		if pdb == nil {
			t.Fatalf("expected non-nil PDBucket instance")
		}

		// 构造两个 PDGroup 的 pods，并通过 FilterByPDLabel 写入 CycleState
		podsGroup1, podsGroup2 := buildTwoPDGroupsPods(1, 4)
		allPods := append(podsGroup1.allPods(), podsGroup2.allPods()...)

		state := types.NewCycleState()
		rawParams := []byte(`{
			"pdLabelName": "` + testPDLabelName + `",
			"pdGroupLabelName": "` + testPDGroupLabelName + `",
			"prefillValue": "` + testRolePrefill + `",
			"decodeValue": "` + testRoleDecode + `",
			"leaderValue": "` + testRoleLeader + `"
		}`)
		pdFilter := filter.NewFilterByPDLabel(ctx, "test-filter", rawParams)

		filtered := pdFilter.Filter(ctx, state, &types.LLMRequest{RequestId: "req-initial"}, allPods)
		if len(filtered) != len(allPods) {
			t.Fatalf("expected %d pods after filter, got %d", len(allPods), len(filtered))
		}

		pdGroupList, err := types.ReadCycleStateKey[*common.PDGroupList](state, common.PDGroupsCycleStateKey)
		if err != nil {
			t.Fatalf("failed to read PDGroupList from cycle state: %v", err)
		}
		if pdGroupList == nil || len(pdGroupList.Groups) != 2 {
			t.Fatalf("expected 2 PD groups, got %d", len(pdGroupList.Groups))
		}

		// 设置不同的 prefillTPSize 以触发 TP 分配逻辑
		podsGroup1.applyPrefillTPSizeTo(pdb.prefillTPSize)
		podsGroup2.applyPrefillTPSizeTo(pdb.prefillTPSize)

		// 第一个请求：短请求长度，activeTokens 初始为 0，期望根据 tpShare 选择 group-1
		req1 := newCompletionsRequest("req-1", 100)
		_ = pdb.Score(ctx, state, req1, allPods)

		pdGroupListAfterScore1, err := types.ReadCycleStateKey[*common.PDGroupList](state, common.PDGroupsCycleStateKey)
		if err != nil {
			t.Fatalf("failed to read PDGroupList after first Score: %v", err)
		}
		if len(pdGroupListAfterScore1.Groups) != 2 {
			t.Fatalf("expected 2 PD groups after first Score, got %d", len(pdGroupListAfterScore1.Groups))
		}
		group1Score := pdGroupListAfterScore1.Groups[0].LeaderPod.Score
		group2Score := pdGroupListAfterScore1.Groups[1].LeaderPod.Score
		if group1Score >= group2Score {
			t.Fatalf("expected group1 score < group2 score for first request, got group1=%f, group2=%f", group1Score, group2Score)
		}

		pickRes1 := pdb.Pick(ctx, state, nil)
		if pickRes1 == nil || len(pickRes1.TargetPods) != 3 {
			t.Fatalf("expected 3 target pods from first Pick, got %v", pickRes1)
		}
		leader1 := pickRes1.TargetPods[0].GetPod()
		prefill1 := pickRes1.TargetPods[1].GetPod()
		decode1 := pickRes1.TargetPods[2].GetPod()
		if leader1.PodName != podsGroup1.leaderName || prefill1.PodName != podsGroup1.prefillName || decode1.PodName != podsGroup1.decodeName {
			t.Fatalf("expected group1 pods selected for first request, got leader=%s, prefill=%s, decode=%s",
				leader1.PodName, prefill1.PodName, decode1.PodName)
		}

		schedulingResult1 := &types.SchedulingResult{
			ProfileResults: map[string]*types.ProfileRunResult{
				"pd-profile": pickRes1,
			},
			PrimaryProfileName: "pd-profile",
		}
		pdb.PreRequest(ctx, req1, schedulingResult1)

		if len(pdb.inflight) != 1 {
			t.Fatalf("expected 1 inflight record after first PreRequest, got %d", len(pdb.inflight))
		}
		route1, ok := pdb.inflight[req1.RequestId]
		if !ok {
			t.Fatalf("missing inflight entry for request %s", req1.RequestId)
		}
		if route1.leaderPodName != podsGroup1.leaderName || route1.prefillPodName != podsGroup1.prefillName || route1.decodePodName != podsGroup1.decodeName {
			t.Fatalf("unexpected inflight route for first request: %+v", route1)
		}
		if pdb.activeTokens[podsGroup1.prefillName] <= 0 || pdb.activeTokens[podsGroup1.decodeName] <= 0 {
			t.Fatalf("expected positive active tokens for group1 pods after first PreRequest, got prefill=%f, decode=%f",
				pdb.activeTokens[podsGroup1.prefillName], pdb.activeTokens[podsGroup1.decodeName])
		}
		if pdb.activeTokens[podsGroup2.prefillName] != 0 || pdb.activeTokens[podsGroup2.decodeName] != 0 {
			t.Fatalf("expected zero active tokens for group2 pods before second request, got prefill=%f, decode=%f",
				pdb.activeTokens[podsGroup2.prefillName], pdb.activeTokens[podsGroup2.decodeName])
		}

		// 第二个请求：更长的请求长度，期望由于 group1 activeTokens 较高而选择 group-2
		req2 := newCompletionsRequest("req-2", 900)
		_ = pdb.Score(ctx, state, req2, allPods)

		pdGroupListAfterScore2, err := types.ReadCycleStateKey[*common.PDGroupList](state, common.PDGroupsCycleStateKey)
		if err != nil {
			t.Fatalf("failed to read PDGroupList after second Score: %v", err)
		}
		if len(pdGroupListAfterScore2.Groups) != 2 {
			t.Fatalf("expected 2 PD groups after second Score, got %d", len(pdGroupListAfterScore2.Groups))
		}
		group1Score2 := pdGroupListAfterScore2.Groups[0].LeaderPod.Score
		group2Score2 := pdGroupListAfterScore2.Groups[1].LeaderPod.Score
		if group2Score2 >= group1Score2 {
			t.Fatalf("expected group2 score < group1 score for second request, got group1=%f, group2=%f", group1Score2, group2Score2)
		}

		pickRes2 := pdb.Pick(ctx, state, nil)
		if pickRes2 == nil || len(pickRes2.TargetPods) != 3 {
			t.Fatalf("expected 3 target pods from second Pick, got %v", pickRes2)
		}
		leader2 := pickRes2.TargetPods[0].GetPod()
		prefill2 := pickRes2.TargetPods[1].GetPod()
		decode2 := pickRes2.TargetPods[2].GetPod()
		if leader2.PodName != podsGroup2.leaderName || prefill2.PodName != podsGroup2.prefillName || decode2.PodName != podsGroup2.decodeName {
			t.Fatalf("expected group2 pods selected for second request, got leader=%s, prefill=%s, decode=%s",
				leader2.PodName, prefill2.PodName, decode2.PodName)
		}

		schedulingResult2 := &types.SchedulingResult{
			ProfileResults: map[string]*types.ProfileRunResult{
				"pd-profile": pickRes2,
			},
			PrimaryProfileName: "pd-profile",
		}
		pdb.PreRequest(ctx, req2, schedulingResult2)

		if len(pdb.inflight) != 2 {
			t.Fatalf("expected 2 inflight records after second PreRequest, got %d", len(pdb.inflight))
		}
		if _, ok := pdb.inflight[req2.RequestId]; !ok {
			t.Fatalf("missing inflight entry for request %s", req2.RequestId)
		}
		if pdb.activeTokens[podsGroup2.prefillName] <= 0 || pdb.activeTokens[podsGroup2.decodeName] <= 0 {
			t.Fatalf("expected positive active tokens for group2 pods after second PreRequest, got prefill=%f, decode=%f",
				pdb.activeTokens[podsGroup2.prefillName], pdb.activeTokens[podsGroup2.decodeName])
		}

		// when: 完成第一个请求，调用 ResponseComplete
		pdb.ResponseComplete(ctx, req1, &requestcontrol.Response{}, nil)

		// then: 第一个请求从 inflight 中移除，对应 tokens 归零，第二个请求仍然在 inflight 中
		if len(pdb.inflight) != 1 {
			t.Fatalf("expected 1 inflight record after completing first request, got %d", len(pdb.inflight))
		}
		if _, ok := pdb.inflight[req1.RequestId]; ok {
			t.Fatalf("expected inflight entry for request %s to be removed", req1.RequestId)
		}
		if _, ok := pdb.inflight[req2.RequestId]; !ok {
			t.Fatalf("expected inflight entry for request %s to remain", req2.RequestId)
		}
		if pdb.activeTokens[podsGroup1.prefillName] != 0 || pdb.activeTokens[podsGroup1.decodeName] != 0 {
			t.Fatalf("expected zero active tokens for group1 pods after first ResponseComplete, got prefill=%f, decode=%f",
				pdb.activeTokens[podsGroup1.prefillName], pdb.activeTokens[podsGroup1.decodeName])
		}

		// 完成第二个请求
		pdb.ResponseComplete(ctx, req2, &requestcontrol.Response{}, nil)
		if len(pdb.inflight) != 0 {
			t.Fatalf("expected no inflight records after completing second request, got %d", len(pdb.inflight))
		}
		if pdb.activeTokens[podsGroup2.prefillName] != 0 || pdb.activeTokens[podsGroup2.decodeName] != 0 {
			t.Fatalf("expected zero active tokens for group2 pods after second ResponseComplete, got prefill=%f, decode=%f",
				pdb.activeTokens[podsGroup2.prefillName], pdb.activeTokens[podsGroup2.decodeName])
		}

		// 校验请求头中已经注入 PD header，保证 PreRequest->InjectPDHeadersFromRoute 的链路正常
		if req1.Headers[common.PrefillPodHeader] == "" || req1.Headers[common.DecodePodHeader] == "" {
			t.Fatalf("expected PD headers to be injected for first request, got headers=%v", req1.Headers)
		}
		if req2.Headers[common.PrefillPodHeader] == "" || req2.Headers[common.DecodePodHeader] == "" {
			t.Fatalf("expected PD headers to be injected for second request, got headers=%v", req2.Headers)
		}
	})
}

type pdGroupPods struct {
	groupID     string
	leaderName  string
	prefillName string
	decodeName  string

	leaderPod types.Pod
	decodePod types.Pod

	prefillPod        types.Pod
	extraPrefillPods  []types.Pod
	extraPrefillNames []string

	prefillTPSizes map[string]int
}

func (p pdGroupPods) allPods() []types.Pod {
	pods := []types.Pod{p.leaderPod, p.prefillPod, p.decodePod}
	pods = append(pods, p.extraPrefillPods...)
	return pods
}

func (p pdGroupPods) prefillPods() []types.Pod {
	pods := []types.Pod{p.prefillPod}
	return append(pods, p.extraPrefillPods...)
}

func (p pdGroupPods) applyPrefillTPSizeTo(target map[string]int) {
	for name, size := range p.prefillTPSizes {
		target[name] = size
	}
}

func (p pdGroupPods) totalPrefillTP() int {
	total := 0
	for _, size := range p.prefillTPSizes {
		total += size
	}
	return total
}

func buildTwoPDGroupsPods(tpSizes ...int) (pdGroupPods, pdGroupPods) {
	group1TP := 1
	group2PrimaryTP := 4
	group2SecondaryTP := 2
	if len(tpSizes) > 0 && tpSizes[0] > 0 {
		group1TP = tpSizes[0]
	}
	if len(tpSizes) > 1 && tpSizes[1] > 0 {
		group2PrimaryTP = tpSizes[1]
	}
	if len(tpSizes) > 2 && tpSizes[2] > 0 {
		group2SecondaryTP = tpSizes[2]
	}
	return buildPDGroupPodsWithTPSizes("group-1", []int{group1TP}),
		buildPDGroupPodsWithTPSizes("group-2", []int{group2PrimaryTP, group2SecondaryTP})
}

func buildPDGroupPodsWithTPSizes(groupID string, prefillTPSizes []int) pdGroupPods {
	if len(prefillTPSizes) == 0 {
		prefillTPSizes = []int{1}
	}
	leaderName := groupID + "-leader"
	decodeName := groupID + "-decode"

	leaderPod := newLabeledPod(leaderName, groupID, testRoleLeader, 0)
	decodePod := newLabeledPod(decodeName, groupID, testRoleDecode, 0)

	prefillPods := make([]types.Pod, len(prefillTPSizes))
	prefillNames := make([]string, len(prefillTPSizes))
	prefillTPMap := make(map[string]int, len(prefillTPSizes))
	for i, size := range prefillTPSizes {
		name := fmt.Sprintf("%s-prefill", groupID)
		if i > 0 {
			name = fmt.Sprintf("%s-prefill-%d", groupID, i+1)
		}
		pod := newLabeledPod(name, groupID, testRolePrefill, size)
		prefillPods[i] = pod
		prefillNames[i] = name
		prefillTPMap[name] = tpSizeFromLabel(pod)
	}

	extraPods := []types.Pod{}
	extraNames := []string{}
	if len(prefillPods) > 1 {
		extraPods = append(extraPods, prefillPods[1:]...)
		extraNames = append(extraNames, prefillNames[1:]...)
	}

	return pdGroupPods{
		groupID:           groupID,
		leaderName:        leaderName,
		prefillName:       prefillNames[0],
		decodeName:        decodeName,
		leaderPod:         leaderPod,
		prefillPod:        prefillPods[0],
		decodePod:         decodePod,
		extraPrefillPods:  extraPods,
		extraPrefillNames: extraNames,
		prefillTPSizes:    prefillTPMap,
	}
}

func newLabeledPod(podName, groupID, roleValue string, tpSize int) types.Pod {
	labels := map[string]string{
		testPDLabelName:      roleValue,
		testPDGroupLabelName: groupID,
	}
	if tpSize > 0 && roleValue == testRolePrefill {
		labels[testTPLabelName] = strconv.Itoa(tpSize)
	}

	return &types.PodMetrics{
		Pod: &backend.Pod{
			PodName: podName,
			Labels:  labels,
		},
		MetricsState: &backendmetrics.MetricsState{},
	}
}

func tpSizeFromLabel(pod types.Pod) int {
	if pod == nil || pod.GetPod() == nil {
		return 1
	}
	if val, ok := pod.GetPod().Labels[testTPLabelName]; ok {
		if size, err := strconv.Atoi(val); err == nil && size > 0 {
			return size
		}
	}
	return 1
}

func newCompletionsRequest(requestID string, promptLength int) *types.LLMRequest {
	prompt := make([]rune, promptLength)
	for i := range prompt {
		prompt[i] = 'a'
	}

	return &types.LLMRequest{
		RequestId: requestID,
		Body: &types.LLMRequestBody{
			Completions: &types.CompletionsRequest{
				Prompt: string(prompt),
			},
		},
	}
}
