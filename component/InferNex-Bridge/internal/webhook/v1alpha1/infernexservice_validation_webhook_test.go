/*
 * Copyright (c) 2026 Huawei Technologies Co., Ltd.
 * openFuyao is licensed under Mulan PSL v2.
 */

package v1alpha1

import (
	"context"
	"encoding/json"
	"testing"

	admissionv1 "k8s.io/api/admission/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	infernexv1alpha1 "gitcode.com/openFuyao/InferNex/api/v1alpha1"
	"gitcode.com/openFuyao/InferNex/internal/controller"
)

const testTemplateNS = "default"

func testScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	s := runtime.NewScheme()
	if err := infernexv1alpha1.AddToScheme(s); err != nil {
		t.Fatal(err)
	}
	return s
}

func defaultAggregateConfigNoEngine(ns string) *infernexv1alpha1.InferNexServiceConfig {
	return &infernexv1alpha1.InferNexServiceConfig{
		ObjectMeta: metav1.ObjectMeta{Name: "infernex-default-aggregate-template", Namespace: ns},
		Spec: infernexv1alpha1.InferNexServiceConfigSpec{
			InferNexServiceSpec: infernexv1alpha1.InferNexServiceSpec{
				IntelligentGatewayRouting: &infernexv1alpha1.IntelligentGatewayRoutingSpec{
					Router: &infernexv1alpha1.ComponentSpec{Enabled: ptr.To(false)},
				},
			},
		},
	}
}

func defaultPDConfigNoEngine(ns string) *infernexv1alpha1.InferNexServiceConfig {
	return &infernexv1alpha1.InferNexServiceConfig{
		ObjectMeta: metav1.ObjectMeta{Name: "infernex-default-pd-template", Namespace: ns},
		Spec: infernexv1alpha1.InferNexServiceConfigSpec{
			InferNexServiceSpec: infernexv1alpha1.InferNexServiceSpec{
				IntelligentGatewayRouting: &infernexv1alpha1.IntelligentGatewayRoutingSpec{
					Router: &infernexv1alpha1.ComponentSpec{Enabled: ptr.To(false)},
				},
				Engine: &infernexv1alpha1.InferenceEngineSpec{
					PD: &infernexv1alpha1.PDModeServingSpec{
						ProxyServer: &infernexv1alpha1.ComponentSpec{
							Enabled: ptr.To(true),
							Template: &corev1.PodTemplateSpec{
								Spec: corev1.PodSpec{
									Containers: []corev1.Container{{Name: "proxy-server", Image: "proxy:default"}},
								},
							},
						},
					},
				},
			},
		},
	}
}

func buildEffective(t *testing.T, insvc *infernexv1alpha1.InferNexService, extra ...client.Object) infernexv1alpha1.InferNexServiceSpec {
	t.Helper()
	s := testScheme(t)
	objs := []client.Object{
		defaultAggregateConfigNoEngine(testTemplateNS),
		defaultPDConfigNoEngine(testTemplateNS),
	}
	objs = append(objs, extra...)
	cl := fake.NewClientBuilder().WithScheme(s).WithObjects(objs...).Build()
	eff, _, err := controller.BuildEffectiveSpecForWebhook(context.Background(), cl, testTemplateNS, insvc)
	if err != nil {
		t.Fatal(err)
	}
	return eff
}

func minimalAggregateEngine() *infernexv1alpha1.InferenceEngineSpec {
	return &infernexv1alpha1.InferenceEngineSpec{
		Aggregate: &infernexv1alpha1.InferenceEngineWorkloadSpec{
			Replicas: 1,
			Template: &corev1.PodTemplateSpec{
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{{
						Name:  "main",
						Image: "infer/engine:v1",
					}},
				},
			},
		},
	}
}

func TestValidateDirectInferNexService_ExplicitEnabled(t *testing.T) {
	t.Parallel()
	base := func() *infernexv1alpha1.InferNexService {
		return &infernexv1alpha1.InferNexService{
			ObjectMeta: metav1.ObjectMeta{Name: "x", Namespace: testTemplateNS},
			Spec: infernexv1alpha1.InferNexServiceSpec{
				Engine: minimalAggregateEngine(),
			},
		}
	}

	t.Run("allows no components", func(t *testing.T) {
		t.Parallel()
		ins := base()
		if err := validateDirectInferNexServiceExplicitComponents(ins); err != nil {
			t.Fatal(err)
		}
		eff := buildEffective(t, ins)
		if err := validateMergedDirectInferNexService(eff); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("denies cacheIndexer without explicit enabled", func(t *testing.T) {
		t.Parallel()
		ins := base()
		ins.Spec.Components = &infernexv1alpha1.InfernexComponentsSpec{
			CacheIndexer: &infernexv1alpha1.CacheIndexerComponentSpec{
				ComponentSpec: infernexv1alpha1.ComponentSpec{
					Replicas: 1,
					Template: &corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{{Name: "cache-indexer", Image: "ci:v1"}},
						},
					},
				},
			},
		}
		if err := validateDirectInferNexServiceExplicitComponents(ins); err == nil {
			t.Fatal("expected error for missing cacheIndexer.enabled")
		}
	})

	t.Run("allows cacheIndexer with enabled true", func(t *testing.T) {
		t.Parallel()
		ins := base()
		ins.Spec.Components = &infernexv1alpha1.InfernexComponentsSpec{
			CacheIndexer: &infernexv1alpha1.CacheIndexerComponentSpec{
				ComponentSpec: infernexv1alpha1.ComponentSpec{
					Enabled:  ptr.To(true),
					Replicas: 1,
					Template: &corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{{Name: "cache-indexer", Image: "ci:v1"}},
						},
					},
				},
			},
		}
		if err := validateDirectInferNexServiceExplicitComponents(ins); err != nil {
			t.Fatal(err)
		}
		eff := buildEffective(t, ins)
		if err := validateMergedDirectInferNexService(eff); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("denies router block on CR without explicit enabled", func(t *testing.T) {
		t.Parallel()
		ins := base()
		ins.Spec.IntelligentGatewayRouting = &infernexv1alpha1.IntelligentGatewayRoutingSpec{
			Router: &infernexv1alpha1.ComponentSpec{
				Template: &corev1.PodTemplateSpec{
					Spec: corev1.PodSpec{
						Containers: []corev1.Container{{Name: "main", Image: "router:v1"}},
					},
				},
			},
		}
		if err := validateRawRouterExplicitEnabledIfPresent(ins); err == nil {
			t.Fatal("expected error for missing router.enabled on submitted CR")
		}
	})

	t.Run("allows router with enabled true and template", func(t *testing.T) {
		t.Parallel()
		ins := base()
		ins.Spec.IntelligentGatewayRouting = &infernexv1alpha1.IntelligentGatewayRoutingSpec{
			Router: &infernexv1alpha1.ComponentSpec{
				Enabled: ptr.To(true),
				Template: &corev1.PodTemplateSpec{
					Spec: corev1.PodSpec{
						Containers: []corev1.Container{{Name: "main", Image: "router:v1"}},
					},
				},
			},
		}
		if err := validateRawRouterExplicitEnabledIfPresent(ins); err != nil {
			t.Fatal(err)
		}
		eff := buildEffective(t, ins)
		if err := validateMergedDirectInferNexService(eff); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("allows mooncake master without nested enabled", func(t *testing.T) {
		t.Parallel()
		ins := base()
		ins.Spec.Components = &infernexv1alpha1.InfernexComponentsSpec{
			Mooncake: &infernexv1alpha1.MooncakeComponentSpec{
				Enabled: ptr.To(true),
				Master: &infernexv1alpha1.TemplateComponentSpec{
					Replicas: 1,
					Template: &corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{{Name: "mooncake-master", Image: "m:v1"}},
						},
					},
				},
			},
		}
		if err := validateDirectInferNexServiceExplicitComponents(ins); err != nil {
			t.Fatalf("expected mooncake.master without nested enabled to pass validation, got %v", err)
		}
	})

	t.Run("merged PD normalizes proxyServer enabled when omitted", func(t *testing.T) {
		t.Parallel()
		ins := base()
		ins.Spec.Engine = &infernexv1alpha1.InferenceEngineSpec{
			PD: &infernexv1alpha1.PDModeServingSpec{
				Prefill: &infernexv1alpha1.InferenceEngineWorkloadSpec{
					Replicas: 1,
					Template: &corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{{Name: "main", Image: "p:v1"}},
						},
					},
				},
				Decode: &infernexv1alpha1.InferenceEngineWorkloadSpec{
					Replicas: 1,
					Template: &corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{{Name: "main", Image: "d:v1"}},
						},
					},
				},
				ProxyServer: &infernexv1alpha1.ComponentSpec{
					Template: &corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{{Name: "proxy-server", Image: "proxy:v1"}},
						},
					},
				},
			},
		}
		eff := buildEffective(t, ins)
		if eff.Engine.PD.ProxyServer == nil || eff.Engine.PD.ProxyServer.Enabled == nil || !*eff.Engine.PD.ProxyServer.Enabled {
			t.Fatalf("expected controller to set proxyServer.enabled=true for PD workloads, got %#v", eff.Engine.PD.ProxyServer)
		}
		if err := validateMergedDirectInferNexService(eff); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("merged PD forces proxy on even when user sets enabled false", func(t *testing.T) {
		t.Parallel()
		ins := base()
		ins.Spec.Engine = &infernexv1alpha1.InferenceEngineSpec{
			PD: &infernexv1alpha1.PDModeServingSpec{
				Prefill: &infernexv1alpha1.InferenceEngineWorkloadSpec{
					Replicas: 1,
					Template: &corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{{Name: "main", Image: "p:v1"}},
						},
					},
				},
				Decode: &infernexv1alpha1.InferenceEngineWorkloadSpec{
					Replicas: 1,
					Template: &corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{{Name: "main", Image: "d:v1"}},
						},
					},
				},
				ProxyServer: &infernexv1alpha1.ComponentSpec{
					Enabled: ptr.To(false),
				},
			},
		}
		eff := buildEffective(t, ins)
		if eff.Engine.PD.ProxyServer == nil || eff.Engine.PD.ProxyServer.Enabled == nil || !*eff.Engine.PD.ProxyServer.Enabled {
			t.Fatalf("expected controller to override proxyServer.enabled to true for PD workloads, got %#v", eff.Engine.PD.ProxyServer)
		}
		if err := validateMergedDirectInferNexService(eff); err != nil {
			t.Fatal(err)
		}
	})
}

func TestValidateMergedDirectInferNexService_EngineFromBaseRefsOnly(t *testing.T) {
	t.Parallel()
	cfg := &infernexv1alpha1.InferNexServiceConfig{
		ObjectMeta: metav1.ObjectMeta{Name: "my-engine", Namespace: testTemplateNS},
		Spec: infernexv1alpha1.InferNexServiceConfigSpec{
			InferNexServiceSpec: infernexv1alpha1.InferNexServiceSpec{
				Engine: minimalAggregateEngine(),
			},
		},
	}
	ins := &infernexv1alpha1.InferNexService{
		ObjectMeta: metav1.ObjectMeta{Name: "svc", Namespace: testTemplateNS},
		Spec: infernexv1alpha1.InferNexServiceSpec{
			BaseRefs: []infernexv1alpha1.NamedRef{{Name: "my-engine"}},
		},
	}
	eff := buildEffective(t, ins, cfg)
	if err := validateMergedDirectInferNexService(eff); err != nil {
		t.Fatal(err)
	}
}

func TestValidatePodTemplate_ProxyTemplateRequiresContainers(t *testing.T) {
	t.Parallel()
	err := validatePodTemplate("spec.engine.pd.proxyServer.template", &corev1.PodTemplateSpec{
		Spec: corev1.PodSpec{Containers: []corev1.Container{}},
	})
	if err == nil {
		t.Fatal("expected error for empty containers")
	}
}

func TestInferNexServiceValidationWebhook_Handle_TerminatingSkipsMissingBaseRefTemplate(t *testing.T) {
	t.Parallel()
	s := testScheme(t)
	cl := fake.NewClientBuilder().WithScheme(s).
		WithObjects(defaultAggregateConfigNoEngine(testTemplateNS), defaultPDConfigNoEngine(testTemplateNS)).
		Build()

	dec := admission.NewDecoder(s)
	h := &inferNexServiceValidatingHandler{
		decoder:           dec,
		apiClient:         cl,
		templateNamespace: testTemplateNS,
	}

	baseInfsvc := func() *infernexv1alpha1.InferNexService {
		return &infernexv1alpha1.InferNexService{
			TypeMeta: metav1.TypeMeta{
				APIVersion: infernexv1alpha1.GroupVersion.String(),
				Kind:       "InferNexService",
			},
			ObjectMeta: metav1.ObjectMeta{
				Name:       "q",
				Namespace:  testTemplateNS,
				Finalizers: []string{"infernex.infernex.io/infernexservice"},
			},
			Spec: infernexv1alpha1.InferNexServiceSpec{
				BaseRefs: []infernexv1alpha1.NamedRef{{Name: "vllm-ascend-aggregate-engine-with-mooncake-template"}},
				Engine:   minimalAggregateEngine(),
			},
		}
	}

	t.Run("new object has deletionTimestamp", func(t *testing.T) {
		t.Parallel()
		ins := baseInfsvc()
		now := metav1.Now()
		ins.DeletionTimestamp = &now
		raw, err := json.Marshal(ins)
		if err != nil {
			t.Fatal(err)
		}
		req := admission.Request{
			AdmissionRequest: admissionv1.AdmissionRequest{
				Operation: admissionv1.Update,
				Object:    runtime.RawExtension{Raw: raw},
			},
		}
		resp := h.Handle(context.Background(), req)
		if !resp.Allowed {
			t.Fatalf("expected Allowed, got %+v", resp)
		}
	})

	t.Run("update old object was terminating", func(t *testing.T) {
		t.Parallel()
		oldIns := baseInfsvc()
		now := metav1.Now()
		oldIns.DeletionTimestamp = &now
		oldRaw, err := json.Marshal(oldIns)
		if err != nil {
			t.Fatal(err)
		}

		newIns := baseInfsvc()
		newRaw, err := json.Marshal(newIns)
		if err != nil {
			t.Fatal(err)
		}

		req := admission.Request{
			AdmissionRequest: admissionv1.AdmissionRequest{
				Operation: admissionv1.Update,
				Object:    runtime.RawExtension{Raw: newRaw},
				OldObject: runtime.RawExtension{Raw: oldRaw},
			},
		}
		resp := h.Handle(context.Background(), req)
		if !resp.Allowed {
			t.Fatalf("expected Allowed, got %+v", resp)
		}
	})
}
