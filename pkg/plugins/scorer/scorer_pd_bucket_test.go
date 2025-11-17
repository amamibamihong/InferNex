package scorer

import (
	"context"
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
	testPDGroupLabelName = "test/pdGroupId"
	testRolePrefill      = "prefill"
	testRoleDecode       = "decode"
	testRoleLeader       = "leader"
)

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
		podsGroup1, podsGroup2 := buildTwoPDGroupsPods()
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
		pdb.prefillTPSize[podsGroup1.prefillName] = 1
		pdb.prefillTPSize[podsGroup2.prefillName] = 4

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
		group1Score := pdGroupListAfterScore1.Groups[0].Score
		group2Score := pdGroupListAfterScore1.Groups[1].Score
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
		group1Score2 := pdGroupListAfterScore2.Groups[0].Score
		group2Score2 := pdGroupListAfterScore2.Groups[1].Score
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

	leaderPod  types.Pod
	prefillPod types.Pod
	decodePod  types.Pod
}

func (p pdGroupPods) allPods() []types.Pod {
	return []types.Pod{p.leaderPod, p.prefillPod, p.decodePod}
}

func buildTwoPDGroupsPods() (pdGroupPods, pdGroupPods) {
	return buildPDGroupPods("group-1"), buildPDGroupPods("group-2")
}

func buildPDGroupPods(groupID string) pdGroupPods {
	leaderName := groupID + "-leader"
	prefillName := groupID + "-prefill"
	decodeName := groupID + "-decode"

	leaderPod := newLabeledPod(leaderName, groupID, testRoleLeader)
	prefillPod := newLabeledPod(prefillName, groupID, testRolePrefill)
	decodePod := newLabeledPod(decodeName, groupID, testRoleDecode)

	return pdGroupPods{
		groupID:     groupID,
		leaderName:  leaderName,
		prefillName: prefillName,
		decodeName:  decodeName,
		leaderPod:   leaderPod,
		prefillPod:  prefillPod,
		decodePod:   decodePod,
	}
}

func newLabeledPod(podName, groupID, roleValue string) types.Pod {
	labels := map[string]string{
		testPDLabelName:      roleValue,
		testPDGroupLabelName: groupID,
	}

	return &types.PodMetrics{
		Pod: &backend.Pod{
			PodName: podName,
			Labels:  labels,
		},
		MetricsState: &backendmetrics.MetricsState{},
	}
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
