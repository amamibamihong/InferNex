/*
 * Copyright (c) 2026 Huawei Technologies Co., Ltd.
 * openFuyao is licensed under Mulan PSL v2.
 */

package controller

import (
	"testing"

	"k8s.io/utils/ptr"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	infernexv1alpha1 "gitcode.com/openFuyao/InferNex/api/v1alpha1"
)

func TestNeedsPlatformTemplateFill(t *testing.T) {
	t.Parallel()
	spec := &infernexv1alpha1.InferNexServiceSpec{
		Components: &infernexv1alpha1.InfernexComponentsSpec{
			CacheIndexer: &infernexv1alpha1.CacheIndexerComponentSpec{
				ComponentSpec: infernexv1alpha1.ComponentSpec{
					Enabled: ptr.To(true),
					Replicas: 1,
				},
			},
		},
	}
	if !needsPlatformTemplateFill(spec) {
		t.Fatal("expected true when cacheIndexer enabled without template")
	}
	spec.Components.CacheIndexer.Template = &corev1.PodTemplateSpec{
		ObjectMeta: metav1.ObjectMeta{Name: "x"},
		Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "c", Image: "img"}}},
	}
	if needsPlatformTemplateFill(spec) {
		t.Fatal("expected false after template set")
	}
}

func TestFillMissingTemplatesFromPlatformDefault(t *testing.T) {
	t.Parallel()
	dst := &infernexv1alpha1.InferNexServiceSpec{
		Components: &infernexv1alpha1.InfernexComponentsSpec{
			CacheIndexer: &infernexv1alpha1.CacheIndexerComponentSpec{
				ComponentSpec: infernexv1alpha1.ComponentSpec{
					Enabled: ptr.To(true),
					Replicas: 2,
				},
			},
		},
	}
	src := &infernexv1alpha1.InferNexServiceSpec{
		Components: &infernexv1alpha1.InfernexComponentsSpec{
			CacheIndexer: &infernexv1alpha1.CacheIndexerComponentSpec{
				ComponentSpec: infernexv1alpha1.ComponentSpec{
					Enabled: ptr.To(true),
					Replicas: 1,
					Template: &corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{{Name: "cache-indexer", Image: "default/img:v1"}},
						},
					},
				},
			},
		},
	}
	fillMissingTemplatesFromPlatformDefault(dst, src)
	if dst.Components.CacheIndexer.Template == nil {
		t.Fatal("expected template filled from platform default")
	}
	if got := dst.Components.CacheIndexer.Template.Spec.Containers[0].Image; got != "default/img:v1" {
		t.Fatalf("image: got %q", got)
	}
	if dst.Components.CacheIndexer.Replicas != 2 {
		t.Fatalf("replicas should stay user value 2, got %d", dst.Components.CacheIndexer.Replicas)
	}
}

func TestMergePlatformDefaultComponentsFillsOmittedSubtrees(t *testing.T) {
	t.Parallel()
	dst := &infernexv1alpha1.InferNexServiceSpec{
		Components: &infernexv1alpha1.InfernexComponentsSpec{
			CacheIndexer: &infernexv1alpha1.CacheIndexerComponentSpec{
				ComponentSpec: infernexv1alpha1.ComponentSpec{
					Enabled:  ptr.To(true),
					Replicas: 1,
					Template: &corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{{Name: "cache-indexer", Image: "user/idx:v1"}},
						},
					},
				},
			},
		},
	}
	src := &infernexv1alpha1.InferNexServiceSpec{
		Components: &infernexv1alpha1.InfernexComponentsSpec{
			Mooncake: &infernexv1alpha1.MooncakeComponentSpec{
				Enabled: ptr.To(true),
				Master: &infernexv1alpha1.ComponentSpec{
					Enabled: ptr.To(true),
					Template: &corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{{Name: "mooncake-master", Image: "plat/moon:v1"}},
						},
					},
				},
			},
		},
	}
	mergePlatformDefaultComponents(dst, src)
	if dst.Components.Mooncake == nil || dst.Components.Mooncake.Master == nil {
		t.Fatal("expected mooncake.master merged from platform components")
	}
	if dst.Components.CacheIndexer.Template.Spec.Containers[0].Image != "user/idx:v1" {
		t.Fatal("user cache-indexer template must be preserved")
	}
}

func TestFillMissingTemplatesRespectsUserTemplate(t *testing.T) {
	t.Parallel()
	userTpl := &corev1.PodTemplateSpec{
		Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "cache-indexer", Image: "user/img:v2"}}},
	}
	dst := &infernexv1alpha1.InferNexServiceSpec{
		Components: &infernexv1alpha1.InfernexComponentsSpec{
			CacheIndexer: &infernexv1alpha1.CacheIndexerComponentSpec{
				ComponentSpec: infernexv1alpha1.ComponentSpec{
					Enabled:  ptr.To(true),
					Replicas: 1,
					Template: userTpl,
				},
			},
		},
	}
	src := &infernexv1alpha1.InferNexServiceSpec{
		Components: &infernexv1alpha1.InfernexComponentsSpec{
			CacheIndexer: &infernexv1alpha1.CacheIndexerComponentSpec{
				ComponentSpec: infernexv1alpha1.ComponentSpec{
					Enabled: ptr.To(true),
					Template: &corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{{Name: "cache-indexer", Image: "default/img:v1"}},
						},
					},
				},
			},
		},
	}
	fillMissingTemplatesFromPlatformDefault(dst, src)
	if dst.Components.CacheIndexer.Template.Spec.Containers[0].Image != "user/img:v2" {
		t.Fatal("user template should not be replaced")
	}
}

// Direct-mode platform overlay uses mergeSpecFromTemplate (KServe-like gap fill): servicePort and other
// zero / nil fields are copied from infernex-default-* when the user template already exists.
func TestMergeSpecFromTemplateFillsCacheIndexerServicePort(t *testing.T) {
	t.Parallel()
	dst := &infernexv1alpha1.InferNexServiceSpec{
		Components: &infernexv1alpha1.InfernexComponentsSpec{
			CacheIndexer: &infernexv1alpha1.CacheIndexerComponentSpec{
				ComponentSpec: infernexv1alpha1.ComponentSpec{
					Enabled:  ptr.To(true),
					Replicas: 1,
					Template: &corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{{Name: "cache-indexer", Image: "user:v1"}},
						},
					},
				},
			},
		},
	}
	src := &infernexv1alpha1.InferNexServiceSpec{
		Components: &infernexv1alpha1.InfernexComponentsSpec{
			CacheIndexer: &infernexv1alpha1.CacheIndexerComponentSpec{
				ComponentSpec: infernexv1alpha1.ComponentSpec{
					Enabled:     ptr.To(true),
					Replicas:    1,
					ServicePort: 8080,
					Template: &corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{{Name: "cache-indexer", Image: "plat:v1"}},
						},
					},
				},
			},
		},
	}
	mergeSpecFromTemplate(dst, *src)
	if dst.Components.CacheIndexer.ServicePort != 8080 {
		t.Fatalf("servicePort: got %d want 8080", dst.Components.CacheIndexer.ServicePort)
	}
	if dst.Components.CacheIndexer.Template.Spec.Containers[0].Image != "user:v1" {
		t.Fatal("user container image must be preserved when both sides have templates")
	}
}
