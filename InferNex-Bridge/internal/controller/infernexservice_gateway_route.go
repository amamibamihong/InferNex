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

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	igwapiv1 "sigs.k8s.io/gateway-api-inference-extension/api/v1"
	gwapiv1 "sigs.k8s.io/gateway-api/apis/v1"

	infernexv1alpha1 "gitcode.com/openFuyao/InferNex/api/v1alpha1"
)

const (
	managedGatewaySuffix       = "infernex-gateway"
	managedHTTPRouteSuffix     = "infernex-route"
	managedInferencePoolSuffix = "inference-pool"
	defaultEndpointPickerName  = "inference-gateway"
	defaultEndpointPickerPort  = 9002
	defaultGatewayClassName    = "envoy"
	defaultGatewayListenerName = "http"
	defaultGatewayPort         = 80
)

func (r *InferNexServiceReconciler) reconcileGatewayRouting(
	ctx context.Context,
	owner *infernexv1alpha1.InferNexService,
	spec infernexv1alpha1.InferNexServiceSpec,
) error {
	// Linked LLMInferenceService mode keeps gateway objects managed by KServe.
	if owner.Spec.SourceRef != nil {
		return r.deleteManagedGatewayRouting(ctx, owner)
	}
	if spec.IntelligentGatewayRouting == nil {
		return r.deleteManagedGatewayRouting(ctx, owner)
	}
	igr := spec.IntelligentGatewayRouting
	if igr.Router == nil || !enabled(igr.Router.Enabled) {
		return r.deleteManagedGatewayRouting(ctx, owner)
	}
	parentRefs, err := r.reconcileGateway(ctx, owner, igr.Gateway)
	if err != nil {
		return err
	}
	poolName, err := r.reconcileInferencePool(ctx, owner, spec, igr.InferencePool)
	if err != nil {
		return err
	}
	if err := r.reconcileHTTPRoute(ctx, owner, igr.HTTPRoute, parentRefs, poolName); err != nil {
		return err
	}
	return nil
}

func (r *InferNexServiceReconciler) reconcileGateway(
	ctx context.Context,
	owner *infernexv1alpha1.InferNexService,
	cfg *infernexv1alpha1.GatewayRefSpec,
) ([]gwapiv1.ParentReference, error) {
	if cfg != nil && cfg.Ref != nil {
		if err := r.deleteManagedGateway(ctx, owner); err != nil {
			r.recordWarn(owner, "GatewayRefFailed", "failed to cleanup managed gateway before using ref %q: %v", cfg.Ref.Name, err)
			return nil, err
		}
		r.recordNormal(owner, "GatewayReferenced", "use gateway ref %s/%s", owner.Namespace, cfg.Ref.Name)
		return toHTTPRouteParentRef(owner.Namespace, *cfg.Ref), nil
	}
	spec := defaultGatewaySpec()
	if cfg != nil && cfg.Spec != nil {
		spec = cfg.Spec.DeepCopy()
	}
	name := fmt.Sprintf("%s-%s", owner.Name, managedGatewaySuffix)
	gw := &gwapiv1.Gateway{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: owner.Namespace}}
	op, err := controllerutil.CreateOrUpdate(ctx, r.Client, gw, func() error {
		gw.Labels = managedGatewayLabels(owner.Name)
		gw.Spec = *spec
		return controllerutil.SetControllerReference(owner, gw, r.Scheme)
	})
	if err != nil {
		r.recordWarn(owner, "GatewayReconcileFailed", "reconcile gateway %s/%s failed: %v", owner.Namespace, name, err)
		return nil, err
	}
	if op != controllerutil.OperationResultNone {
		r.recordNormal(owner, "GatewayReconciled", "gateway %s/%s %s", owner.Namespace, name, op)
	}
	return []gwapiv1.ParentReference{{
		Name:      gwapiv1.ObjectName(name),
		Namespace: ptr.To[gwapiv1.Namespace](gwapiv1.Namespace(owner.Namespace)),
		Group:     ptr.To[gwapiv1.Group](gwapiv1.Group(gwapiv1.GroupName)),
		Kind:      ptr.To[gwapiv1.Kind](gwapiv1.Kind("Gateway")),
	}}, nil
}

func (r *InferNexServiceReconciler) reconcileInferencePool(
	ctx context.Context,
	owner *infernexv1alpha1.InferNexService,
	spec infernexv1alpha1.InferNexServiceSpec,
	cfg *infernexv1alpha1.InferencePoolRefSpec,
) (string, error) {
	if cfg != nil && cfg.Ref != nil {
		if err := r.deleteManagedInferencePool(ctx, owner); err != nil {
			r.recordWarn(owner, "InferencePoolRefFailed", "failed to cleanup managed inferencepool before using ref %q: %v", cfg.Ref.Name, err)
			return "", err
		}
		r.recordNormal(owner, "InferencePoolReferenced", "use inferencepool ref %s/%s", owner.Namespace, cfg.Ref.Name)
		return cfg.Ref.Name, nil
	}
	name := fmt.Sprintf("%s-%s", owner.Name, managedInferencePoolSuffix)
	pool := &igwapiv1.InferencePool{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: owner.Namespace}}
	op, err := controllerutil.CreateOrUpdate(ctx, r.Client, pool, func() error {
		pool.Labels = managedGatewayLabels(owner.Name)
		pool.Spec = defaultInferencePoolSpec(owner, spec)
		if cfg != nil && cfg.Spec != nil {
			pool.Spec = *cfg.Spec.DeepCopy()
		}
		return controllerutil.SetControllerReference(owner, pool, r.Scheme)
	})
	if err != nil {
		r.recordWarn(owner, "InferencePoolReconcileFailed", "reconcile inferencepool %s/%s failed: %v", owner.Namespace, name, err)
		return "", err
	}
	if op != controllerutil.OperationResultNone {
		r.recordNormal(owner, "InferencePoolReconciled", "inferencepool %s/%s %s", owner.Namespace, name, op)
	}
	return name, nil
}

func (r *InferNexServiceReconciler) reconcileHTTPRoute(
	ctx context.Context,
	owner *infernexv1alpha1.InferNexService,
	cfg *infernexv1alpha1.HTTPRouteRefSpec,
	parentRefs []gwapiv1.ParentReference,
	poolName string,
) error {
	if cfg != nil && cfg.Ref != nil {
		r.recordNormal(owner, "HTTPRouteReferenced", "use httproute ref %s/%s", owner.Namespace, cfg.Ref.Name)
		return r.deleteManagedHTTPRoute(ctx, owner)
	}
	name := fmt.Sprintf("%s-%s", owner.Name, managedHTTPRouteSuffix)
	route := &gwapiv1.HTTPRoute{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: owner.Namespace}}
	op, err := controllerutil.CreateOrUpdate(ctx, r.Client, route, func() error {
		route.Labels = managedGatewayLabels(owner.Name)
		route.Spec = defaultHTTPRouteSpec(owner, parentRefs, poolName)
		if cfg != nil && cfg.Spec != nil {
			route.Spec = *cfg.Spec.DeepCopy()
			if len(route.Spec.ParentRefs) == 0 {
				route.Spec.ParentRefs = parentRefs
			}
		}
		return controllerutil.SetControllerReference(owner, route, r.Scheme)
	})
	if err != nil {
		r.recordWarn(owner, "HTTPRouteReconcileFailed", "reconcile httproute %s/%s failed: %v", owner.Namespace, name, err)
		return err
	}
	if op != controllerutil.OperationResultNone {
		r.recordNormal(owner, "HTTPRouteReconciled", "httproute %s/%s %s", owner.Namespace, name, op)
	}
	return err
}

func defaultGatewaySpec() *gwapiv1.GatewaySpec {
	return &gwapiv1.GatewaySpec{
		GatewayClassName: gwapiv1.ObjectName(defaultGatewayClassName),
		Listeners: []gwapiv1.Listener{{
			Name:     gwapiv1.SectionName(defaultGatewayListenerName),
			Port:     gwapiv1.PortNumber(defaultGatewayPort),
			Protocol: gwapiv1.HTTPProtocolType,
		}},
	}
}

func defaultInferencePoolSpec(owner *infernexv1alpha1.InferNexService, spec infernexv1alpha1.InferNexServiceSpec) igwapiv1.InferencePoolSpec {
	backendComponent := inferBackendComponent(spec)
	return igwapiv1.InferencePoolSpec{
		Selector: igwapiv1.LabelSelector{
			MatchLabels: map[igwapiv1.LabelKey]igwapiv1.LabelValue{
				"infernex.io/owner":     igwapiv1.LabelValue(owner.Name),
				"infernex.io/component": igwapiv1.LabelValue(backendComponent),
			},
		},
		TargetPorts: []igwapiv1.Port{{
			Number: igwapiv1.PortNumber(defaultWorkloadServicePort),
		}},
		EndpointPickerRef: igwapiv1.EndpointPickerRef{
			Name: igwapiv1.ObjectName(defaultEndpointPickerName),
			Port: &igwapiv1.Port{
				Number: igwapiv1.PortNumber(defaultEndpointPickerPort),
			},
		},
	}
}

func inferBackendComponent(spec infernexv1alpha1.InferNexServiceSpec) string {
	if spec.Engine != nil && spec.Engine.PD != nil {
		if spec.Engine.PD.Decode != nil {
			return "engine-pd-decode"
		}
		if spec.Engine.PD.Prefill != nil {
			return "engine-pd-prefill"
		}
	}
	return "engine-aggregate"
}

func defaultHTTPRouteSpec(
	owner *infernexv1alpha1.InferNexService,
	parentRefs []gwapiv1.ParentReference,
	poolName string,
) gwapiv1.HTTPRouteSpec {
	return gwapiv1.HTTPRouteSpec{
		CommonRouteSpec: gwapiv1.CommonRouteSpec{
			ParentRefs: parentRefs,
		},
		Rules: []gwapiv1.HTTPRouteRule{{
			BackendRefs: []gwapiv1.HTTPBackendRef{{
				BackendRef: gwapiv1.BackendRef{
					BackendObjectReference: gwapiv1.BackendObjectReference{
						Group:     ptr.To[gwapiv1.Group](gwapiv1.Group(igwapiv1.GroupName)),
						Kind:      ptr.To[gwapiv1.Kind](gwapiv1.Kind("InferencePool")),
						Name:      gwapiv1.ObjectName(poolName),
						Namespace: ptr.To[gwapiv1.Namespace](gwapiv1.Namespace(owner.Namespace)),
					},
				},
			}},
		}},
	}
}

func toHTTPRouteParentRef(defaultNS string, ref infernexv1alpha1.NamedRef) []gwapiv1.ParentReference {
	return []gwapiv1.ParentReference{{
		Name:      gwapiv1.ObjectName(ref.Name),
		Namespace: ptr.To[gwapiv1.Namespace](gwapiv1.Namespace(defaultNS)),
		Group:     ptr.To[gwapiv1.Group](gwapiv1.Group(gwapiv1.GroupName)),
		Kind:      ptr.To[gwapiv1.Kind](gwapiv1.Kind("Gateway")),
	}}
}

func managedGatewayLabels(ownerName string) map[string]string {
	return map[string]string{
		"infernex.io/owner":              ownerName,
		"infernex.io/managed-gw-routing": "true",
	}
}

func (r *InferNexServiceReconciler) deleteManagedGatewayRouting(
	ctx context.Context,
	owner *infernexv1alpha1.InferNexService,
) error {
	if err := r.deleteManagedHTTPRoute(ctx, owner); err != nil {
		return err
	}
	if err := r.deleteManagedInferencePool(ctx, owner); err != nil {
		return err
	}
	if err := r.deleteManagedGateway(ctx, owner); err != nil {
		return err
	}
	return nil
}

func (r *InferNexServiceReconciler) deleteManagedHTTPRoute(ctx context.Context, owner *infernexv1alpha1.InferNexService) error {
	name := fmt.Sprintf("%s-%s", owner.Name, managedHTTPRouteSuffix)
	obj := &gwapiv1.HTTPRoute{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: owner.Namespace}}
	if err := r.Delete(ctx, obj); err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	return nil
}

func (r *InferNexServiceReconciler) deleteManagedInferencePool(ctx context.Context, owner *infernexv1alpha1.InferNexService) error {
	name := fmt.Sprintf("%s-%s", owner.Name, managedInferencePoolSuffix)
	obj := &igwapiv1.InferencePool{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: owner.Namespace}}
	if err := r.Delete(ctx, obj); err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	return nil
}

func (r *InferNexServiceReconciler) deleteManagedGateway(ctx context.Context, owner *infernexv1alpha1.InferNexService) error {
	name := fmt.Sprintf("%s-%s", owner.Name, managedGatewaySuffix)
	obj := &gwapiv1.Gateway{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: owner.Namespace}}
	if err := r.Delete(ctx, obj); err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	return nil
}
