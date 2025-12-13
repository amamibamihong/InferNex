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

package common

import (
	"testing"

	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/backend"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/backend/metrics"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/plugins"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/types"
)

// TestCloneNil tests Clone method with nil PDGroupList.
func TestCloneNil(t *testing.T) {
	var pdGroupList *PDGroupList

	cloned := pdGroupList.Clone()

	clonedList := assertClonedPDGroupList(t, cloned)
	assertGroupCount(t, clonedList, 0)
}

// TestCloneEmpty tests Clone method with empty PDGroupList.
const (
	testEmptyGroupsLength = 0
)

func TestCloneEmpty(t *testing.T) {
	pdGroupList := &PDGroupList{
		Groups: []PDGroup{},
	}

	cloned := pdGroupList.Clone()

	clonedList := assertClonedPDGroupList(t, cloned)
	assertGroupCount(t, clonedList, testEmptyGroupsLength)
}

// TestCloneSingleGroup tests Clone method with single PDGroup.
const (
	testG1ID        = "group-1"
	testG1P1Name    = "prefill-1"
	testG1P1IP      = "10.0.0.1"
	testG1P1Score   = 0.5
	testG1D1Name    = "decode-1"
	testG1D1IP      = "10.0.1.1"
	testG1D1Score   = 0.6
	testG1LName     = "leader-1"
	testG1LIP       = "10.0.2.1"
	testG1LScore    = 1.0
	testG1SelPName  = "selected-prefill-1"
	testG1SelPIP    = "10.0.3.1"
	testG1SelPScore = 0.7
	testG1SelDName  = "selected-decode-1"
	testG1SelDIP    = "10.0.4.1"
	testG1SelDScore = 0.8
)

func TestCloneSingleGroup(t *testing.T) {
	pdGroupList := createSingleGroupList()

	cloned := pdGroupList.Clone()

	clonedList := assertClonedPDGroupList(t, cloned)
	assertGroupCount(t, clonedList, 1)
	verifyGroupClone(t, pdGroupList.Groups[0], clonedList.Groups[0])
}

// TestCloneMultipleGroups tests Clone method with multiple PDGroups.
const (
	testG2ID        = "group-2"
	testG2P1Name    = "prefill-2-1"
	testG2P1IP      = "10.0.0.2"
	testG2P1Score   = 0.3
	testG2P2Name    = "prefill-2-2"
	testG2P2IP      = "10.0.0.3"
	testG2P2Score   = 0.4
	testG2D1Name    = "decode-2-1"
	testG2D1IP      = "10.0.1.2"
	testG2D1Score   = 0.5
	testG2LName     = "leader-2"
	testG2LIP       = "10.0.2.2"
	testG2LScore    = 1.5
	testG2SelPName  = "selected-prefill-2"
	testG2SelPIP    = "10.0.3.2"
	testG2SelPScore = 0.6
	testG2SelDName  = "selected-decode-2"
	testG2SelDIP    = "10.0.4.2"
	testG2SelDScore = 0.7
	testExpGrpCnt   = 2
)

func TestCloneMultipleGroups(t *testing.T) {
	pdGroupList := createMultipleGroupsList()

	cloned := pdGroupList.Clone()

	clonedList := assertClonedPDGroupList(t, cloned)
	assertGroupCount(t, clonedList, testExpGrpCnt)
	for i := range pdGroupList.Groups {
		verifyGroupClone(t, pdGroupList.Groups[i], clonedList.Groups[i])
	}
}

// TestCloneDeepCopy tests that Clone creates a deep copy.
const (
	testModifiedScore = 999.0
)

func TestCloneDeepCopy(t *testing.T) {
	pdGroupList := createSingleGroupList()

	cloned := pdGroupList.Clone()
	clonedList := assertClonedPDGroupList(t, cloned)

	modifyGroup(t, pdGroupList, 0)
	assertDeepCopyUnchanged(t, clonedList, 0)
}

// Helper functions
// assertClonedPDGroupList 断言克隆结果是有效的 PDGroupList。
func assertClonedPDGroupList(t *testing.T, cloned plugins.StateData) *PDGroupList {
	t.Helper()
	if cloned == nil {
		t.Fatal("expected non-nil cloned result, got nil")
	}
	clonedList, ok := cloned.(*PDGroupList)
	if !ok {
		t.Fatal("expected cloned result to be *PDGroupList")
	}
	if clonedList == nil {
		t.Fatal("clonedList should not be nil")
	}
	if clonedList.Groups == nil {
		t.Fatal("clonedList.Groups should not be nil")
	}
	return clonedList
}

// assertGroupCount 断言组数量。
func assertGroupCount(t *testing.T, clonedList *PDGroupList, expected int) {
	t.Helper()
	if len(clonedList.Groups) != expected {
		t.Fatalf("expected %d groups, got %d", expected, len(clonedList.Groups))
	}
}

// newScoredPod 创建带指定名称、地址和分数的 ScoredPod。
func newScoredPod(name, address string, score float64) types.ScoredPod {
	return types.ScoredPod{
		Pod: &types.PodMetrics{
			Pod: &backend.Pod{
				PodName: name,
				Address: address,
			},
			MetricsState: &metrics.MetricsState{},
		},
		Score: score,
	}
}

type selectedPods struct {
	prefill types.ScoredPod
	decode  types.ScoredPod
}

// createPDGroup 创建指定 ID 和 pod 信息的 PDGroup。
func createPDGroup(
	groupID string,
	prefillPods []types.ScoredPod,
	decodePods []types.ScoredPod,
	leaderPod types.ScoredPod,
	selected selectedPods,
) PDGroup {
	return PDGroup{
		ID:                 groupID,
		PrefillPods:        prefillPods,
		DecodePods:         decodePods,
		LeaderPod:          leaderPod,
		SelectedPrefillPod: selected.prefill,
		SelectedDecodePod:  selected.decode,
	}
}

// createTestGroup1 创建测试用的第一个组。
func createTestGroup1() PDGroup {
	return createPDGroup(
		testG1ID,
		[]types.ScoredPod{newScoredPod(testG1P1Name, testG1P1IP, testG1P1Score)},
		[]types.ScoredPod{newScoredPod(testG1D1Name, testG1D1IP, testG1D1Score)},
		newScoredPod(testG1LName, testG1LIP, testG1LScore),
		selectedPods{
			prefill: newScoredPod(testG1SelPName, testG1SelPIP, testG1SelPScore),
			decode:  newScoredPod(testG1SelDName, testG1SelDIP, testG1SelDScore),
		},
	)
}

// createTestGroup2 创建测试用的第二个组。
func createTestGroup2() PDGroup {
	return createPDGroup(
		testG2ID,
		[]types.ScoredPod{
			newScoredPod(testG2P1Name, testG2P1IP, testG2P1Score),
			newScoredPod(testG2P2Name, testG2P2IP, testG2P2Score),
		},
		[]types.ScoredPod{newScoredPod(testG2D1Name, testG2D1IP, testG2D1Score)},
		newScoredPod(testG2LName, testG2LIP, testG2LScore),
		selectedPods{
			prefill: newScoredPod(testG2SelPName, testG2SelPIP, testG2SelPScore),
			decode:  newScoredPod(testG2SelDName, testG2SelDIP, testG2SelDScore),
		},
	)
}

// createSingleGroupList 创建包含单个组的 PDGroupList。
func createSingleGroupList() *PDGroupList {
	return &PDGroupList{
		Groups: []PDGroup{createTestGroup1()},
	}
}

// createMultipleGroupsList 创建包含多个组的 PDGroupList。
func createMultipleGroupsList() *PDGroupList {
	return &PDGroupList{
		Groups: []PDGroup{
			createTestGroup1(),
			createTestGroup2(),
		},
	}
}

// modifyGroup 修改指定索引的组以测试深拷贝。
func modifyGroup(t *testing.T, pdGroupList *PDGroupList, index int) {
	t.Helper()
	if index >= len(pdGroupList.Groups) {
		t.Fatalf("index %d out of range", index)
	}
	group := &pdGroupList.Groups[index]
	group.ID = testG2ID
	if len(group.PrefillPods) > 0 {
		group.PrefillPods[0].Score = testModifiedScore
	}
	if len(group.DecodePods) > 0 {
		group.DecodePods[0].Score = testModifiedScore
	}
	group.LeaderPod.Score = testModifiedScore
	group.SelectedPrefillPod.Score = testModifiedScore
	group.SelectedDecodePod.Score = testModifiedScore
}

// assertDeepCopyUnchanged 断言克隆的组未被原始修改影响。
func assertDeepCopyUnchanged(t *testing.T, clonedList *PDGroupList, index int) {
	t.Helper()
	if index >= len(clonedList.Groups) {
		t.Fatalf("index %d out of range", index)
	}
	group := clonedList.Groups[index]
	if group.ID == testG2ID {
		t.Error("cloned group ID should not be affected by original modification")
	}
	if len(group.PrefillPods) > 0 && group.PrefillPods[0].Score == testModifiedScore {
		t.Error("cloned prefill pod score should not be affected by original modification")
	}
	if len(group.DecodePods) > 0 && group.DecodePods[0].Score == testModifiedScore {
		t.Error("cloned decode pod score should not be affected by original modification")
	}
	if group.LeaderPod.Score == testModifiedScore {
		t.Error("cloned leader pod score should not be affected by original modification")
	}
	if group.SelectedPrefillPod.Score == testModifiedScore {
		t.Error("cloned selected prefill pod score should not be affected by original modification")
	}
	if group.SelectedDecodePod.Score == testModifiedScore {
		t.Error("cloned selected decode pod score should not be affected by original modification")
	}
}

func verifyGroupClone(t *testing.T, original, cloned PDGroup) {
	if original.ID != cloned.ID {
		t.Errorf("expected cloned group ID %s, got %s", original.ID, cloned.ID)
	}
	if len(original.PrefillPods) != len(cloned.PrefillPods) {
		t.Errorf("expected %d prefill pods, got %d", len(original.PrefillPods), len(cloned.PrefillPods))
	}
	for i := range original.PrefillPods {
		if original.PrefillPods[i].Score != cloned.PrefillPods[i].Score {
			t.Errorf("prefill pod %d: expected score %f, got %f",
				i, original.PrefillPods[i].Score, cloned.PrefillPods[i].Score)
		}
	}
	if len(original.DecodePods) != len(cloned.DecodePods) {
		t.Errorf("expected %d decode pods, got %d", len(original.DecodePods), len(cloned.DecodePods))
	}
	for i := range original.DecodePods {
		if original.DecodePods[i].Score != cloned.DecodePods[i].Score {
			t.Errorf("decode pod %d: expected score %f, got %f",
				i, original.DecodePods[i].Score, cloned.DecodePods[i].Score)
		}
	}
	if original.LeaderPod.Score != cloned.LeaderPod.Score {
		t.Errorf("expected leader pod score %f, got %f", original.LeaderPod.Score, cloned.LeaderPod.Score)
	}
	if original.SelectedPrefillPod.Score != cloned.SelectedPrefillPod.Score {
		t.Errorf("expected selected prefill pod score %f, got %f",
			original.SelectedPrefillPod.Score, cloned.SelectedPrefillPod.Score)
	}
	if original.SelectedDecodePod.Score != cloned.SelectedDecodePod.Score {
		t.Errorf("expected selected decode pod score %f, got %f",
			original.SelectedDecodePod.Score, cloned.SelectedDecodePod.Score)
	}
}
