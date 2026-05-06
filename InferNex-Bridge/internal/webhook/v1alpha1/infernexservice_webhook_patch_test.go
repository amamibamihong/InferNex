/*
 * Copyright (c) 2026 Huawei Technologies Co., Ltd.
 * openFuyao is licensed under Mulan PSL v2.
 * You can use this software according to the terms and conditions of the Mulan PSL v2.
 * You may obtain a copy of Mulan PSL v2 at:
 *          http://license.coscl.org.cn/MulanPSL2
 * THIS SOFTWARE IS PROVIDED ON AN "AS IS" BASIS, WITHOUT WARRANTIES OF ANY KIND,
 * EITHER EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO NON-INFRINGEMENT,
 * MERCHANTABILITY OR FIT FOR A PARTICULAR PURPOSE.
 * See the Mulan PSL v2 for more details.
 */
package v1alpha1

import (
	"encoding/json"
	"testing"
)

func TestApplyInferNexPatchesToLLMInferenceServiceConfig_decodeTemplate(t *testing.T) {
	raw := `{
  "apiVersion": "serving.kserve.io/v1alpha1",
  "kind": "LLMInferenceServiceConfig",
  "spec": {
    "template": {
      "containers": [{
        "name": "main",
        "securityContext": {
          "capabilities": { "drop": ["ALL"] }
        }
      }],
      "initContainers": [{
        "name": "llm-d-routing-sidecar",
        "image": "sidecar:1"
      }]
    }
  }
}`
	var obj map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &obj); err != nil {
		t.Fatal(err)
	}
	applyInferNexPatchesToLLMInferenceServiceConfig(obj)

	spec := obj["spec"].(map[string]interface{})
	tpl := spec["template"].(map[string]interface{})
	containers := tpl["containers"].([]interface{})
	main := containers[0].(map[string]interface{})
	sc := main["securityContext"].(map[string]interface{})
	if caps, ok := sc["capabilities"].(map[string]interface{}); ok {
		if drop, ok := caps["drop"].([]interface{}); ok && len(drop) != 0 {
			t.Fatalf("expected drop ALL removed or field cleared, got %v", drop)
		}
	}

	inits := tpl["initContainers"].([]interface{})
	if len(inits) != 0 {
		t.Fatalf("expected initContainers cleared, got len %d", len(inits))
	}
}
