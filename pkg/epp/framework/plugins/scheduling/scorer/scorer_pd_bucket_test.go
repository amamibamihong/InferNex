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
	"testing"

	fwkscheduling "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/scheduling"

	"hermes-router/pkg/epp/internal/endpointmeta"
	"hermes-router/pkg/epp/internal/pd"
	"hermes-router/pkg/epp/internal/requestutil"
)

func TestPDBucketFactoryAndTypedName(t *testing.T) {
	plugin, err := PDBucketFactory("pd-bucket", json.RawMessage(`{"alpha":0.5,"beta":0.5,"decayFactor":0.5,"bucketSeperateLength":10}`), newTestHandle())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	bucket, ok := plugin.(*PDBucket)
	if !ok {
		t.Fatalf("expected *PDBucket, got %T", plugin)
	}
	bucket.WithName("renamed")
	if got := bucket.TypedName(); got.Type != PDBucketType || got.Name != "renamed" {
		t.Fatalf("unexpected typed name: %+v", got)
	}
}

func TestPDBucketFactoryRejectsMissingParams(t *testing.T) {
	plugin, err := PDBucketFactory("pd-bucket", nil, newTestHandle())
	if err == nil {
		t.Fatal("expected missing parameters error")
	}
	if plugin != nil {
		t.Fatalf("expected nil plugin on invalid params, got %T", plugin)
	}
}

func TestNewPDBucketRejectsInvalidParams(t *testing.T) {
	if bucket := NewPDBucket(context.Background(), nil); bucket != nil {
		t.Fatal("expected nil bucket for nil params")
	}
}

func TestPDBucketPreRequestInjectsHeadersAndTracksInflight(t *testing.T) {
	bucket := NewPDBucket(context.Background(), &scorerPDBucketParameters{Alpha: 0.5, Beta: 0.5, DecayFactor: 0.5, BucketSeperateLength: 10})
	leader := newTestScoredEndpoint("leader-a", "10.0.10.1", 0, 0, 0, nil).Endpoint
	prefill := newTestScoredEndpoint("prefill-a", "10.0.10.2", 0, 0, 0, nil).Endpoint
	decode := newTestScoredEndpoint("decode-a", "10.0.10.3", 0, 0, 0, nil).Endpoint
	request := newCompletionsRequest("req-1", "model", "hello world")

	bucket.PreRequest(context.Background(), request, newSchedulingResult(leader, prefill, decode))

	if request.Headers[requestutil.PrefillPodHeader] != "10.0.10.2:8000" {
		t.Fatalf("expected prefill header to be injected, got %q", request.Headers[requestutil.PrefillPodHeader])
	}
	if request.Headers[requestutil.DecodePodHeader] != "10.0.10.3:8000" {
		t.Fatalf("expected decode header to be injected, got %q", request.Headers[requestutil.DecodePodHeader])
	}
	if len(bucket.inflight) != 1 {
		t.Fatalf("expected one inflight request, got %d", len(bucket.inflight))
	}
	if bucket.activeTokens["prefill-a"] <= 0 || bucket.activeTokens["decode-a"] <= 0 {
		t.Fatal("expected active tokens to increase for selected pods")
	}
}

func TestPDBucketPreRequestWithEmptyRequestIDDoesNotTrackInflight(t *testing.T) {
	bucket := NewPDBucket(context.Background(), &scorerPDBucketParameters{Alpha: 0.5, Beta: 0.5, DecayFactor: 0.5, BucketSeperateLength: 10})
	leader := newTestScoredEndpoint("leader-a", "10.0.14.1", 0, 0, 0, nil).Endpoint
	prefill := newTestScoredEndpoint("prefill-a", "10.0.14.2", 0, 0, 0, nil).Endpoint
	decode := newTestScoredEndpoint("decode-a", "10.0.14.3", 0, 0, 0, nil).Endpoint
	request := newCompletionsRequest("", "model", "hello world")

	bucket.PreRequest(context.Background(), request, newSchedulingResult(leader, prefill, decode))

	if request.Headers[requestutil.PrefillPodHeader] != "10.0.14.2:8000" {
		t.Fatalf("expected prefill header to be injected, got %q", request.Headers[requestutil.PrefillPodHeader])
	}
	if request.Headers[requestutil.DecodePodHeader] != "10.0.14.3:8000" {
		t.Fatalf("expected decode header to be injected, got %q", request.Headers[requestutil.DecodePodHeader])
	}
	if len(bucket.inflight) != 0 {
		t.Fatalf("expected no inflight tracking for empty request id, got %d entries", len(bucket.inflight))
	}
	if bucket.activeTokens["prefill-a"] != 0 || bucket.activeTokens["decode-a"] != 0 {
		t.Fatal("expected no active token tracking for empty request id")
	}
}

func TestPDBucketResponseBodyReleasesInflightState(t *testing.T) {
	bucket := NewPDBucket(context.Background(), &scorerPDBucketParameters{Alpha: 0.5, Beta: 0.5, DecayFactor: 0.5, BucketSeperateLength: 10})
	request := newCompletionsRequest("req-2", "model", "hello world")
	bucket.PreRequest(context.Background(), request, newSchedulingResult(
		newTestScoredEndpoint("leader-a", "10.0.11.1", 0, 0, 0, nil).Endpoint,
		newTestScoredEndpoint("prefill-a", "10.0.11.2", 0, 0, 0, nil).Endpoint,
		newTestScoredEndpoint("decode-a", "10.0.11.3", 0, 0, 0, nil).Endpoint,
	))

	bucket.ResponseBody(context.Background(), request, endOfStreamResponse(), nil)

	if len(bucket.inflight) != 0 {
		t.Fatalf("expected inflight map to be cleared, got %d entries", len(bucket.inflight))
	}
	if bucket.activeTokens["prefill-a"] != 0 || bucket.activeTokens["decode-a"] != 0 {
		t.Fatal("expected active tokens to be released on response completion")
	}
}

func TestPDBucketScoreAndPickUsePDGroupState(t *testing.T) {
	bucket := NewPDBucket(context.Background(), &scorerPDBucketParameters{Alpha: 1.0, Beta: 0.1, DecayFactor: 0.5, BucketSeperateLength: 10})
	state := fwkscheduling.NewCycleState()
	writePDGroups(state,
		newPDGroup(
			"group-a",
			newTestScoredEndpoint("leader-a", "10.0.12.1", 0, 0, 0, map[string]string{testPDRoleLabelKey: testLeaderRoleValue, testPDGroupLabelKey: "group-a"}),
			[]fwkscheduling.ScoredEndpoint{
				newTestScoredEndpoint("prefill-a-1", "10.0.12.2", 0, 0, 0, map[string]string{testPDRoleLabelKey: testPrefillRoleValue, testPDGroupLabelKey: "group-a"}),
				newTestScoredEndpoint("prefill-a-2", "10.0.12.3", 0, 0, 0, map[string]string{testPDRoleLabelKey: testPrefillRoleValue, testPDGroupLabelKey: "group-a"}),
			},
			[]fwkscheduling.ScoredEndpoint{
				newTestScoredEndpoint("decode-a-1", "10.0.12.4", 0, 0, 0, map[string]string{testPDRoleLabelKey: testDecodeRoleValue, testPDGroupLabelKey: "group-a"}),
				newTestScoredEndpoint("decode-a-2", "10.0.12.5", 0, 0, 0, map[string]string{testPDRoleLabelKey: testDecodeRoleValue, testPDGroupLabelKey: "group-a"}),
			},
		),
		newPDGroup(
			"group-b",
			newTestScoredEndpoint("leader-b", "10.0.13.1", 0, 0, 0, map[string]string{testPDRoleLabelKey: testLeaderRoleValue, testPDGroupLabelKey: "group-b"}),
			[]fwkscheduling.ScoredEndpoint{newTestScoredEndpoint("prefill-b", "10.0.13.2", 0, 0, 0, map[string]string{testPDRoleLabelKey: testPrefillRoleValue, testPDGroupLabelKey: "group-b"})},
			[]fwkscheduling.ScoredEndpoint{newTestScoredEndpoint("decode-b", "10.0.13.3", 0, 0, 0, map[string]string{testPDRoleLabelKey: testDecodeRoleValue, testPDGroupLabelKey: "group-b"})},
		),
	)
	bucket.activeTokens["prefill-a-1"] = 50
	bucket.activeTokens["prefill-a-2"] = 60
	bucket.activeTokens["decode-a-1"] = 40
	bucket.activeTokens["decode-a-2"] = 30
	bucket.activeTokens["prefill-b"] = 5
	bucket.activeTokens["decode-b"] = 10

	scores := bucket.Score(context.Background(), state, newCompletionsRequest("req-3", "model", "hello hello"), nil)
	if len(scores) != 0 {
		t.Fatalf("expected empty score map, got %d entries", len(scores))
	}
	stored, err := fwkscheduling.ReadCycleStateKey[*pd.PDGroupList](state, pd.PDGroupsCycleStateKey)
	if err != nil {
		t.Fatalf("read cycle state: %v", err)
	}
	if stored.Groups[0].LeaderPod.Score <= 0 && stored.Groups[1].LeaderPod.Score <= 0 {
		t.Fatal("expected group scores to be written during Score")
	}

	result := bucket.Pick(context.Background(), state, nil)
	if len(result.TargetEndpoints) != 3 {
		t.Fatalf("expected 3 target endpoints, got %d", len(result.TargetEndpoints))
	}
	if got := endpointmeta.EndpointPodName(result.TargetEndpoints[0]); got != "leader-b" {
		t.Fatalf("expected lower-load group leader-b to be selected, got %q", got)
	}
	if got := endpointmeta.EndpointPodName(result.TargetEndpoints[1]); got != "prefill-b" {
		t.Fatalf("expected prefill-b to be selected, got %q", got)
	}
	if got := endpointmeta.EndpointPodName(result.TargetEndpoints[2]); got != "decode-b" {
		t.Fatalf("expected decode-b to be selected, got %q", got)
	}
}
