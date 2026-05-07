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

package controller

import (
	"fmt"
	"strconv"
	"strings"

	corev1 "k8s.io/api/core/v1"

	infernexv1alpha1 "gitcode.com/openFuyao/InferNex/api/v1alpha1"
)

// KServe P/D workload label conventions (see 穿刺文档 / KServe llmisvc).
const (
	kserveWorkloadComponentDecode  = "llminferenceservice-workload"
	kserveWorkloadComponentPrefill = "llminferenceservice-workload-prefill"
	labelAppKubernetesIOName       = "app.kubernetes.io/name"
	labelAppKubernetesIOComponent  = "app.kubernetes.io/component"
	labelAppKubernetesIOPartOf     = "app.kubernetes.io/part-of"
	labelKServeComponent           = "kserve.io/component"
	labelProxyService              = "proxy-service"

	roleLeader = "leader"

	envCacheIndexerLabelSelector   = "INFERNEX_CACHE_INDEXER_LABEL_SELECTOR"
	envCacheIndexerRefreshInterval = "INFERNEX_CACHE_INDEXER_REFRESH_INTERVAL_SEC"
	envServiceDiscoveryNamespace   = "SERVICE_DISCOVERY_NAMESPACE"
	envServiceDiscoveryLabel       = "SERVICE_DISCOVERY_LABEL_SELECTOR"

	envProxyPrefillLabel      = "INFERNEX_PROXY_PREFILLER_LABEL"
	envProxyDecoderLabel      = "INFERNEX_PROXY_DECODER_LABEL"
	envProxyWorkloadNS        = "INFERNEX_PROXY_WORKLOAD_NAMESPACE"
	envProxyDiscoveryInterval = "INFERNEX_PROXY_DISCOVERY_INTERVAL_SEC"
	envProxyLegacyPrefillArg  = "INFERNEX_PROXY_ARG_PREFILLER_LABEL"
	envProxyLegacyDecoderArg  = "INFERNEX_PROXY_ARG_DECODER_LABEL"
	defaultProxyDiscoverySec  = 10
)

func kservePrefillPodSelectorString(workloadName string) string {
	return fmt.Sprintf("%s=%s,%s=%s",
		labelAppKubernetesIOComponent, kserveWorkloadComponentPrefill,
		labelAppKubernetesIOName, workloadName,
	)
}

func kserveDecodePodSelectorString(workloadName string) string {
	return fmt.Sprintf("%s=%s,%s=%s",
		labelAppKubernetesIOComponent, kserveWorkloadComponentDecode,
		labelAppKubernetesIOName, workloadName,
	)
}

func mergeCacheIndexerDiscoveryEnv(tpl *corev1.PodTemplateSpec, disc *infernexv1alpha1.CacheIndexerServiceDiscovery) {
	if tpl == nil || disc == nil {
		return
	}
	idx := 0
	for i := range tpl.Spec.Containers {
		if tpl.Spec.Containers[i].Name == "main" || tpl.Spec.Containers[i].Name == "cache-indexer" {
			idx = i
			break
		}
	}
	c := &tpl.Spec.Containers[idx]
	mergeEnvVar(c, envCacheIndexerLabelSelector, strings.TrimSpace(disc.LabelSelector))
	mergeEnvVar(c, envServiceDiscoveryLabel, strings.TrimSpace(disc.LabelSelector))
	if disc.RefreshInterval > 0 {
		mergeEnvVar(c, envCacheIndexerRefreshInterval, strconv.Itoa(int(disc.RefreshInterval)))
	}
}

func mergeCacheIndexerDefaultDiscoveryEnv(tpl *corev1.PodTemplateSpec, workloadName, workloadNS string) {
	if tpl == nil {
		return
	}
	idx := 0
	for i := range tpl.Spec.Containers {
		if tpl.Spec.Containers[i].Name == "cache-indexer" || tpl.Spec.Containers[i].Name == "main" {
			idx = i
			break
		}
	}
	c := &tpl.Spec.Containers[idx]
	mergeEnvVar(c, envServiceDiscoveryNamespace, strings.TrimSpace(workloadNS))
	// Keep a single key=value selector to match cache-indexer parser semantics.
	mergeEnvVar(c, envServiceDiscoveryLabel, fmt.Sprintf("%s=workload", labelKServeComponent))
}

func mergeProxyPDLabelsAndEnv(
	tpl *corev1.PodTemplateSpec,
	workloadName,
	workloadNS string,
	discoveryIntervalSec int32,
) {
	if tpl == nil {
		return
	}
	if tpl.Labels == nil {
		tpl.Labels = map[string]string{}
	}
	// Align with 穿刺文档: Router / proxy discovery uses llm-d.ai/role and app.kubernetes.io/name group.
	tpl.Labels[labelAppKubernetesIOPartOf] = "llminferenceservice"
	tpl.Labels[labelAppKubernetesIOComponent] = "pd-proxy"
	tpl.Labels[labelKServeComponent] = "workload"
	tpl.Labels[labelProxyService] = "true"
	tpl.Labels[labelAppKubernetesIOName] = workloadName

	pref := kservePrefillPodSelectorString(workloadName)
	dec := kserveDecodePodSelectorString(workloadName)
	interval := discoveryIntervalSec
	if interval <= 0 {
		interval = defaultProxyDiscoverySec
	}

	idx := 0
	for i := range tpl.Spec.Containers {
		if tpl.Spec.Containers[i].Name == "proxy-server" {
			idx = i
			break
		}
	}
	c := &tpl.Spec.Containers[idx]
	mergeEnvVar(c, envProxyPrefillLabel, pref)
	mergeEnvVar(c, envProxyDecoderLabel, dec)
	mergeEnvVar(c, envProxyWorkloadNS, workloadNS)
	mergeEnvVar(c, envProxyDiscoveryInterval, strconv.Itoa(int(interval)))
	// Quoted strings suitable for copying into --prefiller-label / --decoder-label style CLIs.
	mergeEnvVar(c, envProxyLegacyPrefillArg, pref)
	mergeEnvVar(c, envProxyLegacyDecoderArg, dec)
}

func mergeEnvVar(c *corev1.Container, name, value string) {
	if strings.TrimSpace(value) == "" {
		return
	}
	for i := range c.Env {
		if c.Env[i].Name == name {
			c.Env[i].Value = value
			return
		}
	}
	c.Env = append(c.Env, corev1.EnvVar{Name: name, Value: value})
}
