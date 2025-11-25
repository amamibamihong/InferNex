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
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/types"
)

// TestCloneNil tests Clone method with nil PDGroupList.
func TestCloneNil(t *testing.T) {
	var pdGroupList *PDGroupList

	cloned := pdGroupList.Clone()

	if cloned == nil {
		t.Fatal("expected non-nil cloned result, got nil")
	}
	clonedList, ok := cloned.(*PDGroupList)
	if !ok {
		t.Fatal("expected cloned result to be *PDGroupList")
	}
	if len(clonedList.Groups) != 0 {
		t.Fatalf("expected empty groups, got %d", len(clonedList.Groups))
	}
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

	clonedList, ok := cloned.(*PDGroupList)
	if !ok {
		t.Fatal("expected cloned result to be *PDGroupList")
	}
	if len(clonedList.Groups) != testEmptyGroupsLength {
		t.Fatalf("expected %d groups, got %d", testEmptyGroupsLength, len(clonedList.Groups))
	}
}

// TestCloneSingleGroup tests Clone method with single PDGroup.
const (
	testGroup1ID                      = "group-1"
	testGroup1PrefillPod1Name         = "prefill-1"
	testGroup1PrefillPod1IP           = "10.0.0.1"
	testGroup1PrefillPod1Score        = 0.5
	testGroup1DecodePod1Name          = "decode-1"
	testGroup1DecodePod1IP            = "10.0.1.1"
	testGroup1DecodePod1Score         = 0.6
	testGroup1LeaderPodName           = "leader-1"
	testGroup1LeaderPodIP             = "10.0.2.1"
	testGroup1LeaderPodScore          = 1.0
	testGroup1SelectedPrefillPodName  = "selected-prefill-1"
	testGroup1SelectedPrefillPodIP    = "10.0.3.1"
	testGroup1SelectedPrefillPodScore = 0.7
	testGroup1SelectedDecodePodName   = "selected-decode-1"
	testGroup1SelectedDecodePodIP     = "10.0.4.1"
	testGroup1SelectedDecodePodScore  = 0.8
)

func TestCloneSingleGroup(t *testing.T) {
	pdGroupList := &PDGroupList{
		Groups: []PDGroup{
			{
				ID: testGroup1ID,
				PrefillPods: []types.ScoredPod{
					newScoredPod(testGroup1PrefillPod1Name, testGroup1PrefillPod1IP, testGroup1PrefillPod1Score),
				},
				DecodePods: []types.ScoredPod{
					newScoredPod(testGroup1DecodePod1Name, testGroup1DecodePod1IP, testGroup1DecodePod1Score),
				},
				LeaderPod: newScoredPod(testGroup1LeaderPodName, testGroup1LeaderPodIP, testGroup1LeaderPodScore),
				SelectedPrefillPod: newScoredPod(testGroup1SelectedPrefillPodName,
					testGroup1SelectedPrefillPodIP, testGroup1SelectedPrefillPodScore),
				SelectedDecodePod: newScoredPod(testGroup1SelectedDecodePodName,
					testGroup1SelectedDecodePodIP, testGroup1SelectedDecodePodScore),
			},
		},
	}

	cloned := pdGroupList.Clone()
	clonedList, ok := cloned.(*PDGroupList)
	if !ok {
		t.Fatal("expected cloned result to be *PDGroupList")
	}
	if len(clonedList.Groups) != 1 {
		t.Fatalf("expected 1 group, got %d", len(clonedList.Groups))
	}
	verifyGroupClone(t, pdGroupList.Groups[0], clonedList.Groups[0])
}

// TestCloneMultipleGroups tests Clone method with multiple PDGroups.
const (
	testGroup2ID                      = "group-2"
	testGroup2PrefillPod1Name         = "prefill-2-1"
	testGroup2PrefillPod1IP           = "10.0.0.2"
	testGroup2PrefillPod1Score        = 0.3
	testGroup2PrefillPod2Name         = "prefill-2-2"
	testGroup2PrefillPod2IP           = "10.0.0.3"
	testGroup2PrefillPod2Score        = 0.4
	testGroup2DecodePod1Name          = "decode-2-1"
	testGroup2DecodePod1IP            = "10.0.1.2"
	testGroup2DecodePod1Score         = 0.5
	testGroup2LeaderPodName           = "leader-2"
	testGroup2LeaderPodIP             = "10.0.2.2"
	testGroup2LeaderPodScore          = 1.5
	testGroup2SelectedPrefillPodName  = "selected-prefill-2"
	testGroup2SelectedPrefillPodIP    = "10.0.3.2"
	testGroup2SelectedPrefillPodScore = 0.6
	testGroup2SelectedDecodePodName   = "selected-decode-2"
	testGroup2SelectedDecodePodIP     = "10.0.4.2"
	testGroup2SelectedDecodePodScore  = 0.7
	testExpectedGroupCount            = 2
)

func TestCloneMultipleGroups(t *testing.T) {
	pdGroupList := &PDGroupList{
		Groups: []PDGroup{
			{
				ID: testGroup1ID,
				PrefillPods: []types.ScoredPod{
					newScoredPod(testGroup1PrefillPod1Name, testGroup1PrefillPod1IP, testGroup1PrefillPod1Score),
				},
				DecodePods: []types.ScoredPod{
					newScoredPod(testGroup1DecodePod1Name, testGroup1DecodePod1IP, testGroup1DecodePod1Score),
				},
				LeaderPod: newScoredPod(testGroup1LeaderPodName, testGroup1LeaderPodIP, testGroup1LeaderPodScore),
				SelectedPrefillPod: newScoredPod(testGroup1SelectedPrefillPodName,
					testGroup1SelectedPrefillPodIP, testGroup1SelectedPrefillPodScore),
				SelectedDecodePod: newScoredPod(testGroup1SelectedDecodePodName,
					testGroup1SelectedDecodePodIP, testGroup1SelectedDecodePodScore),
			},
			{
				ID: testGroup2ID,
				PrefillPods: []types.ScoredPod{
					newScoredPod(testGroup2PrefillPod1Name, testGroup2PrefillPod1IP, testGroup2PrefillPod1Score),
					newScoredPod(testGroup2PrefillPod2Name, testGroup2PrefillPod2IP, testGroup2PrefillPod2Score),
				},
				DecodePods: []types.ScoredPod{
					newScoredPod(testGroup2DecodePod1Name, testGroup2DecodePod1IP, testGroup2DecodePod1Score),
				},
				LeaderPod: newScoredPod(testGroup2LeaderPodName, testGroup2LeaderPodIP, testGroup2LeaderPodScore),
				SelectedPrefillPod: newScoredPod(testGroup2SelectedPrefillPodName,
					testGroup2SelectedPrefillPodIP, testGroup2SelectedPrefillPodScore),
				SelectedDecodePod: newScoredPod(testGroup2SelectedDecodePodName,
					testGroup2SelectedDecodePodIP, testGroup2SelectedDecodePodScore),
			},
		},
	}

	cloned := pdGroupList.Clone()
	clonedList, ok := cloned.(*PDGroupList)
	if !ok {
		t.Fatal("expected cloned result to be *PDGroupList")
	}
	if len(clonedList.Groups) != testExpectedGroupCount {
		t.Fatalf("expected %d groups, got %d", testExpectedGroupCount, len(clonedList.Groups))
	}
	for i := range pdGroupList.Groups {
		verifyGroupClone(t, pdGroupList.Groups[i], clonedList.Groups[i])
	}
}

// TestCloneDeepCopy tests that Clone creates a deep copy.
const (
	testModifiedScore = 999.0
)

func TestCloneDeepCopy(t *testing.T) {
	pdGroupList := &PDGroupList{
		Groups: []PDGroup{
			{
				ID: testGroup1ID,
				PrefillPods: []types.ScoredPod{
					newScoredPod(testGroup1PrefillPod1Name, testGroup1PrefillPod1IP, testGroup1PrefillPod1Score),
				},
				DecodePods: []types.ScoredPod{
					newScoredPod(testGroup1DecodePod1Name, testGroup1DecodePod1IP, testGroup1DecodePod1Score),
				},
				LeaderPod: newScoredPod(testGroup1LeaderPodName, testGroup1LeaderPodIP, testGroup1LeaderPodScore),
				SelectedPrefillPod: newScoredPod(testGroup1SelectedPrefillPodName,
					testGroup1SelectedPrefillPodIP, testGroup1SelectedPrefillPodScore),
				SelectedDecodePod: newScoredPod(testGroup1SelectedDecodePodName,
					testGroup1SelectedDecodePodIP, testGroup1SelectedDecodePodScore),
			},
		},
	}

	cloned := pdGroupList.Clone()
	clonedList, ok := cloned.(*PDGroupList)
	if !ok {
		t.Fatal("expected cloned result to be *PDGroupList")
	}

	pdGroupList.Groups[0].ID = testGroup2ID
	pdGroupList.Groups[0].PrefillPods[0].Score = testModifiedScore
	pdGroupList.Groups[0].DecodePods[0].Score = testModifiedScore
	pdGroupList.Groups[0].LeaderPod.Score = testModifiedScore
	pdGroupList.Groups[0].SelectedPrefillPod.Score = testModifiedScore
	pdGroupList.Groups[0].SelectedDecodePod.Score = testModifiedScore

	if clonedList.Groups[0].ID == testGroup2ID {
		t.Error("cloned group ID should not be affected by original modification")
	}
	if clonedList.Groups[0].PrefillPods[0].Score == testModifiedScore {
		t.Error("cloned prefill pod score should not be affected by original modification")
	}
	if clonedList.Groups[0].DecodePods[0].Score == testModifiedScore {
		t.Error("cloned decode pod score should not be affected by original modification")
	}
	if clonedList.Groups[0].LeaderPod.Score == testModifiedScore {
		t.Error("cloned leader pod score should not be affected by original modification")
	}
	if clonedList.Groups[0].SelectedPrefillPod.Score == testModifiedScore {
		t.Error("cloned selected prefill pod score should not be affected by original modification")
	}
	if clonedList.Groups[0].SelectedDecodePod.Score == testModifiedScore {
		t.Error("cloned selected decode pod score should not be affected by original modification")
	}
}

// Helper functions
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
