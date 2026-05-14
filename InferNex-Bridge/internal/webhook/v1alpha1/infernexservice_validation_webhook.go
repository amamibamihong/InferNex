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

package v1alpha1

import (
	"context"
	"fmt"
	"os"
	"strings"

	admissionv1 "k8s.io/api/admission/v1"
	corev1 "k8s.io/api/core/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	infernexv1alpha1 "gitcode.com/openFuyao/InferNex/api/v1alpha1"
	"gitcode.com/openFuyao/InferNex/internal/controller"
)

const llmInferenceServiceKind = "LLMInferenceService"

// +kubebuilder:webhook:path=/validate-infernex-infernex-io-v1alpha1-infernexservice,mutating=false,failurePolicy=fail,sideEffects=None,groups=infernex.infernex.io,resources=infernexservices,verbs=create;update,versions=v1alpha1,name=vinfernexservice-v1alpha1.kb.io,admissionReviewVersions=v1

func SetupInferNexServiceValidationWebhookWithManager(mgr ctrl.Manager) {
	dec := admission.NewDecoder(mgr.GetScheme())
	server := mgr.GetWebhookServer()
	tmplNS := infernexTemplateNamespaceForWebhook()
	server.Register("/validate-infernex-infernex-io-v1alpha1-infernexservice", &admission.Webhook{
		Handler: &inferNexServiceValidatingHandler{
			decoder:           dec,
			apiClient:         mgr.GetClient(),
			templateNamespace: tmplNS,
		},
	})
}

func infernexTemplateNamespaceForWebhook() string {
	// Keep in sync with cmd/main.go controllerTemplateNamespace().
	if ns := strings.TrimSpace(os.Getenv("INFERNEX_TEMPLATE_NAMESPACE")); ns != "" {
		return ns
	}
	return strings.TrimSpace(os.Getenv("POD_NAMESPACE"))
}

type inferNexServiceValidatingHandler struct {
	decoder           admission.Decoder
	apiClient         client.Client
	templateNamespace string
}

func (h *inferNexServiceValidatingHandler) Handle(ctx context.Context, req admission.Request) admission.Response {
	insvc := &infernexv1alpha1.InferNexService{}
	if err := h.decoder.Decode(req, insvc); err != nil {
		return admission.Errored(400, err)
	}
	if isLLMISourceMode(insvc) {
		return admission.Allowed("sourceRef mode: skip infernexservice validation for LLMInferenceService-linked object")
	}
	if err := validateRawRouterExplicitEnabledIfPresent(insvc); err != nil {
		return admission.Denied(err.Error())
	}
	if err := validateDirectInferNexServiceExplicitComponents(insvc); err != nil {
		return admission.Denied(err.Error())
	}
	// Updates that only drop the controller finalizer (or other metadata) still run through
	// validation. Merged-spec checks load InferNexServiceConfig from baseRefs; if templates were
	// deleted first, those lookups fail and the InferNexService stays Terminating forever.
	if !insvc.DeletionTimestamp.IsZero() {
		return admission.Allowed("terminating InferNexService: skip effective-spec merge validation")
	}
	if req.Operation == admissionv1.Update && len(req.OldObject.Raw) > 0 {
		old := &infernexv1alpha1.InferNexService{}
		if err := h.decoder.DecodeRaw(req.OldObject, old); err == nil && !old.DeletionTimestamp.IsZero() {
			return admission.Allowed("terminating InferNexService update: skip effective-spec merge validation")
		}
	}
	effective, _, err := controller.BuildEffectiveSpecForWebhook(ctx, h.apiClient, h.templateNamespace, insvc)
	if err != nil {
		return admission.Denied(fmt.Sprintf("effective spec (merge baseRefs / defaults): %v", err))
	}
	if err := validateGatewayRefSpec(effective.IntelligentGatewayRouting); err != nil {
		return admission.Denied(err.Error())
	}
	if err := validateMergedDirectInferNexService(effective); err != nil {
		return admission.Denied(err.Error())
	}
	return admission.Allowed("validated direct infernexservice spec")
}

func validateRawRouterExplicitEnabledIfPresent(insvc *infernexv1alpha1.InferNexService) error {
	if igr := insvc.Spec.IntelligentGatewayRouting; igr != nil && igr.Router != nil {
		return requireExplicitEnabled("spec.intelligentGatewayRouting.router", igr.Router.Enabled)
	}
	return nil
}

func isLLMISourceMode(insvc *infernexv1alpha1.InferNexService) bool {
	return insvc != nil &&
		insvc.Spec.SourceRef != nil &&
		strings.EqualFold(strings.TrimSpace(insvc.Spec.SourceRef.Kind), llmInferenceServiceKind)
}

// validateMergedDirectInferNexService validates engine and router on the reconcile-time effective spec
// (after baseRefs and platform template merge), so engine may come only from InferNexServiceConfig.
func validateMergedDirectInferNexService(effective infernexv1alpha1.InferNexServiceSpec) error {
	if effective.Engine == nil {
		return fmt.Errorf("merged spec must define spec.engine (set on InferNexService or supply it via baseRefs / InferNexServiceConfig)")
	}
	engine := effective.Engine
	if engine.Aggregate == nil && engine.PD == nil {
		return fmt.Errorf("merged spec.engine must set aggregate or pd")
	}
	if engine.Aggregate != nil {
		if err := validateWorkloadTemplate("spec.engine.aggregate", engine.Aggregate.Template); err != nil {
			return err
		}
	}
	if engine.PD != nil {
		if engine.PD.Prefill == nil && engine.PD.Decode == nil {
			return fmt.Errorf("merged spec.engine.pd.prefill or spec.engine.pd.decode must be provided")
		}
		if engine.PD.Prefill != nil {
			if err := validateWorkloadTemplate("spec.engine.pd.prefill", engine.PD.Prefill.Template); err != nil {
				return err
			}
		}
		if engine.PD.Decode != nil {
			if err := validateWorkloadTemplate("spec.engine.pd.decode", engine.PD.Decode.Template); err != nil {
				return err
			}
		}
		if engine.PD.Prefill != nil || engine.PD.Decode != nil {
			if engine.PD.ProxyServer == nil {
				return fmt.Errorf("merged spec.engine.pd.proxyServer is required when prefill or decode workloads are defined (controller enables it from platform defaults when missing)")
			}
			if err := validatePodTemplate("spec.engine.pd.proxyServer.template", engine.PD.ProxyServer.Template); err != nil {
				return err
			}
		}
	}
	if igr := effective.IntelligentGatewayRouting; igr != nil && igr.Router != nil {
		if err := requireExplicitEnabled("spec.intelligentGatewayRouting.router", igr.Router.Enabled); err != nil {
			return err
		}
		if isComponentEnabled(igr.Router.Enabled) {
			if err := validatePodTemplate("spec.intelligentGatewayRouting.router.template", igr.Router.Template); err != nil {
				return err
			}
		}
	}
	return nil
}

// validateDirectInferNexServiceExplicitComponents requires every declared optional component block
// to set enabled explicitly (true/false), so admission matches controller semantics (nil enabled
// would otherwise mean "on") and avoids accidental sidecars.
func validateDirectInferNexServiceExplicitComponents(insvc *infernexv1alpha1.InferNexService) error {
	c := insvc.Spec.Components
	if c == nil {
		return nil
	}
	if c.CacheIndexer != nil {
		if err := requireExplicitEnabled("spec.components.cacheIndexer", c.CacheIndexer.Enabled); err != nil {
			return err
		}
	}
	if c.Mooncake != nil {
		if err := requireExplicitEnabled("spec.components.mooncake", c.Mooncake.Enabled); err != nil {
			return err
		}
		if c.Mooncake.Master != nil {
			if err := requireExplicitEnabled("spec.components.mooncake.master", c.Mooncake.Master.Enabled); err != nil {
				return err
			}
		}
		if c.Mooncake.MetadataServer != nil {
			if err := requireExplicitEnabled("spec.components.mooncake.metadataServer", c.Mooncake.MetadataServer.Enabled); err != nil {
				return err
			}
		}
	}
	if p := c.PDOrchestrator; p != nil {
		if p.ElasticScaler != nil {
			if err := requireExplicitEnabled("spec.components.pdOrchestrator.elasticScaler", p.ElasticScaler.Enabled); err != nil {
				return err
			}
		}
		if p.Tidal != nil {
			if err := requireExplicitEnabled("spec.components.pdOrchestrator.tidal", p.Tidal.Enabled); err != nil {
				return err
			}
		}
		if p.ResourceScalingGroup != nil {
			if err := requireExplicitEnabled("spec.components.pdOrchestrator.resourceScalingGroup", p.ResourceScalingGroup.Enabled); err != nil {
				return err
			}
		}
	}
	if e := c.EagleEye; e != nil {
		if e.HardwareMonitor != nil {
			if err := requireExplicitEnabled("spec.components.eagleEye.hardwareMonitor", e.HardwareMonitor.Enabled); err != nil {
				return err
			}
		}
		if e.HardwareDiagnosis != nil {
			if err := requireExplicitEnabled("spec.components.eagleEye.hardwareDiagnosis", e.HardwareDiagnosis.Enabled); err != nil {
				return err
			}
		}
	}
	return nil
}

func requireExplicitEnabled(path string, enabled *bool) error {
	if enabled == nil {
		return fmt.Errorf("%s.enabled is required for direct InferNexService (set true or false explicitly)", path)
	}
	return nil
}

func validateGatewayRefSpec(igr *infernexv1alpha1.IntelligentGatewayRoutingSpec) error {
	if igr == nil {
		return nil
	}
	if igr.Router == nil || !isComponentEnabled(igr.Router.Enabled) {
		return nil
	}
	if err := validateHTTPRouteRefsAndSpecExclusivity("spec.intelligentGatewayRouting.httpRoute", igr.HTTPRoute); err != nil {
		return err
	}
	if err := validateGatewayRefsAndSpecExclusivity("spec.intelligentGatewayRouting.gateway", igr.Gateway); err != nil {
		return err
	}
	if err := validateInferencePoolRefsAndSpecExclusivity("spec.intelligentGatewayRouting.inferencePool", igr.InferencePool); err != nil {
		return err
	}
	return nil
}

func validateHTTPRouteRefsAndSpecExclusivity(path string, cfg *infernexv1alpha1.HTTPRouteRefSpec) error {
	if cfg == nil {
		return nil
	}
	if cfg.Ref != nil && cfg.Spec != nil {
		return fmt.Errorf("%s.ref and %s.spec are mutually exclusive", path, path)
	}
	return nil
}

func validateGatewayRefsAndSpecExclusivity(path string, cfg *infernexv1alpha1.GatewayRefSpec) error {
	if cfg == nil {
		return nil
	}
	if cfg.Ref != nil && cfg.Spec != nil {
		return fmt.Errorf("%s.ref and %s.spec are mutually exclusive", path, path)
	}
	return nil
}

func validateInferencePoolRefsAndSpecExclusivity(path string, cfg *infernexv1alpha1.InferencePoolRefSpec) error {
	if cfg == nil {
		return nil
	}
	if cfg.Ref != nil && cfg.Spec != nil {
		return fmt.Errorf("%s.ref and %s.spec are mutually exclusive", path, path)
	}
	return nil
}

func isComponentEnabled(enabled *bool) bool {
	return enabled == nil || *enabled
}

func validateWorkloadTemplate(path string, tpl *corev1.PodTemplateSpec) error {
	return validatePodTemplate(path+".template", tpl)
}

func validatePodTemplate(path string, tpl *corev1.PodTemplateSpec) error {
	if tpl == nil {
		return fmt.Errorf("%s is required", path)
	}
	if len(tpl.Spec.Containers) == 0 {
		return fmt.Errorf("%s.spec.containers must not be empty", path)
	}
	for i := range tpl.Spec.Containers {
		if strings.TrimSpace(tpl.Spec.Containers[i].Image) == "" {
			return fmt.Errorf("%s.spec.containers[%d].image is required", path, i)
		}
	}
	return nil
}
