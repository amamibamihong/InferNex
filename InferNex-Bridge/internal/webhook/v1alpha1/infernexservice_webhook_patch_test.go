/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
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
