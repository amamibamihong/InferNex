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
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	infernexv1alpha1 "gitcode.com/openFuyao/InferNex/api/v1alpha1"
)

const (
	proxyServiceAccountSuffix = "infernex-pd-proxy"
	proxyRoleSuffix           = "infernex-pd-proxy-pods"
	proxyRoleBindingSuffix    = "infernex-pd-proxy-binding"
	maxProxySANameBaseLen     = 40
)

// ensureProxyPodRBAC creates namespaced ServiceAccount, Role (pods get/list/watch), RoleBinding
// so an independent PD proxy can discover prefill/decode Pods via the API.
func (r *InferNexServiceReconciler) ensureProxyPodRBAC(
	ctx context.Context,
	owner *infernexv1alpha1.InferNexService,
) error {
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
	if len(base) > maxProxySANameBaseLen {
		base = base[:maxProxySANameBaseLen]
	}
	return fmt.Sprintf("%s-%s", base, proxyServiceAccountSuffix)
}

// syncProxyRBACCleanup removes namespaced proxy RBAC when there is no proxy workload or when PD
// discovery targets another namespace (Role in InferNexService NS cannot list pods elsewhere).
func (r *InferNexServiceReconciler) syncProxyRBACCleanup(
	ctx context.Context,
	owner *infernexv1alpha1.InferNexService,
	desired map[string]componentPlan,
) error {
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

func (r *InferNexServiceReconciler) deleteProxyRBAC(
	ctx context.Context,
	owner *infernexv1alpha1.InferNexService,
) error {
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
