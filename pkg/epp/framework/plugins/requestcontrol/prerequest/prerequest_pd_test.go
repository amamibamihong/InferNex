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

package prerequest

import (
	"context"
	"testing"

	metav1types "k8s.io/apimachinery/pkg/types"
	fwkdl "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/datalayer"
	fwkscheduling "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/scheduling"

	"hermes-router/pkg/epp/internal/pdgroup"
	"hermes-router/pkg/epp/internal/utils"
)

const (
	testPrimaryProfileName = "primary"
	testLeaderName         = "leader"
	testLeaderAddress      = "10.0.0.1"
	testPrefillName        = "prefill"
	testPrefillAddress     = "10.0.0.2"
	testDecodeName         = "decode"
	testDecodeAddress      = "10.0.0.3"
	testEndpointPort       = "8080"
	testHeaderHandlerName  = "header-handler"
)

func TestExtractPrimaryRouteReadsSelectedLeaderPods(t *testing.T) {
	leader := newTestEndpoint(testLeaderName, testLeaderAddress)
	prefill := newTestEndpoint(testPrefillName, testPrefillAddress)
	decode := newTestEndpoint(testDecodeName, testDecodeAddress)
	pdgroup.Set(leader, &pdgroup.PDGroupInfo{
		GroupID:            "group-a",
		PrefillPods:        []fwkscheduling.ScoredEndpoint{{Endpoint: prefill, Score: 0}},
		DecodePods:         []fwkscheduling.ScoredEndpoint{{Endpoint: decode, Score: 0}},
		SelectedPrefillPod: &fwkscheduling.ScoredEndpoint{Endpoint: prefill, Score: 0},
		SelectedDecodePod:  &fwkscheduling.ScoredEndpoint{Endpoint: decode, Score: 0},
	})
	schedulingResult := &fwkscheduling.SchedulingResult{
		PrimaryProfileName: testPrimaryProfileName,
		ProfileResults: map[string]*fwkscheduling.ProfileRunResult{
			testPrimaryProfileName: {
				TargetEndpoints: []fwkscheduling.Endpoint{leader},
			},
		},
	}

	route := ExtractPrimaryRoute(context.Background(), schedulingResult)

	if route == nil {
		t.Fatal("expected non-nil route")
	}
	if route.Leader == nil || route.Leader.Address != testLeaderAddress {
		t.Fatalf("expected leader address %s, got %+v", testLeaderAddress, route.Leader)
	}
	if route.Prefill == nil || route.Prefill.Address != testPrefillAddress {
		t.Fatalf("expected prefill address %s, got %+v", testPrefillAddress, route.Prefill)
	}
	if route.Decode == nil || route.Decode.Address != testDecodeAddress {
		t.Fatalf("expected decode address %s, got %+v", testDecodeAddress, route.Decode)
	}
}

func TestExtractPrimaryRouteRejectsIncompleteSelectedLeaderPods(t *testing.T) {
	leader := newTestEndpoint(testLeaderName, testLeaderAddress)
	prefill := newTestEndpoint(testPrefillName, testPrefillAddress)
	decode := newTestEndpoint(testDecodeName, testDecodeAddress)
	pdgroup.Set(leader, &pdgroup.PDGroupInfo{
		GroupID:            "group-a",
		PrefillPods:        []fwkscheduling.ScoredEndpoint{{Endpoint: prefill, Score: 0}},
		DecodePods:         []fwkscheduling.ScoredEndpoint{{Endpoint: decode, Score: 0}},
		SelectedPrefillPod: &fwkscheduling.ScoredEndpoint{Endpoint: prefill, Score: 0},
	})
	schedulingResult := &fwkscheduling.SchedulingResult{
		PrimaryProfileName: testPrimaryProfileName,
		ProfileResults: map[string]*fwkscheduling.ProfileRunResult{
			testPrimaryProfileName: {
				TargetEndpoints: []fwkscheduling.Endpoint{leader},
			},
		},
	}

	route := ExtractPrimaryRoute(context.Background(), schedulingResult)
	if route != nil {
		t.Fatalf("expected nil route for incomplete selected leader route, got %+v", route)
	}
}

func TestInjectHeadersFromRouteSetsPrefillAndDecode(t *testing.T) {
	request := &fwkscheduling.LLMRequest{}
	route := &Route{
		Prefill: newTestEndpoint(testPrefillName, testPrefillAddress).GetMetadata(),
		Decode:  newTestEndpoint(testDecodeName, testDecodeAddress).GetMetadata(),
	}

	InjectHeadersFromRoute(context.Background(), request, route)

	if request.Headers[utils.PrefillPodHeader] != testPrefillAddress+":"+testEndpointPort {
		t.Fatalf("expected prefill header to be set, got %q", request.Headers[utils.PrefillPodHeader])
	}
	if request.Headers[utils.DecodePodHeader] != testDecodeAddress+":"+testEndpointPort {
		t.Fatalf("expected decode header to be set, got %q", request.Headers[utils.DecodePodHeader])
	}
}

func TestHeaderHandlerPreRequestInjectsHeaders(t *testing.T) {
	handler := NewHeaderHandler().WithName(testHeaderHandlerName)
	request := &fwkscheduling.LLMRequest{}
	leader := newTestEndpoint(testLeaderName, testLeaderAddress)
	prefill := newTestEndpoint(testPrefillName, testPrefillAddress)
	decode := newTestEndpoint(testDecodeName, testDecodeAddress)
	pdgroup.Set(leader, &pdgroup.PDGroupInfo{
		GroupID:            "group-a",
		PrefillPods:        []fwkscheduling.ScoredEndpoint{{Endpoint: prefill, Score: 0}},
		DecodePods:         []fwkscheduling.ScoredEndpoint{{Endpoint: decode, Score: 0}},
		SelectedPrefillPod: &fwkscheduling.ScoredEndpoint{Endpoint: prefill, Score: 0},
		SelectedDecodePod:  &fwkscheduling.ScoredEndpoint{Endpoint: decode, Score: 0},
	})
	result := &fwkscheduling.SchedulingResult{
		PrimaryProfileName: testPrimaryProfileName,
		ProfileResults: map[string]*fwkscheduling.ProfileRunResult{
			testPrimaryProfileName: {
				TargetEndpoints: []fwkscheduling.Endpoint{leader},
			},
		},
	}

	handler.PreRequest(context.Background(), request, result)

	if request.Headers[utils.PrefillPodHeader] == "" {
		t.Fatal("expected prefill header to be injected")
	}
	if request.Headers[utils.DecodePodHeader] == "" {
		t.Fatal("expected decode header to be injected")
	}
}

func newTestEndpoint(name, address string) fwkscheduling.Endpoint {
	return fwkscheduling.NewEndpoint(
		&fwkdl.EndpointMetadata{
			NamespacedName: metav1types.NamespacedName{Namespace: "default", Name: name},
			PodName:        name,
			Address:        address,
			Port:           testEndpointPort,
			Labels:         map[string]string{},
		},
		fwkdl.NewMetrics(),
		fwkdl.NewAttributes(),
	)
}
