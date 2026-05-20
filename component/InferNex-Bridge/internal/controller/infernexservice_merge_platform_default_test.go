/*
 * Copyright (c) 2026 Huawei Technologies Co., Ltd.
 * openFuyao is licensed under Mulan PSL v2.
 */

package controller

import (
	"testing"

	"k8s.io/utils/ptr"

	corev1 "k8s.io/api/core/v1"

	infernexv1alpha1 "gitcode.com/openFuyao/InferNex/api/v1alpha1"
)

func TestNeedsPlatformTemplateFill_Mooncake(t *testing.T) {
	t.Parallel()
	spec := &infernexv1alpha1.InferNexServiceSpec{
		Components: &infernexv1alpha1.InfernexComponentsSpec{
			Mooncake: &infernexv1alpha1.MooncakeComponentSpec{
				Enabled: ptr.To(true),
				Master:  &infernexv1alpha1.TemplateComponentSpec{Replicas: 1},
			},
		},
	}
	if !needsPlatformTemplateFill(spec) {
		t.Fatal("expected true when mooncake enabled without master template")
	}
	spec.Components.Mooncake.Master.Template = &corev1.PodTemplateSpec{
		Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "mooncake-master", Image: "img"}}},
	}
	if needsPlatformTemplateFill(spec) {
		t.Fatal("expected false after mooncake master template set")
	}
}

func TestNeedsPlatformTemplateFill_CacheIndexerDoesNotRequirePlatformTemplate(t *testing.T) {
	t.Parallel()
	spec := &infernexv1alpha1.InferNexServiceSpec{
		Components: &infernexv1alpha1.InfernexComponentsSpec{
			CacheIndexer: &infernexv1alpha1.CacheIndexerComponentSpec{
				Enabled: ptr.To(true),
			},
		},
	}
	if needsPlatformTemplateFill(spec) {
		t.Fatal("cache-indexer uses built-in assets; platform template fill not required")
	}
}

func TestFillMissingTemplatesFromPlatformDefault_Mooncake(t *testing.T) {
	t.Parallel()
	dst := &infernexv1alpha1.InferNexServiceSpec{
		Components: &infernexv1alpha1.InfernexComponentsSpec{
			Mooncake: &infernexv1alpha1.MooncakeComponentSpec{
				Enabled: ptr.To(true),
				Master:  &infernexv1alpha1.TemplateComponentSpec{Replicas: 2},
			},
		},
	}
	src := &infernexv1alpha1.InferNexServiceSpec{
		Components: &infernexv1alpha1.InfernexComponentsSpec{
			Mooncake: &infernexv1alpha1.MooncakeComponentSpec{
				Enabled: ptr.To(true),
				Master: &infernexv1alpha1.TemplateComponentSpec{
					Replicas: 1,
					Template: &corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{{Name: "mooncake-master", Image: "default/img:v1"}},
						},
					},
				},
			},
		},
	}
	fillMissingTemplatesFromPlatformDefault(dst, src)
	if dst.Components.Mooncake.Master.Template == nil {
		t.Fatal("expected mooncake master template filled from platform default")
	}
	if got := dst.Components.Mooncake.Master.Template.Spec.Containers[0].Image; got != "default/img:v1" {
		t.Fatalf("image: got %q", got)
	}
	if dst.Components.Mooncake.Master.Replicas != 2 {
		t.Fatalf("replicas should stay user value 2, got %d", dst.Components.Mooncake.Master.Replicas)
	}
}

func TestMergePlatformDefaultComponentsFillsOmittedSubtrees(t *testing.T) {
	t.Parallel()
	dst := &infernexv1alpha1.InferNexServiceSpec{
		Components: &infernexv1alpha1.InfernexComponentsSpec{
			CacheIndexer: &infernexv1alpha1.CacheIndexerComponentSpec{
				Enabled:  ptr.To(true),
				Replicas: 1,
			},
		},
	}
	src := &infernexv1alpha1.InferNexServiceSpec{
		Components: &infernexv1alpha1.InfernexComponentsSpec{
			Mooncake: &infernexv1alpha1.MooncakeComponentSpec{
				Enabled: ptr.To(true),
				Master: &infernexv1alpha1.TemplateComponentSpec{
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
	if dst.Components.CacheIndexer.Replicas != 1 {
		t.Fatal("user cache-indexer replicas must be preserved")
	}
}

func TestMergeCacheIndexer_MergesEnabledAndReplicas(t *testing.T) {
	t.Parallel()
	dst := &infernexv1alpha1.CacheIndexerComponentSpec{Replicas: 2}
	src := &infernexv1alpha1.CacheIndexerComponentSpec{
		Enabled:  ptr.To(true),
		Replicas: 1,
	}
	mergeCacheIndexer(dst, src)
	if dst.Enabled == nil || !*dst.Enabled {
		t.Fatal("expected enabled merged from src")
	}
	if dst.Replicas != 2 {
		t.Fatal("dst replicas should win when non-zero")
	}
}
