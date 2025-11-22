package picker

import (
	"context"
	"testing"

	"hermes-router/pkg/plugins/common"

	backend "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/backend"
	backendmetrics "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/backend/metrics"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/types"
)

const (
	testPickerPDKVCacheAwareName = "test-picker-pd-kv-cache-aware"
)

func TestPickerPDKVCacheAwarePick(t *testing.T) {
	// 创建3个PD组，模拟score计算完成后的状态
	// Group 1: LeaderPod.Score = 1.5 (最高分，不应该被选中)
	// Group 2: LeaderPod.Score = 0.8 (最低分，应该被选中)
	// Group 3: LeaderPod.Score = 1.2 (中等分，不应该被选中)
	groups := []common.PDGroup{
		{
			ID: "group-1",
			PrefillPods: []types.ScoredPod{
				newScoredPodValue("group-1-prefill-0", "10.0.0.1", 0.5),
				newScoredPodValue("group-1-prefill-1", "10.0.0.2", 0.6),
			},
			DecodePods: []types.ScoredPod{
				newScoredPodValue("group-1-decode-0", "10.0.1.1", 0.4),
				newScoredPodValue("group-1-decode-1", "10.0.1.2", 0.5),
				newScoredPodValue("group-1-decode-2", "10.0.1.3", 0.3),
			},
			LeaderPod:          newScoredPodValue("group-1-leader", "10.0.2.1", 1.5),
			SelectedPrefillPod: newScoredPodValue("group-1-prefill-0", "10.0.0.1", 0.5),
			SelectedDecodePod:  newScoredPodValue("group-1-decode-2", "10.0.1.3", 0.3),
		},
		{
			ID: "group-2",
			PrefillPods: []types.ScoredPod{
				newScoredPodValue("group-2-prefill-0", "10.0.0.3", 0.2),
				newScoredPodValue("group-2-prefill-1", "10.0.0.4", 0.3),
				newScoredPodValue("group-2-prefill-2", "10.0.0.5", 0.25),
			},
			DecodePods: []types.ScoredPod{
				newScoredPodValue("group-2-decode-0", "10.0.1.4", 0.3),
			},
			LeaderPod:          newScoredPodValue("group-2-leader", "10.0.2.2", 0.8),
			SelectedPrefillPod: newScoredPodValue("group-2-prefill-0", "10.0.0.3", 0.2),
			SelectedDecodePod:  newScoredPodValue("group-2-decode-0", "10.0.1.4", 0.3),
		},
		{
			ID: "group-3",
			PrefillPods: []types.ScoredPod{
				newScoredPodValue("group-3-prefill-0", "10.0.0.6", 0.4),
				newScoredPodValue("group-3-prefill-1", "10.0.0.7", 0.45),
				newScoredPodValue("group-3-prefill-2", "10.0.0.8", 0.35),
			},
			DecodePods: []types.ScoredPod{
				newScoredPodValue("group-3-decode-0", "10.0.1.5", 0.4),
				newScoredPodValue("group-3-decode-1", "10.0.1.6", 0.35),
				newScoredPodValue("group-3-decode-2", "10.0.1.7", 0.45),
			},
			LeaderPod:          newScoredPodValue("group-3-leader", "10.0.2.3", 1.2),
			SelectedPrefillPod: newScoredPodValue("group-3-prefill-2", "10.0.0.8", 0.35),
			SelectedDecodePod:  newScoredPodValue("group-3-decode-1", "10.0.1.6", 0.35),
		},
	}

	// 构建PDGroupList并写入CycleState
	pdGroupList := &common.PDGroupList{
		Groups: groups,
	}

	state := &types.CycleState{}
	state.Write(common.PDGroupsCycleStateKey, pdGroupList)

	// 创建picker
	picker := NewPickerPDKVCacheAware(testPickerPDKVCacheAwareName, context.Background())

	// 执行Pick函数
	result := picker.Pick(context.Background(), state, nil)

	// 验证结果
	if result == nil {
		t.Fatalf("expected non-nil result")
	}

	if len(result.TargetPods) != 3 {
		t.Fatalf("expected 3 target pods, got %d", len(result.TargetPods))
	}

	// 验证返回的pods是group-2的pods（得分最低的组）
	expectedLeaderPod := groups[1].LeaderPod.Pod
	expectedPrefillPod := groups[1].SelectedPrefillPod.Pod
	expectedDecodePod := groups[1].SelectedDecodePod.Pod

	if result.TargetPods[0] != expectedLeaderPod {
		t.Errorf("expected leader pod %v, got %v", expectedLeaderPod, result.TargetPods[0])
	}

	if result.TargetPods[1] != expectedPrefillPod {
		t.Errorf("expected prefill pod %v, got %v", expectedPrefillPod, result.TargetPods[1])
	}

	if result.TargetPods[2] != expectedDecodePod {
		t.Errorf("expected decode pod %v, got %v", expectedDecodePod, result.TargetPods[2])
	}

	// 验证返回的pods顺序：leader, prefill, decode
	leaderPod := result.TargetPods[0].GetPod()
	prefillPod := result.TargetPods[1].GetPod()
	decodePod := result.TargetPods[2].GetPod()

	if leaderPod == nil || prefillPod == nil || decodePod == nil {
		t.Fatalf("expected all pods to have valid backend pod")
	}

	if leaderPod.Address != "10.0.2.2" {
		t.Errorf("expected leader pod address 10.0.2.2, got %s", leaderPod.Address)
	}

	if prefillPod.Address != "10.0.0.3" {
		t.Errorf("expected prefill pod address 10.0.0.3, got %s", prefillPod.Address)
	}

	if decodePod.Address != "10.0.1.4" {
		t.Errorf("expected decode pod address 10.0.1.4, got %s", decodePod.Address)
	}
}

func TestPickerPDKVCacheAwarePickEmptyGroupList(t *testing.T) {
	state := &types.CycleState{}
	state.Write(common.PDGroupsCycleStateKey, &common.PDGroupList{
		Groups: []common.PDGroup{},
	})

	picker := NewPickerPDKVCacheAware(testPickerPDKVCacheAwareName, context.Background())
	result := picker.Pick(context.Background(), state, nil)

	if result != nil {
		t.Errorf("expected nil result for empty group list, got %v", result)
	}
}

func TestPickerPDKVCacheAwarePickMissingState(t *testing.T) {
	state := &types.CycleState{}

	picker := NewPickerPDKVCacheAware(testPickerPDKVCacheAwareName, context.Background())
	result := picker.Pick(context.Background(), state, nil)

	if result != nil {
		t.Errorf("expected nil result for missing state, got %v", result)
	}
}

func TestPickerPDKVCacheAwarePickSingleGroup(t *testing.T) {
	groups := []common.PDGroup{
		{
			ID: "group-1",
			PrefillPods: []types.ScoredPod{
				newScoredPodValue("group-1-prefill-0", "10.0.0.1", 0.5),
			},
			DecodePods: []types.ScoredPod{
				newScoredPodValue("group-1-decode-0", "10.0.1.1", 0.4),
			},
			LeaderPod:          newScoredPodValue("group-1-leader", "10.0.2.1", 1.0),
			SelectedPrefillPod: newScoredPodValue("group-1-prefill-0", "10.0.0.1", 0.5),
			SelectedDecodePod:  newScoredPodValue("group-1-decode-0", "10.0.1.1", 0.4),
		},
	}

	state := &types.CycleState{}
	state.Write(common.PDGroupsCycleStateKey, &common.PDGroupList{
		Groups: groups,
	})

	picker := NewPickerPDKVCacheAware(testPickerPDKVCacheAwareName, context.Background())
	result := picker.Pick(context.Background(), state, nil)

	if result == nil {
		t.Fatalf("expected non-nil result for single group")
	}

	if len(result.TargetPods) != 3 {
		t.Fatalf("expected 3 target pods, got %d", len(result.TargetPods))
	}
}

// newScoredPodValue 创建一个带有指定得分的ScoredPod（值类型）
func newScoredPodValue(name, address string, score float64) types.ScoredPod {
	return types.ScoredPod{
		Pod: &types.PodMetrics{
			Pod: &backend.Pod{
				PodName: name,
				Address: address,
			},
			MetricsState: &backendmetrics.MetricsState{},
		},
		Score: score,
	}
}
