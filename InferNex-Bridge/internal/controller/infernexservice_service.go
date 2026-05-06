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

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	infernexv1alpha1 "gitcode.com/openFuyao/InferNex/api/v1alpha1"
)

const (
	defaultComponentServicePort  = 8000
	cacheIndexerServicePort      = 28080
	managedServiceLabelKey       = "infernex.io/managed-service"
	managedServiceLabelValueTrue = "true"
)

func (r *InferNexServiceReconciler) reconcileComponentService(
	ctx context.Context,
	owner *infernexv1alpha1.InferNexService,
	component string,
	plan componentPlan,
) error {
	if plan.ServicePort <= 0 {
		return nil
	}
	sel := deploymentSelectorLabels(owner.Name, component, plan.AppKubernetesIOName)
	target := firstContainerTargetPort(component, plan.Template)
	for _, name := range componentServiceNames(owner.Name, component) {
		svc := &corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: owner.Namespace}}
		if _, err := controllerutil.CreateOrUpdate(ctx, r.Client, svc, func() error {
			svc.Labels = serviceManagerLabels(owner.Name, component)
			svc.Spec.Type = corev1.ServiceTypeClusterIP
			svc.Spec.Selector = sel
			svc.Spec.Ports = []corev1.ServicePort{{
				Name:       "http",
				Port:       plan.ServicePort,
				Protocol:   corev1.ProtocolTCP,
				TargetPort: target,
			}}
			return controllerutil.SetControllerReference(owner, svc, r.Scheme)
		}); err != nil {
			return err
		}
	}
	return nil
}

func (r *InferNexServiceReconciler) pruneComponentServices(
	ctx context.Context,
	owner *infernexv1alpha1.InferNexService,
	desired map[string]componentPlan,
) error {
	var list corev1.ServiceList
	if err := r.List(
		ctx,
		&list,
		client.InNamespace(owner.Namespace),
		client.MatchingLabels{"infernex.io/owner": owner.Name},
	); err != nil {
		return err
	}
	for i := range list.Items {
		s := &list.Items[i]
		if s.Labels[managedServiceLabelKey] != managedServiceLabelValueTrue {
			continue
		}
		component := s.Labels["infernex.io/component"]
		if component == "" {
			continue
		}
		plan, ok := desired[component]
		if ok && plan.ServicePort > 0 && shouldKeepComponentService(owner.Name, component, s.Name) {
			continue
		}
		if err := r.Delete(ctx, s); err != nil && !apierrors.IsNotFound(err) {
			return err
		}
	}
	return nil
}

func serviceManagerLabels(ownerName, component string) map[string]string {
	return map[string]string{
		"app.kubernetes.io/name":      "infernex-component",
		"infernex.io/owner":           ownerName,
		"infernex.io/component":       component,
		"infernex.io/managed-service": "true",
	}
}

func componentServiceNames(ownerName, component string) []string {
	switch component {
	case "mooncake-master":
		// Keep only the chart-compatible fixed Service name.
		return []string{"mooncake-master-service"}
	case "mooncake-metadata":
		// Keep only the chart-compatible fixed Service name.
		return []string{"redis-service"}
	default:
		return []string{fmt.Sprintf("%s-%s", ownerName, component)}
	}
}

func shouldKeepComponentService(ownerName, component, serviceName string) bool {
	for _, n := range componentServiceNames(ownerName, component) {
		if serviceName == n {
			return true
		}
	}
	return false
}

func firstContainerTargetPort(component string, tpl *corev1.PodTemplateSpec) intstr.IntOrString {
	defaultPort := defaultComponentServicePort
	if component == "cache-indexer" {
		defaultPort = cacheIndexerServicePort
	}
	if tpl == nil || len(tpl.Spec.Containers) == 0 {
		return intstr.FromInt(defaultPort)
	}
	ports := tpl.Spec.Containers[0].Ports
	if len(ports) == 0 {
		return intstr.FromInt(defaultPort)
	}
	p := ports[0]
	if p.Name != "" {
		return intstr.FromString(p.Name)
	}
	if p.ContainerPort > 0 {
		return intstr.FromInt(int(p.ContainerPort))
	}
	return intstr.FromInt(defaultPort)
}
