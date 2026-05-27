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
	"fmt"
	"net/url"
	"testing"

	metav1types "k8s.io/apimachinery/pkg/types"
	fwkdl "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/datalayer"
	fwkplugin "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/plugin"
	fwkreq "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/requestcontrol"
	fwkscheduling "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/scheduling"

	"hermes-router/pkg/epp/internal/pd"
)

const (
	testNamespace        = "default"
	testInferencePort    = "8000"
	testMetricsPort      = "9090"
	testPDGroupLabelKey  = "test/pdGroupID"
	testPDRoleLabelKey   = "test/pdRole"
	testPrefillRoleValue = "prefill"
	testDecodeRoleValue  = "decode"
	testLeaderRoleValue  = "leader"
)

func newTestHandle() fwkplugin.Handle {
	return fwkplugin.NewEppHandle(context.Background(), func() []metav1types.NamespacedName { return nil })
}

func newTestEndpoint(name, address string, labels map[string]string) fwkscheduling.Endpoint {
	metrics := fwkdl.NewMetrics()
	metadata := &fwkdl.EndpointMetadata{
		NamespacedName: metav1types.NamespacedName{Namespace: testNamespace, Name: name},
		PodName:        name,
		Address:        address,
		Port:           testInferencePort,
		MetricsHost:    address + ":" + testMetricsPort,
		Labels:         cloneLabels(labels),
	}
	return fwkscheduling.NewEndpoint(metadata, metrics, fwkdl.NewAttributes())
}

func newTestScoredEndpoint(name, address string, score float64, waiting int, kvUsage float64, labels map[string]string) fwkscheduling.ScoredEndpoint {
	metrics := fwkdl.NewMetrics()
	metrics.WaitingQueueSize = waiting
	metrics.KVCacheUsagePercent = kvUsage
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

func newCompletionsRequest(requestID, model, prompt string) *fwkscheduling.LLMRequest {
	return &fwkscheduling.LLMRequest{
		RequestId:   requestID,
		TargetModel: model,
		Headers:     map[string]string{},
		Body: &fwkscheduling.LLMRequestBody{
			Completions: &fwkscheduling.CompletionsRequest{
				Prompt: fwkscheduling.Prompt{Raw: prompt},
			},
		},
	}
}

func newChatRequest(requestID, model string, messages ...string) *fwkscheduling.LLMRequest {
	chatMessages := make([]fwkscheduling.Message, 0, len(messages))
	for _, message := range messages {
		chatMessages = append(chatMessages, fwkscheduling.Message{Content: fwkscheduling.Content{Raw: message}})
	}
	return &fwkscheduling.LLMRequest{
		RequestId:   requestID,
		TargetModel: model,
		Headers:     map[string]string{},
		Body: &fwkscheduling.LLMRequestBody{
			ChatCompletions: &fwkscheduling.ChatCompletionsRequest{Messages: chatMessages},
		},
	}
}

func mustSplitHostPort(t *testing.T, rawURL string) (string, int) {
	t.Helper()
	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	hostname := parsed.Hostname()
	port := 0
	if parsed.Port() != "" {
		_, err = fmt.Sscanf(parsed.Port(), "%d", &port)
		if err != nil {
			t.Fatalf("parse port: %v", err)
		}
	}
	return hostname, port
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

func newPDGroup(id string, leader fwkscheduling.ScoredEndpoint, prefill []fwkscheduling.ScoredEndpoint, decode []fwkscheduling.ScoredEndpoint) pd.PDGroup {
	return pd.PDGroup{
		ID:          id,
		LeaderPod:   leader,
		PrefillPods: prefill,
		DecodePods:  decode,
	}
}

func writePDGroups(state *fwkscheduling.CycleState, groups ...pd.PDGroup) {
	state.Write(pd.PDGroupsCycleStateKey, &pd.PDGroupList{Groups: groups})
}

func newSchedulingResult(leader, prefill, decode fwkscheduling.Endpoint) *fwkscheduling.SchedulingResult {
	return &fwkscheduling.SchedulingResult{
		PrimaryProfileName: "primary",
		ProfileResults: map[string]*fwkscheduling.ProfileRunResult{
			"primary": {
				TargetEndpoints: []fwkscheduling.Endpoint{leader, prefill, decode},
			},
		},
	}
}

func endOfStreamResponse() *fwkreq.Response {
	return &fwkreq.Response{EndOfStream: true}
}
