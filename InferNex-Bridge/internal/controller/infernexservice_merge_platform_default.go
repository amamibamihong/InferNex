/*
 * Copyright (c) 2026 Huawei Technologies Co., Ltd.
 * openFuyao is licensed under Mulan PSL v2.
 */

package controller

import (
	"context"
	"fmt"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/utils/ptr"

	infernexv1alpha1 "gitcode.com/openFuyao/InferNex/api/v1alpha1"
)

// Merge order (effective spec for one InferNexService reconcile):
//  1. Start from InferNexService.spec (deep copy).
//  2. For each baseRefs entry in order, mergeSpecFromTemplate(effective, config):
//     config fills gaps in effective; where both sides set values, field-level rules apply
//     (e.g. mergePodTemplateSpecs keeps user labels/annotations and fills empty container images from config).
//  3. Direct mode: serving mode is re-derived from merged engine.pd (aggregate vs pd).
//  4. mergePlatformDefaultTemplates: load infernex-default-aggregate or infernex-default-pd (from mode).
//     - Linked LLMInferenceService (spec.sourceRef): merges platform spec.components into effective so sidecars
//       follow the same chart defaults as KServe-adjacent flows; then fills any still-missing pod templates.
//     - Direct InferNexService (no sourceRef): KServe-like well-known overlay — after user/baseRefs merge,
//       mergeSpecFromTemplate(effective, platformSpec) fills any remaining gaps from the chart-installed
//       InferNexServiceConfig (same objects as infernexserviceconfig-{aggregate,pd}.yaml templates), including
//       servicePort, replicas where zero, nil pod templates, and omitted subtrees. User/baseRefs values win
//       when already set (see mergeComponentSpecFields / mergePodTemplateSpecs). If the platform Config is
//       missing and something still needs a pod template, reconcile fails with the same error as before.

func (r *InferNexServiceReconciler) mergePlatformDefaultTemplates(
	ctx context.Context,
	infsvc *infernexv1alpha1.InferNexService,
	effective *infernexv1alpha1.InferNexServiceSpec,
	platformCfgName string,
) error {
	linked := infsvc.Spec.SourceRef != nil
	cfg, err := r.getInferNexServiceConfig(ctx, platformCfgName)
	if err != nil {
		if apierrors.IsNotFound(err) {
			if needsPlatformTemplateFill(effective) {
				return fmt.Errorf(
					"InferNexServiceConfig %q not found (required to fill missing fields/templates); install chart defaults (%s / %s) or set spec.template on enabled components",
					platformCfgName,
					defaultAggregateTemplateName,
					defaultPDTemplateName,
				)
			}
			return nil
		}
		return err
	}
	plat := &cfg.Spec.InferNexServiceSpec
	if linked {
		mergePlatformDefaultComponents(effective, plat)
	} else {
		mergeSpecFromTemplate(effective, *plat)
	}
	fillMissingTemplatesFromPlatformDefault(effective, plat)
	return nil
}

// mergePlatformDefaultComponents overlays platform InferNexServiceConfig.components onto effective.
// Used for InferNexService linked to LLMInferenceService (sourceRef) so platform chart defaults apply.
func mergePlatformDefaultComponents(dst *infernexv1alpha1.InferNexServiceSpec, src *infernexv1alpha1.InferNexServiceSpec) {
	if dst == nil || src == nil || src.Components == nil {
		return
	}
	if dst.Components == nil {
		dst.Components = src.Components.DeepCopy()
		return
	}
	mergeComponents(dst.Components, src.Components)
}

func needsPlatformTemplateFill(spec *infernexv1alpha1.InferNexServiceSpec) bool {
	if spec.IntelligentGatewayRouting != nil && spec.IntelligentGatewayRouting.Router != nil {
		r := spec.IntelligentGatewayRouting.Router
		if enabled(r.Enabled) && r.Template == nil {
			return true
		}
	}
	if spec.Components != nil {
		c := spec.Components
		if c.CacheIndexer != nil && enabled(c.CacheIndexer.Enabled) && c.CacheIndexer.Template == nil {
			return true
		}
		if c.Mooncake != nil && enabled(c.Mooncake.Enabled) {
			if c.Mooncake.Master != nil && enabled(c.Mooncake.Master.Enabled) && c.Mooncake.Master.Template == nil {
				return true
			}
			if c.Mooncake.MetadataServer != nil && enabled(c.Mooncake.MetadataServer.Enabled) && c.Mooncake.MetadataServer.Template == nil {
				return true
			}
		}
		if c.PDOrchestrator != nil {
			p := c.PDOrchestrator
			if p.ElasticScaler != nil && enabled(p.ElasticScaler.Enabled) && p.ElasticScaler.Template == nil {
				return true
			}
			if p.Tidal != nil && enabled(p.Tidal.Enabled) && p.Tidal.Template == nil {
				return true
			}
			if p.ResourceScalingGroup != nil && enabled(p.ResourceScalingGroup.Enabled) && p.ResourceScalingGroup.Template == nil {
				return true
			}
		}
		if c.EagleEye != nil {
			e := c.EagleEye
			if e.HardwareMonitor != nil && enabled(e.HardwareMonitor.Enabled) && e.HardwareMonitor.Template == nil {
				return true
			}
			if e.HardwareDiagnosis != nil && enabled(e.HardwareDiagnosis.Enabled) && e.HardwareDiagnosis.Template == nil {
				return true
			}
		}
	}
	if spec.Engine != nil {
		if spec.Engine.Aggregate != nil && spec.Engine.Aggregate.Template == nil {
			return true
		}
		if spec.Engine.PD != nil {
			if spec.Engine.PD.Prefill != nil && spec.Engine.PD.Prefill.Template == nil {
				return true
			}
			if spec.Engine.PD.Decode != nil && spec.Engine.PD.Decode.Template == nil {
				return true
			}
			if spec.Engine.PD.ProxyServer != nil && enabled(spec.Engine.PD.ProxyServer.Enabled) && spec.Engine.PD.ProxyServer.Template == nil {
				return true
			}
		}
	}
	return false
}

func fillMissingTemplatesFromPlatformDefault(
	dst *infernexv1alpha1.InferNexServiceSpec,
	src *infernexv1alpha1.InferNexServiceSpec,
) {
	if dst == nil || src == nil {
		return
	}
	if dst.IntelligentGatewayRouting != nil && dst.IntelligentGatewayRouting.Router != nil &&
		src.IntelligentGatewayRouting != nil && src.IntelligentGatewayRouting.Router != nil {
		fillComponentTemplateIfNeeded(dst.IntelligentGatewayRouting.Router, src.IntelligentGatewayRouting.Router)
	}
	if dst.Components != nil && src.Components != nil {
		d, s := dst.Components, src.Components
		if d.CacheIndexer != nil && s.CacheIndexer != nil {
			fillComponentTemplateIfNeeded(&d.CacheIndexer.ComponentSpec, &s.CacheIndexer.ComponentSpec)
		}
		fillMooncakeTemplates(d.Mooncake, s.Mooncake)
		fillPDOrchestratorTemplates(d.PDOrchestrator, s.PDOrchestrator)
		fillEagleEyeTemplates(d.EagleEye, s.EagleEye)
	}
	fillEngineTemplates(dst.Engine, src.Engine)
}

func fillComponentTemplateIfNeeded(dst, src *infernexv1alpha1.ComponentSpec) {
	if dst == nil || src == nil {
		return
	}
	if !enabled(dst.Enabled) {
		return
	}
	if dst.Template != nil {
		return
	}
	if src.Template != nil {
		dst.Template = src.Template.DeepCopy()
	}
}

func fillMooncakeTemplates(dst, src *infernexv1alpha1.MooncakeComponentSpec) {
	if dst == nil || src == nil || !enabled(dst.Enabled) {
		return
	}
	if dst.Master != nil && src.Master != nil {
		fillComponentTemplateIfNeeded(dst.Master, src.Master)
	}
	if dst.MetadataServer != nil && src.MetadataServer != nil {
		fillComponentTemplateIfNeeded(dst.MetadataServer, src.MetadataServer)
	}
}

func fillPDOrchestratorTemplates(dst, src *infernexv1alpha1.PDOrchestratorComponentSpec) {
	if dst == nil || src == nil {
		return
	}
	if dst.ElasticScaler != nil && src.ElasticScaler != nil {
		fillComponentTemplateIfNeeded(dst.ElasticScaler, src.ElasticScaler)
	}
	if dst.Tidal != nil && src.Tidal != nil {
		fillComponentTemplateIfNeeded(dst.Tidal, src.Tidal)
	}
	if dst.ResourceScalingGroup != nil && src.ResourceScalingGroup != nil {
		fillComponentTemplateIfNeeded(dst.ResourceScalingGroup, src.ResourceScalingGroup)
	}
}

func fillEagleEyeTemplates(dst, src *infernexv1alpha1.EagleEyeComponentSpec) {
	if dst == nil || src == nil {
		return
	}
	if dst.HardwareMonitor != nil && src.HardwareMonitor != nil {
		fillComponentTemplateIfNeeded(dst.HardwareMonitor, src.HardwareMonitor)
	}
	if dst.HardwareDiagnosis != nil && src.HardwareDiagnosis != nil {
		fillComponentTemplateIfNeeded(dst.HardwareDiagnosis, src.HardwareDiagnosis)
	}
}

func fillEngineTemplates(dst, src *infernexv1alpha1.InferenceEngineSpec) {
	if dst == nil || src == nil {
		return
	}
	if dst.Aggregate != nil && src.Aggregate != nil {
		fillWorkloadTemplate(dst.Aggregate, src.Aggregate)
	}
	if dst.PD != nil && src.PD != nil {
		if dst.PD.Prefill != nil && src.PD.Prefill != nil {
			fillWorkloadTemplate(dst.PD.Prefill, src.PD.Prefill)
		}
		if dst.PD.Decode != nil && src.PD.Decode != nil {
			fillWorkloadTemplate(dst.PD.Decode, src.PD.Decode)
		}
		if (dst.PD.Prefill != nil || dst.PD.Decode != nil) && dst.PD.ProxyServer == nil && src.PD.ProxyServer != nil {
			dst.PD.ProxyServer = src.PD.ProxyServer.DeepCopy()
		}
		if dst.PD.ProxyServer != nil && src.PD.ProxyServer != nil {
			fillComponentTemplateIfNeeded(dst.PD.ProxyServer, src.PD.ProxyServer)
		}
	}
}

func fillWorkloadTemplate(dst, src *infernexv1alpha1.InferenceEngineWorkloadSpec) {
	if dst == nil || src == nil {
		return
	}
	if dst.Template != nil {
		return
	}
	if src.Template != nil {
		dst.Template = src.Template.DeepCopy()
	}
}

// ensureDirectPDProxyServer requires proxy-server for direct InferNexService PD workloads so inference
// gateway schedulers (leader / PD group) always have a leader pod; fills from infernex-default-pd when missing.
func (r *InferNexServiceReconciler) ensureDirectPDProxyServer(
	ctx context.Context,
	infsvc *infernexv1alpha1.InferNexService,
	effective *infernexv1alpha1.InferNexServiceSpec,
) error {
	if infsvc.Spec.SourceRef != nil {
		return nil
	}
	if effective.Engine == nil || effective.Engine.PD == nil {
		return nil
	}
	pd := effective.Engine.PD
	if pd.Prefill == nil && pd.Decode == nil {
		return nil
	}
	if pd.ProxyServer == nil {
		cfg, err := r.getInferNexServiceConfig(ctx, defaultPDTemplateName)
		if err != nil {
			if apierrors.IsNotFound(err) {
				return fmt.Errorf(
					"direct PD requires spec.engine.pd.proxyServer or InferNexServiceConfig %q in template namespace",
					defaultPDTemplateName,
				)
			}
			return err
		}
		if cfg.Spec.InferNexServiceSpec.Engine == nil || cfg.Spec.InferNexServiceSpec.Engine.PD == nil ||
			cfg.Spec.InferNexServiceSpec.Engine.PD.ProxyServer == nil {
			return fmt.Errorf("InferNexServiceConfig %q has no engine.pd.proxyServer to use as default", defaultPDTemplateName)
		}
		effective.Engine.PD.ProxyServer = cfg.Spec.InferNexServiceSpec.Engine.PD.ProxyServer.DeepCopy()
	}
	pd.ProxyServer.Enabled = ptr.To(true)
	return nil
}
