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
	"math"
	"net/http"
	"net/http/httptest"
	"testing"

	fwkplugin "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/plugin"
	fwkscheduling "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/scheduling"

	"hermes-router/pkg/epp/internal/kvcache"
)

func TestAggKVCacheAwareFactoryDefaultsAndName(t *testing.T) {
	plugin, err := AggKVCacheAwareFactory("agg-kv", json.RawMessage(`{}`), newTestHandle())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	scorer, ok := plugin.(*AggKVCacheAware)
	if !ok {
		t.Fatalf("expected *AggKVCacheAware, got %T", plugin)
	}
	if scorer.typedName.Name != "agg-kv" {
		t.Fatalf("expected name agg-kv, got %q", scorer.typedName.Name)
	}
	if scorer.params.KVCacheNotHitRateWeight != kvcache.DefaultKVCacheNotHitRateWeight {
		t.Fatalf("expected default KV weight %v, got %v", kvcache.DefaultKVCacheNotHitRateWeight, scorer.params.KVCacheNotHitRateWeight)
	}
}

func TestAggKVCacheAwareFactoryRejectsInvalidJSON(t *testing.T) {
	_, err := AggKVCacheAwareFactory("agg-kv", json.RawMessage(`{invalid}`), newTestHandle())
	if err == nil {
		t.Fatal("expected invalid json error")
	}
}

func TestAggKVCacheAwareTypedNameAndWithName(t *testing.T) {
	scorer := &AggKVCacheAware{typedName: fwkplugin.TypedName{Type: AggKVCacheAwareType, Name: "before"}}
	scorer.WithName("after")
	if got := scorer.TypedName(); got.Type != AggKVCacheAwareType || got.Name != "after" {
		t.Fatalf("unexpected typed name: %+v", got)
	}
}

func TestAggKVCacheAwareScoreSuccess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(kvcache.KVCacheManagerResponse{
			ServerScoreList: []map[string]float64{{"10.0.0.1": 0.8}, {"10.0.0.2": 0.5}},
			Message:         "ok",
			Status:          http.StatusOK,
		})
	}))
	defer server.Close()
	host, port := mustSplitHostPort(t, server.URL)
	scorer := NewAggKVCacheAware(context.Background(), kvcache.KVCacheAwareParameters{
		KVCacheNotHitRateWeight: 1.0,
		XPUCacheUsageWeight:     2.0,
		WaitingRequestWeight:    3.0,
		KVCacheManagerIP:        host,
		KVCacheManagerPort:      port,
		KVCacheManagerPath:      "",
		KVCacheManagerTimeout:   kvcache.DurationInSeconds(kvcache.DefaultKVCacheManagerTimeout),
	})
	endpoints := []fwkscheduling.Endpoint{
		newTestScoredEndpoint("pod-a", "10.0.0.1", 0, 10, 0.1, nil).Endpoint,
		newTestScoredEndpoint("pod-b", "10.0.0.2", 0, 20, 0.2, nil).Endpoint,
	}

	scores := scorer.Score(context.Background(), fwkscheduling.NewCycleState(), newCompletionsRequest("req-1", "test-model", "hello world"), endpoints)

	if len(scores) != 2 {
		t.Fatalf("expected 2 scores, got %d", len(scores))
	}
	if math.Abs(scores[endpoints[0]]-1.9) > 1e-6 {
		t.Fatalf("expected score 1.9 for pod-a, got %v", scores[endpoints[0]])
	}
	if math.Abs(scores[endpoints[1]]-3.9) > 1e-6 {
		t.Fatalf("expected score 3.9 for pod-b, got %v", scores[endpoints[1]])
	}
}

func TestAggKVCacheAwareScoreReturnsEmptyMapOnManagerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer server.Close()
	host, port := mustSplitHostPort(t, server.URL)
	scorer := NewAggKVCacheAware(context.Background(), kvcache.KVCacheAwareParameters{
		KVCacheNotHitRateWeight: 1.0,
		XPUCacheUsageWeight:     2.0,
		WaitingRequestWeight:    3.0,
		KVCacheManagerIP:        host,
		KVCacheManagerPort:      port,
		KVCacheManagerPath:      "",
		KVCacheManagerTimeout:   kvcache.DurationInSeconds(kvcache.DefaultKVCacheManagerTimeout),
	})

	scores := scorer.Score(context.Background(), fwkscheduling.NewCycleState(), newCompletionsRequest("req-2", "test-model", "hello"), []fwkscheduling.Endpoint{
		newTestScoredEndpoint("pod-a", "10.0.0.1", 0, 10, 0.1, nil).Endpoint,
	})

	if len(scores) != 0 {
		t.Fatalf("expected empty score map, got %d entries", len(scores))
	}
}
