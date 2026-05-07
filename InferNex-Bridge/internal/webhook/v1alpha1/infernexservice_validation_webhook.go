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
	"strings"

	corev1 "k8s.io/api/core/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	infernexv1alpha1 "gitcode.com/openFuyao/InferNex/api/v1alpha1"
)

const llmInferenceServiceKind = "LLMInferenceService"

// +kubebuilder:webhook:path=/validate-infernex-infernex-io-v1alpha1-infernexservice,mutating=false,failurePolicy=fail,sideEffects=None,groups=infernex.infernex.io,resources=infernexservices,verbs=create;update,versions=v1alpha1,name=vinfernexservice-v1alpha1.kb.io,admissionReviewVersions=v1

func SetupInferNexServiceValidationWebhookWithManager(mgr ctrl.Manager) {
	dec := admission.NewDecoder(mgr.GetScheme())
	server := mgr.GetWebhookServer()
	server.Register("/validate-infernex-infernex-io-v1alpha1-infernexservice", &admission.Webhook{
		Handler: &inferNexServiceValidatingHandler{decoder: dec},
	})
}

type inferNexServiceValidatingHandler struct {
	decoder admission.Decoder
}

func (h *inferNexServiceValidatingHandler) Handle(_ context.Context, req admission.Request) admission.Response {
	insvc := &infernexv1alpha1.InferNexService{}
	if err := h.decoder.Decode(req, insvc); err != nil {
		return admission.Errored(400, err)
	}
	if isLLMISourceMode(insvc) {
		return admission.Allowed("sourceRef mode: skip infernexservice validation for LLMInferenceService-linked object")
	}
	if err := validateGatewayRefSpec(insvc); err != nil {
		return admission.Denied(err.Error())
	}
	if err := validateDirectInferNexService(insvc); err != nil {
		return admission.Denied(err.Error())
	}
	return admission.Allowed("validated direct infernexservice spec")
}

func isLLMISourceMode(insvc *infernexv1alpha1.InferNexService) bool {
	return insvc != nil &&
		insvc.Spec.SourceRef != nil &&
		strings.EqualFold(strings.TrimSpace(insvc.Spec.SourceRef.Kind), llmInferenceServiceKind)
}

func validateDirectInferNexService(insvc *infernexv1alpha1.InferNexService) error {
	if insvc.Spec.Engine == nil {
		return fmt.Errorf("spec.engine is required when sourceRef is not LLMInferenceService")
	}
	engine := insvc.Spec.Engine
	if engine.Aggregate == nil && engine.PD == nil {
		return fmt.Errorf("spec.engine.aggregate or spec.engine.pd must be provided")
	}
	if engine.Aggregate != nil {
		if err := validateWorkloadTemplate("spec.engine.aggregate", engine.Aggregate.Template); err != nil {
			return err
		}
	}
	if engine.PD != nil {
		if engine.PD.Prefill == nil && engine.PD.Decode == nil {
			return fmt.Errorf("spec.engine.pd.prefill or spec.engine.pd.decode must be provided")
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
	}
	if insvc.Spec.IntelligentGatewayRouting != nil &&
		insvc.Spec.IntelligentGatewayRouting.Router != nil &&
		isComponentEnabled(insvc.Spec.IntelligentGatewayRouting.Router.Enabled) {
		if err := validatePodTemplate("spec.intelligentGatewayRouting.router.template", insvc.Spec.IntelligentGatewayRouting.Router.Template); err != nil {
			return err
		}
	}
	return nil
}

func validateGatewayRefSpec(insvc *infernexv1alpha1.InferNexService) error {
	igr := insvc.Spec.IntelligentGatewayRouting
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
