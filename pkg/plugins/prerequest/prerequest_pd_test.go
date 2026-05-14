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

	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/backend"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/backend/metrics"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/types"

	"hermes-router/pkg/plugins/common"
)

const (
	testProfileName = "pd-profile"
	testLeaderName  = "leader"
	testLeaderIP    = "10.0.0.1"
	testPrefillName = "prefill"
	testPrefillIP   = "10.0.0.2"
	testDecodeName  = "decode"
	testDecodeIP    = "10.0.0.3"
	testPort        = "8000"
)

func TestExtractPrimaryRouteFromLeaderMetadata(t *testing.T) {
	leader := &types.PodMetrics{
		Pod: &backend.Pod{
			PodName: testLeaderName,
			Address: testLeaderIP,
			Port:    testPort,
		},
		MetricsState: &metrics.MetricsState{},
	}
	prefill := &types.PodMetrics{
		Pod: &backend.Pod{
			PodName: testPrefillName,
			Address: testPrefillIP,
			Port:    testPort,
		},
		MetricsState: &metrics.MetricsState{},
	}
	decode := &types.PodMetrics{
		Pod: &backend.Pod{
			PodName: testDecodeName,
			Address: testDecodeIP,
			Port:    testPort,
		},
		MetricsState: &metrics.MetricsState{},
	}

	schedulingResult := &types.SchedulingResult{
		ProfileResults: map[string]*types.ProfileRunResult{
			testProfileName: common.NewPDProfileRunResult(leader, prefill, decode),
		},
		PrimaryProfileName: testProfileName,
	}

	route := ExtractPrimaryRoute(context.Background(), schedulingResult)
	if route == nil {
		t.Fatal("expected route to be extracted from leader metadata")
	}
	if route.Leader == nil || route.Leader.PodName != testLeaderName {
		t.Fatalf("expected leader %s, got %+v", testLeaderName, route.Leader)
	}
	if route.Prefill == nil || route.Prefill.PodName != testPrefillName {
		t.Fatalf("expected prefill %s, got %+v", testPrefillName, route.Prefill)
	}
	if route.Decode == nil || route.Decode.PodName != testDecodeName {
		t.Fatalf("expected decode %s, got %+v", testDecodeName, route.Decode)
	}
}
