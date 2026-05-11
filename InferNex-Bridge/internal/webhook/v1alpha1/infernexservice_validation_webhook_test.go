/*
 * Copyright (c) 2026 Huawei Technologies Co., Ltd.
 * openFuyao is licensed under Mulan PSL v2.
 */

package v1alpha1

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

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
		ObjectMeta: metav1.ObjectMeta{Name: "infernex-default-aggregate", Namespace: ns},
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
		ObjectMeta: metav1.ObjectMeta{Name: "infernex-default-pd", Namespace: ns},
		Spec: infernexv1alpha1.InferNexServiceConfigSpec{
			InferNexServiceSpec: infernexv1alpha1.InferNexServiceSpec{
				IntelligentGatewayRouting: &infernexv1alpha1.IntelligentGatewayRoutingSpec{
					Router: &infernexv1alpha1.ComponentSpec{Enabled: ptr.To(false)},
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
					Enabled: ptr.To(true),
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

	t.Run("denies mooncake master without explicit enabled", func(t *testing.T) {
		t.Parallel()
		ins := base()
		ins.Spec.Components = &infernexv1alpha1.InfernexComponentsSpec{
			Mooncake: &infernexv1alpha1.MooncakeComponentSpec{
				Enabled: ptr.To(true),
				Master: &infernexv1alpha1.ComponentSpec{
					Replicas: 1,
					Template: &corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{{Name: "mooncake-master", Image: "m:v1"}},
						},
					},
				},
			},
		}
		if err := validateDirectInferNexServiceExplicitComponents(ins); err == nil {
			t.Fatal("expected error for missing mooncake.master.enabled")
		}
	})

	t.Run("denies proxyServer without explicit enabled", func(t *testing.T) {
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
		if err := validateMergedDirectInferNexService(eff); err == nil {
			t.Fatal("expected error for missing proxyServer.enabled")
		}
	})

	t.Run("allows proxyServer disabled without template", func(t *testing.T) {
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

func TestValidateMergedDirectInferNexService_ProxyEnabledNeedsTemplate(t *testing.T) {
	t.Parallel()
	ins := &infernexv1alpha1.InferNexService{
		ObjectMeta: metav1.ObjectMeta{Name: "x", Namespace: testTemplateNS},
		Spec: infernexv1alpha1.InferNexServiceSpec{
			Engine: &infernexv1alpha1.InferenceEngineSpec{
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
						Enabled: ptr.To(true),
						Template: &corev1.PodTemplateSpec{
							Spec: corev1.PodSpec{
								Containers: []corev1.Container{{Name: "proxy-server", Image: ""}},
							},
						},
					},
				},
			},
		},
	}
	eff := buildEffective(t, ins)
	if err := validateMergedDirectInferNexService(eff); err == nil {
		t.Fatal("expected error for empty proxy image")
	}
}
