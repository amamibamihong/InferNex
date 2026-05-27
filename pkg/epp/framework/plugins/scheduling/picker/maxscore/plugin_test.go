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

package maxscore

import (
	"context"
	"encoding/json"
	"math/rand"
	"testing"

	metav1types "k8s.io/apimachinery/pkg/types"
	fwkdl "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/datalayer"
	fwkplugin "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/plugin"
	fwkscheduling "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/scheduling"

	"hermes-router/pkg/epp/internal/utils"
)

func TestFactory(t *testing.T) {
	plugin, err := Factory("max-score", json.RawMessage(`{}`), fwkplugin.NewEppHandle(context.Background(), nil))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	picker, ok := plugin.(*MaxScorePicker)
	if !ok {
		t.Fatalf("expected *MaxScorePicker, got %T", plugin)
	}
	if picker.TypedName().Type != PluginType {
		t.Fatalf("expected plugin type %q, got %q", PluginType, picker.TypedName().Type)
	}
}

func TestFactoryRejectsInvalidParameters(t *testing.T) {
	if _, err := Factory("max-score", json.RawMessage(`null`), fwkplugin.NewEppHandle(context.Background(), nil)); err == nil {
		t.Fatal("expected null parameters error")
	}
	if _, err := Factory("max-score", json.RawMessage(`{"unexpected":1}`), fwkplugin.NewEppHandle(context.Background(), nil)); err == nil {
		t.Fatal("expected unknown field error")
	}
}

func TestPickChoosesOneHighestScoreCandidate(t *testing.T) {
	picker := &MaxScorePicker{typedName: fwkplugin.TypedName{Type: PluginType, Name: "max-score"}, rng: rand.New(rand.NewSource(1))}
	first := newMaxScoreTestScoredPod("pod-a", 1.2)
	second := newMaxScoreTestScoredPod("pod-b", 2.4)
	third := newMaxScoreTestScoredPod("pod-c", 0.8)

	result := picker.Pick(context.Background(), fwkscheduling.NewCycleState(), []*fwkscheduling.ScoredEndpoint{first, second, third})
	if len(result.TargetEndpoints) != 1 {
		t.Fatalf("expected one selected endpoint, got %d", len(result.TargetEndpoints))
	}
	if !fwkscheduling.EndpointComparer(result.TargetEndpoints[0], second.Endpoint) {
		t.Fatal("expected highest score endpoint to be selected")
	}
}

func TestPickPreparesPDCandidates(t *testing.T) {
	picker := &MaxScorePicker{typedName: fwkplugin.TypedName{Type: PluginType, Name: "max-score"}, rng: rand.New(rand.NewSource(1))}
	invalidLeader := newMaxScoreTestEndpoint("leader-invalid")
	utils.Set(invalidLeader, &utils.PDGroupInfo{GroupID: "invalid"})

	readyLeader := newMaxScoreTestEndpoint("leader-ready")
	utils.Set(readyLeader, newMaxScoreTestGroupInfo("group-ready", "prefill-ready", "decode-ready"))

	pendingLeader := newMaxScoreTestEndpoint("leader-pending")
	utils.Set(pendingLeader, &utils.PDGroupInfo{
		GroupID:     "group-pending",
		PrefillPods: []fwkscheduling.ScoredEndpoint{{Endpoint: newMaxScoreTestEndpoint("prefill-pending"), Score: 0.3}},
		DecodePods:  []fwkscheduling.ScoredEndpoint{{Endpoint: newMaxScoreTestEndpoint("decode-pending"), Score: 0.4}},
	})

	result := picker.Pick(context.Background(), fwkscheduling.NewCycleState(), []*fwkscheduling.ScoredEndpoint{
		{Endpoint: invalidLeader, Score: 0.1},
		{Endpoint: readyLeader, Score: 0.8},
		{Endpoint: pendingLeader, Score: 1.2},
	})
	if len(result.TargetEndpoints) != 1 {
		t.Fatalf("expected one selected PD leader, got %d", len(result.TargetEndpoints))
	}
	if !fwkscheduling.EndpointComparer(result.TargetEndpoints[0], pendingLeader) {
		t.Fatal("expected highest score valid PD leader to be selected")
	}
	preparedInfo, ok := utils.Get(pendingLeader)
	if !ok {
		t.Fatal("expected selected PD leader to retain PD metadata")
	}
	if preparedInfo.SelectedPrefillPod == nil || preparedInfo.SelectedDecodePod == nil {
		t.Fatal("expected pending PD leader to receive selected members")
	}
}

func newMaxScoreTestEndpoint(name string) fwkscheduling.Endpoint {
	metadata := &fwkdl.EndpointMetadata{
		NamespacedName: metav1types.NamespacedName{Namespace: "default", Name: name},
		PodName:        name,
		Address:        name + ".svc.cluster.local",
		Port:           "8080",
	}
	return fwkscheduling.NewEndpoint(metadata, fwkdl.NewMetrics(), fwkdl.NewAttributes())
}

func newMaxScoreTestScoredPod(name string, score float64) *fwkscheduling.ScoredEndpoint {
	return &fwkscheduling.ScoredEndpoint{Endpoint: newMaxScoreTestEndpoint(name), Score: score}
}

func newMaxScoreTestGroupInfo(groupID, prefillName, decodeName string) *utils.PDGroupInfo {
	prefill := fwkscheduling.ScoredEndpoint{Endpoint: newMaxScoreTestEndpoint(prefillName), Score: 0.1}
	decode := fwkscheduling.ScoredEndpoint{Endpoint: newMaxScoreTestEndpoint(decodeName), Score: 0.2}
	return &utils.PDGroupInfo{
		GroupID:            groupID,
		PrefillPods:        []fwkscheduling.ScoredEndpoint{prefill},
		DecodePods:         []fwkscheduling.ScoredEndpoint{decode},
		SelectedPrefillPod: &prefill,
		SelectedDecodePod:  &decode,
	}
}