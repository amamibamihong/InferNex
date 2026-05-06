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

// Package v1alpha1 provides webhooks for KServe v1alpha1 resources.
package v1alpha1

import (
	"context"
	"strings"

	servingv1alpha1 "github.com/kserve/kserve/pkg/apis/serving/v1alpha1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"
)

const (
	runtimeLabelKey   = "infernex.io/runtime"
	runtimeLabelValue = "true"

	configMutatedAnnotationKey = "infernex.io/llm-inference-service-config-mutated"
	mutatedAnnotationValue     = "infernex"
)

// +kubebuilder:webhook:path=/validate-serving-kserve-io-v1alpha1-llminferenceservice,mutating=false,failurePolicy=fail,sideEffects=None,groups=serving.kserve.io,resources=llminferenceservices,verbs=create;update,versions=v1alpha1,name=vllminferenceservice-v1alpha1.kb.io,admissionReviewVersions=v1
// +kubebuilder:webhook:path=/mutate-serving-kserve-io-v1alpha1-llminferenceservice,mutating=true,failurePolicy=fail,sideEffects=NoneOnDryRun,groups=serving.kserve.io,resources=llminferenceservices,verbs=create;update,versions=v1alpha1,name=mllminferenceservice-v1alpha1.kb.io,admissionReviewVersions=v1
// +kubebuilder:rbac:groups=serving.kserve.io,resources=llminferenceserviceconfigs,verbs=get;list;watch;update;patch

// SetupLLMInferenceServiceWebhooksWithManager registers exactly two webhooks:
// 1) validating on LLMInferenceService
// 2) mutating on LLMInferenceService (which updates referenced LLMInferenceServiceConfig)
func SetupLLMInferenceServiceWebhooksWithManager(mgr ctrl.Manager) {
	dec := admission.NewDecoder(mgr.GetScheme())
	server := mgr.GetWebhookServer()
	server.Register("/validate-serving-kserve-io-v1alpha1-llminferenceservice", &admission.Webhook{
		Handler: &llmInferenceServiceValidatingHandler{decoder: dec},
	})
	server.Register("/mutate-serving-kserve-io-v1alpha1-llminferenceservice", &admission.Webhook{
		Handler: &llmInferenceServiceMutatingHandler{
			client:  mgr.GetClient(),
			decoder: dec,
		},
	})
}

type llmInferenceServiceValidatingHandler struct {
	decoder admission.Decoder
}

func (h *llmInferenceServiceValidatingHandler) Handle(_ context.Context, req admission.Request) admission.Response {
	llm := &servingv1alpha1.LLMInferenceService{}
	if err := h.decoder.Decode(req, llm); err != nil {
		return admission.Errored(400, err)
	}
	if !infernexRuntimeLabels(llm.Labels) {
		return admission.Allowed("skip validation for non-infernex runtime")
	}

	modelURI := strings.TrimSpace(llm.Spec.Model.URI.String())
	if modelURI == "" {
		return admission.Denied("spec.model.uri is required when infernex.io/runtime=true")
	}

	return admission.Allowed("validated infernex runtime llmisvc")
}

type llmInferenceServiceMutatingHandler struct {
	client  client.Client
	decoder admission.Decoder
}

func (h *llmInferenceServiceMutatingHandler) Handle(ctx context.Context, req admission.Request) admission.Response {
	llm := &servingv1alpha1.LLMInferenceService{}
	if err := h.decoder.Decode(req, llm); err != nil {
		return admission.Errored(400, err)
	}
	if !infernexRuntimeLabels(llm.Labels) {
		return admission.Allowed("skip mutation for non-infernex runtime")
	}

	ns := strings.TrimSpace(llm.Namespace)
	if err := h.mutateInstalledConfigs(ctx, ns); err != nil {
		return admission.Errored(500, err)
	}

	return admission.Allowed("mutated installed llmisvc configs for infernex runtime")
}

func (h *llmInferenceServiceMutatingHandler) mutateInstalledConfigs(ctx context.Context, namespace string) error {
	candidateNS := make([]string, 0, 2)
	if namespace != "" {
		candidateNS = append(candidateNS, namespace)
	}
	if namespace != "kserve" {
		candidateNS = append(candidateNS, "kserve")
	}
	for _, ns := range candidateNS {
		if err := h.mutateKnownConfigsInNamespace(ctx, ns); err != nil {
			return err
		}
	}
	return nil
}

func (h *llmInferenceServiceMutatingHandler) mutateKnownConfigsInNamespace(
	ctx context.Context,
	namespace string,
) error {
	for _, name := range infernexMutateTargetLLMInferenceServiceConfigNames {
		if strings.TrimSpace(name) == "" {
			continue
		}
		if _, err := h.tryMutateConfigInNamespace(ctx, namespace, name); err != nil {
			return err
		}
	}
	return nil
}

func (h *llmInferenceServiceMutatingHandler) tryMutateConfigInNamespace(
	ctx context.Context,
	namespace,
	configName string,
) (bool, error) {
	cfg := &unstructured.Unstructured{}
	cfg.SetAPIVersion("serving.kserve.io/v1alpha1")
	cfg.SetKind("LLMInferenceServiceConfig")
	key := types.NamespacedName{Namespace: namespace, Name: configName}
	if err := h.client.Get(ctx, key, cfg); err != nil {
		if client.IgnoreNotFound(err) == nil {
			return false, nil
		}
		return false, err
	}

	obj := cfg.Object
	annotations := getStringMap(obj, "metadata", "annotations")
	if annotations == nil {
		annotations = map[string]string{}
	}
	if strings.EqualFold(strings.TrimSpace(annotations[configMutatedAnnotationKey]), mutatedAnnotationValue) {
		return true, nil
	}

	applyInferNexPatchesToLLMInferenceServiceConfig(obj)

	annotations[configMutatedAnnotationKey] = mutatedAnnotationValue
	setStringMap(obj, annotations, "metadata", "annotations")
	cfg.Object = obj
	if err := h.client.Update(ctx, cfg); err != nil {
		return false, err
	}
	return true, nil
}

func infernexRuntimeLabels(labels map[string]string) bool {
	if labels == nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(labels[runtimeLabelKey]), runtimeLabelValue)
}

func getStringMap(obj map[string]interface{}, path ...string) map[string]string {
	cur := interface{}(obj)
	for _, p := range path {
		m, ok := cur.(map[string]interface{})
		if !ok {
			return nil
		}
		cur, ok = m[p]
		if !ok {
			return nil
		}
	}
	rawMap, ok := cur.(map[string]interface{})
	if !ok {
		return nil
	}
	out := make(map[string]string, len(rawMap))
	for k, v := range rawMap {
		if s, ok := v.(string); ok {
			out[k] = s
		}
	}
	return out
}

func setStringMap(obj map[string]interface{}, val map[string]string, path ...string) {
	if len(path) == 0 {
		return
	}
	cur := obj
	for i := 0; i < len(path)-1; i++ {
		next, ok := cur[path[i]]
		if !ok {
			n := map[string]interface{}{}
			cur[path[i]] = n
			cur = n
			continue
		}
		nextMap, ok := next.(map[string]interface{})
		if !ok {
			n := map[string]interface{}{}
			cur[path[i]] = n
			cur = n
			continue
		}
		cur = nextMap
	}
	last := path[len(path)-1]
	m := make(map[string]interface{}, len(val))
	for k, v := range val {
		m[k] = v
	}
	cur[last] = m
}

// applyInferNexPatchesToLLMInferenceServiceConfig strips capabilities.drop ALL and clears decode
// initContainers (llm-d sidecar) on well-known KServe LLMInferenceServiceConfig shapes.
func applyInferNexPatchesToLLMInferenceServiceConfig(obj map[string]interface{}) {
	// Main workload templates (decode / aggregate).
	removeDropAllInTemplate(obj, "spec", "template")
	removeCapabilitiesDropAllFromContainersInTemplate(obj, "spec", "template")
	clearInitContainers(obj, "spec", "template")

	// P/D prefill template.
	removeDropAllInTemplate(obj, "spec", "prefill", "template")
	removeCapabilitiesDropAllFromContainersInTemplate(obj, "spec", "prefill", "template")

	// Router scheduler pod template (EPP / inference scheduler).
	removeDropAllInTemplate(obj, "spec", "router", "scheduler", "template")
	removeCapabilitiesDropAllFromContainersInTemplate(obj, "spec", "router", "scheduler", "template")

	// Multi-node worker blocks use spec.worker / spec.prefill.worker with containers at the same level.
	removeDropAllInTemplate(obj, "spec", "worker")
	removeCapabilitiesDropAllFromContainersInTemplate(obj, "spec", "worker")
	removeDropAllInTemplate(obj, "spec", "prefill", "worker")
	removeCapabilitiesDropAllFromContainersInTemplate(obj, "spec", "prefill", "worker")
}

func removeDropAllInTemplate(obj map[string]interface{}, path ...string) {
	capsPath := append(path, "securityContext", "capabilities", "drop")
	drop, found, err := unstructured.NestedSlice(obj, capsPath...)
	if err != nil || !found {
		return
	}
	filtered := make([]interface{}, 0, len(drop))
	for _, v := range drop {
		s, ok := v.(string)
		if !ok {
			filtered = append(filtered, v)
			continue
		}
		if strings.EqualFold(strings.TrimSpace(s), "ALL") {
			continue
		}
		filtered = append(filtered, s)
	}
	if len(filtered) == 0 {
		unstructured.RemoveNestedField(obj, capsPath...)
		return
	}
	_ = unstructured.SetNestedSlice(obj, filtered, capsPath...)
}

// removeCapabilitiesDropAllFromContainersInTemplate strips capabilities.drop ALL from each container and
// initContainer under a pod-like section (e.g. spec.template, spec.worker).
func removeCapabilitiesDropAllFromContainersInTemplate(obj map[string]interface{}, path ...string) {
	for _, field := range []string{"containers", "initContainers"} {
		p := append(path, field)
		containers, found, err := unstructured.NestedSlice(obj, p...)
		if err != nil || !found {
			continue
		}
		for i := range containers {
			cm, ok := containers[i].(map[string]interface{})
			if !ok {
				continue
			}
			stripDropAllFromContainerSecurityContext(cm)
			containers[i] = cm
		}
		_ = unstructured.SetNestedSlice(obj, containers, p...)
	}
}

func stripDropAllFromContainerSecurityContext(container map[string]interface{}) {
	sc, ok := container["securityContext"].(map[string]interface{})
	if !ok {
		return
	}
	caps, ok := sc["capabilities"].(map[string]interface{})
	if !ok {
		return
	}
	drop, ok := caps["drop"].([]interface{})
	if !ok || len(drop) == 0 {
		return
	}
	filtered := make([]interface{}, 0, len(drop))
	for _, v := range drop {
		s, ok := v.(string)
		if !ok {
			filtered = append(filtered, v)
			continue
		}
		if strings.EqualFold(strings.TrimSpace(s), "ALL") {
			continue
		}
		filtered = append(filtered, v)
	}
	if len(filtered) == 0 {
		delete(caps, "drop")
		if len(caps) == 0 {
			delete(sc, "capabilities")
		}
	} else {
		caps["drop"] = filtered
	}
}

func clearInitContainers(obj map[string]interface{}, path ...string) {
	p := append(path, "initContainers")
	_ = unstructured.SetNestedSlice(obj, []interface{}{}, p...)
}
