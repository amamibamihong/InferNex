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
	"encoding/json"
	"testing"

	fwkplugin "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/plugin"
	fwkscheduling "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/scheduling"

	"hermes-router/pkg/epp/internal/endpointmeta"
	"hermes-router/pkg/epp/internal/pd"
)

const (
	testPDKVCacheAwareFactoryName   = "test-factory-picker-pd-kv-cache-aware"
	testPDKVCacheAwareNewPickerName = "test-new-picker-pd-kv-cache-aware"
	testPDKVCacheAwareTypedNameName = "test-typed-name"
	testPDKVCacheAwareOriginalName  = "original-name"
	testPDKVCacheAwareNewName       = "new-name"
	testPDKVCacheAwarePickerName    = "test-picker-pd-kv-cache-aware"
	testGroup1ID                    = "group-1"
	testGroup2ID                    = "group-2"
	testGroup3ID                    = "group-3"
	testGroup1LeaderScore           = 1.5
	testGroup2LeaderScore           = 0.8
	testGroup3LeaderScore           = 1.2
	testGroup1PrefillScore          = 0.5
	testGroup1DecodeScore           = 0.3
	testGroup2PrefillScore          = 0.2
	testGroup2DecodeScore           = 0.3
	testGroup3PrefillScore          = 0.35
	testGroup3DecodeScore           = 0.35
	testExpectedTargetPods          = 3
	testGroupIndex1                 = 1
	testPodIndex0                   = 0
	testPodIndex1                   = 1
	testPodIndex2                   = 2
	testSingleGroupLeaderScore      = 1.0
	testSingleGroupPrefillScore     = 0.5
	testSingleGroupDecodeScore      = 0.4
	g1Pre0Name                      = "group-1-prefill-0"
	g1Pre0IP                        = "10.0.0.1"
	g1Pre1Name                      = "group-1-prefill-1"
	g1Pre1IP                        = "10.0.0.2"
	g1Dec0Name                      = "group-1-decode-0"
	g1Dec0IP                        = "10.0.1.1"
	g1Dec1Name                      = "group-1-decode-1"
	g1Dec1IP                        = "10.0.1.2"
	g1Dec2Name                      = "group-1-decode-2"
	g1Dec2IP                        = "10.0.1.3"
	g1LeadName                      = "group-1-leader"
	g1LeadIP                        = "10.0.2.1"
	g2Pre0Name                      = "group-2-prefill-0"
	g2Pre0IP                        = "10.0.0.3"
	g2Pre1Name                      = "group-2-prefill-1"
	g2Pre1IP                        = "10.0.0.4"
	g2Pre2Name                      = "group-2-prefill-2"
	g2Pre2IP                        = "10.0.0.5"
	g2Dec0Name                      = "group-2-decode-0"
	g2Dec0IP                        = "10.0.1.4"
	g2LeadName                      = "group-2-leader"
	g2LeadIP                        = "10.0.2.2"
	g3Pre0Name                      = "group-3-prefill-0"
	g3Pre0IP                        = "10.0.0.6"
	g3Pre1Name                      = "group-3-prefill-1"
	g3Pre1IP                        = "10.0.0.7"
	g3Pre2Name                      = "group-3-prefill-2"
	g3Pre2IP                        = "10.0.0.8"
	g3Dec0Name                      = "group-3-decode-0"
	g3Dec0IP                        = "10.0.1.5"
	g3Dec1Name                      = "group-3-decode-1"
	g3Dec1IP                        = "10.0.1.6"
	g3Dec2Name                      = "group-3-decode-2"
	g3Dec2IP                        = "10.0.1.7"
	g3LeadName                      = "group-3-leader"
	g3LeadIP                        = "10.0.2.3"
	g1Pre0Score                     = 0.5
	g1Pre1Score                     = 0.6
	g1Dec0Score                     = 0.4
	g1Dec1Score                     = 0.5
	g1Dec2Score                     = 0.3
	g2Pre0Score                     = 0.2
	g2Pre1Score                     = 0.3
	g2Pre2Score                     = 0.25
	g2Dec0Score                     = 0.3
	g3Pre0Score                     = 0.4
	g3Pre1Score                     = 0.45
	g3Pre2Score                     = 0.35
	g3Dec0Score                     = 0.4
	g3Dec1Score                     = 0.35
	g3Dec2Score                     = 0.45
	defPreIP                        = "10.0.0.1"
	defDecIP                        = "10.0.1.1"
	defLeadIP                       = "10.0.2.1"
	preSuffix                       = "-prefill-0"
	decSuffix                       = "-decode-0"
	leadSuffix                      = "-leader"
)

func TestPickerPDKVCacheAwareFactory(t *testing.T) {
	rawParams := json.RawMessage(`{}`)
	handle := fwkplugin.NewEppHandle(context.Background(), nil)

	plugin, err := PDKVCacheAwareFactory(testPDKVCacheAwareFactoryName, rawParams, handle)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if plugin == nil {
		t.Fatal("expected non-nil plugin, got nil")
	}
	picker, ok := plugin.(*PDKVCacheAware)
	if !ok {
		t.Fatal("expected *PDKVCacheAware type")
	}
	if picker.typedName.Name != testPDKVCacheAwareFactoryName {
		t.Errorf("expected name %s, got %s", testPDKVCacheAwareFactoryName, picker.typedName.Name)
	}
}

func TestNewPickerPDKVCacheAware(t *testing.T) {
	picker := NewPDKVCacheAware(testPDKVCacheAwareNewPickerName, context.Background())
	if picker.typedName.Name != testPDKVCacheAwareNewPickerName {
		t.Errorf("expected name %s, got %s", testPDKVCacheAwareNewPickerName, picker.typedName.Name)
	}
	if picker.typedName.Type != PDKVCacheAwareType {
		t.Errorf("expected type %s, got %s", PDKVCacheAwareType, picker.typedName.Type)
	}
}

func TestPickerPDKVCacheAwareTypedName(t *testing.T) {
	picker := &PDKVCacheAware{typedName: fwkplugin.TypedName{Type: PDKVCacheAwareType, Name: testPDKVCacheAwareTypedNameName}}
	typedName := picker.TypedName()
	if typedName.Type != PDKVCacheAwareType {
		t.Errorf("expected type %s, got %s", PDKVCacheAwareType, typedName.Type)
	}
	if typedName.Name != testPDKVCacheAwareTypedNameName {
		t.Errorf("expected name %s, got %s", testPDKVCacheAwareTypedNameName, typedName.Name)
	}
}

func TestPickerPDKVCacheAwareWithName(t *testing.T) {
	original := &PDKVCacheAware{typedName: fwkplugin.TypedName{Type: PDKVCacheAwareType, Name: testPDKVCacheAwareOriginalName}}
	newPicker := original.WithName(testPDKVCacheAwareNewName)
	if newPicker.typedName.Name != testPDKVCacheAwareNewName {
		t.Errorf("expected name %s, got %s", testPDKVCacheAwareNewName, newPicker.typedName.Name)
	}
	if original.typedName.Name != testPDKVCacheAwareNewName {
		t.Error("expected original picker to be modified")
	}
}

func TestPickMultipleGroups(t *testing.T) {
	groups := createTestGroups()
	state := createStateWithGroups(groups)
	picker := NewPDKVCacheAware(testPDKVCacheAwarePickerName, context.Background())

	result := picker.Pick(context.Background(), state, nil)
	if result == nil {
		t.Fatal("expected non-nil result")
	}
	if len(result.TargetEndpoints) != testExpectedTargetPods {
		t.Errorf("expected %d target pods, got %d", testExpectedTargetPods, len(result.TargetEndpoints))
	}
	if testGroupIndex1 >= 0 && testGroupIndex1 < len(groups) {
		verifySelectedGroup(t, result, groups[testGroupIndex1])
	}
	if testGroupIndex1 >= len(groups) {
		t.Fatalf("group index %d out of range, groups len=%d", testGroupIndex1, len(groups))
	}
}

func TestPickEmptyGroupList(t *testing.T) {
	state := fwkscheduling.NewCycleState()
	state.Write(pd.PDGroupsCycleStateKey, &pd.PDGroupList{Groups: []pd.PDGroup{}})
	picker := NewPDKVCacheAware(testPDKVCacheAwarePickerName, context.Background())

	result := picker.Pick(context.Background(), state, nil)
	if result != nil {
		t.Error("expected nil result for empty group list")
	}
}

func TestPickMissingState(t *testing.T) {
	state := fwkscheduling.NewCycleState()
	picker := NewPDKVCacheAware(testPDKVCacheAwarePickerName, context.Background())

	result := picker.Pick(context.Background(), state, nil)
	if result != nil {
		t.Error("expected nil result for missing state")
	}
}

func TestPickSingleGroup(t *testing.T) {
	groups := []pd.PDGroup{createPDGroup(testGroup1ID, testSingleGroupLeaderScore, testSingleGroupPrefillScore, testSingleGroupDecodeScore)}
	state := createStateWithGroups(groups)
	picker := NewPDKVCacheAware(testPDKVCacheAwarePickerName, context.Background())

	result := picker.Pick(context.Background(), state, nil)
	if result == nil {
		t.Fatal("expected non-nil result for single group")
	}
	if len(result.TargetEndpoints) != testExpectedTargetPods {
		t.Errorf("expected %d target pods, got %d", testExpectedTargetPods, len(result.TargetEndpoints))
	}
}

func createTestGroups() []pd.PDGroup {
	return []pd.PDGroup{
		{
			ID: testGroup1ID,
			PrefillPods: []fwkscheduling.ScoredEndpoint{
				newTestScoredPod(g1Pre0Name, g1Pre0IP, g1Pre0Score),
				newTestScoredPod(g1Pre1Name, g1Pre1IP, g1Pre1Score),
			},
			DecodePods: []fwkscheduling.ScoredEndpoint{
				newTestScoredPod(g1Dec0Name, g1Dec0IP, g1Dec0Score),
				newTestScoredPod(g1Dec1Name, g1Dec1IP, g1Dec1Score),
				newTestScoredPod(g1Dec2Name, g1Dec2IP, g1Dec2Score),
			},
			LeaderPod:          newTestScoredPod(g1LeadName, g1LeadIP, testGroup1LeaderScore),
			SelectedPrefillPod: newTestScoredPod(g1Pre0Name, g1Pre0IP, g1Pre0Score),
			SelectedDecodePod:  newTestScoredPod(g1Dec2Name, g1Dec2IP, g1Dec2Score),
		},
		{
			ID: testGroup2ID,
			PrefillPods: []fwkscheduling.ScoredEndpoint{
				newTestScoredPod(g2Pre0Name, g2Pre0IP, g2Pre0Score),
				newTestScoredPod(g2Pre1Name, g2Pre1IP, g2Pre1Score),
				newTestScoredPod(g2Pre2Name, g2Pre2IP, g2Pre2Score),
			},
			DecodePods: []fwkscheduling.ScoredEndpoint{
				newTestScoredPod(g2Dec0Name, g2Dec0IP, g2Dec0Score),
			},
			LeaderPod:          newTestScoredPod(g2LeadName, g2LeadIP, testGroup2LeaderScore),
			SelectedPrefillPod: newTestScoredPod(g2Pre0Name, g2Pre0IP, g2Pre0Score),
			SelectedDecodePod:  newTestScoredPod(g2Dec0Name, g2Dec0IP, g2Dec0Score),
		},
		{
			ID: testGroup3ID,
			PrefillPods: []fwkscheduling.ScoredEndpoint{
				newTestScoredPod(g3Pre0Name, g3Pre0IP, g3Pre0Score),
				newTestScoredPod(g3Pre1Name, g3Pre1IP, g3Pre1Score),
				newTestScoredPod(g3Pre2Name, g3Pre2IP, g3Pre2Score),
			},
			DecodePods: []fwkscheduling.ScoredEndpoint{
				newTestScoredPod(g3Dec0Name, g3Dec0IP, g3Dec0Score),
				newTestScoredPod(g3Dec1Name, g3Dec1IP, g3Dec1Score),
				newTestScoredPod(g3Dec2Name, g3Dec2IP, g3Dec2Score),
			},
			LeaderPod:          newTestScoredPod(g3LeadName, g3LeadIP, testGroup3LeaderScore),
			SelectedPrefillPod: newTestScoredPod(g3Pre2Name, g3Pre2IP, g3Pre2Score),
			SelectedDecodePod:  newTestScoredPod(g3Dec1Name, g3Dec1IP, g3Dec1Score),
		},
	}
}

func createPDGroup(groupID string, leaderScore, prefillScore, decodeScore float64) pd.PDGroup {
	return pd.PDGroup{
		ID:                 groupID,
		PrefillPods:        []fwkscheduling.ScoredEndpoint{newTestScoredPod(groupID+preSuffix, defPreIP, prefillScore)},
		DecodePods:         []fwkscheduling.ScoredEndpoint{newTestScoredPod(groupID+decSuffix, defDecIP, decodeScore)},
		LeaderPod:          newTestScoredPod(groupID+leadSuffix, defLeadIP, leaderScore),
		SelectedPrefillPod: newTestScoredPod(groupID+preSuffix, defPreIP, prefillScore),
		SelectedDecodePod:  newTestScoredPod(groupID+decSuffix, defDecIP, decodeScore),
	}
}

func createStateWithGroups(groups []pd.PDGroup) *fwkscheduling.CycleState {
	state := fwkscheduling.NewCycleState()
	state.Write(pd.PDGroupsCycleStateKey, &pd.PDGroupList{Groups: groups})
	return state
}

func verifySelectedGroup(t *testing.T, result *fwkscheduling.ProfileRunResult, expectedGroup pd.PDGroup) {
	t.Helper()
	expectedLeaderPod := expectedGroup.LeaderPod.Endpoint
	expectedPrefillPod := expectedGroup.SelectedPrefillPod.Endpoint
	expectedDecodePod := expectedGroup.SelectedDecodePod.Endpoint

	if !fwkscheduling.EndpointComparer(result.TargetEndpoints[testPodIndex0], expectedLeaderPod) {
		t.Errorf("expected leader pod %v, got %v", expectedLeaderPod, result.TargetEndpoints[testPodIndex0])
	}
	if !fwkscheduling.EndpointComparer(result.TargetEndpoints[testPodIndex1], expectedPrefillPod) {
		t.Errorf("expected prefill pod %v, got %v", expectedPrefillPod, result.TargetEndpoints[testPodIndex1])
	}
	if !fwkscheduling.EndpointComparer(result.TargetEndpoints[testPodIndex2], expectedDecodePod) {
		t.Errorf("expected decode pod %v, got %v", expectedDecodePod, result.TargetEndpoints[testPodIndex2])
	}

	leaderAddress := endpointmeta.EndpointAddress(result.TargetEndpoints[testPodIndex0])
	prefillAddress := endpointmeta.EndpointAddress(result.TargetEndpoints[testPodIndex1])
	decodeAddress := endpointmeta.EndpointAddress(result.TargetEndpoints[testPodIndex2])

	if leaderAddress != g2LeadIP {
		t.Errorf("expected leader pod address %s, got %s", g2LeadIP, leaderAddress)
	}
	if prefillAddress != g2Pre0IP {
		t.Errorf("expected prefill pod address %s, got %s", g2Pre0IP, prefillAddress)
	}
	if decodeAddress != g2Dec0IP {
		t.Errorf("expected decode pod address %s, got %s", g2Dec0IP, decodeAddress)
	}
}
