/*
 * Copyright (c) 2026 Huawei Technologies Co., Ltd.
 * openFuyao is licensed under Mulan PSL v2.
 */

package controller

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"

	infernexv1alpha1 "gitcode.com/openFuyao/InferNex/api/v1alpha1"
)

func TestMergePDInferenceWorkloadPodTemplateLabels_InfernexBranding(t *testing.T) {
	tpl := &corev1.PodTemplateSpec{
		Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "main"}}},
	}
	mergePDInferenceWorkloadPodTemplateLabels(tpl, "mywl", true)
	if got := tpl.Labels[labelAppKubernetesIOPartOf]; got != valueInfernexAppPartOf {
		t.Fatalf("part-of: got %q want %q", got, valueInfernexAppPartOf)
	}
	if got := tpl.Labels[labelInfernexPDEngineGroup]; got != "mywl" {
		t.Fatalf("pdEngineGroup: got %q", got)
	}
	if got := tpl.Labels[labelAppKubernetesIOComponent]; got != valueInfernexPDPrefillComponent {
		t.Fatalf("component prefill: got %q want %q", got, valueInfernexPDPrefillComponent)
	}
	if got := tpl.Labels[labelOpenFuyaoPDRole]; got != openfuyaoPDRolePrefill {
		t.Fatalf("pdRole: got %q", got)
	}
	if _, ok := tpl.Labels["kserve.io/component"]; ok {
		t.Fatal("unexpected kserve.io/component label")
	}

	tplDecode := &corev1.PodTemplateSpec{
		Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "main"}}},
	}
	mergePDInferenceWorkloadPodTemplateLabels(tplDecode, "mywl", false)
	if got := tplDecode.Labels[labelAppKubernetesIOComponent]; got != valueInfernexPDDecodeComponent {
		t.Fatalf("component decode: got %q want %q", got, valueInfernexPDDecodeComponent)
	}
	if got := tplDecode.Labels[labelOpenFuyaoPDRole]; got != openfuyaoPDRoleDecode {
		t.Fatalf("pdRole decode: got %q", got)
	}
}

func TestMergePDInferenceWorkloadPodTemplateLabels_DoesNotOverwriteNonEmptyUserLabels(t *testing.T) {
	tpl := &corev1.PodTemplateSpec{
		ObjectMeta: metav1.ObjectMeta{
			Labels: map[string]string{
				labelOpenFuyaoPDGroup:      "user-chosen-group",
				labelOpenFuyaoPDRole:       openfuyaoPDRolePrefill,
				labelAppKubernetesIOPartOf: "user-part-of",
			},
		},
		Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "main"}}},
	}
	mergePDInferenceWorkloadPodTemplateLabels(tpl, "canonical-wl", true)
	if got := tpl.Labels[labelOpenFuyaoPDGroup]; got != "user-chosen-group" {
		t.Fatalf("user pdGroupID should be kept: got %q", got)
	}
	if got := tpl.Labels[labelOpenFuyaoPDRole]; got != openfuyaoPDRolePrefill {
		t.Fatalf("user pdRole kept: got %q", got)
	}
	if got := tpl.Labels[labelAppKubernetesIOPartOf]; got != "user-part-of" {
		t.Fatalf("user part-of kept: got %q", got)
	}
	if got := tpl.Labels[labelInfernexPDEngineGroup]; got != "canonical-wl" {
		t.Fatalf("expected absent pdEngineGroup filled: got %q", got)
	}
}

func TestMergePDInferenceWorkloadPodTemplateLabels_OverwritesEmptyString(t *testing.T) {
	tpl := &corev1.PodTemplateSpec{
		ObjectMeta: metav1.ObjectMeta{
			Labels: map[string]string{
				labelOpenFuyaoPDGroup: " ",
			},
		},
		Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "main"}}},
	}
	mergePDInferenceWorkloadPodTemplateLabels(tpl, "wl1", false)
	if got := tpl.Labels[labelOpenFuyaoPDGroup]; got != "wl1" {
		t.Fatalf("whitespace-only value should be replaced: got %q", got)
	}
}

func TestMergeProxyPDLabelsAndEnv_NoKServeLabels(t *testing.T) {
	tpl := &corev1.PodTemplateSpec{
		Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "proxy-server"}}},
	}
	mergeProxyPDLabelsAndEnv(tpl, "gw", "ns1", 10, false)
	if _, ok := tpl.Labels["kserve.io/component"]; ok {
		t.Fatal("unexpected kserve.io/component on proxy")
	}
	if got := tpl.Labels[labelAppKubernetesIOComponent]; got != valueInfernexPDProxyComponent {
		t.Fatalf("proxy component: got %q", got)
	}
	c := tpl.Spec.Containers[0]
	var prefill, dec string
	for _, e := range c.Env {
		switch e.Name {
		case envProxyPrefillLabel:
			prefill = e.Value
		case envProxyDecoderLabel:
			dec = e.Value
		}
	}
	wantPref := openfuyaoPDPodSelectorString(openfuyaoPDRolePrefill, "gw")
	wantDec := openfuyaoPDPodSelectorString(openfuyaoPDRoleDecode, "gw")
	if prefill != wantPref {
		t.Fatalf("INFERNEX_PROXY_PREFILLER_LABEL: got %q want %q", prefill, wantPref)
	}
	if dec != wantDec {
		t.Fatalf("INFERNEX_PROXY_DECODER_LABEL: got %q want %q", dec, wantDec)
	}
}

func TestMergeCacheIndexerDefaultDiscoveryEnv_PDEngineGroup(t *testing.T) {
	tpl := &corev1.PodTemplateSpec{
		Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "cache-indexer"}}},
	}
	owner := &infernexv1alpha1.InferNexService{
		Spec: infernexv1alpha1.InferNexServiceSpec{
			Engine: &infernexv1alpha1.InferenceEngineSpec{
				PD: &infernexv1alpha1.PDModeServingSpec{},
			},
		},
	}
	mergeCacheIndexerDefaultDiscoveryEnv(tpl, "mygroup", "ns-a", owner.Spec.SourceRef, owner.Spec.Engine)
	c := tpl.Spec.Containers[0]
	for _, e := range c.Env {
		if e.Name == envServiceDiscoveryLabel {
			if want := labelInfernexPDEngineGroup + "=mygroup"; e.Value != want {
				t.Fatalf("SERVICE_DISCOVERY_LABEL_SELECTOR: got %q want %q", e.Value, want)
			}
			return
		}
	}
	t.Fatal("missing SERVICE_DISCOVERY_LABEL_SELECTOR")
}

func TestMergeProxyPDLabelsAndEnv_KServeLinkedKeepsLlmisvcSelectors(t *testing.T) {
	tpl := &corev1.PodTemplateSpec{
		Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "proxy-server"}}},
	}
	mergeProxyPDLabelsAndEnv(tpl, "llmname", "ns1", 10, true)
	if got := tpl.Labels[labelKServeComponent]; got != "workload" {
		t.Fatalf("kserve component on proxy: got %q", got)
	}
	c := tpl.Spec.Containers[0]
	var prefill string
	for _, e := range c.Env {
		if e.Name == envProxyPrefillLabel {
			prefill = e.Value
			break
		}
	}
	want := llmisvcPDPodSelectorString(true, "llmname")
	if prefill != want {
		t.Fatalf("prefill env: got %q want %q", prefill, want)
	}
}

func TestMergeCacheIndexerDefaultDiscoveryEnv_KServeLinked(t *testing.T) {
	tpl := &corev1.PodTemplateSpec{
		Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "cache-indexer"}}},
	}
	owner := &infernexv1alpha1.InferNexService{
		Spec: infernexv1alpha1.InferNexServiceSpec{
			SourceRef: &infernexv1alpha1.SourceRef{
				Kind: "LLMInferenceService",
				Name: "llm",
			},
		},
	}
	mergeCacheIndexerDefaultDiscoveryEnv(tpl, "ignored", "ns-a", owner.Spec.SourceRef, owner.Spec.Engine)
	c := tpl.Spec.Containers[0]
	for _, e := range c.Env {
		if e.Name == envServiceDiscoveryLabel {
			if want := labelKServeComponent + "=workload"; e.Value != want {
				t.Fatalf("SERVICE_DISCOVERY_LABEL_SELECTOR: got %q want %q", e.Value, want)
			}
			return
		}
	}
	t.Fatal("missing SERVICE_DISCOVERY_LABEL_SELECTOR")
}

func TestMergeCacheIndexerDefaultDiscoveryEnv_EffectivePDWhenOwnerCRHasNoEngine(t *testing.T) {
	tpl := &corev1.PodTemplateSpec{
		Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "cache-indexer"}}},
	}
	effectiveEngine := &infernexv1alpha1.InferenceEngineSpec{
		PD: &infernexv1alpha1.PDModeServingSpec{
			Prefill: &infernexv1alpha1.InferenceEngineWorkloadSpec{Replicas: ptr.To(int32(1))},
		},
	}
	mergeCacheIndexerDefaultDiscoveryEnv(tpl, "from-config", "ns-a", nil, effectiveEngine)
	c := tpl.Spec.Containers[0]
	for _, e := range c.Env {
		if e.Name == envServiceDiscoveryLabel {
			if want := labelInfernexPDEngineGroup + "=from-config"; e.Value != want {
				t.Fatalf("SERVICE_DISCOVERY_LABEL_SELECTOR: got %q want %q", e.Value, want)
			}
			return
		}
	}
	t.Fatal("missing SERVICE_DISCOVERY_LABEL_SELECTOR")
}

func TestMergeCacheIndexerDefaultDiscoveryEnv_AggregateOwnerComponent(t *testing.T) {
	tpl := &corev1.PodTemplateSpec{
		Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "cache-indexer"}}},
	}
	owner := &infernexv1alpha1.InferNexService{
		ObjectMeta: metav1.ObjectMeta{Name: "qwen3-8b-aggregate"},
		Spec: infernexv1alpha1.InferNexServiceSpec{
			Engine: &infernexv1alpha1.InferenceEngineSpec{
				Aggregate: &infernexv1alpha1.InferenceEngineWorkloadSpec{},
			},
		},
	}
	mergeCacheIndexerDefaultDiscoveryEnv(tpl, "qwen3-8b-aggregate", "infernex-bridge-system", owner.Spec.SourceRef, owner.Spec.Engine)
	c := tpl.Spec.Containers[0]
	want := labelInfernexOwner + "=qwen3-8b-aggregate," + labelInfernexComponent + "=" + valueInfernexEngineAggregate
	for _, e := range c.Env {
		if e.Name == envServiceDiscoveryLabel {
			if e.Value != want {
				t.Fatalf("SERVICE_DISCOVERY_LABEL_SELECTOR: got %q want %q", e.Value, want)
			}
			return
		}
	}
	t.Fatal("missing SERVICE_DISCOVERY_LABEL_SELECTOR")
}
