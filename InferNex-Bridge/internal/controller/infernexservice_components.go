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

package controller

import (
	"context"
	"fmt"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	infernexv1alpha1 "gitcode.com/openFuyao/InferNex/api/v1alpha1"
)

type componentPlan struct {
	Replicas    int32
	Template    *corev1.PodTemplateSpec
	ServicePort int32
	// Empty means default infernex-component; PD proxy uses llmisvc name for KServe label alignment.
	AppKubernetesIOName string

	CacheDiscovery *infernexv1alpha1.CacheIndexerServiceDiscovery

	IsProxyServer       bool
	ProxyPDWorkloadName string
	ProxyPDWorkloadNS   string
}

const (
	defaultWorkloadServicePort = 8000
)

func (r *InferNexServiceReconciler) buildDesiredComponents(
	ctx context.Context,
	infsvc *infernexv1alpha1.InferNexService,
	spec infernexv1alpha1.InferNexServiceSpec,
) (map[string]componentPlan, error) {
	out := map[string]componentPlan{}
	manageInferenceRuntime := infsvc.Spec.SourceRef == nil
	if manageInferenceRuntime && spec.Engine != nil {
		if spec.Engine.Aggregate != nil {
			plan, err := buildEngineWorkloadPlan("engine-aggregate", spec.Engine.Aggregate)
			if err != nil {
				return nil, err
			}
			out["engine-aggregate"] = plan
		}
		if spec.Engine.PD != nil {
			if spec.Engine.PD.Prefill != nil {
				plan, err := buildEngineWorkloadPlan("engine-pd-prefill", spec.Engine.PD.Prefill)
				if err != nil {
					return nil, err
				}
				out["engine-pd-prefill"] = plan
			}
			if spec.Engine.PD.Decode != nil {
				plan, err := buildEngineWorkloadPlan("engine-pd-decode", spec.Engine.PD.Decode)
				if err != nil {
					return nil, err
				}
				out["engine-pd-decode"] = plan
			}
		}
	}
	if manageInferenceRuntime &&
		spec.IntelligentGatewayRouting != nil &&
		spec.IntelligentGatewayRouting.Router != nil &&
		enabled(spec.IntelligentGatewayRouting.Router.Enabled) {
		router := spec.IntelligentGatewayRouting.Router
		tpl, err := buildComponentPodTemplate("router", router)
		if err != nil {
			return nil, err
		}
		routerPort := router.ServicePort
		if routerPort <= 0 {
			routerPort = defaultWorkloadServicePort
		}
		out["router"] = componentPlan{
			Replicas:    replicas(router.Replicas),
			Template:    tpl,
			ServicePort: routerPort,
		}
	}
	if spec.Components != nil {
		if c := spec.Components.CacheIndexer; c != nil && enabled(c.Enabled) {
			tpl, err := buildComponentPodTemplate("cache-indexer", &c.ComponentSpec)
			if err != nil {
				return nil, err
			}
			plan := componentPlan{
				Replicas:    replicas(c.Replicas),
				Template:    tpl,
				ServicePort: c.ServicePort,
			}
			if c.ServiceDiscovery != nil {
				d := c.ServiceDiscovery.DeepCopy()
				plan.CacheDiscovery = d
			}
			out["cache-indexer"] = plan
		}
		if c := spec.Components.Mooncake; c != nil && enabled(c.Enabled) {
			if c.Master != nil && enabled(c.Master.Enabled) {
				tpl, err := buildComponentPodTemplate("mooncake-master", c.Master)
				if err != nil {
					return nil, err
				}
				out["mooncake-master"] = componentPlan{
					Replicas:    replicas(c.Master.Replicas),
					Template:    tpl,
					ServicePort: c.Master.ServicePort,
				}
			}
			if c.MetadataServer != nil && enabled(c.MetadataServer.Enabled) {
				tpl, err := buildComponentPodTemplate("mooncake-metadata", c.MetadataServer)
				if err != nil {
					return nil, err
				}
				out["mooncake-metadata"] = componentPlan{
					Replicas:    replicas(c.MetadataServer.Replicas),
					Template:    tpl,
					ServicePort: c.MetadataServer.ServicePort,
				}
			}
		}
		if c := spec.Components.PDOrchestrator; c != nil {
			if c.ElasticScaler != nil && enabled(c.ElasticScaler.Enabled) {
				tpl, err := buildComponentPodTemplate("pd-orchestrator-elastic-scaler", c.ElasticScaler)
				if err != nil {
					return nil, err
				}
				out["pd-orchestrator-elastic-scaler"] = componentPlan{
					Replicas:    replicas(c.ElasticScaler.Replicas),
					Template:    tpl,
					ServicePort: c.ElasticScaler.ServicePort,
				}
			}
			if c.Tidal != nil && enabled(c.Tidal.Enabled) {
				tpl, err := buildComponentPodTemplate("pd-orchestrator-tidal", c.Tidal)
				if err != nil {
					return nil, err
				}
				out["pd-orchestrator-tidal"] = componentPlan{
					Replicas:    replicas(c.Tidal.Replicas),
					Template:    tpl,
					ServicePort: c.Tidal.ServicePort,
				}
			}
			if c.ResourceScalingGroup != nil && enabled(c.ResourceScalingGroup.Enabled) {
				tpl, err := buildComponentPodTemplate("pd-orchestrator-rsg", c.ResourceScalingGroup)
				if err != nil {
					return nil, err
				}
				out["pd-orchestrator-rsg"] = componentPlan{
					Replicas:    replicas(c.ResourceScalingGroup.Replicas),
					Template:    tpl,
					ServicePort: c.ResourceScalingGroup.ServicePort,
				}
			}
		}
		if c := spec.Components.EagleEye; c != nil {
			if c.HardwareMonitor != nil && enabled(c.HardwareMonitor.Enabled) {
				tpl, err := buildComponentPodTemplate("eagle-eye-hardware-monitor", c.HardwareMonitor)
				if err != nil {
					return nil, err
				}
				out["eagle-eye-hardware-monitor"] = componentPlan{
					Replicas:    replicas(c.HardwareMonitor.Replicas),
					Template:    tpl,
					ServicePort: c.HardwareMonitor.ServicePort,
				}
			}
			if c.HardwareDiagnosis != nil && enabled(c.HardwareDiagnosis.Enabled) {
				tpl, err := buildComponentPodTemplate("eagle-eye-hardware-diagnosis", c.HardwareDiagnosis)
				if err != nil {
					return nil, err
				}
				out["eagle-eye-hardware-diagnosis"] = componentPlan{
					Replicas:    replicas(c.HardwareDiagnosis.Replicas),
					Template:    tpl,
					ServicePort: c.HardwareDiagnosis.ServicePort,
				}
			}
		}
	}

	// Proxy-server is always reconciled by InferNex when enabled in effective spec, including
	// LLMInferenceService-linked mode (sourceRef): KServe owns prefill/decode workloads, but not proxy-server.
	launchProxy, err := r.shouldLaunchProxyServer(ctx, infsvc, spec)
	if err != nil {
		return nil, err
	}
	proxyEnabled := false
	if launchProxy && spec.Engine != nil && spec.Engine.PD != nil {
		ps := spec.Engine.PD.ProxyServer
		proxyEnabled = ps != nil && enabled(ps.Enabled)
	}
	if proxyEnabled {
		tpl, err := buildComponentPodTemplate("proxy-server", spec.Engine.PD.ProxyServer)
		if err != nil {
			return nil, err
		}
		wlName, wlNS := pdWorkloadIdentity(infsvc)
		svcPort := spec.Engine.PD.ProxyServer.ServicePort
		if svcPort <= 0 {
			svcPort = 8000
		}
		out["proxy-server"] = componentPlan{
			Replicas:            replicas(spec.Engine.PD.ProxyServer.Replicas),
			Template:            tpl,
			ServicePort:         svcPort,
			AppKubernetesIOName: wlName,
			IsProxyServer:       true,
			ProxyPDWorkloadName: wlName,
			ProxyPDWorkloadNS:   wlNS,
		}
	}

	return out, nil
}

func buildEngineWorkloadPlan(component string, w *infernexv1alpha1.InferenceEngineWorkloadSpec) (componentPlan, error) {
	if w == nil {
		return componentPlan{}, fmt.Errorf("component %q: workload is nil", component)
	}
	if w.Template == nil {
		return componentPlan{}, fmt.Errorf("component %q: spec.template is required", component)
	}
	tpl := w.Template.DeepCopy()
	if len(tpl.Spec.Containers) == 0 {
		return componentPlan{}, fmt.Errorf("component %q: spec.template.spec.containers must not be empty", component)
	}
	for i := range tpl.Spec.Containers {
		if strings.TrimSpace(tpl.Spec.Containers[i].Image) == "" {
			return componentPlan{}, fmt.Errorf("component %q: container %d must set image", component, i)
		}
		if strings.TrimSpace(tpl.Spec.Containers[i].Name) == "" {
			if len(tpl.Spec.Containers) == 1 {
				tpl.Spec.Containers[i].Name = component
			} else {
				tpl.Spec.Containers[i].Name = fmt.Sprintf("%s-%d", component, i)
			}
		}
	}
	return componentPlan{
		Replicas:    replicas(w.Replicas),
		Template:    tpl,
		ServicePort: firstContainerServicePort(tpl, defaultWorkloadServicePort),
	}, nil
}

func firstContainerServicePort(tpl *corev1.PodTemplateSpec, defaultPort int32) int32 {
	if tpl == nil || len(tpl.Spec.Containers) == 0 || len(tpl.Spec.Containers[0].Ports) == 0 {
		return defaultPort
	}
	if p := tpl.Spec.Containers[0].Ports[0].ContainerPort; p > 0 {
		return p
	}
	return defaultPort
}

// buildComponentPodTemplate validates and normalizes PodTemplateSpec from the component spec.
// Images must be set on template.spec.containers (same as Deployment).
func buildComponentPodTemplate(component string, c *infernexv1alpha1.ComponentSpec) (*corev1.PodTemplateSpec, error) {
	if c == nil {
		return nil, fmt.Errorf("component %q: spec is nil", component)
	}
	if c.Template == nil {
		return nil, fmt.Errorf("component %q: spec.template is required when the component is enabled", component)
	}
	t := c.Template.DeepCopy()
	if len(t.Spec.Containers) == 0 {
		return nil, fmt.Errorf("component %q: spec.template.spec.containers must not be empty", component)
	}
	for i := range t.Spec.Containers {
		if strings.TrimSpace(t.Spec.Containers[i].Image) == "" {
			return nil, fmt.Errorf("component %q: container %d must set image in spec.template.spec.containers", component, i)
		}
		if t.Spec.Containers[i].Name == "" {
			if len(t.Spec.Containers) == 1 {
				t.Spec.Containers[i].Name = component
			} else {
				t.Spec.Containers[i].Name = fmt.Sprintf("%s-%d", component, i)
			}
		}
	}
	return t, nil
}

func (r *InferNexServiceReconciler) shouldLaunchProxyServer(
	ctx context.Context,
	infsvc *infernexv1alpha1.InferNexService,
	spec infernexv1alpha1.InferNexServiceSpec,
) (bool, error) {
	if spec.Engine == nil || spec.Engine.PD == nil || spec.Engine.PD.ProxyServer == nil {
		return false, nil
	}
	if !enabled(spec.Engine.PD.ProxyServer.Enabled) {
		return false, nil
	}

	// Direct InferNexService mode: no sourceRef, respect its own PD config.
	if infsvc.Spec.SourceRef == nil {
		return true, nil
	}

	// LLMInferenceService-linked mode: PD is determined by llmisvc.spec.prefill presence.
	sourceNS := infsvc.Spec.SourceRef.Namespace
	if sourceNS == "" {
		sourceNS = infsvc.Namespace
	}
	llm := &unstructured.Unstructured{}
	llm.SetKind("LLMInferenceService")
	apiVersion := strings.TrimSpace(infsvc.Spec.SourceRef.APIVersion)
	if apiVersion == "" {
		apiVersion = "serving.kserve.io/v1alpha1"
	}
	llm.SetAPIVersion(apiVersion)
	if err := r.Get(ctx, types.NamespacedName{
		Namespace: sourceNS,
		Name:      infsvc.Spec.SourceRef.Name,
	}, llm); err != nil {
		if apierrors.IsNotFound(err) {
			return false, nil
		}
		return false, err
	}
	_, hasPrefill, err := unstructured.NestedFieldNoCopy(llm.Object, "spec", "prefill")
	if err != nil {
		return false, err
	}
	return hasPrefill, nil
}

func pdWorkloadIdentity(infsvc *infernexv1alpha1.InferNexService) (name, ns string) {
	if infsvc.Spec.SourceRef != nil {
		ns = strings.TrimSpace(infsvc.Spec.SourceRef.Namespace)
		if ns == "" {
			ns = infsvc.Namespace
		}
		return strings.TrimSpace(infsvc.Spec.SourceRef.Name), ns
	}
	return infsvc.Name, infsvc.Namespace
}

func enabled(v *bool) bool {
	return v == nil || *v
}

func replicas(v int32) int32 {
	if v > 0 {
		return v
	}
	return 1
}

func (r *InferNexServiceReconciler) reconcileComponentDeployment(
	ctx context.Context,
	owner *infernexv1alpha1.InferNexService,
	component string,
	plan componentPlan,
) error {
	if plan.IsProxyServer && plan.ProxyPDWorkloadNS == owner.Namespace {
		if err := r.ensureProxyPodRBAC(ctx, owner); err != nil {
			return err
		}
	}
	if err := r.ensureComponentControllerRBAC(ctx, owner, component); err != nil {
		return err
	}
	name := fmt.Sprintf("%s-%s", owner.Name, component)
	managerLabels := deploymentSelectorLabels(owner.Name, component, plan.AppKubernetesIOName)
	dep := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: owner.Namespace}}
	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, dep, func() error {
		dep.Labels = managerLabels
		dep.Spec.Replicas = &plan.Replicas
		dep.Spec.Selector = &metav1.LabelSelector{MatchLabels: managerLabels}

		tpl := plan.Template.DeepCopy()
		if tpl.Labels == nil {
			tpl.Labels = map[string]string{}
		}
		for k, v := range managerLabels {
			tpl.Labels[k] = v
		}
		if component == cacheIndexerComponent {
			workloadName, workloadNS := pdWorkloadIdentity(owner)
			mergeCacheIndexerDefaultDiscoveryEnv(tpl, workloadName, workloadNS)
		}
		if plan.CacheDiscovery != nil {
			mergeCacheIndexerDiscoveryEnv(tpl, plan.CacheDiscovery)
		}
		if plan.IsProxyServer {
			mergeProxyPDLabelsAndEnv(tpl, plan.ProxyPDWorkloadName, plan.ProxyPDWorkloadNS, 10)
			if strings.TrimSpace(tpl.Spec.ServiceAccountName) == "" && plan.ProxyPDWorkloadNS == owner.Namespace {
				tpl.Spec.ServiceAccountName = proxySANamespacedName(owner.Name)
			}
		}
		if !plan.IsProxyServer && strings.TrimSpace(tpl.Spec.ServiceAccountName) == "" {
			if saName := componentControllerSAName(component); saName != "" {
				tpl.Spec.ServiceAccountName = saName
			}
		}
		if componentNeedsWebhookCert(component) {
			secretName, certErr := r.ensureComponentWebhookCertSecret(ctx, owner, component)
			if certErr != nil {
				return certErr
			}
			ensureWebhookCertVolumeAndMount(tpl, secretName)
		}
		dep.Spec.Template = *tpl
		return controllerutil.SetControllerReference(owner, dep, r.Scheme)
	})
	return err
}

func deploymentSelectorLabels(ownerName, component, appKubernetesIONameOverride string) map[string]string {
	appName := strings.TrimSpace(appKubernetesIONameOverride)
	if appName == "" {
		appName = "infernex-component"
	}
	return map[string]string{
		"app.kubernetes.io/name": appName,
		"infernex.io/owner":      ownerName,
		"infernex.io/component":  component,
	}
}

func (r *InferNexServiceReconciler) pruneComponentDeployments(
	ctx context.Context,
	owner *infernexv1alpha1.InferNexService,
	desired map[string]componentPlan,
) error {
	var deps appsv1.DeploymentList
	if err := r.List(
		ctx,
		&deps,
		client.InNamespace(owner.Namespace),
		client.MatchingLabels{"infernex.io/owner": owner.Name},
	); err != nil {
		return err
	}
	for i := range deps.Items {
		d := &deps.Items[i]
		component := d.Labels["infernex.io/component"]
		if _, ok := desired[component]; ok {
			continue
		}
		if err := r.Delete(ctx, d); err != nil && !apierrors.IsNotFound(err) {
			return err
		}
	}
	return nil
}
