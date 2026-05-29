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

package score

import (
	"math"
	"math/rand"
	"testing"

	"hermes-router/pkg/epp/internal/testutil"

	fwkscheduling "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/scheduling"
)

func TestClamp01(t *testing.T) {
	cases := []struct {
		name string
		in   float64
		want float64
	}{
		{"below zero clamps to zero", -0.5, 0},
		{"zero stays zero", 0, 0},
		{"middle stays middle", 0.42, 0.42},
		{"one stays one", 1, 1},
		{"above one clamps to one", 1.7, 1},
		{"NaN clamps to zero", math.NaN(), 0},
		{"+Inf clamps to one", math.Inf(1), 1},
		{"-Inf clamps to zero", math.Inf(-1), 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Clamp01(tc.in); got != tc.want {
				t.Fatalf("Clamp01(%v) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}

func TestFromBadnessLinearFlip(t *testing.T) {
	cases := []struct {
		name string
		in   float64
		want float64
	}{
		{"zero badness yields max score", 0, 1},
		{"half badness yields half score", 0.5, 0.5},
		{"full badness yields zero score", 1, 0},
		{"out of range clamps", 1.5, 0},
		{"negative badness clamps", -0.2, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			testutil.AssertFloatClose(t, FromBadness(tc.in), tc.want)
		})
	}
}

func TestWeightedBadnessAveragesActiveSignals(t *testing.T) {
	signals := []Signal{
		{Name: "kv", Weight: 1, Badness: 0.4},
		{Name: "queue", Weight: 3, Badness: 0.8},
	}
	got, ok := WeightedBadness(signals)
	if !ok {
		t.Fatal("expected weighted badness to be available")
	}
	// (1*0.4 + 3*0.8) / (1+3) = 2.8/4 = 0.7
	testutil.AssertFloatClose(t, got, 0.7)
}

func TestWeightedBadnessSkipsNonPositiveWeights(t *testing.T) {
	signals := []Signal{
		{Name: "kv", Weight: 0, Badness: 1},     // skipped
		{Name: "queue", Weight: -1, Badness: 1}, // skipped
		{Name: "inflight", Weight: 2, Badness: 0.3},
	}
	got, ok := WeightedBadness(signals)
	if !ok {
		t.Fatal("expected weighted badness to be available")
	}
	testutil.AssertFloatClose(t, got, 0.3)
}

func TestWeightedBadnessReturnsFalseWhenAllSkipped(t *testing.T) {
	signals := []Signal{
		{Name: "kv", Weight: 0, Badness: 1},
		{Name: "queue", Weight: 0, Badness: 1},
	}
	if got, ok := WeightedBadness(signals); ok || got != 0 {
		t.Fatalf("expected (0, false), got (%v, %v)", got, ok)
	}
}

func TestWeightedBadnessClampsPerSignalBadness(t *testing.T) {
	signals := []Signal{
		{Name: "out-of-range", Weight: 1, Badness: 1.5}, // clamped to 1
		{Name: "negative", Weight: 1, Badness: -0.2},    // clamped to 0
	}
	got, ok := WeightedBadness(signals)
	if !ok {
		t.Fatal("expected weighted badness to be available")
	}
	// (1*1 + 1*0) / 2 = 0.5
	testutil.AssertFloatClose(t, got, 0.5)
}

func TestSelectBestPrefillRandomizesEqualBadness(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	weights := PrefillWeights{KVWeight: 1, PrefixWeight: 1, QueueWeight: 1, InflightWeight: 1}
	first := testutil.NewScoredEndpoint("prefill-a", "10.0.31.1", testutil.TestInferencePort, testutil.ScoredEndpointMetrics{Score: 0, Waiting: 2, KVUsage: 20, Running: 0}, nil)
	second := testutil.NewScoredEndpoint("prefill-b", "10.0.31.2", testutil.TestInferencePort, testutil.ScoredEndpointMetrics{Score: 0, Waiting: 2, KVUsage: 20, Running: 0}, nil)

	selected, badness := SelectBestPrefill([]fwkscheduling.ScoredEndpoint{first, second}, 2, 0, weights, rng.Intn)

	if selected == nil || selected.Endpoint == nil {
		t.Fatal("expected a selected prefill endpoint")
	}
	if got := selected.Endpoint.GetMetadata().PodName; got != "prefill-b" {
		t.Fatalf("expected second tied prefill endpoint, got %q", got)
	}
	if want := PrefillBadness(second.Endpoint, 2, 0, weights); badness != want {
		t.Fatalf("expected badness %v, got %v", want, badness)
	}
}

func TestSelectBestDecodeRandomizesEqualBadness(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	weights := DecodeWeights{RunningWeight: 1, KVWeight: 1, QueueWeight: 1, InflightWeight: 1}
	first := testutil.NewScoredEndpoint("decode-a", "10.0.32.1", testutil.TestInferencePort, testutil.ScoredEndpointMetrics{Score: 0, Waiting: 3, KVUsage: 30, Running: 4}, nil)
	second := testutil.NewScoredEndpoint("decode-b", "10.0.32.2", testutil.TestInferencePort, testutil.ScoredEndpointMetrics{Score: 0, Waiting: 3, KVUsage: 30, Running: 4}, nil)

	selected, badness := SelectBestDecode(
		[]fwkscheduling.ScoredEndpoint{first, second},
		DecodeLimits{MaxRunning: 4, MaxQueue: 3},
		weights,
		rng.Intn,
	)

	if selected == nil || selected.Endpoint == nil {
		t.Fatal("expected a selected decode endpoint")
	}
	if got := selected.Endpoint.GetMetadata().PodName; got != "decode-b" {
		t.Fatalf("expected second tied decode endpoint, got %q", got)
	}
	if want := DecodeBadness(second.Endpoint, 4, 3, 0, weights); badness != want {
		t.Fatalf("expected badness %v, got %v", want, badness)
	}
}
