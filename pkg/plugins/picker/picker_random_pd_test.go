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

package picker

import (
	"context"
	"math/rand"
	"testing"

	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/backend"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/backend/metrics"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/plugins"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/types"

	"hermes-router/pkg/plugins/common"
)

const (
	testRandomPDPickerName = "test-picker-random-pd"
	testRandomSeed         = 12345 // Fixed seed for deterministic testing
)

func TestNewRandomPD(t *testing.T) {
	picker := NewRandomPD(testRandomPDPickerName, context.Background())

	if picker.typedName.Name != testRandomPDPickerName {
		t.Errorf("expected name %s, got %s", testRandomPDPickerName, picker.typedName.Name)
	}
	if picker.typedName.Type != RandomPDType {
		t.Errorf("expected type %s, got %s", RandomPDType, picker.typedName.Type)
	}
	if picker.rng == nil {
		t.Error("expected non-nil rng")
	}
}

// TestRandomPDTypedName tests TypedName method.
const (
	testRandomPDTypedNameName = "test-typed-name"
)

func TestRandomPDTypedName(t *testing.T) {
	picker := &RandomPD{
		typedName: plugins.TypedName{Type: RandomPDType, Name: testRandomPDTypedNameName},
	}

	typedName := picker.TypedName()

	if typedName.Type != RandomPDType {
		t.Errorf("expected type %s, got %s", RandomPDType, typedName.Type)
	}
	if typedName.Name != testRandomPDTypedNameName {
		t.Errorf("expected name %s, got %s", testRandomPDTypedNameName, typedName.Name)
	}
}

// TestRandomPDWithName tests WithName method.
const (
	testRandomPDOriginalName = "original-name"
	testRandomPDNewName      = "new-name"
)

func TestRandomPDWithName(t *testing.T) {
	original := &RandomPD{
		typedName: plugins.TypedName{Type: RandomPDType, Name: testRandomPDOriginalName},
	}

	newPicker := original.WithName(testRandomPDNewName)

	if newPicker.typedName.Name != testRandomPDNewName {
		t.Errorf("expected name %s, got %s", testRandomPDNewName, newPicker.typedName.Name)
	}
	if original.typedName.Name != testRandomPDNewName {
		t.Error("expected original picker to be modified")
	}
}

// TestPickRandomSelection tests Pick with multiple groups and pods to verify selection.
// Note: Since it's random, we can't strictly predict the output without fixing the seed,
// but we can verify the structure of the result.
const (
	testGroupCount         = 3
	testPodsPerGroup       = 2
	testExpectedResultPods = 1 // leader only
)

func TestPickRandomSelection(t *testing.T) {
	groups := createRandomTestGroups(testGroupCount, testPodsPerGroup)
	state := &types.CycleState{}
	state.Write(common.PDGroupsCycleStateKey, &common.PDGroupList{Groups: groups})

	// Use fixed seed for deterministic behavior if needed, or just test valid structure
	picker := &RandomPD{
		typedName: plugins.TypedName{Type: RandomPDType, Name: testRandomPDPickerName},
		rng:       rand.New(rand.NewSource(testRandomSeed)),
	}

	result := picker.Pick(context.Background(), state, nil)

	if result == nil {
		t.Fatal("expected non-nil result")
	}
	if len(result.TargetPods) != testExpectedResultPods {
		t.Errorf("expected %d target pods, got %d", testExpectedResultPods, len(result.TargetPods))
	}

	// Verify selected leader belongs to one of the valid groups and carries PD route metadata.
	leader := result.TargetPods[0]
	route := common.ReadPDRoute(leader)
	if route == nil || route.Prefill == nil || route.Decode == nil {
		t.Fatal("expected leader pod to carry PD route metadata")
	}

	found := false
	for _, g := range groups {
		if sameBackendPod(g.LeaderPod.Pod, leader.GetPod()) &&
			containsBackendPod(g.PrefillPods, route.Prefill) &&
			containsBackendPod(g.DecodePods, route.Decode) {
			found = true
			break
		}
	}

	if !found {
		t.Error("selected pods do not form a valid group combination from the input")
	}
}

// TestPickEmptyState tests Pick with empty or missing state.
func TestPickEmptyState(t *testing.T) {
	picker := NewRandomPD(testRandomPDPickerName, context.Background())

	// Case 1: Missing state key
	state := &types.CycleState{}
	result := picker.Pick(context.Background(), state, nil)
	if result == nil || len(result.TargetPods) != 0 {
		t.Error("expected empty result for missing state key")
	}

	// Case 2: Empty group list
	state.Write(common.PDGroupsCycleStateKey, &common.PDGroupList{Groups: []common.PDGroup{}})
	result = picker.Pick(context.Background(), state, nil)
	if result == nil || len(result.TargetPods) != 0 {
		t.Error("expected empty result for empty group list")
	}
}

// TestPickInvalidGroups tests Pick with groups missing required pods.
func TestPickInvalidGroups(t *testing.T) {
	picker := NewRandomPD(testRandomPDPickerName, context.Background())
	state := &types.CycleState{}

	// Group with no prefill pods
	invalidGroup := common.PDGroup{
		ID:          "invalid-group",
		LeaderPod:   types.ScoredPod{Pod: newTestPod("leader")},
		PrefillPods: []types.ScoredPod{}, // Empty
		DecodePods:  []types.ScoredPod{{Pod: newTestPod("decode")}},
	}
	state.Write(common.PDGroupsCycleStateKey, &common.PDGroupList{Groups: []common.PDGroup{invalidGroup}})

	result := picker.Pick(context.Background(), state, nil)
	if result == nil || len(result.TargetPods) != 0 {
		t.Error("expected empty result for group with no prefill pods")
	}
}

// Helper functions
func createRandomTestGroups(numGroups, podsPerGroup int) []common.PDGroup {
	groups := make([]common.PDGroup, numGroups)
	for i := 0; i < numGroups; i++ {
		leader := types.ScoredPod{Pod: newTestPod("leader")}
		prefills := make([]types.ScoredPod, podsPerGroup)
		decodes := make([]types.ScoredPod, podsPerGroup)

		for j := 0; j < podsPerGroup; j++ {
			prefills[j] = types.ScoredPod{Pod: newTestPod("prefill")}
			decodes[j] = types.ScoredPod{Pod: newTestPod("decode")}
		}

		groups[i] = common.PDGroup{
			ID:          "group",
			LeaderPod:   leader,
			PrefillPods: prefills,
			DecodePods:  decodes,
		}
	}
	return groups
}

func newTestPod(name string) types.Pod {
	return &types.PodMetrics{
		Pod:          &backend.Pod{PodName: name},
		MetricsState: &metrics.MetricsState{},
	}
}

func containsBackendPod(list []types.ScoredPod, target *backend.Pod) bool {
	for _, sp := range list {
		if sp.Pod == nil || sp.GetPod() == nil || target == nil {
			continue
		}
		if sp.GetPod().PodName == target.PodName &&
			sp.GetPod().Address == target.Address &&
			sp.GetPod().Port == target.Port {
			return true
		}
	}
	return false
}

func sameBackendPod(target types.Pod, actual *backend.Pod) bool {
	if target == nil || target.GetPod() == nil || actual == nil {
		return false
	}
	return target.GetPod().PodName == actual.PodName &&
		target.GetPod().Address == actual.Address &&
		target.GetPod().Port == actual.Port
}
