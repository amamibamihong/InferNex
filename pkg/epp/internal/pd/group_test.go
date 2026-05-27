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

package pd

import (
	"strings"
	"testing"

	metav1types "k8s.io/apimachinery/pkg/types"
	fwkdl "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/datalayer"
	fwkplugin "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/plugin"
	fwkscheduling "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/scheduling"
)

const (
	testNamespace          = "default"
	testInferencePort      = "8080"
	testMetricsPort        = "9090"
	testLeaderEndpointName = "leader-a"
	testLeaderAddress      = "10.0.0.1"
	testLeaderScore        = 1.5
	testPrefillEndpoint    = "prefill-a"
	testPrefillAddress     = "10.0.0.2"
	testPrefillScore       = 0.4
	testDecodeEndpoint     = "decode-a"
	testDecodeAddress      = "10.0.0.3"
	testDecodeScore        = 0.6
	testGroupID            = "group-a"
	testRoleLabelKey       = "role"
	testChangedEndpoint    = "prefill-changed"
	testChangedLabelValue  = "changed"
	testChangedScore       = 9.9
	testChangedWaiting     = 99
)

func TestPDGroupValidateRejectsEmptyID(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(group *PDGroup)
	}{
		{
			name: "empty ID",
			mutate: func(group *PDGroup) {
				group.ID = ""
			},
		},
		{
			name: "empty prefill pods",
			mutate: func(group *PDGroup) {
				group.PrefillPods = nil
			},
		},
		{
			name: "empty decode pods",
			mutate: func(group *PDGroup) {
				group.DecodePods = nil
			},
		},
		{
			name: "missing leader pod",
			mutate: func(group *PDGroup) {
				group.LeaderPod = fwkscheduling.ScoredEndpoint{}
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			group := newTestPDGroup()
			test.mutate(&group)

			if err := group.Validate(); err == nil {
				t.Fatalf("expected validation error for %s", test.name)
			}
		})
	}
}

func TestPDGroupListValidateRejectsNilList(t *testing.T) {
	var groups *PDGroupList

	if err := groups.Validate(); err == nil {
		t.Fatal("expected validation error for nil PDGroupList")
	}
}

func TestPDGroupListValidateWrapsFailingGroupIndexAndCause(t *testing.T) {
	groups := &PDGroupList{Groups: []PDGroup{newTestPDGroup(), newTestPDGroup()}}
	groups.Groups[1].DecodePods = nil

	err := groups.Validate()
	if err == nil {
		t.Fatal("expected validation error")
	}
	if !strings.Contains(err.Error(), "index 1") {
		t.Fatalf("expected validation error to include failing index, got %q", err)
	}
	if !strings.Contains(err.Error(), "DecodePods cannot be empty") {
		t.Fatalf("expected validation error to wrap group failure, got %q", err)
	}
}

func TestPDGroupListCloneReturnsDeepCopy(t *testing.T) {
	original := &PDGroupList{Groups: []PDGroup{newTestPDGroup()}}

	cloned := original.Clone()
	clonedList := assertClonedPDGroupList(t, cloned)

	assertGroupCloneIsolation(t, original.Groups[0].LeaderPod, clonedList.Groups[0].LeaderPod, testLeaderEndpointName, testLeaderScore)
	assertGroupCloneIsolation(t, original.Groups[0].DecodePods[0], clonedList.Groups[0].DecodePods[0], testDecodeEndpoint, testDecodeScore)
	assertGroupCloneIsolation(t, original.Groups[0].SelectedPrefillPod, clonedList.Groups[0].SelectedPrefillPod, testPrefillEndpoint, testPrefillScore)
	assertGroupCloneIsolation(t, original.Groups[0].SelectedDecodePod, clonedList.Groups[0].SelectedDecodePod, testDecodeEndpoint, testDecodeScore)

	clonedGroup := &clonedList.Groups[0]
	clonedGroup.ID = testChangedEndpoint
	clonedGroup.PrefillPods[0].Score = testChangedScore
	clonedGroup.PrefillPods[0].Endpoint.GetMetadata().PodName = testChangedEndpoint
	clonedGroup.PrefillPods[0].Endpoint.GetMetadata().Labels[testRoleLabelKey] = testChangedLabelValue
	clonedGroup.PrefillPods[0].Endpoint.GetMetrics().WaitingQueueSize = testChangedWaiting

	if original.Groups[0].ID != testGroupID {
		t.Fatalf("expected original group ID %q, got %q", testGroupID, original.Groups[0].ID)
	}
	if original.Groups[0].PrefillPods[0].Score != testPrefillScore {
		t.Fatalf("expected original score %.1f, got %.1f", testPrefillScore, original.Groups[0].PrefillPods[0].Score)
	}
	if got := original.Groups[0].PrefillPods[0].Endpoint.GetMetadata().PodName; got != testPrefillEndpoint {
		t.Fatalf("expected original pod name %q, got %q", testPrefillEndpoint, got)
	}
	if got := original.Groups[0].PrefillPods[0].Endpoint.GetMetadata().Labels[testRoleLabelKey]; got == testChangedLabelValue {
		t.Fatalf("expected original label to remain unchanged, got %q", got)
	}
	if got := original.Groups[0].PrefillPods[0].Endpoint.GetMetrics().WaitingQueueSize; got == testChangedWaiting {
		t.Fatalf("expected original metrics to remain unchanged, got waiting queue size %d", got)
	}
}

func TestPDGroupListCloneHandlesNilReceiverAsInitializedEmptyList(t *testing.T) {
	var original *PDGroupList

	cloned := original.Clone()
	clonedList := assertClonedPDGroupList(t, cloned)

	if len(clonedList.Groups) != 0 {
		t.Fatalf("expected cloned groups to be empty, got %d", len(clonedList.Groups))
	}
}

func newTestPDGroup() PDGroup {
	leader := newTestScoredEndpoint(testLeaderEndpointName, testLeaderAddress, testLeaderScore, map[string]string{
		testRoleLabelKey: "leader",
	})
	prefill := newTestScoredEndpoint(testPrefillEndpoint, testPrefillAddress, testPrefillScore, map[string]string{
		testRoleLabelKey: "prefill",
	})
	decode := newTestScoredEndpoint(testDecodeEndpoint, testDecodeAddress, testDecodeScore, map[string]string{
		testRoleLabelKey: "decode",
	})

	return PDGroup{
		ID:                 testGroupID,
		PrefillPods:        []fwkscheduling.ScoredEndpoint{prefill},
		DecodePods:         []fwkscheduling.ScoredEndpoint{decode},
		LeaderPod:          leader,
		SelectedPrefillPod: prefill,
		SelectedDecodePod:  decode,
	}
}

func newTestScoredEndpoint(name, address string, score float64, labels map[string]string) fwkscheduling.ScoredEndpoint {
	metrics := fwkdl.NewMetrics()
	metrics.WaitingQueueSize = 2
	metrics.KVCacheUsagePercent = 0.5

	metadata := &fwkdl.EndpointMetadata{
		NamespacedName: metav1types.NamespacedName{Namespace: testNamespace, Name: name},
		PodName:        name,
		Address:        address,
		Port:           testInferencePort,
		MetricsHost:    address + ":" + testMetricsPort,
		Labels:         cloneLabels(labels),
	}

	return fwkscheduling.ScoredEndpoint{
		Endpoint: fwkscheduling.NewEndpoint(metadata, metrics, fwkdl.NewAttributes()),
		Score:    score,
	}
}

func assertClonedPDGroupList(t *testing.T, cloned fwkplugin.StateData) *PDGroupList {
	t.Helper()
	if cloned == nil {
		t.Fatal("expected non-nil cloned result")
	}

	clonedList, ok := cloned.(*PDGroupList)
	if !ok {
		t.Fatalf("expected cloned result to be *PDGroupList, got %T", cloned)
	}
	if clonedList.Groups == nil {
		t.Fatal("expected cloned group slice to be initialized")
	}
	return clonedList
}

func assertGroupCloneIsolation(
	t *testing.T,
	original fwkscheduling.ScoredEndpoint,
	cloned fwkscheduling.ScoredEndpoint,
	expectedPodName string,
	expectedScore float64,
) {
	t.Helper()

	cloned.Score = testChangedScore
	cloned.Endpoint.GetMetadata().PodName = testChangedEndpoint
	cloned.Endpoint.GetMetadata().Labels[testRoleLabelKey] = testChangedLabelValue
	cloned.Endpoint.GetMetrics().WaitingQueueSize = testChangedWaiting

	if original.Score != expectedScore {
		t.Fatalf("expected original score %.1f, got %.1f", expectedScore, original.Score)
	}
	if got := original.Endpoint.GetMetadata().PodName; got != expectedPodName {
		t.Fatalf("expected original pod name %q, got %q", expectedPodName, got)
	}
	if got := original.Endpoint.GetMetadata().Labels[testRoleLabelKey]; got == testChangedLabelValue {
		t.Fatalf("expected original label to remain unchanged, got %q", got)
	}
	if got := original.Endpoint.GetMetrics().WaitingQueueSize; got == testChangedWaiting {
		t.Fatalf("expected original metrics to remain unchanged, got waiting queue size %d", got)
	}
}

func cloneLabels(labels map[string]string) map[string]string {
	if labels == nil {
		return map[string]string{}
	}

	cloned := make(map[string]string, len(labels))
	for key, value := range labels {
		cloned[key] = value
	}
	return cloned
}
