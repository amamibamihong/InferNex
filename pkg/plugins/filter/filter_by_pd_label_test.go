package filter

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"hermes-router/pkg/plugins/common"

	backend "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/backend"
	backendmetrics "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/backend/metrics"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/plugins"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/types"
)

const (
	roleLabelName    = "openfuyao.com/pdRole"
	groupLabelName   = "openfuyao.com/pdGroupID"
	prefillRoleValue = "prefill"
	decodeRoleValue  = "decode"
	leaderRoleValue  = "leader"
	totalGroupCount  = 3
	podsPerPrefill   = 2
	podsPerDecode    = 2
)

func TestFilterByPDLabelGroupsPodsAndWritesToState(t *testing.T) {
	filter := &FilterByPDLabel{
		typedName:      plugins.TypedName{Type: FilterByPDLabelType, Name: "test-filter"},
		roleLabelName:  roleLabelName,
		groupLabelName: groupLabelName,
		prefillValue:   prefillRoleValue,
		decodeValue:    decodeRoleValue,
		leaderValue:    leaderRoleValue,
	}

	pods := buildMockPods()
	state := types.NewCycleState()

	resultPods := filter.Filter(context.Background(), state, &types.LLMRequest{RequestId: "request"}, pods)
	if len(resultPods) != len(pods) {
		t.Fatalf("expected %d pods returned, got %d", len(pods), len(resultPods))
	}

	pdGroupList, err := types.ReadCycleStateKey[*common.PDGroupList](state, common.PDGroupsCycleStateKey)
	if err != nil {
		t.Fatalf("failed to read pd groups from cycle state: %v", err)
	}

	if len(pdGroupList.Groups) != totalGroupCount {
		t.Fatalf("expected %d groups, got %d", totalGroupCount, len(pdGroupList.Groups))
	}

	for _, group := range pdGroupList.Groups {
		if group.ID == "" {
			t.Fatalf("group ID should not be empty")
		}
		if len(group.PrefillPods) != podsPerPrefill {
			t.Fatalf("group %s expected %d prefill pods, got %d", group.ID, podsPerPrefill, len(group.PrefillPods))
		}
		if len(group.DecodePods) != podsPerDecode {
			t.Fatalf("group %s expected %d decode pods, got %d", group.ID, podsPerDecode, len(group.DecodePods))
		}
		if group.LeaderPod.Pod == nil {
			t.Fatalf("group %s missing leader pod", group.ID)
		}

		// 将 ScoredPod 转换为 Pod 进行验证
		prefillPods := make([]types.Pod, len(group.PrefillPods))
		for i, pod := range group.PrefillPods {
			prefillPods[i] = pod.Pod
		}
		decodePods := make([]types.Pod, len(group.DecodePods))
		for i, pod := range group.DecodePods {
			decodePods[i] = pod.Pod
		}
		validatePodsRole(t, prefillPods, prefillRoleValue)
		validatePodsRole(t, decodePods, decodeRoleValue)
		validatePodsRole(t, []types.Pod{group.LeaderPod.Pod}, leaderRoleValue)
	}
}

func buildMockPods() []types.Pod {
	pods := make([]types.Pod, 0, totalGroupCount*(podsPerPrefill+podsPerDecode+1))
	for idx := 1; idx <= totalGroupCount; idx++ {
		groupID := "group-" + strconv.Itoa(idx)

		for i := 0; i < podsPerPrefill; i++ {
			pods = append(pods, newPod(groupID, roleLabelName, prefillRoleValue, i, "prefill"))
		}

		for i := 0; i < podsPerDecode; i++ {
			pods = append(pods, newPod(groupID, roleLabelName, decodeRoleValue, i, "decode"))
		}

		pods = append(pods, newPod(groupID, roleLabelName, leaderRoleValue, 0, "leader"))
	}
	return pods
}

func newPod(groupID, roleLabel, roleValue string, index int, roleSuffix string) types.Pod {
	podName := strings.Join([]string{groupID, roleSuffix, strconv.Itoa(index)}, "-")
	labels := map[string]string{
		roleLabel:      roleValue,
		groupLabelName: groupID,
	}

	return &types.PodMetrics{
		Pod: &backend.Pod{
			PodName: podName,
			Labels:  labels,
		},
		MetricsState: &backendmetrics.MetricsState{},
	}
}

func validatePodsRole(t *testing.T, pods []types.Pod, expectedRole string) {
	for _, pod := range pods {
		backendPod := pod.GetPod()
		roleValue := backendPod.Labels[roleLabelName]
		if roleValue != expectedRole {
			t.Fatalf("pod %s expected role %s, got %s", backendPod.PodName, expectedRole, roleValue)
		}
		groupValue := backendPod.Labels[groupLabelName]
		if groupValue == "" {
			t.Fatalf("pod %s missing group label %s", backendPod.PodName, groupLabelName)
		}
	}
}
