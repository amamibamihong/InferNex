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

package controller

import (
	corev1 "k8s.io/api/core/v1"

	infernexv1alpha1 "gitcode.com/openFuyao/InferNex/api/v1alpha1"
)

// mergeSpecFromTemplate overlays src (InferNexServiceConfig) onto dst (InferNexService spec copy).
// Pointers from the API server are not aliased into dst except via DeepCopy.
func mergeSpecFromTemplate(dst *infernexv1alpha1.InferNexServiceSpec, src infernexv1alpha1.InferNexServiceSpec) {
	if dst.Components == nil && src.Components != nil {
		dst.Components = src.Components.DeepCopy()
	} else if dst.Components != nil && src.Components != nil {
		mergeComponents(dst.Components, src.Components)
	}

	if dst.Engine == nil && src.Engine != nil {
		dst.Engine = src.Engine.DeepCopy()
	} else if dst.Engine != nil && src.Engine != nil {
		mergeEngine(dst.Engine, src.Engine)
	}
}

func mergeComponents(dst, src *infernexv1alpha1.InfernexComponentsSpec) {
	if dst.CacheIndexer == nil && src.CacheIndexer != nil {
		dst.CacheIndexer = src.CacheIndexer.DeepCopy()
	} else if dst.CacheIndexer != nil && src.CacheIndexer != nil {
		mergeCacheIndexer(dst.CacheIndexer, src.CacheIndexer)
	}

	if dst.Mooncake == nil && src.Mooncake != nil {
		dst.Mooncake = src.Mooncake.DeepCopy()
	} else if dst.Mooncake != nil && src.Mooncake != nil {
		mergeMooncake(dst.Mooncake, src.Mooncake)
	}

	if dst.PDOrchestrator == nil && src.PDOrchestrator != nil {
		dst.PDOrchestrator = src.PDOrchestrator.DeepCopy()
	} else if dst.PDOrchestrator != nil && src.PDOrchestrator != nil {
		mergePDOrchestrator(dst.PDOrchestrator, src.PDOrchestrator)
	}

	if dst.EagleEye == nil && src.EagleEye != nil {
		dst.EagleEye = src.EagleEye.DeepCopy()
	} else if dst.EagleEye != nil && src.EagleEye != nil {
		mergeEagleEye(dst.EagleEye, src.EagleEye)
	}
}

func mergeCacheIndexer(dst, src *infernexv1alpha1.CacheIndexerComponentSpec) {
	mergeComponentSpecFields(&dst.ComponentSpec, &src.ComponentSpec)
	if dst.ServiceDiscovery == nil {
		dst.ServiceDiscovery = src.ServiceDiscovery
	} else if src.ServiceDiscovery != nil {
		if dst.ServiceDiscovery.LabelSelector == "" {
			dst.ServiceDiscovery.LabelSelector = src.ServiceDiscovery.LabelSelector
		}
		if dst.ServiceDiscovery.RefreshInterval == 0 && src.ServiceDiscovery.RefreshInterval != 0 {
			dst.ServiceDiscovery.RefreshInterval = src.ServiceDiscovery.RefreshInterval
		}
	}
}

func mergeMooncake(dst, src *infernexv1alpha1.MooncakeComponentSpec) {
	if dst.Enabled == nil {
		dst.Enabled = src.Enabled
	}
	mergePtrComponentSpec(&dst.Master, src.Master)
	mergePtrComponentSpec(&dst.MetadataServer, src.MetadataServer)
}

func mergePDOrchestrator(dst, src *infernexv1alpha1.PDOrchestratorComponentSpec) {
	mergePtrComponentSpec(&dst.ElasticScaler, src.ElasticScaler)
	mergePtrComponentSpec(&dst.Tidal, src.Tidal)
	mergePtrComponentSpec(&dst.ResourceScalingGroup, src.ResourceScalingGroup)
}

func mergeEagleEye(dst, src *infernexv1alpha1.EagleEyeComponentSpec) {
	mergePtrComponentSpec(&dst.HardwareMonitor, src.HardwareMonitor)
	mergePtrComponentSpec(&dst.HardwareDiagnosis, src.HardwareDiagnosis)
}

func mergePtrComponentSpec(dst **infernexv1alpha1.ComponentSpec, src *infernexv1alpha1.ComponentSpec) {
	if src == nil {
		return
	}
	if *dst == nil {
		*dst = src.DeepCopy()
		return
	}
	mergeComponentSpecFields(*dst, src)
}

func mergeEngine(dst, src *infernexv1alpha1.InferenceEngineSpec) {
	if dst.Aggregate == nil && src.Aggregate != nil {
		dst.Aggregate = src.Aggregate.DeepCopy()
	} else if dst.Aggregate != nil && src.Aggregate != nil {
		mergeInferenceEngineWorkloadSpec(dst.Aggregate, src.Aggregate)
	}
	if dst.PD == nil && src.PD != nil {
		dst.PD = src.PD.DeepCopy()
	} else if dst.PD != nil && src.PD != nil {
		mergePD(dst.PD, src.PD)
	}
}

func mergeInferenceEngineWorkloadSpec(dst, src *infernexv1alpha1.InferenceEngineWorkloadSpec) {
	if dst.Parallelism == nil && src.Parallelism != nil {
		dst.Parallelism = src.Parallelism.DeepCopy()
	}
	if dst.Replicas == 0 && src.Replicas != 0 {
		dst.Replicas = src.Replicas
	}
	if dst.Template == nil && src.Template != nil {
		dst.Template = src.Template.DeepCopy()
	} else if dst.Template != nil && src.Template != nil {
		mergePodTemplateSpecs(dst.Template, src.Template)
	}
	if dst.Worker == nil && src.Worker != nil {
		dst.Worker = src.Worker.DeepCopy()
	} else if dst.Worker != nil && src.Worker != nil {
		mergePodTemplateSpecs(dst.Worker, src.Worker)
	}
}

func mergePD(dst, src *infernexv1alpha1.PDModeServingSpec) {
	if dst.Prefill == nil && src.Prefill != nil {
		dst.Prefill = src.Prefill.DeepCopy()
	} else if dst.Prefill != nil && src.Prefill != nil {
		mergeInferenceEngineWorkloadSpec(dst.Prefill, src.Prefill)
	}
	if dst.Decode == nil && src.Decode != nil {
		dst.Decode = src.Decode.DeepCopy()
	} else if dst.Decode != nil && src.Decode != nil {
		mergeInferenceEngineWorkloadSpec(dst.Decode, src.Decode)
	}
	if dst.ProxyServer == nil && src.ProxyServer != nil {
		dst.ProxyServer = src.ProxyServer.DeepCopy()
	} else if dst.ProxyServer != nil && src.ProxyServer != nil {
		mergeComponentSpecFields(dst.ProxyServer, src.ProxyServer)
	}
}

func mergeComponentSpecFields(dst, src *infernexv1alpha1.ComponentSpec) {
	if dst.Replicas == 0 && src.Replicas != 0 {
		dst.Replicas = src.Replicas
	}
	if dst.ServicePort == 0 && src.ServicePort != 0 {
		dst.ServicePort = src.ServicePort
	}
	if dst.Enabled == nil {
		dst.Enabled = src.Enabled
	}
	if dst.Template == nil && src.Template != nil {
		dst.Template = src.Template.DeepCopy()
	} else if dst.Template != nil && src.Template != nil {
		mergePodTemplateSpecs(dst.Template, src.Template)
	}
}

// mergePodTemplateSpecs fills gaps in dst using src (dst is user/service, src is config template).
func mergePodTemplateSpecs(dst, src *corev1.PodTemplateSpec) {
	if src == nil {
		return
	}
	if dst.Labels == nil {
		dst.Labels = map[string]string{}
	}
	for k, v := range src.Labels {
		if _, ok := dst.Labels[k]; !ok {
			dst.Labels[k] = v
		}
	}
	if dst.Annotations == nil {
		dst.Annotations = map[string]string{}
	}
	for k, v := range src.Annotations {
		if _, ok := dst.Annotations[k]; !ok {
			dst.Annotations[k] = v
		}
	}
	if len(dst.Spec.Containers) == 0 && len(src.Spec.Containers) > 0 {
		dst.Spec = *src.Spec.DeepCopy()
		return
	}
	for i := range dst.Spec.Containers {
		if i >= len(src.Spec.Containers) {
			break
		}
		if dst.Spec.Containers[i].Image == "" {
			dst.Spec.Containers[i].Image = src.Spec.Containers[i].Image
		}
		if dst.Spec.Containers[i].ImagePullPolicy == "" {
			dst.Spec.Containers[i].ImagePullPolicy = src.Spec.Containers[i].ImagePullPolicy
		}
	}
}
