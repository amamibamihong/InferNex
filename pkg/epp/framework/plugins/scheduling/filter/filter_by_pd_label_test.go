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

package filter

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"

	metav1types "k8s.io/apimachinery/pkg/types"
	fwkdl "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/datalayer"
	fwkplugin "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/plugin"
	fwkscheduling "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/scheduling"

	"hermes-router/pkg/epp/internal/pd"
)

// TestByPDLabelFactory tests ByPDLabelFactory function.
const (
	testFactoryName = "test-factory-filter"
)

func TestByPDLabelFactory(t *testing.T) {
	rawParams := json.RawMessage(`{}`)
	handle := fwkplugin.NewEppHandle(context.Background(), nil)

	plugin, err := ByPDLabelFactory(testFactoryName, rawParams, handle)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if plugin == nil {
		t.Fatal("expected non-nil plugin, got nil")
	}
	filter, ok := plugin.(*ByPDLabel)
	if !ok {
		t.Fatal("expected *ByPDLabel type")
	}
	if filter.typedName.Name != testFactoryName {
		t.Errorf("expected name %s, got %s", testFactoryName, filter.typedName.Name)
	}
}

func TestByPDLabelFactoryInvalidParameters(t *testing.T) {
	rawParams := json.RawMessage(`{"pdLabelName":`)
	handle := fwkplugin.NewEppHandle(context.Background(), nil)

	plugin, err := ByPDLabelFactory(testFactoryName, rawParams, handle)

	if err == nil {
		t.Fatal("expected error for invalid parameters")
	}
	if plugin != nil {
		t.Fatalf("expected nil plugin on invalid parameters, got %T", plugin)
	}
}

// TestNewByPDLabel tests NewByPDLabel function.
const (
	testNewFilterName       = "test-new-filter"
	testParamRoleLabelName  = "openfuyao.com/pdRole"
	testParamGroupLabelName = "openfuyao.com/pdGroupID"
	testParamPrefillValue   = "prefill"
	testParamDecodeValue    = "decode"
	testParamLeaderValue    = "leader"
)

func TestNewByPDLabel(t *testing.T) {
	rawParams := json.RawMessage(`{
		"pdLabelName": "openfuyao.com/pdRole",
		"pdGroupLabelName": "openfuyao.com/pdGroupID",
		"prefillValue": "prefill",
		"decodeValue": "decode",
		"leaderValue": "leader"
	}`)

	filter := NewByPDLabel(context.Background(), testNewFilterName, rawParams)

	if filter.typedName.Name != testNewFilterName {
		t.Errorf("expected name %s, got %s", testNewFilterName, filter.typedName.Name)
	}
	if filter.roleLabelName != testParamRoleLabelName {
		t.Errorf("expected roleLabelName %s, got %s", testParamRoleLabelName, filter.roleLabelName)
	}
	if filter.groupLabelName != testParamGroupLabelName {
		t.Errorf("expected groupLabelName %s, got %s", testParamGroupLabelName, filter.groupLabelName)
	}
	if filter.prefillValue != testParamPrefillValue {
		t.Errorf("expected prefillValue %s, got %s", testParamPrefillValue, filter.prefillValue)
	}
	if filter.decodeValue != testParamDecodeValue {
		t.Errorf("expected decodeValue %s, got %s", testParamDecodeValue, filter.decodeValue)
	}
	if filter.leaderValue != testParamLeaderValue {
		t.Errorf("expected leaderValue %s, got %s", testParamLeaderValue, filter.leaderValue)
	}
}

// TestNewByPDLabelEmptyParams tests NewByPDLabel with empty parameters.
func TestNewByPDLabelEmptyParams(t *testing.T) {
	rawParams := json.RawMessage(`{}`)

	filter := NewByPDLabel(context.Background(), testNewFilterName, rawParams)

	if filter.typedName.Name != testNewFilterName {
		t.Errorf("expected name %s, got %s", testNewFilterName, filter.typedName.Name)
	}
	if filter.roleLabelName != "" {
		t.Errorf("expected empty roleLabelName, got %s", filter.roleLabelName)
	}
}

// TestTypedName tests TypedName method.
const (
	testTypedNameName = "test-typed-name"
	testOldName       = "old-name"
	testNewName       = "new-name"
)

func TestTypedName(t *testing.T) {
	filter := &ByPDLabel{
		typedName: fwkplugin.TypedName{Type: ByPDLabelType, Name: testTypedNameName},
	}

	typedName := filter.TypedName()

	if typedName.Type != ByPDLabelType {
		t.Errorf("expected type %s, got %s", ByPDLabelType, typedName.Type)
	}
	if typedName.Name != testTypedNameName {
		t.Errorf("wanted name %s, got %s", testTypedNameName, typedName.Name)
	}
}

func TestWithName(t *testing.T) {
	original := &ByPDLabel{
		typedName:      fwkplugin.TypedName{Type: ByPDLabelType, Name: testOldName},
		roleLabelName:  testParamRoleLabelName,
		groupLabelName: testParamGroupLabelName,
		prefillValue:   testParamPrefillValue,
		decodeValue:    testParamDecodeValue,
		leaderValue:    testParamLeaderValue,
	}

	newFilter := original.WithName(testNewName)

	if newFilter.typedName.Name != testNewName {
		t.Errorf("expected name %s, got %s", testNewName, newFilter.typedName.Name)
	}
	if newFilter.roleLabelName != testParamRoleLabelName {
		t.Errorf("expected roleLabelName %s, got %s", testParamRoleLabelName, newFilter.roleLabelName)
	}
	if original.typedName.Name != testOldName {
		t.Error("original filter should not be modified")
	}
}

// TestFilterEmptyPods tests Filter with empty pods list.
const (
	testEmptyPodsLength = 0
	testRequestID       = "test-request"
)

func TestFilterEmptyPods(t *testing.T) {
	filter := createTestFilter()
	state, request := newTestStateAndRequest()

	resultPods := filter.Filter(context.Background(), state, request, []fwkscheduling.Endpoint{})

	assertPodCount(t, resultPods, testEmptyPodsLength)
	assertStateDeleted(t, state)
}

// TestFilterGroupsPods tests Filter with multiple groups.
const (
	testGroup1ID        = "group-1"
	testGroup2ID        = "group-2"
	testGroup3ID        = "group-3"
	testPrefillPodCount = 2
	testDecodePodCount  = 2
	testExpectedGroups  = 3
)

func TestFilterGroupsPods(t *testing.T) {
	filter := createTestFilter()
	pods := createPodsWithGroups(testGroup1ID, testGroup2ID, testGroup3ID)
	state, request := newTestStateAndRequest()

	resultPods := filter.Filter(context.Background(), state, request, pods)

	assertPodCount(t, resultPods, len(pods))
	pdGroupList := readPDGroupList(t, state)
	assertGroupCount(t, pdGroupList, testExpectedGroups)
	verifyGroupStructure(t, pdGroupList.Groups[0], testPrefillPodCount, testDecodePodCount)
}

// TestFilterPodsMissingLabels tests Filter with pods missing labels.
const (
	testPodWithoutRoleLabelName  = "pod-no-role"
	testPodWithoutGroupLabelName = "pod-no-group"
	testPodWithEmptyGroupIDName  = "pod-empty-group"
	testEmptyString              = ""
	testOldGroupID               = "old-group"
)

func TestFilterPodsMissingLabels(t *testing.T) {
	filter := createTestFilter()
	pods := []fwkscheduling.Endpoint{
		createPodWithLabels(testPodWithoutRoleLabelName, map[string]string{
			testParamGroupLabelName: testGroup1ID,
		}),
		createPodWithLabels(testPodWithoutGroupLabelName, map[string]string{
			testParamRoleLabelName: testParamPrefillValue,
		}),
		createPodWithLabels(testPodWithEmptyGroupIDName, map[string]string{
			testParamRoleLabelName:  testParamPrefillValue,
			testParamGroupLabelName: testEmptyString,
		}),
	}
	state, request := newTestStateAndRequest()
	state.Write(pd.PDGroupsCycleStateKey, &pd.PDGroupList{
		Groups: []pd.PDGroup{{ID: testOldGroupID}},
	})

	resultPods := filter.Filter(context.Background(), state, request, pods)

	assertPodCount(t, resultPods, len(pods))
	assertStateDeleted(t, state)
}

// TestFilterPodsWithInvalidRole tests Filter with pods having invalid role values.
const (
	testPodInvalidRoleName = "pod-invalid-role"
	testInvalidRoleValue   = "invalid-role"
	testEmptyPodCount      = 0
)

func TestFilterPodsWithInvalidRole(t *testing.T) {
	filter := createTestFilter()
	pods := []fwkscheduling.Endpoint{
		createPodWithLabels(testPodInvalidRoleName, map[string]string{
			testParamRoleLabelName:  testInvalidRoleValue,
			testParamGroupLabelName: testGroup1ID,
		}),
	}
	state, request := newTestStateAndRequest()

	resultPods := filter.Filter(context.Background(), state, request, pods)

	assertPodCount(t, resultPods, len(pods))
	// Invalid role creates an invalid group (no PrefillPods and DecodePods),
	// which will be filtered out by validation, resulting in state deletion.
	assertStateDeleted(t, state)
}

// TestFilterPodsWithValidGroup tests Filter with pods that form a valid group.
const (
	testPodPrefillName = "pod-prefill"
	testPodDecodeName  = "pod-decode"
	testPodLeaderName  = "pod-leader"
	testSingleGroup    = 1
)

func TestFilterPodsWithValidGroup(t *testing.T) {
	filter := createTestFilter()
	pods := []fwkscheduling.Endpoint{
		createPodWithLabels(testPodPrefillName, map[string]string{
			testParamRoleLabelName:  testParamPrefillValue,
			testParamGroupLabelName: testGroup1ID,
		}),
		createPodWithLabels(testPodDecodeName, map[string]string{
			testParamRoleLabelName:  testParamDecodeValue,
			testParamGroupLabelName: testGroup1ID,
		}),
		createPodWithLabels(testPodLeaderName, map[string]string{
			testParamRoleLabelName:  testParamLeaderValue,
			testParamGroupLabelName: testGroup1ID,
		}),
	}
	state, request := newTestStateAndRequest()

	resultPods := filter.Filter(context.Background(), state, request, pods)

	assertPodCount(t, resultPods, len(pods))
	pdGroupList := readPDGroupList(t, state)
	assertGroupCount(t, pdGroupList, testSingleGroup)
}

// TestFilterSortsGroupIDs tests that Filter sorts group IDs alphabetically.
const (
	testGroupAID = "group-a"
	testGroupBID = "group-b"
	testGroupCID = "group-c"
)

const (
	testGroupIndex0 = 0
	testGroupIndex1 = 1
	testGroupIndex2 = 2
)

func TestFilterSortsGroupIDs(t *testing.T) {
	filter := createTestFilter()
	pods := createPodsWithGroups(testGroupCID, testGroupAID, testGroupBID)
	state, request := newTestStateAndRequest()

	filter.Filter(context.Background(), state, request, pods)

	pdGroupList := readPDGroupList(t, state)
	assertGroupCount(t, pdGroupList, testExpectedGroups)
	if pdGroupList.Groups[testGroupIndex0].ID != testGroupAID {
		t.Errorf("expected first group ID %s, got %s", testGroupAID, pdGroupList.Groups[testGroupIndex0].ID)
	}
	if pdGroupList.Groups[testGroupIndex1].ID != testGroupBID {
		t.Errorf("expected second group ID %s, got %s", testGroupBID, pdGroupList.Groups[testGroupIndex1].ID)
	}
	if pdGroupList.Groups[testGroupIndex2].ID != testGroupCID {
		t.Errorf("expected third group ID %s, got %s", testGroupCID, pdGroupList.Groups[testGroupIndex2].ID)
	}
}

// Helper functions
const (
	testFilterName = "test-filter"
)

func createTestFilter() *ByPDLabel {
	return &ByPDLabel{
		typedName:      fwkplugin.TypedName{Type: ByPDLabelType, Name: testFilterName},
		roleLabelName:  testParamRoleLabelName,
		groupLabelName: testParamGroupLabelName,
		prefillValue:   testParamPrefillValue,
		decodeValue:    testParamDecodeValue,
		leaderValue:    testParamLeaderValue,
	}
}

func createPodsWithGroups(groupIDs ...string) []fwkscheduling.Endpoint {
	pods := make([]fwkscheduling.Endpoint, 0)
	for _, groupID := range groupIDs {
		for i := 0; i < testPrefillPodCount; i++ {
			pods = append(pods, createPodWithLabels(
				groupID+"-prefill-"+strconv.Itoa(i),
				map[string]string{
					testParamRoleLabelName:  testParamPrefillValue,
					testParamGroupLabelName: groupID,
				}))
		}
		for i := 0; i < testDecodePodCount; i++ {
			pods = append(pods, createPodWithLabels(
				groupID+"-decode-"+strconv.Itoa(i),
				map[string]string{
					testParamRoleLabelName:  testParamDecodeValue,
					testParamGroupLabelName: groupID,
				}))
		}
		pods = append(pods, createPodWithLabels(
			groupID+"-leader-0",
			map[string]string{
				testParamRoleLabelName:  testParamLeaderValue,
				testParamGroupLabelName: groupID,
			}))
	}
	return pods
}

func createPodWithLabels(name string, labels map[string]string) fwkscheduling.Endpoint {
	metadata := &fwkdl.EndpointMetadata{
		NamespacedName: metav1types.NamespacedName{Namespace: "default", Name: name},
		PodName:        name,
		Address:        name + ".svc.cluster.local",
		Port:           "8080",
		Labels:         commonCloneLabels(labels),
	}
	return fwkscheduling.NewEndpoint(metadata, fwkdl.NewMetrics(), fwkdl.NewAttributes())
}

// newTestStateAndRequest 创建测试用的 state 和 request。
func newTestStateAndRequest() (*fwkscheduling.CycleState, *fwkscheduling.LLMRequest) {
	return fwkscheduling.NewCycleState(), &fwkscheduling.LLMRequest{RequestId: testRequestID}
}

// assertPodCount 断言 pods 数量。
func assertPodCount(t *testing.T, pods []fwkscheduling.Endpoint, expected int) {
	t.Helper()
	if len(pods) != expected {
		t.Errorf("expected %d pods, got %d", expected, len(pods))
	}
}

// readPDGroupList 从 state 中读取 PDGroupList，失败时终止测试。
func readPDGroupList(t *testing.T, state *fwkscheduling.CycleState) *pd.PDGroupList {
	t.Helper()
	pdGroupList, err := fwkscheduling.ReadCycleStateKey[*pd.PDGroupList](
		state, pd.PDGroupsCycleStateKey,
	)
	if err != nil {
		t.Fatalf("failed to read pd groups: %v", err)
	}
	return pdGroupList
}

// assertGroupCount 断言 PDGroupList 中的组数量。
func assertGroupCount(t *testing.T, pdGroupList *pd.PDGroupList, expected int) {
	t.Helper()
	if len(pdGroupList.Groups) != expected {
		t.Errorf("expected %d groups, got %d", expected, len(pdGroupList.Groups))
	}
}

// assertStateDeleted 断言 state 中的 PDGroupList 已被删除。
func assertStateDeleted(t *testing.T, state *fwkscheduling.CycleState) {
	t.Helper()
	_, err := fwkscheduling.ReadCycleStateKey[*pd.PDGroupList](
		state, pd.PDGroupsCycleStateKey,
	)
	if err == nil {
		t.Error("expected state key to be deleted")
	}
}

// assertGroupID 断言组的 ID。
func assertGroupID(t *testing.T, group pd.PDGroup, expected string) {
	t.Helper()
	if group.ID != expected {
		t.Errorf("expected group ID %s, got %s", expected, group.ID)
	}
}

// assertPodCountInGroup 断言组中 prefill 和 decode pods 的数量。
func assertPodCountInGroup(
	t *testing.T,
	group pd.PDGroup,
	expectedPrefill, expectedDecode int,
) {
	t.Helper()
	if len(group.PrefillPods) != expectedPrefill {
		t.Errorf("expected %d prefill pods, got %d", expectedPrefill, len(group.PrefillPods))
	}
	if len(group.DecodePods) != expectedDecode {
		t.Errorf("expected %d decode pods, got %d", expectedDecode, len(group.DecodePods))
	}
}

func verifyGroupStructure(t *testing.T, group pd.PDGroup, expectedPrefill, expectedDecode int) {
	if group.ID == "" {
		t.Error("group ID should not be empty")
	}
	if len(group.PrefillPods) != expectedPrefill {
		t.Errorf("expected %d prefill pods, got %d", expectedPrefill, len(group.PrefillPods))
	}
	if len(group.DecodePods) != expectedDecode {
		t.Errorf("expected %d decode pods, got %d", expectedDecode, len(group.DecodePods))
	}
	if group.LeaderPod.Endpoint == nil {
		t.Error("leader pod should not be nil")
	}
}

func commonCloneLabels(labels map[string]string) map[string]string {
	if labels == nil {
		return map[string]string{}
	}

	cloned := make(map[string]string, len(labels))
	for key, value := range labels {
		cloned[key] = value
	}
	return cloned
}
