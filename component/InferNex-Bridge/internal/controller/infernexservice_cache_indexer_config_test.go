package controller

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
	corev1 "k8s.io/api/core/v1"
)

func TestCacheIndexerConfigYAML(t *testing.T) {
	t.Parallel()

	t.Run("insvc aggregate uses openfuyao labels", func(t *testing.T) {
		yaml := cacheIndexerConfigYAML(cacheIndexerDiscoveryInsvcAggregate)
		if !strings.Contains(yaml, "engineKey: openfuyao.com/engine") ||
			!strings.Contains(yaml, "pdRoleKey: openfuyao.com/pdRole") {
			t.Fatalf("expected openfuyao discovery keys, got:\n%s", yaml)
		}
		if !strings.Contains(yaml, "- aggregate") || strings.Contains(yaml, "kserve.io/component") {
			t.Fatalf("expected insvc aggregate pdRole only, got:\n%s", yaml)
		}
	})

	t.Run("insvc pd uses openfuyao prefill and aggregate not decode", func(t *testing.T) {
		yaml := cacheIndexerConfigYAML(cacheIndexerDiscoveryInsvcPD)
		if !strings.Contains(yaml, "pdRoleKey: openfuyao.com/pdRole") ||
			!strings.Contains(yaml, "- prefill") || !strings.Contains(yaml, "- aggregate") {
			t.Fatalf("expected openfuyao prefill+aggregate, got:\n%s", yaml)
		}
		if strings.Contains(yaml, "- decode") {
			t.Fatal("insvc pd must not discover decode pods")
		}
	})

	t.Run("kserve pd uses app.kubernetes.io component prefill only", func(t *testing.T) {
		yaml := cacheIndexerConfigYAML(cacheIndexerDiscoveryKServePD)
		if !strings.Contains(yaml, "engineKey: kserve.io/component") ||
			!strings.Contains(yaml, "pdRoleKey: app.kubernetes.io/component") ||
			!strings.Contains(yaml, "llminferenceservice-workload-prefill") {
			t.Fatalf("expected kserve engine + app component prefill, got:\n%s", yaml)
		}
		if strings.Contains(yaml, "llm-d.ai/role") || strings.Contains(yaml, "- decode") {
			t.Fatal("kserve pd must not use llm-d role or decode")
		}
	})

	t.Run("yaml is parseable for all discovery modes", func(t *testing.T) {
		modes := []cacheIndexerDiscoveryMode{
			cacheIndexerDiscoveryInsvcAggregate,
			cacheIndexerDiscoveryInsvcPD,
			cacheIndexerDiscoveryKServePD,
			cacheIndexerDiscoveryKServeWorkload,
		}
		for _, mode := range modes {
			var doc map[string]any
			if err := yaml.Unmarshal([]byte(cacheIndexerConfigYAML(mode)), &doc); err != nil {
				t.Fatalf("mode %d: invalid config yaml: %v\n%s", mode, err, cacheIndexerConfigYAML(mode))
			}
		}
	})

	t.Run("kserve workload uses app component aggregate label", func(t *testing.T) {
		yaml := cacheIndexerConfigYAML(cacheIndexerDiscoveryKServeWorkload)
		if !strings.Contains(yaml, "engineKey: kserve.io/component") ||
			!strings.Contains(yaml, "pdRoleKey: app.kubernetes.io/component") ||
			!strings.Contains(yaml, "llminferenceservice-workload") {
			t.Fatalf("expected kserve workload + llminferenceservice-workload, got:\n%s", yaml)
		}
		if strings.Contains(yaml, "workload-prefill") || strings.Contains(yaml, "openfuyao.com/pdRole") {
			t.Fatal("kserve aggregate must not match prefill component suffix")
		}
	})
}

func TestCacheIndexerDiscoveryProfileFor(t *testing.T) {
	t.Parallel()

	p := cacheIndexerDiscoveryProfileFor(cacheIndexerDiscoveryKServePD)
	if p.engineKey != labelKServeComponent || p.pdRoleKey != labelAppKubernetesIOComponent ||
		len(p.pdRoleValues) != 1 || p.pdRoleValues[0] != kserveWorkloadComponentPrefill {
		t.Fatalf("unexpected kserve pd profile: %#v", p)
	}
}

func TestApplyCacheIndexerPodTemplate(t *testing.T) {
	t.Parallel()

	tpl := &corev1.PodTemplateSpec{
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{{
				Name: "cache-indexer",
				Ports: []corev1.ContainerPort{{
					Name: "http", ContainerPort: 28080,
				}},
			}},
		},
	}
	applyCacheIndexerPodTemplate(tpl, "demo-cache-indexer-config")

	c := tpl.Spec.Containers[0]
	foundNS := false
	for _, e := range c.Env {
		if e.Name == envPodNamespace && e.ValueFrom != nil && e.ValueFrom.FieldRef != nil &&
			e.ValueFrom.FieldRef.FieldPath == "metadata.namespace" {
			foundNS = true
		}
	}
	if !foundNS {
		t.Fatalf("expected POD_NAMESPACE fieldRef, got %#v", c.Env)
	}
	if c.LivenessProbe == nil || c.ReadinessProbe == nil {
		t.Fatal("expected health probes")
	}
	volFound, mountFound := false, false
	for _, v := range tpl.Spec.Volumes {
		if v.Name == cacheIndexerConfigVolumeName && v.ConfigMap != nil && v.ConfigMap.Name == "demo-cache-indexer-config" {
			volFound = true
		}
	}
	for _, m := range c.VolumeMounts {
		if m.Name == cacheIndexerConfigVolumeName && m.MountPath == cacheIndexerConfigMountPath {
			mountFound = true
		}
	}
	if !volFound || !mountFound {
		t.Fatalf("expected config volume/mount, volumes=%#v mounts=%#v", tpl.Spec.Volumes, c.VolumeMounts)
	}
}

func TestMergeAggregateInferenceWorkloadPodTemplateLabels(t *testing.T) {
	t.Parallel()

	tpl := &corev1.PodTemplateSpec{}
	mergeAggregateInferenceWorkloadPodTemplateLabels(tpl)
	if tpl.Labels[labelOpenFuyaoEngine] != openfuyaoEngineValueVLLM ||
		tpl.Labels[labelOpenFuyaoPDRole] != openfuyaoPDRoleAggregate {
		t.Fatalf("unexpected aggregate openfuyao labels: %#v", tpl.Labels)
	}
}
