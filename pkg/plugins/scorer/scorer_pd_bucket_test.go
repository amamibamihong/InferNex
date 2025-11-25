package scorer

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"sync"
	"testing"

	"hermes-router/pkg/plugins/common"

	backend "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/backend"
	backendmetrics "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/backend/metrics"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/plugins"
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

func TestNewPDBucketValidParameters(t *testing.T) {
	t.Run("valid_parameters", func(t *testing.T) {
		// given
		ctx := context.Background()
		params := &scorerPDBucketParameters{
			Alpha:                0.5,
			Beta:                 0.5,
			DecayFactor:          0.5,
			BucketSeperateLength: 10.0,
		}

		// when
		pdb := NewPDBucket(ctx, params)

		// then
		if pdb == nil {
			t.Fatal("expected non-nil PDBucket")
		}
		if pdb.alpha != params.Alpha {
			t.Errorf("alpha = %f, want %f", pdb.alpha, params.Alpha)
		}
		if pdb.beta != params.Beta {
			t.Errorf("beta = %f, want %f", pdb.beta, params.Beta)
		}
		if pdb.decayFactor != params.DecayFactor {
			t.Errorf("decayFactor = %f, want %f", pdb.decayFactor, params.DecayFactor)
		}
		if pdb.bucketSeperateLength != params.BucketSeperateLength {
			t.Errorf("bucketSeperateLength = %f, want %f", pdb.bucketSeperateLength, params.BucketSeperateLength)
		}
		if pdb.typedName.Type != PDBucketType {
			t.Errorf("typedName.Type = %s, want %s", pdb.typedName.Type, PDBucketType)
		}
		if pdb.activeTokens == nil {
			t.Error("expected activeTokens to be initialized")
		}
		if pdb.prefillTPSize == nil {
			t.Error("expected prefillTPSize to be initialized")
		}
		if pdb.inflight == nil {
			t.Error("expected inflight to be initialized")
		}
	})
}

func TestNewPDBucketInvalidParameters(t *testing.T) {
	// given
	ctx := context.Background()
	base := scorerPDBucketParameters{
		Alpha:                0.5,
		Beta:                 0.5,
		DecayFactor:          0.5,
		BucketSeperateLength: 10.0,
	}

	testCases := []struct {
		name   string
		params *scorerPDBucketParameters
	}{
		{
			name:   "nil_params",
			params: nil,
		},
		{
			name: "alpha_zero",
			params: func() *scorerPDBucketParameters {
				p := base
				p.Alpha = 0
				return &p
			}(),
		},
		{
			name: "alpha_gt_one",
			params: func() *scorerPDBucketParameters {
				p := base
				p.Alpha = 1.1
				return &p
			}(),
		},
		{
			name: "beta_zero",
			params: func() *scorerPDBucketParameters {
				p := base
				p.Beta = 0
				return &p
			}(),
		},
		{
			name: "beta_gt_one",
			params: func() *scorerPDBucketParameters {
				p := base
				p.Beta = 1.1
				return &p
			}(),
		},
		{
			name: "decayFactor_zero",
			params: func() *scorerPDBucketParameters {
				p := base
				p.DecayFactor = 0
				return &p
			}(),
		},
		{
			name: "decayFactor_gt_one",
			params: func() *scorerPDBucketParameters {
				p := base
				p.DecayFactor = 1.1
				return &p
			}(),
		},
		{
			name: "bucketSeperateLength_non_positive",
			params: func() *scorerPDBucketParameters {
				p := base
				p.BucketSeperateLength = 0
				return &p
			}(),
		},
	}

	for _, tc := range testCases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			// when
			pdb := NewPDBucket(ctx, tc.params)

			// then
			if pdb != nil {
				t.Errorf("expected nil PDBucket for case %q, got non-nil", tc.name)
			}
		})
	}
}

func TestPDBucketTypedNameAndWithName(t *testing.T) {
	t.Run("with_name_updates_typed_name", func(t *testing.T) {
		// given
		pdb := &PDBucket{
			typedName: plugins.TypedName{
				Type: PDBucketType,
				Name: "",
			},
		}

		// when
		const name = "test-pd-bucket"
		pdb.WithName(name)

		// then
		typed := pdb.TypedName()
		if typed.Name != name {
			t.Errorf("typedName.Name = %s, want %s", typed.Name, name)
		}
		if typed.Type != PDBucketType {
			t.Errorf("typedName.Type = %s, want %s", typed.Type, PDBucketType)
		}
	})
}

func TestPDBucketPreRequestNoPrimaryRoute(t *testing.T) {
	// given
	ctx := context.Background()
	pdb := &PDBucket{
		activeTokens:  make(map[string]float64),
		prefillTPSize: make(map[string]int),
		inflight:      make(map[string]*requestRoute),
	}
	req := newCompletionsRequest("req-no-route", 100)

	// when
	pdb.PreRequest(ctx, req, nil)

	// then
	if len(pdb.inflight) != 0 {
		t.Fatalf("expected no inflight records when route is nil, got %d", len(pdb.inflight))
	}
	if len(pdb.activeTokens) != 0 {
		t.Fatalf("expected no activeTokens updated when route is nil, got %v", pdb.activeTokens)
	}
	if req.Headers != nil {
		t.Fatalf("expected no headers injected when route is nil, got %v", req.Headers)
	}
}

func TestPDBucketPreRequestUpdateTokensAndHeaders(t *testing.T) {
	// given
	ctx := context.Background()
	pdb := &PDBucket{
		activeTokens:  make(map[string]float64),
		prefillTPSize: make(map[string]int),
		inflight:      make(map[string]*requestRoute),
	}

	podsGroup1, _ := buildTwoPDGroupsPods(2, 2)
	reqID := "req-1"
	requestLength := 100
	req := newCompletionsRequest(reqID, requestLength)

	// 构造一个包含 (leader, prefill, decode) 的 primary profile 结果
	profileResult := &types.ProfileRunResult{
		TargetPods: []types.Pod{
			podsGroup1.leaderPod,
			podsGroup1.prefillPod,
			podsGroup1.decodePod,
		},
	}
	schedulingResult := &types.SchedulingResult{
		ProfileResults: map[string]*types.ProfileRunResult{
			"pd-profile": profileResult,
		},
		PrimaryProfileName: "pd-profile",
	}

	// when
	pdb.PreRequest(ctx, req, schedulingResult)

	// then
	// 1. inflight 记录正确
	if len(pdb.inflight) != 1 {
		t.Fatalf("expected 1 inflight record, got %d", len(pdb.inflight))
	}
	route, ok := pdb.inflight[reqID]
	if !ok {
		t.Fatalf("expected inflight entry for request %s", reqID)
	}
	if route.leaderPodName != podsGroup1.leaderName ||
		route.prefillPodName != podsGroup1.prefillName ||
		route.decodePodName != podsGroup1.decodeName {
		t.Fatalf("unexpected inflight route, got %+v, want leader=%s prefill=%s decode=%s",
			route, podsGroup1.leaderName, podsGroup1.prefillName, podsGroup1.decodeName)
	}

	// 2. activeTokens 按预期更新
	expectedPrefillTokens := (float64(requestLength)/4.0)*0.0345 + 120.0745
	expectedDecodeTokens := float64(requestLength)

	assertFloatApproxEqual(t, pdb.activeTokens[podsGroup1.prefillName], expectedPrefillTokens)
	assertFloatApproxEqual(t, pdb.activeTokens[podsGroup1.decodeName], expectedDecodeTokens)

	if route.prefillTokensAdded != expectedPrefillTokens {
		t.Errorf("prefillTokensAdded = %f, want %f", route.prefillTokensAdded, expectedPrefillTokens)
	}
	if route.decodeTokensAdded != expectedDecodeTokens {
		t.Errorf("decodeTokensAdded = %f, want %f", route.decodeTokensAdded, expectedDecodeTokens)
	}

	// 3. 请求头中已注入 PD header
	if req.Headers == nil {
		t.Fatal("expected headers to be initialized")
	}
	if req.Headers[common.PrefillPodHeader] == "" {
		t.Fatalf("expected %s header to be set, got headers=%v", common.PrefillPodHeader, req.Headers)
	}
	if req.Headers[common.DecodePodHeader] == "" {
		t.Fatalf("expected %s header to be set, got headers=%v", common.DecodePodHeader, req.Headers)
	}
}

func TestPDBucketPreRequestConcurrentUpdates(t *testing.T) {
	// given
	ctx := context.Background()
	pdb := &PDBucket{
		activeTokens:  make(map[string]float64),
		prefillTPSize: make(map[string]int),
		inflight:      make(map[string]*requestRoute),
	}

	podsGroup1, _ := buildTwoPDGroupsPods(2, 2)
	requestLength := 80
	reqCount := 50

	profileResult := &types.ProfileRunResult{
		TargetPods: []types.Pod{
			podsGroup1.leaderPod,
			podsGroup1.prefillPod,
			podsGroup1.decodePod,
		},
	}
	schedulingResult := &types.SchedulingResult{
		ProfileResults: map[string]*types.ProfileRunResult{
			"pd-profile": profileResult,
		},
		PrimaryProfileName: "pd-profile",
	}

	var wg sync.WaitGroup
	wg.Add(reqCount)
	for i := 0; i < reqCount; i++ {
		i := i
		go func() {
			defer wg.Done()
			req := newCompletionsRequest(fmt.Sprintf("req-%d", i), requestLength)
			pdb.PreRequest(ctx, req, schedulingResult)
		}()
	}
	wg.Wait()

	// then
	if len(pdb.inflight) != reqCount {
		t.Fatalf("expected %d inflight records, got %d", reqCount, len(pdb.inflight))
	}

	expectedPrefillTokens := float64(reqCount) * ((float64(requestLength)/4.0)*0.0345 + 120.0745)
	expectedDecodeTokens := float64(reqCount * requestLength)

	assertFloatApproxEqual(t, pdb.activeTokens[podsGroup1.prefillName], expectedPrefillTokens)
	assertFloatApproxEqual(t, pdb.activeTokens[podsGroup1.decodeName], expectedDecodeTokens)
}

func TestPDBucketResponseComplete(t *testing.T) {
	t.Helper()
	// given
	ctx := context.Background()
	pdb := &PDBucket{
		activeTokens:  make(map[string]float64),
		prefillTPSize: make(map[string]int),
		inflight:      make(map[string]*requestRoute),
	}

	podsGroup1, _ := buildTwoPDGroupsPods(1, 4)
	reqID := "req-functional"
	requestLength := 120
	req := newCompletionsRequest(reqID, requestLength)

	// 先通过 PreRequest 建立 inflight 记录与 activeTokens
	profileResult := &types.ProfileRunResult{
		TargetPods: []types.Pod{
			podsGroup1.leaderPod,
			podsGroup1.prefillPod,
			podsGroup1.decodePod,
		},
	}
	schedulingResult := &types.SchedulingResult{
		ProfileResults: map[string]*types.ProfileRunResult{
			"pd-profile": profileResult,
		},
		PrimaryProfileName: "pd-profile",
	}
	pdb.PreRequest(ctx, req, schedulingResult)

	if len(pdb.inflight) != 1 {
		t.Fatalf("expected 1 inflight record before ResponseComplete, got %d", len(pdb.inflight))
	}
	if pdb.activeTokens[podsGroup1.prefillName] <= 0 || pdb.activeTokens[podsGroup1.decodeName] <= 0 {
		t.Fatalf("expected positive tokens before ResponseComplete, got prefill=%f decode=%f",
			pdb.activeTokens[podsGroup1.prefillName], pdb.activeTokens[podsGroup1.decodeName])
	}

	// when: 完成该请求
	pdb.ResponseComplete(ctx, req, &requestcontrol.Response{}, nil)

	// then: inflight 记录被删除，对应 tokens 归零
	if len(pdb.inflight) != 0 {
		t.Fatalf("expected 0 inflight records after ResponseComplete, got %d", len(pdb.inflight))
	}
	if pdb.activeTokens[podsGroup1.prefillName] != 0 {
		t.Fatalf("expected zero prefill tokens after ResponseComplete, got %f", pdb.activeTokens[podsGroup1.prefillName])
	}
	if pdb.activeTokens[podsGroup1.decodeName] != 0 {
		t.Fatalf("expected zero decode tokens after ResponseComplete, got %f", pdb.activeTokens[podsGroup1.decodeName])
	}
}

func TestPDBucketResponseCompleteConcurrent(t *testing.T) {
	// given
	ctx := context.Background()
	pdb := &PDBucket{
		activeTokens:  make(map[string]float64),
		prefillTPSize: make(map[string]int),
		inflight:      make(map[string]*requestRoute),
	}

	reqCount := 50
	tokenBase := 100.0

	// 预先构造多条 inflight 记录和对应的 tokens
	for i := 0; i < reqCount; i++ {
		reqID := fmt.Sprintf("req-%d", i)
		prefillName := fmt.Sprintf("prefill-%d", i)
		decodeName := fmt.Sprintf("decode-%d", i)
		tokens := tokenBase + float64(i)

		pdb.activeTokens[prefillName] += tokens
		pdb.activeTokens[decodeName] += tokens
		pdb.inflight[reqID] = &requestRoute{
			prefillPodName:     prefillName,
			decodePodName:      decodeName,
			prefillTokensAdded: tokens,
			decodeTokensAdded:  tokens,
		}
	}

	var wg sync.WaitGroup
	wg.Add(reqCount)
	for i := 0; i < reqCount; i++ {
		i := i
		go func() {
			defer wg.Done()
			reqID := fmt.Sprintf("req-%d", i)
			req := &types.LLMRequest{RequestId: reqID}
			pdb.ResponseComplete(ctx, req, &requestcontrol.Response{}, nil)
		}()
	}
	wg.Wait()

	// then: 所有 inflight 记录被清理，对应 tokens 不为负且应为 0
	if len(pdb.inflight) != 0 {
		t.Fatalf("expected 0 inflight records after concurrent ResponseComplete, got %d", len(pdb.inflight))
	}
	for name, v := range pdb.activeTokens {
		if v < 0 {
			t.Fatalf("expected non-negative tokens for pod %s, got %f", name, v)
		}
		if v != 0 {
			t.Fatalf("expected zero tokens for pod %s after concurrent ResponseComplete, got %f", name, v)
		}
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

func TestScorePDGroupListImbalancedLoadUsesActiveFactors(t *testing.T) {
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
}

func TestScorePDGroupListBalancedLoadAppliesTPFactors(t *testing.T) {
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
}

func TestCalculateGroupLoadsSingleGroupBasic(t *testing.T) {
	// given
	pdb := &PDBucket{
		bucketSeperateLength: 500.0,
		activeTokens:         make(map[string]float64),
		prefillTPSize:        make(map[string]int),
	}

	group := buildPDGroupPodsWithTPSizes("group-1", []int{2, 3})
	pdb.activeTokens[group.prefillName] = 10.0
	pdb.activeTokens[group.decodeName] = 20.0
	group.applyPrefillTPSizeTo(pdb.prefillTPSize)

	pdGroupList := common.PDGroupList{
		Groups: []common.PDGroup{
			{
				ID:          group.groupID,
				PrefillPods: toScoredPods(group.prefillPods()),
				DecodePods:  toScoredPods([]types.Pod{group.decodePod}),
				LeaderPod:   types.ScoredPod{Pod: group.leaderPod, Score: 0.0},
			},
		},
	}

	// when
	groupLoads, groupPrefillTP, bucketSep := pdb.calculateGroupLoadsAndPrefillTP(pdGroupList)

	// then
	if len(groupLoads) != 1 || len(groupPrefillTP) != 1 {
		t.Fatalf("expected 1 group, got loads=%d tp=%d", len(groupLoads), len(groupPrefillTP))
	}
	// load = (prefill + decode) / decodeCount
	expectedLoad := (10.0 + 20.0) / 1.0
	assertFloatApproxEqual(t, groupLoads[0], expectedLoad)

	// prefill TP should be sum of all prefill TP sizes in the group
	expectedTP := float64(group.totalPrefillTP())
	assertFloatApproxEqual(t, groupPrefillTP[0], expectedTP)

	if bucketSep != pdb.bucketSeperateLength {
		t.Errorf("bucketSeperateLength = %f, want %f", bucketSep, pdb.bucketSeperateLength)
	}
}

func TestCalculateGroupLoadsNoDecodeUsesSingleDecodeCount(t *testing.T) {
	// given
	pdb := &PDBucket{
		bucketSeperateLength: 1000.0,
		activeTokens:         make(map[string]float64),
		prefillTPSize:        make(map[string]int),
	}

	group1 := buildPDGroupPodsWithTPSizes("group-1", []int{1})
	group2 := buildPDGroupPodsWithTPSizes("group-2", []int{1})

	pdb.activeTokens[group1.prefillName] = 40
	pdb.activeTokens[group1.decodeName] = 60
	pdb.activeTokens[group2.prefillName] = 30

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
				DecodePods:  nil, // 明确无 decodePods，触发 decodeCount=1 分支
				LeaderPod:   types.ScoredPod{Pod: group2.leaderPod, Score: 0.0},
			},
		},
	}

	// when
	groupLoads, groupPrefillTP, bucketSep := pdb.calculateGroupLoadsAndPrefillTP(pdGroupList)

	// then
	if len(groupLoads) != 2 || len(groupPrefillTP) != 2 {
		t.Fatalf("expected 2 groups, got loads=%d tp=%d", len(groupLoads), len(groupPrefillTP))
	}

	// group1: load = (40 + 60) / 1
	assertFloatApproxEqual(t, groupLoads[0], 100.0)
	// group2: load = 30 / 1 (因为 decodeCount=0 时会被设置为 1)
	assertFloatApproxEqual(t, groupLoads[1], 30.0)

	if groupPrefillTP[0] <= 0 || groupPrefillTP[1] <= 0 {
		t.Fatalf("expected positive prefill TP values, got %v", groupPrefillTP)
	}

	if bucketSep != pdb.bucketSeperateLength {
		t.Errorf("bucketSeperateLength = %f, want %f", bucketSep, pdb.bucketSeperateLength)
	}
}

func TestPDBucketScoreWithMissingPDGroups(t *testing.T) {
	ctx := context.Background()
	pdb := &PDBucket{}
	state := types.NewCycleState()
	req := newCompletionsRequest("req-score-missing", 50)

	result := pdb.Score(ctx, state, req, nil)

	if len(result) != 0 {
		t.Fatalf("expected empty score map when PDGroupList missing, got %d entries", len(result))
	}
	_, err := types.ReadCycleStateKey[*common.PDGroupList](state, common.PDGroupsCycleStateKey)
	if err == nil {
		t.Fatalf("expected error when PDGroupList missing in state")
	}
}

func TestPDBucketScoreUpdatesPDGroupScores(t *testing.T) {
	ctx := context.Background()
	pdb := &PDBucket{
		alpha:                0.6,
		beta:                 0.4,
		bucketSeperateLength: 1000.0,
		activeTokens:         make(map[string]float64),
		prefillTPSize:        make(map[string]int),
	}
	group1, group2 := buildTwoPDGroupsPods(1, 1)
	group1.applyPrefillTPSizeTo(pdb.prefillTPSize)
	group2.applyPrefillTPSizeTo(pdb.prefillTPSize)

	// Make group1 heavier to force different scores.
	pdb.activeTokens[group1.prefillName] = 200
	pdb.activeTokens[group1.decodeName] = 50
	pdb.activeTokens[group2.prefillName] = 20
	pdb.activeTokens[group2.decodeName] = 10

	state := types.NewCycleState()
	initialList := &common.PDGroupList{
		Groups: []common.PDGroup{
			{
				ID:          group1.groupID,
				PrefillPods: toScoredPods(group1.prefillPods()),
				DecodePods:  toScoredPods([]types.Pod{group1.decodePod}),
				LeaderPod:   types.ScoredPod{Pod: group1.leaderPod, Score: 0},
			},
			{
				ID:          group2.groupID,
				PrefillPods: toScoredPods(group2.prefillPods()),
				DecodePods:  toScoredPods([]types.Pod{group2.decodePod}),
				LeaderPod:   types.ScoredPod{Pod: group2.leaderPod, Score: 0},
			},
		},
	}
	state.Write(common.PDGroupsCycleStateKey, initialList)

	req := newCompletionsRequest("req-score-update", 120)
	result := pdb.Score(ctx, state, req, nil)
	if len(result) != 0 {
		t.Fatalf("expected empty score map, got %d entries", len(result))
	}

	updated, err := types.ReadCycleStateKey[*common.PDGroupList](state, common.PDGroupsCycleStateKey)
	if err != nil {
		t.Fatalf("failed reading updated PDGroupList: %v", err)
	}
	if updated.Groups[0].LeaderPod.Score <= updated.Groups[1].LeaderPod.Score {
		t.Fatalf("expected group1 score > group2 score, got %f <= %f",
			updated.Groups[0].LeaderPod.Score, updated.Groups[1].LeaderPod.Score)
	}
}

func TestPDBucketPickNoGroupsReturnsEmpty(t *testing.T) {
	ctx := context.Background()
	pdb := &PDBucket{}
	state := types.NewCycleState()

	result := pdb.Pick(ctx, state, nil)
	if len(result.TargetPods) != 0 {
		t.Fatalf("expected zero target pods, got %d", len(result.TargetPods))
	}
}

func TestPDBucketPickSelectsMinScoreGroup(t *testing.T) {
	ctx := context.Background()
	pdb := &PDBucket{}
	state := types.NewCycleState()

	group1, group2 := buildTwoPDGroupsPods(1, 1)
	pdGroupList := &common.PDGroupList{
		Groups: []common.PDGroup{
			{
				ID:          group1.groupID,
				PrefillPods: toScoredPods(group1.prefillPods()),
				DecodePods:  toScoredPods([]types.Pod{group1.decodePod}),
				LeaderPod: types.ScoredPod{
					Pod:   group1.leaderPod,
					Score: 10,
				},
			},
			{
				ID:          group2.groupID,
				PrefillPods: toScoredPods(group2.prefillPods()),
				DecodePods:  toScoredPods([]types.Pod{group2.decodePod}),
				LeaderPod: types.ScoredPod{
					Pod:   group2.leaderPod,
					Score: 5,
				},
			},
		},
	}
	state.Write(common.PDGroupsCycleStateKey, pdGroupList)

	result := pdb.Pick(ctx, state, nil)
	if result == nil || len(result.TargetPods) != 3 {
		t.Fatalf("expected 3 target pods, got %v", result)
	}
	if result.TargetPods[0].GetPod().PodName != group2.leaderName {
		t.Fatalf("expected leader %s, got %s", group2.leaderName, result.TargetPods[0].GetPod().PodName)
	}
	if result.TargetPods[1].GetPod().PodName != group2.prefillName {
		t.Fatalf("expected prefill %s, got %s", group2.prefillName, result.TargetPods[1].GetPod().PodName)
	}
	if result.TargetPods[2].GetPod().PodName != group2.decodeName {
		t.Fatalf("expected decode %s, got %s", group2.decodeName, result.TargetPods[2].GetPod().PodName)
	}
}

func TestCalculateGroupLoadsAndPrefillTPConcurrentAccess(t *testing.T) {
	// given
	ctx := context.Background()
	pdb := &PDBucket{
		bucketSeperateLength: 2000.0,
		activeTokens:         make(map[string]float64),
		prefillTPSize:        make(map[string]int),
		inflight:             make(map[string]*requestRoute),
	}

	group, _ := buildTwoPDGroupsPods(2, 2)
	group.applyPrefillTPSizeTo(pdb.prefillTPSize)

	pdGroupList := common.PDGroupList{
		Groups: []common.PDGroup{
			{
				ID:          group.groupID,
				PrefillPods: toScoredPods(group.prefillPods()),
				DecodePods:  toScoredPods([]types.Pod{group.decodePod}),
				LeaderPod:   types.ScoredPod{Pod: group.leaderPod, Score: 0.0},
			},
		},
	}

	profileResult := &types.ProfileRunResult{
		TargetPods: []types.Pod{
			group.leaderPod,
			group.prefillPod,
			group.decodePod,
		},
	}
	schedulingResult := &types.SchedulingResult{
		ProfileResults: map[string]*types.ProfileRunResult{
			"pd-profile": profileResult,
		},
		PrimaryProfileName: "pd-profile",
	}

	reqCount := 50
	errCh := make(chan error, 1)
	stopCh := make(chan struct{})
	var readerWG sync.WaitGroup
	readerWG.Add(1)
	go func() {
		defer readerWG.Done()
		for {
			select {
			case <-stopCh:
				return
			default:
				loads, tps, bucket := pdb.calculateGroupLoadsAndPrefillTP(pdGroupList)
				if len(loads) != 1 || len(tps) != 1 {
					errCh <- fmt.Errorf("unexpected lengths loads=%d tp=%d", len(loads), len(tps))
					return
				}
				if loads[0] < 0 || tps[0] < 0 {
					errCh <- fmt.Errorf("negative values loads=%v tp=%v", loads, tps)
					return
				}
				if bucket != pdb.bucketSeperateLength {
					errCh <- fmt.Errorf("bucketSep=%f want=%f", bucket, pdb.bucketSeperateLength)
					return
				}
			}
		}
	}()

	var wg sync.WaitGroup
	wg.Add(reqCount)
	for i := 0; i < reqCount; i++ {
		i := i
		go func() {
			defer wg.Done()
			req := newCompletionsRequest(fmt.Sprintf("req-calc-%d", i), 50+i)
			pdb.PreRequest(ctx, req, schedulingResult)
			pdb.ResponseComplete(ctx, req, &requestcontrol.Response{}, nil)
		}()
	}

	wg.Wait()
	close(stopCh)
	readerWG.Wait()

	select {
	case err := <-errCh:
		t.Fatalf("concurrent reader error: %v", err)
	default:
	}

	loads, tps, bucket := pdb.calculateGroupLoadsAndPrefillTP(pdGroupList)
	if len(loads) != 1 || len(tps) != 1 {
		t.Fatalf("unexpected lengths after completion loads=%d tp=%d", len(loads), len(tps))
	}
	assertFloatApproxEqual(t, loads[0], 0)
	assertFloatApproxEqual(t, tps[0], float64(group.totalPrefillTP()))
	if bucket != pdb.bucketSeperateLength {
		t.Fatalf("bucketSep=%f want=%f", bucket, pdb.bucketSeperateLength)
	}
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
