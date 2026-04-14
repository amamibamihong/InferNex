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
	"context"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	infernexv1alpha1 "gitcode.com/openFuyao/InferNex/api/v1alpha1"
)

const (
	proxyServiceAccountSuffix = "infernex-pd-proxy"
	proxyRoleSuffix           = "infernex-pd-proxy-pods"
	proxyRoleBindingSuffix    = "infernex-pd-proxy-binding"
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
	name := fmt.Sprintf("%s-%s", owner.Name, component)
	target := firstContainerTargetPort(plan.Template)
	svc := &corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: owner.Namespace}}
	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, svc, func() error {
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
	})
	return err
}

func (r *InferNexServiceReconciler) pruneComponentServices(ctx context.Context, owner *infernexv1alpha1.InferNexService, desired map[string]componentPlan) error {
	var list corev1.ServiceList
	if err := r.List(ctx, &list, client.InNamespace(owner.Namespace), client.MatchingLabels{"infernex.io/owner": owner.Name}); err != nil {
		return err
	}
	for i := range list.Items {
		s := &list.Items[i]
		if s.Labels["infernex.io/managed-service"] != "true" {
			continue
		}
		component := s.Labels["infernex.io/component"]
		if component == "" {
			continue
		}
		plan, ok := desired[component]
		if ok && plan.ServicePort > 0 {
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
		"app.kubernetes.io/name":       "infernex-component",
		"infernex.io/owner":            ownerName,
		"infernex.io/component":        component,
		"infernex.io/managed-service": "true",
	}
}

func firstContainerTargetPort(tpl *corev1.PodTemplateSpec) intstr.IntOrString {
	if tpl == nil || len(tpl.Spec.Containers) == 0 {
		return intstr.FromInt(8000)
	}
	ports := tpl.Spec.Containers[0].Ports
	if len(ports) == 0 {
		return intstr.FromInt(8000)
	}
	p := ports[0]
	if p.Name != "" {
		return intstr.FromString(p.Name)
	}
	if p.ContainerPort > 0 {
		return intstr.FromInt(int(p.ContainerPort))
	}
	return intstr.FromInt(8000)
}

// ensureProxyPodRBAC creates namespaced ServiceAccount, Role (pods get/list/watch), RoleBinding
// so an independent PD proxy can discover prefill/decode Pods via the API.
func (r *InferNexServiceReconciler) ensureProxyPodRBAC(ctx context.Context, owner *infernexv1alpha1.InferNexService) error {
	ns := owner.Namespace
	saName := proxySANamespacedName(owner.Name)
	roleName := fmt.Sprintf("%s-%s", owner.Name, proxyRoleSuffix)
	rbName := fmt.Sprintf("%s-%s", owner.Name, proxyRoleBindingSuffix)

	sa := &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Name: saName, Namespace: ns}}
	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, sa, func() error {
		if sa.Labels == nil {
			sa.Labels = map[string]string{}
		}
		sa.Labels["infernex.io/owner"] = owner.Name
		return controllerutil.SetControllerReference(owner, sa, r.Scheme)
	})
	if err != nil {
		return err
	}

	role := &rbacv1.Role{ObjectMeta: metav1.ObjectMeta{Name: roleName, Namespace: ns}}
	_, err = controllerutil.CreateOrUpdate(ctx, r.Client, role, func() error {
		if role.Labels == nil {
			role.Labels = map[string]string{}
		}
		role.Labels["infernex.io/owner"] = owner.Name
		role.Rules = []rbacv1.PolicyRule{
			{
				APIGroups: []string{""},
				Resources: []string{"pods"},
				Verbs:     []string{"get", "list", "watch"},
			},
			{
				APIGroups: []string{""},
				Resources: []string{"pods/status"},
				Verbs:     []string{"get"},
			},
		}
		return controllerutil.SetControllerReference(owner, role, r.Scheme)
	})
	if err != nil {
		return err
	}

	rb := &rbacv1.RoleBinding{ObjectMeta: metav1.ObjectMeta{Name: rbName, Namespace: ns}}
	_, err = controllerutil.CreateOrUpdate(ctx, r.Client, rb, func() error {
		if rb.Labels == nil {
			rb.Labels = map[string]string{}
		}
		rb.Labels["infernex.io/owner"] = owner.Name
		rb.RoleRef = rbacv1.RoleRef{
			APIGroup: rbacv1.GroupName,
			Kind:     "Role",
			Name:     roleName,
		}
		rb.Subjects = []rbacv1.Subject{{
			Kind:      rbacv1.ServiceAccountKind,
			Name:      saName,
			Namespace: ns,
		}}
		return controllerutil.SetControllerReference(owner, rb, r.Scheme)
	})
	return err
}

func proxySANamespacedName(infsvcName string) string {
	base := infsvcName
	if len(base) > 40 {
		base = base[:40]
	}
	return fmt.Sprintf("%s-%s", base, proxyServiceAccountSuffix)
}

// syncProxyRBACCleanup removes namespaced proxy RBAC when there is no proxy workload or when PD
// discovery targets another namespace (Role in InferNexService NS cannot list pods elsewhere).
func (r *InferNexServiceReconciler) syncProxyRBACCleanup(ctx context.Context, owner *infernexv1alpha1.InferNexService, desired map[string]componentPlan) error {
	var proxy *componentPlan
	for k := range desired {
		if !desired[k].IsProxyServer {
			continue
		}
		p := desired[k]
		proxy = &p
		break
	}
	if proxy != nil && proxy.ProxyPDWorkloadNS == owner.Namespace {
		return nil
	}
	return r.deleteProxyRBAC(ctx, owner)
}

func (r *InferNexServiceReconciler) deleteProxyRBAC(ctx context.Context, owner *infernexv1alpha1.InferNexService) error {
	ns := owner.Namespace
	saName := proxySANamespacedName(owner.Name)
	roleName := fmt.Sprintf("%s-%s", owner.Name, proxyRoleSuffix)
	rbName := fmt.Sprintf("%s-%s", owner.Name, proxyRoleBindingSuffix)
	for _, obj := range []client.Object{
		&rbacv1.RoleBinding{ObjectMeta: metav1.ObjectMeta{Name: rbName, Namespace: ns}},
		&rbacv1.Role{ObjectMeta: metav1.ObjectMeta{Name: roleName, Namespace: ns}},
		&corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Name: saName, Namespace: ns}},
	} {
		if err := r.Delete(ctx, obj); err != nil && !apierrors.IsNotFound(err) {
			return err
		}
	}
	return nil
}
