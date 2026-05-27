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

package scorer

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	fwkplugin "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/plugin"
	fwkscheduling "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/scheduling"

	"hermes-router/pkg/epp/internal/endpointmeta"
	"hermes-router/pkg/epp/internal/kvcache"
	"hermes-router/pkg/epp/internal/pd"
)

func TestPDKVCacheAwareFactoryDefaultsAndName(t *testing.T) {
	plugin, err := PDKVCacheAwareFactory("pd-kv", json.RawMessage(`{}`), newTestHandle())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	scorer, ok := plugin.(*PDKVCacheAware)
	if !ok {
		t.Fatalf("expected *PDKVCacheAware, got %T", plugin)
	}
	if scorer.typedName.Name != "pd-kv" {
		t.Fatalf("expected name pd-kv, got %q", scorer.typedName.Name)
	}
	if scorer.params.DecodeWaitingRequestWeight != kvcache.DefaultDecodeWaitingRequestWeight {
		t.Fatalf("expected default decode waiting weight %v, got %v", kvcache.DefaultDecodeWaitingRequestWeight, scorer.params.DecodeWaitingRequestWeight)
	}
}

func TestPDKVCacheAwareFactoryRejectsInvalidJSON(t *testing.T) {
	_, err := PDKVCacheAwareFactory("pd-kv", json.RawMessage(`{invalid}`), newTestHandle())
	if err == nil {
		t.Fatal("expected invalid json error")
	}
}

func TestPDKVCacheAwareTypedNameAndWithName(t *testing.T) {
	scorer := &PDKVCacheAware{typedName: fwkplugin.TypedName{Type: PDKVCacheAwareType, Name: "before"}}
	scorer.WithName("after")
	if got := scorer.TypedName(); got.Type != PDKVCacheAwareType || got.Name != "after" {
		t.Fatalf("unexpected typed name: %+v", got)
	}
}

func TestPDKVCacheAwareScoreMissingStateReturnsEmptyMap(t *testing.T) {
	scorer := NewPDKVCacheAware(context.Background(), kvcache.KVCacheAwareParameters{})
	scores := scorer.Score(context.Background(), fwkscheduling.NewCycleState(), newCompletionsRequest("req", "model", "hello"), nil)
	if len(scores) != 0 {
		t.Fatalf("expected empty score map, got %d entries", len(scores))
	}
}

func TestPDKVCacheAwareScoreUpdatesPDGroupsInState(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(kvcache.KVCacheManagerResponse{
			ServerScoreList: []map[string]float64{{"10.0.1.2": 0.9}, {"10.0.2.2": 0.4}},
			Message:         "ok",
			Status:          http.StatusOK,
		})
	}))
	defer server.Close()
	host, port := mustSplitHostPort(t, server.URL)
	scorer := NewPDKVCacheAware(context.Background(), kvcache.KVCacheAwareParameters{
		KVCacheNotHitRateWeight:     1.0,
		XPUCacheUsageWeight:         2.0,
		PrefillWaitingRequestWeight: 3.0,
		DecodeWaitingRequestWeight:  4.0,
		PrefillPodScoreWeight:       0.6,
		DecodePodScoreWeight:        0.4,
		KVCacheManagerIP:            host,
		KVCacheManagerPort:          port,
		KVCacheManagerPath:          "",
		KVCacheManagerTimeout:       kvcache.DurationInSeconds(kvcache.DefaultKVCacheManagerTimeout),
	})
	state := fwkscheduling.NewCycleState()
	writePDGroups(state,
		newPDGroup(
			"group-a",
			newTestScoredEndpoint("leader-a", "10.0.1.1", 0, 0, 0, map[string]string{testPDRoleLabelKey: testLeaderRoleValue, testPDGroupLabelKey: "group-a"}),
			[]fwkscheduling.ScoredEndpoint{newTestScoredEndpoint("prefill-a", "10.0.1.2", 0, 1, 0.1, map[string]string{testPDRoleLabelKey: testPrefillRoleValue, testPDGroupLabelKey: "group-a"})},
			[]fwkscheduling.ScoredEndpoint{newTestScoredEndpoint("decode-a", "10.0.1.3", 0, 5, 0.0, map[string]string{testPDRoleLabelKey: testDecodeRoleValue, testPDGroupLabelKey: "group-a"})},
		),
		newPDGroup(
			"group-b",
			newTestScoredEndpoint("leader-b", "10.0.2.1", 0, 0, 0, map[string]string{testPDRoleLabelKey: testLeaderRoleValue, testPDGroupLabelKey: "group-b"}),
			[]fwkscheduling.ScoredEndpoint{newTestScoredEndpoint("prefill-b", "10.0.2.2", 0, 2, 0.3, map[string]string{testPDRoleLabelKey: testPrefillRoleValue, testPDGroupLabelKey: "group-b"})},
			[]fwkscheduling.ScoredEndpoint{newTestScoredEndpoint("decode-b", "10.0.2.3", 0, 9, 0.0, map[string]string{testPDRoleLabelKey: testDecodeRoleValue, testPDGroupLabelKey: "group-b"})},
		),
	)

	scores := scorer.Score(context.Background(), state, newCompletionsRequest("req", "model", "hello"), nil)
	if len(scores) != 0 {
		t.Fatalf("expected empty direct score map, got %d entries", len(scores))
	}
	stored, err := fwkscheduling.ReadCycleStateKey[*pd.PDGroupList](state, pd.PDGroupsCycleStateKey)
	if err != nil {
		t.Fatalf("read cycle state: %v", err)
	}
	if stored.Groups[0].SelectedPrefillPod.Endpoint == nil || stored.Groups[0].SelectedDecodePod.Endpoint == nil {
		t.Fatal("expected selected endpoints to be written back to state")
	}
	if stored.Groups[0].LeaderPod.Score <= 0 && stored.Groups[1].LeaderPod.Score <= 0 {
		t.Fatal("expected at least one group score to be updated")
	}
}

func TestPDKVCacheAwareScoreHandlesDecodePodWithoutMetrics(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(kvcache.KVCacheManagerResponse{ServerScoreList: []map[string]float64{{"10.0.3.2": 0.7}}, Message: "ok", Status: http.StatusOK})
	}))
	defer server.Close()
	host, port := mustSplitHostPort(t, server.URL)
	scorer := NewPDKVCacheAware(context.Background(), kvcache.KVCacheAwareParameters{
		KVCacheNotHitRateWeight:     1.0,
		XPUCacheUsageWeight:         2.0,
		PrefillWaitingRequestWeight: 3.0,
		DecodeWaitingRequestWeight:  4.0,
		PrefillPodScoreWeight:       0.6,
		DecodePodScoreWeight:        0.4,
		KVCacheManagerIP:            host,
		KVCacheManagerPort:          port,
		KVCacheManagerPath:          "",
		KVCacheManagerTimeout:       kvcache.DurationInSeconds(kvcache.DefaultKVCacheManagerTimeout),
	})
	decodeMetadata := endpointmeta.EndpointMetadataOf(newTestEndpoint("decode-nil", "10.0.3.3", map[string]string{testPDRoleLabelKey: testDecodeRoleValue, testPDGroupLabelKey: "group-c"}))
	state := fwkscheduling.NewCycleState()
	writePDGroups(state, newPDGroup(
		"group-c",
		newTestScoredEndpoint("leader-c", "10.0.3.1", 0, 0, 0, map[string]string{testPDRoleLabelKey: testLeaderRoleValue, testPDGroupLabelKey: "group-c"}),
		[]fwkscheduling.ScoredEndpoint{newTestScoredEndpoint("prefill-c", "10.0.3.2", 0, 1, 0.2, map[string]string{testPDRoleLabelKey: testPrefillRoleValue, testPDGroupLabelKey: "group-c"})},
		[]fwkscheduling.ScoredEndpoint{{Endpoint: fwkscheduling.NewEndpoint(decodeMetadata, nil, nil)}},
	))

	_ = scorer.Score(context.Background(), state, newCompletionsRequest("req", "model", "hello"), nil)
	stored, err := fwkscheduling.ReadCycleStateKey[*pd.PDGroupList](state, pd.PDGroupsCycleStateKey)
	if err != nil {
		t.Fatalf("read cycle state: %v", err)
	}
	if stored.Groups[0].SelectedDecodePod.Endpoint == nil {
		t.Fatal("expected decode endpoint to remain selected even without metrics")
	}
}

func TestPDKVCacheAwareScoreFallsBackToLocalMetricsWhenManagerFails(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer server.Close()
	host, port := mustSplitHostPort(t, server.URL)
	scorer := NewPDKVCacheAware(context.Background(), kvcache.KVCacheAwareParameters{
		KVCacheNotHitRateWeight:     1.0,
		XPUCacheUsageWeight:         2.0,
		PrefillWaitingRequestWeight: 3.0,
		DecodeWaitingRequestWeight:  4.0,
		PrefillPodScoreWeight:       0.6,
		DecodePodScoreWeight:        0.4,
		KVCacheManagerIP:            host,
		KVCacheManagerPort:          port,
		KVCacheManagerPath:          "",
		KVCacheManagerTimeout:       kvcache.DurationInSeconds(kvcache.DefaultKVCacheManagerTimeout),
	})
	state := fwkscheduling.NewCycleState()
	writePDGroups(state, newPDGroup(
		"group-fallback",
		newTestScoredEndpoint("leader-a", "10.0.4.1", 0, 0, 0, map[string]string{testPDRoleLabelKey: testLeaderRoleValue, testPDGroupLabelKey: "group-fallback"}),
		[]fwkscheduling.ScoredEndpoint{
			newTestScoredEndpoint("prefill-fast", "10.0.4.2", 0, 1, 0.1, map[string]string{testPDRoleLabelKey: testPrefillRoleValue, testPDGroupLabelKey: "group-fallback"}),
			newTestScoredEndpoint("prefill-slow", "10.0.4.3", 0, 8, 0.6, map[string]string{testPDRoleLabelKey: testPrefillRoleValue, testPDGroupLabelKey: "group-fallback"}),
		},
		[]fwkscheduling.ScoredEndpoint{
			newTestScoredEndpoint("decode-fast", "10.0.4.4", 0, 1, 0, map[string]string{testPDRoleLabelKey: testDecodeRoleValue, testPDGroupLabelKey: "group-fallback"}),
			newTestScoredEndpoint("decode-slow", "10.0.4.5", 0, 7, 0, map[string]string{testPDRoleLabelKey: testDecodeRoleValue, testPDGroupLabelKey: "group-fallback"}),
		},
	))

	_ = scorer.Score(context.Background(), state, newCompletionsRequest("req", "model", "hello"), nil)
	stored, err := fwkscheduling.ReadCycleStateKey[*pd.PDGroupList](state, pd.PDGroupsCycleStateKey)
	if err != nil {
		t.Fatalf("read cycle state: %v", err)
	}
	if got := endpointmeta.EndpointPodName(stored.Groups[0].SelectedPrefillPod.Endpoint); got != "prefill-fast" {
		t.Fatalf("expected prefill-fast from local-metrics fallback, got %q", got)
	}
	if got := endpointmeta.EndpointPodName(stored.Groups[0].SelectedDecodePod.Endpoint); got != "decode-fast" {
		t.Fatalf("expected decode-fast from local-metrics fallback, got %q", got)
	}
	if stored.Groups[0].LeaderPod.Score <= 0 {
		t.Fatal("expected fallback scoring to still write a positive group score")
	}
}
