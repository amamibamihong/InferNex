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
	"strings"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

const llmdTokenizerContainerName = "tokenizer"

var llmdTokenizerVolumeNames = map[string]struct{}{
	"tokenizer-tmp":   {},
	"tokenizer-cache": {},
	"tokenizer-uds":   {},
}

// llmdTokenizerContainerFields are stripped from the preset tokenizer container so
// LLMInferenceService router.scheduler.template can override image, probes, and mounts.
var llmdTokenizerContainerFields = []string{
	"ports",
	"startupProbe",
	"readinessProbe",
	"livenessProbe",
	"workingDir",
	"env",
	"volumeMounts",
}

var schedulerTemplatePath = []string{"spec", "router", "scheduler", "template"}

// stripLLMDTokenizerFromSchedulerTemplate sanitizes the llm-d tokenizer sidecar in
// spec.router.scheduler.template (KServe kserve-config-llm-scheduler preset): keeps the
// tokenizer container shell (image, resources, securityContext, etc.) but removes
// llm-d-only probes, ports, env, and volumeMounts; drops pod volumes used only by llm-d.
func stripLLMDTokenizerFromSchedulerTemplate(obj map[string]interface{}) {
	containersPath := append(schedulerTemplatePath, "containers")
	containers, found, err := unstructured.NestedSlice(obj, containersPath...)
	if err != nil || !found {
		return
	}

	out := make([]interface{}, 0, len(containers))
	for _, c := range containers {
		cm, ok := c.(map[string]interface{})
		if !ok {
			out = append(out, c)
			continue
		}
		name, _ := cm["name"].(string)
		if strings.EqualFold(strings.TrimSpace(name), llmdTokenizerContainerName) {
			sanitizeLLMDTokenizerContainer(cm)
		} else {
			stripLLMDTokenizerVolumeMounts(cm)
		}
		out = append(out, cm)
	}
	_ = unstructured.SetNestedSlice(obj, out, containersPath...)

	volumesPath := append(schedulerTemplatePath, "volumes")
	volumes, found, err := unstructured.NestedSlice(obj, volumesPath...)
	if err != nil || !found {
		return
	}
	filteredVolumes := filterVolumesNotLLMDTokenizer(volumes)
	if len(filteredVolumes) == 0 {
		unstructured.RemoveNestedField(obj, volumesPath...)
		return
	}
	_ = unstructured.SetNestedSlice(obj, filteredVolumes, volumesPath...)
}

func sanitizeLLMDTokenizerContainer(container map[string]interface{}) {
	for _, field := range llmdTokenizerContainerFields {
		delete(container, field)
	}
}

func stripLLMDTokenizerVolumeMounts(container map[string]interface{}) {
	mounts, ok := container["volumeMounts"].([]interface{})
	if !ok || len(mounts) == 0 {
		return
	}
	filtered := make([]interface{}, 0, len(mounts))
	for _, m := range mounts {
		mm, ok := m.(map[string]interface{})
		if !ok {
			filtered = append(filtered, m)
			continue
		}
		volName, _ := mm["name"].(string)
		if _, drop := llmdTokenizerVolumeNames[strings.TrimSpace(volName)]; drop {
			continue
		}
		filtered = append(filtered, mm)
	}
	if len(filtered) == 0 {
		delete(container, "volumeMounts")
		return
	}
	container["volumeMounts"] = filtered
}

func filterVolumesNotLLMDTokenizer(volumes []interface{}) []interface{} {
	filtered := make([]interface{}, 0, len(volumes))
	for _, v := range volumes {
		vm, ok := v.(map[string]interface{})
		if !ok {
			filtered = append(filtered, v)
			continue
		}
		name, _ := vm["name"].(string)
		if _, drop := llmdTokenizerVolumeNames[strings.TrimSpace(name)]; drop {
			continue
		}
		filtered = append(filtered, vm)
	}
	return filtered
}
