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

// infernexMutateTargetLLMInferenceServiceConfigNames lists LLMInferenceServiceConfig objects that
// need InferNex patches (strip llm-d sidecar initContainers on decode template, remove capabilities.drop ALL).
// Only workload templates shipped in llmisvcconfig/ for aggregate + P/D + data-parallel are included here.
//
// Not listed (add if you install and use them in-cluster):
//   - kserve-config-llm-*-pipeline-parallel (PP worker presets from KServe combineBaseRefsConfig)
//   - kserve-config-llm-scheduler (router scheduler pod has drop ALL; include if using default scheduler Config)
//   - kserve-config-llm-router-route (HTTPRoute-only; usually no-op for this webhook)
//
// Resource names match metadata.name in each YAML (prefix kserve-config-llm-*).
var infernexMutateTargetLLMInferenceServiceConfigNames = []string{
	"kserve-config-llm-template",
	"kserve-config-llm-worker-data-parallel",
	"kserve-config-llm-decode-template",
	"kserve-config-llm-decode-worker-data-parallel",
	"kserve-config-llm-prefill-template",
	"kserve-config-llm-prefill-worker-data-parallel",
}
