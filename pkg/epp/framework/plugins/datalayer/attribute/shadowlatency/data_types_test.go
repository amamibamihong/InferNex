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

package shadowlatency

import (
	"testing"

	latencyattr "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/plugins/datalayer/attribute/latency"
)

func TestKeyIsStable(t *testing.T) {
	if Key != "shadow_latency_prediction" {
		t.Fatalf("unexpected shadow latency key %q", Key)
	}
	if Key == latencyattr.LatencyPredictionInfoKey {
		t.Fatalf("shadow key must differ from active key to keep scorer isolated")
	}
}

func TestInfoAliasMatchesUpstream(t *testing.T) {
	var shadow *Info = NewInfo(true, true, 0, 0, 25.5, 1.5)
	var upstream *latencyattr.LatencyPredictionInfo = shadow
	if upstream.TTFT() != 25.5 || upstream.TPOT() != 1.5 {
		t.Fatalf("alias lost prediction values: TTFT=%v TPOT=%v", upstream.TTFT(), upstream.TPOT())
	}
	if !upstream.IsValid() {
		t.Fatalf("expected alias to preserve validity flags")
	}
}

func TestInfoCloneIsIndependent(t *testing.T) {
	original := NewInfo(true, true, 0, 0, 10, 2)
	cloned, ok := original.Clone().(*Info)
	if !ok || cloned == nil {
		t.Fatalf("expected *Info clone, got %T", cloned)
	}
	if cloned == original {
		t.Fatalf("expected clone to be a distinct pointer")
	}
	if cloned.TTFT() != original.TTFT() || cloned.TPOT() != original.TPOT() {
		t.Fatalf("clone lost values: %+v vs %+v", cloned, original)
	}
}
