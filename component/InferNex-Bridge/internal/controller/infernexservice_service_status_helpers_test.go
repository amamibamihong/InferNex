package controller

import (
	"context"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	igwapiv1 "sigs.k8s.io/gateway-api-inference-extension/api/v1"
	gwapiv1 "sigs.k8s.io/gateway-api/apis/v1"

	infernexv1alpha1 "gitcode.com/openFuyao/InferNex/api/v1alpha1"
)

func TestServiceHelpers(t *testing.T) {
	t.Parallel()
	owner := &infernexv1alpha1.InferNexService{
		ObjectMeta: metav1.ObjectMeta{Name: "demo", Namespace: "ns-a"},
	}
	linkedOwner := owner.DeepCopy()
	linkedOwner.Spec.SourceRef = &infernexv1alpha1.SourceRef{Kind: "LLMInferenceService", Name: "demo"}

	t.Run("serviceManagerLabels", func(t *testing.T) {
		labels := serviceManagerLabels("demo", "cache-indexer")
		if labels["infernex.io/managed-service"] != "true" {
			t.Fatalf("expected managed service label, got %v", labels)
		}
	})

	t.Run("componentServiceNames mooncake and pd", func(t *testing.T) {
		if got := componentServiceNames(owner, "mooncake-master"); len(got) != 1 || got[0] != "mooncake-master-service" {
			t.Fatalf("unexpected mooncake-master service names: %v", got)
		}
		if got := componentServiceNames(owner, "engine-pd-prefill"); len(got) != 1 || !strings.Contains(got[0], "-workload-svc") {
			t.Fatalf("unexpected pd service names: %v", got)
		}
		if got := componentServiceNames(linkedOwner, "engine-pd-prefill"); len(got) != 1 || strings.Contains(got[0], "-workload-svc") {
			t.Fatalf("linked owner should not use shared pd workload service: %v", got)
		}
	})

	t.Run("managedServiceComponentLabel", func(t *testing.T) {
		if got := managedServiceComponentLabel(owner, "engine-pd-decode"); got != pdWorkloadServiceComponent {
			t.Fatalf("expected pd-workload label, got %q", got)
		}
		if got := managedServiceComponentLabel(linkedOwner, "engine-pd-decode"); got == pdWorkloadServiceComponent {
			t.Fatalf("linked source should not map to shared pd-workload label")
		}
	})

	t.Run("shouldKeepManagedService", func(t *testing.T) {
		desired := map[string]componentPlan{
			"engine-pd-prefill": {ServicePort: 8000},
			"cache-indexer":     {ServicePort: 8080},
		}
		if !shouldKeepManagedService(owner, desired, pdWorkloadServiceComponent, pdWorkloadServiceName(owner.Name)) {
			t.Fatal("expected shared pd workload service kept")
		}
		if shouldKeepManagedService(owner, desired, "cache-indexer", "unknown-service") {
			t.Fatal("unexpected keep for unmatched service name")
		}
	})

	t.Run("target port and service ports", func(t *testing.T) {
		tpl := &corev1.PodTemplateSpec{
			Spec: corev1.PodSpec{
				Containers: []corev1.Container{{
					Name: "main",
					Ports: []corev1.ContainerPort{
						{Name: "grpc", ContainerPort: 9002},
						{Name: "grpc-health", ContainerPort: 9003},
					},
				}},
			},
		}
		if p := firstContainerTargetPort("cache-indexer", nil); p.IntVal != cacheIndexerServicePort {
			t.Fatalf("cache indexer default target port mismatch: %v", p)
		}
		if p := namedContainerTargetPort(tpl, "grpc", intstr.FromInt(80)); p.Type != intstr.String || p.StrVal != "grpc" {
			t.Fatalf("expected named target port grpc, got %v", p)
		}
		if hp, ok := namedContainerPort(tpl, "grpc-health"); !ok || hp != 9003 {
			t.Fatalf("expected grpc-health=9003, got %d %v", hp, ok)
		}
		ports := componentServicePorts(hermesRouterComponent, componentPlan{ServicePort: 9002, Template: tpl}, intstr.FromInt(9002))
		if len(ports) != 2 {
			t.Fatalf("expected grpc + grpc-health ports, got %v", ports)
		}
	})
}

func TestRolloutAndStatusHelpers(t *testing.T) {
	t.Parallel()
	t.Run("deploymentRolloutReady", func(t *testing.T) {
		d := &appsv1.Deployment{
			ObjectMeta: metav1.ObjectMeta{Generation: 2},
			Spec:       appsv1.DeploymentSpec{Replicas: ptr.To(int32(2))},
			Status: appsv1.DeploymentStatus{
				ObservedGeneration: 2,
				AvailableReplicas:  2,
				UpdatedReplicas:    2,
				Replicas:           2,
			},
		}
		ok, msg := deploymentRolloutReady(d)
		if !ok || msg != "" {
			t.Fatalf("expected ready deployment, got ok=%v msg=%q", ok, msg)
		}
		d.Status.AvailableReplicas = 1
		ok, msg = deploymentRolloutReady(d)
		if ok || !strings.Contains(msg, "available replicas") {
			t.Fatalf("expected not ready available replicas, got ok=%v msg=%q", ok, msg)
		}
	})

	t.Run("daemonSetRolloutReady", func(t *testing.T) {
		ds := &appsv1.DaemonSet{
			ObjectMeta: metav1.ObjectMeta{Generation: 1},
			Status: appsv1.DaemonSetStatus{
				ObservedGeneration:     1,
				DesiredNumberScheduled: 3,
				NumberReady:            3,
				UpdatedNumberScheduled: 3,
			},
		}
		ok, msg := daemonSetRolloutReady(ds)
		if !ok || msg != "" {
			t.Fatalf("expected ready daemonset, got ok=%v msg=%q", ok, msg)
		}
		ds.Status.NumberReady = 2
		ok, msg = daemonSetRolloutReady(ds)
		if ok || !strings.Contains(msg, "ready pods") {
			t.Fatalf("expected not ready daemonset, got ok=%v msg=%q", ok, msg)
		}
	})

	t.Run("summary helpers", func(t *testing.T) {
		desired := map[string]componentPlan{"cache-indexer": {}, "proxy-server": {}}
		if !containsAnyKey(desired, "cache-indexer") {
			t.Fatal("containsAnyKey should match existing key")
		}
		comp := &infernexv1alpha1.InferNexComponentStatuses{
			CacheIndexer: &infernexv1alpha1.ComponentStatus{Ready: false, Message: "cache down"},
		}
		if !hasAnyComponentStatus(comp) {
			t.Fatal("hasAnyComponentStatus should be true")
		}
		msg := statusSummaryFromComponents(comp, false, 1)
		if !strings.Contains(msg, "cacheIndexer: cache down") {
			t.Fatalf("unexpected summary: %q", msg)
		}
	})

	t.Run("gateway and route accepted helpers", func(t *testing.T) {
		gw := &gwapiv1.Gateway{
			ObjectMeta: metav1.ObjectMeta{Name: "gw", Namespace: "ns-a"},
			Status: gwapiv1.GatewayStatus{
				Conditions: []metav1.Condition{
					{Type: "Accepted", Status: metav1.ConditionTrue},
					{Type: "Programmed", Status: metav1.ConditionTrue},
				},
			},
		}
		ok, msg := gatewayProgrammed(gw)
		if !ok || msg != "" {
			t.Fatalf("expected gateway programmed, got ok=%v msg=%q", ok, msg)
		}
		route := &gwapiv1.HTTPRoute{
			ObjectMeta: metav1.ObjectMeta{Name: "route", Namespace: "ns-a"},
			Status: gwapiv1.HTTPRouteStatus{
				RouteStatus: gwapiv1.RouteStatus{
					Parents: []gwapiv1.RouteParentStatus{{
						ParentRef: gwapiv1.ParentReference{Name: "gw"},
						Conditions: []metav1.Condition{
							{Type: "Accepted", Status: metav1.ConditionTrue},
							{Type: "ResolvedRefs", Status: metav1.ConditionTrue},
						},
					}},
				},
			},
		}
		ok, msg = httpRouteAcceptedByGateway(route, "gw")
		if !ok || msg != "" {
			t.Fatalf("expected httproute accepted, got ok=%v msg=%q", ok, msg)
		}
	})
}

func TestInferencePoolReady_FallbackByMatchLabels(t *testing.T) {
	t.Parallel()
	s := gatewayTestScheme(t)
	pool := &igwapiv1.InferencePool{
		ObjectMeta: metav1.ObjectMeta{Name: "pool", Namespace: "ns-a"},
		Spec: igwapiv1.InferencePoolSpec{
			Selector: igwapiv1.LabelSelector{
				MatchLabels: map[igwapiv1.LabelKey]igwapiv1.LabelValue{
					"app": "demo",
				},
			},
		},
	}
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "p1", Namespace: "ns-a", Labels: map[string]string{"app": "demo"}},
	}
	cl := fake.NewClientBuilder().WithScheme(s).WithObjects(pool, pod).Build()
	r := &InferNexServiceReconciler{Client: cl, Scheme: s}

	ok, msg, reason := r.inferencePoolReady(context.Background(), pool, "gw")
	if !ok || msg != "" || reason != "" {
		t.Fatalf("expected pool ready via match labels fallback, got ok=%v msg=%q reason=%q", ok, msg, reason)
	}
}

func TestStatusForWorkloadKeys_DeploymentAndDaemonSet(t *testing.T) {
	t.Parallel()
	s := gatewayTestScheme(t)
	replicas := int32(1)
	owner := "demo"
	dep := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: owner + "-proxy-server", Namespace: "ns-a"},
		Spec:       appsv1.DeploymentSpec{Replicas: &replicas},
		Status: appsv1.DeploymentStatus{
			ObservedGeneration: 1,
			AvailableReplicas:  1,
			UpdatedReplicas:    1,
			Replicas:           1,
		},
	}
	ds := &appsv1.DaemonSet{
		ObjectMeta: metav1.ObjectMeta{Name: owner + "-cache-indexer", Namespace: "ns-a"},
		Spec:       appsv1.DaemonSetSpec{},
		Status: appsv1.DaemonSetStatus{
			ObservedGeneration:     1,
			DesiredNumberScheduled: 1,
			NumberReady:            1,
			UpdatedNumberScheduled: 1,
		},
	}
	cl := fake.NewClientBuilder().WithScheme(s).WithObjects(dep, ds).Build()
	r := &InferNexServiceReconciler{Client: cl, Scheme: s}
	desired := map[string]componentPlan{
		"proxy-server":  {ServicePort: 8000},
		"cache-indexer": {ServicePort: 8080, WorkloadKind: workloadKindDaemonSet},
	}
	st, err := r.statusForWorkloadKeys(context.Background(), "ns-a", owner, []string{"proxy-server", "cache-indexer"}, desired)
	if err != nil {
		t.Fatalf("statusForWorkloadKeys error: %v", err)
	}
	if st == nil || !st.Ready {
		t.Fatalf("expected ready status, got %#v", st)
	}
}

func TestBuildBackendAndComponentConditions(t *testing.T) {
	t.Parallel()
	insvc := &infernexv1alpha1.InferNexService{
		ObjectMeta: metav1.ObjectMeta{Name: "demo", Namespace: "ns-a", Generation: 2},
	}
	cond := buildBackendReadyCondition(insvc, map[string]componentPlan{})
	if cond.Status != metav1.ConditionFalse || cond.Reason != "BackendNotConfigured" {
		t.Fatalf("expected backend not configured, got %#v", cond)
	}
	insvc.Spec.SourceRef = &infernexv1alpha1.SourceRef{Name: "llm", Kind: "LLMInferenceService"}
	cond = buildBackendReadyCondition(insvc, map[string]componentPlan{})
	if cond.Status != metav1.ConditionTrue || cond.Reason != "SourceRefManagedByLLMInferenceService" {
		t.Fatalf("expected sourceRef backend ready, got %#v", cond)
	}

	comp := &infernexv1alpha1.InferNexComponentStatuses{
		ProxyServer: &infernexv1alpha1.ComponentStatus{Ready: false, Message: "starting"},
	}
	readyCond := buildComponentsReadyCondition(insvc, comp, false, 1)
	if readyCond.Status != metav1.ConditionFalse || readyCond.Reason != "ComponentsNotReady" {
		t.Fatalf("expected components not ready condition, got %#v", readyCond)
	}

	keys := keysPresentInDesired(map[string]componentPlan{"a": {}, "b": {}}, []string{"a", "x"})
	if len(keys) != 1 || keys[0] != "a" {
		t.Fatalf("unexpected keysPresentInDesired result: %v", keys)
	}

	specCond := buildSpecValidatedCondition(insvc)
	if specCond.Type != "SpecValidated" || specCond.Status != metav1.ConditionTrue {
		t.Fatalf("unexpected spec validated condition: %#v", specCond)
	}
}

func TestReconcileAndPruneComponentServices(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := gatewayTestScheme(t)
	owner := &infernexv1alpha1.InferNexService{
		ObjectMeta: metav1.ObjectMeta{Name: "demo", Namespace: "ns-a"},
	}
	tpl := &corev1.PodTemplateSpec{
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{{Ports: []corev1.ContainerPort{{Name: "grpc", ContainerPort: 8000}}}},
		},
	}
	cl := fake.NewClientBuilder().WithScheme(s).WithObjects(owner).Build()
	r := &InferNexServiceReconciler{Client: cl, Scheme: s}

	err := r.reconcileComponentService(ctx, owner, hermesRouterComponent, componentPlan{
		ServicePort: 9002,
		Template:    tpl,
	})
	if err != nil {
		t.Fatalf("reconcileComponentService error: %v", err)
	}
	svc := &corev1.Service{}
	if err := cl.Get(ctx, types.NamespacedName{Namespace: owner.Namespace, Name: owner.Name + "-" + hermesRouterComponent}, svc); err != nil {
		t.Fatalf("expected service created: %v", err)
	}
	if len(svc.Spec.Ports) == 0 || svc.Spec.Ports[0].Port != 9002 {
		t.Fatalf("unexpected service ports: %#v", svc.Spec.Ports)
	}

	// keep desired service
	if err := r.pruneComponentServices(ctx, owner, map[string]componentPlan{
		hermesRouterComponent: {ServicePort: 9002},
	}); err != nil {
		t.Fatalf("pruneComponentServices keep error: %v", err)
	}
	if err := cl.Get(ctx, types.NamespacedName{Namespace: owner.Namespace, Name: owner.Name + "-" + hermesRouterComponent}, &corev1.Service{}); err != nil {
		t.Fatalf("service should still exist: %v", err)
	}

	// prune when no longer desired
	if err := r.pruneComponentServices(ctx, owner, map[string]componentPlan{}); err != nil {
		t.Fatalf("pruneComponentServices delete error: %v", err)
	}
	err = cl.Get(ctx, types.NamespacedName{Namespace: owner.Namespace, Name: owner.Name + "-" + hermesRouterComponent}, &corev1.Service{})
	if !apierrors.IsNotFound(err) {
		t.Fatalf("expected service deleted, got err=%v", err)
	}
}

func TestBuildGatewayRoutingReadyCondition(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := gatewayTestScheme(t)
	insvc := &infernexv1alpha1.InferNexService{
		ObjectMeta: metav1.ObjectMeta{Name: "demo", Namespace: "ns-a", Generation: 3},
	}

	t.Run("sourceRef short-circuit", func(t *testing.T) {
		cl := fake.NewClientBuilder().WithScheme(s).Build()
		r := &InferNexServiceReconciler{Client: cl, Scheme: s}
		linked := insvc.DeepCopy()
		linked.Spec.SourceRef = &infernexv1alpha1.SourceRef{Kind: "LLMInferenceService", Name: "llm"}
		cond, err := r.buildGatewayRoutingReadyCondition(ctx, linked, infernexv1alpha1.InferNexServiceSpec{})
		if err != nil {
			t.Fatalf("buildGatewayRoutingReadyCondition error: %v", err)
		}
		if cond.Reason != "SourceRefManagedByLLMInferenceService" || cond.Status != metav1.ConditionTrue {
			t.Fatalf("unexpected condition for sourceRef mode: %#v", cond)
		}
	})

	t.Run("router disabled", func(t *testing.T) {
		cl := fake.NewClientBuilder().WithScheme(s).Build()
		r := &InferNexServiceReconciler{Client: cl, Scheme: s}
		enabledFalse := false
		spec := infernexv1alpha1.InferNexServiceSpec{
			IntelligentGatewayRouting: &infernexv1alpha1.IntelligentGatewayRoutingSpec{
				Router: &infernexv1alpha1.ComponentSpec{Enabled: &enabledFalse},
			},
		}
		cond, err := r.buildGatewayRoutingReadyCondition(ctx, insvc, spec)
		if err != nil {
			t.Fatalf("buildGatewayRoutingReadyCondition error: %v", err)
		}
		if cond.Reason != "RouterDisabled" || cond.Status != metav1.ConditionTrue {
			t.Fatalf("unexpected router disabled condition: %#v", cond)
		}
	})

	t.Run("gateway not found", func(t *testing.T) {
		cl := fake.NewClientBuilder().WithScheme(s).Build()
		r := &InferNexServiceReconciler{Client: cl, Scheme: s}
		enabledTrue := true
		spec := infernexv1alpha1.InferNexServiceSpec{
			IntelligentGatewayRouting: &infernexv1alpha1.IntelligentGatewayRoutingSpec{
				Router:  &infernexv1alpha1.ComponentSpec{Enabled: &enabledTrue},
				Gateway: &infernexv1alpha1.GatewayRefSpec{Ref: &infernexv1alpha1.NamedRef{Name: "gw"}},
			},
		}
		cond, err := r.buildGatewayRoutingReadyCondition(ctx, insvc, spec)
		if err != nil {
			t.Fatalf("buildGatewayRoutingReadyCondition error: %v", err)
		}
		if cond.Reason != "GatewayNotFound" || cond.Status != metav1.ConditionFalse {
			t.Fatalf("unexpected gateway not found condition: %#v", cond)
		}
	})

	t.Run("gateway route and pool ready", func(t *testing.T) {
		enabledTrue := true
		spec := infernexv1alpha1.InferNexServiceSpec{
			IntelligentGatewayRouting: &infernexv1alpha1.IntelligentGatewayRoutingSpec{
				Router:        &infernexv1alpha1.ComponentSpec{Enabled: &enabledTrue},
				Gateway:       &infernexv1alpha1.GatewayRefSpec{Ref: &infernexv1alpha1.NamedRef{Name: "gw"}},
				HTTPRoute:     &infernexv1alpha1.HTTPRouteRefSpec{Ref: &infernexv1alpha1.NamedRef{Name: "route"}},
				InferencePool: &infernexv1alpha1.InferencePoolRefSpec{Ref: &infernexv1alpha1.NamedRef{Name: "pool"}},
			},
		}
		gw := &gwapiv1.Gateway{
			ObjectMeta: metav1.ObjectMeta{Name: "gw", Namespace: "ns-a"},
			Status: gwapiv1.GatewayStatus{Conditions: []metav1.Condition{
				{Type: "Accepted", Status: metav1.ConditionTrue},
				{Type: "Programmed", Status: metav1.ConditionTrue},
			}},
		}
		route := &gwapiv1.HTTPRoute{
			ObjectMeta: metav1.ObjectMeta{Name: "route", Namespace: "ns-a"},
			Status: gwapiv1.HTTPRouteStatus{
				RouteStatus: gwapiv1.RouteStatus{
					Parents: []gwapiv1.RouteParentStatus{{
						ParentRef: gwapiv1.ParentReference{Name: "gw"},
						Conditions: []metav1.Condition{
							{Type: "Accepted", Status: metav1.ConditionTrue},
							{Type: "ResolvedRefs", Status: metav1.ConditionTrue},
						},
					}},
				},
			},
		}
		pool := &igwapiv1.InferencePool{
			ObjectMeta: metav1.ObjectMeta{Name: "pool", Namespace: "ns-a"},
			Status: igwapiv1.InferencePoolStatus{
				Parents: []igwapiv1.ParentStatus{{
					ParentRef: igwapiv1.ParentReference{Name: "gw"},
					Conditions: []metav1.Condition{
						{Type: "Accepted", Status: metav1.ConditionTrue},
						{Type: "ResolvedRefs", Status: metav1.ConditionTrue},
					},
				}},
			},
		}
		cl := fake.NewClientBuilder().WithScheme(s).WithObjects(gw, route, pool).Build()
		r := &InferNexServiceReconciler{Client: cl, Scheme: s}
		cond, err := r.buildGatewayRoutingReadyCondition(ctx, insvc, spec)
		if err != nil {
			t.Fatalf("buildGatewayRoutingReadyCondition error: %v", err)
		}
		if cond.Status != metav1.ConditionTrue || cond.Reason != "GatewayRoutingReady" || !strings.Contains(cond.Message, "gateway routing linked") {
			t.Fatalf("unexpected ready condition: %#v", cond)
		}
	})

	t.Run("gateway not programmed", func(t *testing.T) {
		enabledTrue := true
		spec := infernexv1alpha1.InferNexServiceSpec{
			IntelligentGatewayRouting: &infernexv1alpha1.IntelligentGatewayRoutingSpec{
				Router:  &infernexv1alpha1.ComponentSpec{Enabled: &enabledTrue},
				Gateway: &infernexv1alpha1.GatewayRefSpec{Ref: &infernexv1alpha1.NamedRef{Name: "gw"}},
			},
		}
		gw := &gwapiv1.Gateway{
			ObjectMeta: metav1.ObjectMeta{Name: "gw", Namespace: "ns-a"},
			Status: gwapiv1.GatewayStatus{Conditions: []metav1.Condition{
				{Type: "Accepted", Status: metav1.ConditionTrue},
				{Type: "Programmed", Status: metav1.ConditionFalse, Message: "waiting for controller"},
			}},
		}
		cl := fake.NewClientBuilder().WithScheme(s).WithObjects(gw).Build()
		r := &InferNexServiceReconciler{Client: cl, Scheme: s}
		cond, err := r.buildGatewayRoutingReadyCondition(ctx, insvc, spec)
		if err != nil {
			t.Fatalf("buildGatewayRoutingReadyCondition error: %v", err)
		}
		if cond.Reason != "GatewayNotProgrammed" || cond.Status != metav1.ConditionFalse {
			t.Fatalf("unexpected gateway not programmed condition: %#v", cond)
		}
	})

	t.Run("httproute not found", func(t *testing.T) {
		enabledTrue := true
		spec := infernexv1alpha1.InferNexServiceSpec{
			IntelligentGatewayRouting: &infernexv1alpha1.IntelligentGatewayRoutingSpec{
				Router:    &infernexv1alpha1.ComponentSpec{Enabled: &enabledTrue},
				Gateway:   &infernexv1alpha1.GatewayRefSpec{Ref: &infernexv1alpha1.NamedRef{Name: "gw"}},
				HTTPRoute: &infernexv1alpha1.HTTPRouteRefSpec{Ref: &infernexv1alpha1.NamedRef{Name: "missing-route"}},
			},
		}
		gw := &gwapiv1.Gateway{
			ObjectMeta: metav1.ObjectMeta{Name: "gw", Namespace: "ns-a"},
			Status: gwapiv1.GatewayStatus{Conditions: []metav1.Condition{
				{Type: "Accepted", Status: metav1.ConditionTrue},
				{Type: "Programmed", Status: metav1.ConditionTrue},
			}},
		}
		cl := fake.NewClientBuilder().WithScheme(s).WithObjects(gw).Build()
		r := &InferNexServiceReconciler{Client: cl, Scheme: s}
		cond, err := r.buildGatewayRoutingReadyCondition(ctx, insvc, spec)
		if err != nil {
			t.Fatalf("buildGatewayRoutingReadyCondition error: %v", err)
		}
		if cond.Reason != "HTTPRouteNotFound" || cond.Status != metav1.ConditionFalse {
			t.Fatalf("unexpected httproute not found condition: %#v", cond)
		}
	})

	t.Run("httproute not accepted", func(t *testing.T) {
		enabledTrue := true
		spec := infernexv1alpha1.InferNexServiceSpec{
			IntelligentGatewayRouting: &infernexv1alpha1.IntelligentGatewayRoutingSpec{
				Router:    &infernexv1alpha1.ComponentSpec{Enabled: &enabledTrue},
				Gateway:   &infernexv1alpha1.GatewayRefSpec{Ref: &infernexv1alpha1.NamedRef{Name: "gw"}},
				HTTPRoute: &infernexv1alpha1.HTTPRouteRefSpec{Ref: &infernexv1alpha1.NamedRef{Name: "route"}},
			},
		}
		gw := &gwapiv1.Gateway{
			ObjectMeta: metav1.ObjectMeta{Name: "gw", Namespace: "ns-a"},
			Status: gwapiv1.GatewayStatus{Conditions: []metav1.Condition{
				{Type: "Accepted", Status: metav1.ConditionTrue},
				{Type: "Programmed", Status: metav1.ConditionTrue},
			}},
		}
		route := &gwapiv1.HTTPRoute{
			ObjectMeta: metav1.ObjectMeta{Name: "route", Namespace: "ns-a"},
			Status: gwapiv1.HTTPRouteStatus{
				RouteStatus: gwapiv1.RouteStatus{
					Parents: []gwapiv1.RouteParentStatus{{
						ParentRef: gwapiv1.ParentReference{Name: "gw"},
						Conditions: []metav1.Condition{
							{Type: "Accepted", Status: metav1.ConditionFalse, Message: "backend missing"},
						},
					}},
				},
			},
		}
		cl := fake.NewClientBuilder().WithScheme(s).WithObjects(gw, route).Build()
		r := &InferNexServiceReconciler{Client: cl, Scheme: s}
		cond, err := r.buildGatewayRoutingReadyCondition(ctx, insvc, spec)
		if err != nil {
			t.Fatalf("buildGatewayRoutingReadyCondition error: %v", err)
		}
		if cond.Reason != "HTTPRouteNotAccepted" || cond.Status != metav1.ConditionFalse {
			t.Fatalf("unexpected httproute not accepted condition: %#v", cond)
		}
	})

	t.Run("inference pool no endpoints", func(t *testing.T) {
		enabledTrue := true
		spec := infernexv1alpha1.InferNexServiceSpec{
			IntelligentGatewayRouting: &infernexv1alpha1.IntelligentGatewayRoutingSpec{
				Router:        &infernexv1alpha1.ComponentSpec{Enabled: &enabledTrue},
				Gateway:       &infernexv1alpha1.GatewayRefSpec{Ref: &infernexv1alpha1.NamedRef{Name: "gw"}},
				HTTPRoute:     &infernexv1alpha1.HTTPRouteRefSpec{Ref: &infernexv1alpha1.NamedRef{Name: "route"}},
				InferencePool: &infernexv1alpha1.InferencePoolRefSpec{Ref: &infernexv1alpha1.NamedRef{Name: "pool"}},
			},
		}
		gw := &gwapiv1.Gateway{
			ObjectMeta: metav1.ObjectMeta{Name: "gw", Namespace: "ns-a"},
			Status: gwapiv1.GatewayStatus{Conditions: []metav1.Condition{
				{Type: "Accepted", Status: metav1.ConditionTrue},
				{Type: "Programmed", Status: metav1.ConditionTrue},
			}},
		}
		route := &gwapiv1.HTTPRoute{
			ObjectMeta: metav1.ObjectMeta{Name: "route", Namespace: "ns-a"},
			Status: gwapiv1.HTTPRouteStatus{
				RouteStatus: gwapiv1.RouteStatus{
					Parents: []gwapiv1.RouteParentStatus{{
						ParentRef: gwapiv1.ParentReference{Name: "gw"},
						Conditions: []metav1.Condition{
							{Type: "Accepted", Status: metav1.ConditionTrue},
							{Type: "ResolvedRefs", Status: metav1.ConditionTrue},
						},
					}},
				},
			},
		}
		pool := &igwapiv1.InferencePool{
			ObjectMeta: metav1.ObjectMeta{Name: "pool", Namespace: "ns-a"},
			Spec: igwapiv1.InferencePoolSpec{
				Selector: igwapiv1.LabelSelector{
					MatchLabels: map[igwapiv1.LabelKey]igwapiv1.LabelValue{
						"app": "engine",
					},
				},
			},
		}
		cl := fake.NewClientBuilder().WithScheme(s).WithObjects(gw, route, pool).Build()
		r := &InferNexServiceReconciler{Client: cl, Scheme: s}
		cond, err := r.buildGatewayRoutingReadyCondition(ctx, insvc, spec)
		if err != nil {
			t.Fatalf("buildGatewayRoutingReadyCondition error: %v", err)
		}
		if cond.Reason != "InferencePoolNoEndpoints" || cond.Status != metav1.ConditionFalse {
			t.Fatalf("unexpected inference pool no endpoints condition: %#v", cond)
		}
	})
}

func TestComputeInferNexServiceStatus_UsesGatewayConditionFlow(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := gatewayTestScheme(t)
	cl := fake.NewClientBuilder().WithScheme(s).Build()
	r := &InferNexServiceReconciler{Client: cl, Scheme: s}
	insvc := &infernexv1alpha1.InferNexService{
		ObjectMeta: metav1.ObjectMeta{Name: "demo", Namespace: "ns-a", Generation: 9},
		Spec: infernexv1alpha1.InferNexServiceSpec{
			SourceRef: &infernexv1alpha1.SourceRef{Kind: "LLMInferenceService", Name: "llm"},
		},
	}
	st, err := r.computeInferNexServiceStatus(ctx, insvc, map[string]componentPlan{}, infernexv1alpha1.InferNexServiceSpec{}, "pd")
	if err != nil {
		t.Fatalf("computeInferNexServiceStatus error: %v", err)
	}
	if !st.Ready || st.Mode != "pd" {
		t.Fatalf("unexpected status readiness/mode: %#v", st)
	}
	if len(st.Conditions) == 0 {
		t.Fatal("expected conditions set")
	}
	var hasSpecValidated, hasGateway bool
	for _, c := range st.Conditions {
		if c.Type == "SpecValidated" {
			hasSpecValidated = true
		}
		if c.Type == "GatewayRoutingReady" {
			hasGateway = true
		}
	}
	if !hasSpecValidated || !hasGateway {
		t.Fatalf("expected spec and gateway conditions in %#v", st.Conditions)
	}
}

func TestReconcileInferNexServiceDeletion_CleansOwnedGatewayRouting(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := gatewayTestScheme(t)
	owner := newOwnerInfsvc("demo", "ns-a")
	owner.Finalizers = []string{infernexServiceFinalizer}
	managedLabels := managedGatewayLabels(owner.Name)
	gw := &gwapiv1.Gateway{ObjectMeta: metav1.ObjectMeta{
		Name: "demo-infernex-gateway", Namespace: "ns-a", Labels: managedLabels,
	}}
	route := &gwapiv1.HTTPRoute{ObjectMeta: metav1.ObjectMeta{
		Name: "demo-infernex-route", Namespace: "ns-a", Labels: managedLabels,
	}}
	pool := &igwapiv1.InferencePool{ObjectMeta: metav1.ObjectMeta{
		Name: "demo-inference-pool", Namespace: "ns-a", Labels: managedLabels,
	}}
	cl := fake.NewClientBuilder().WithScheme(s).WithObjects(owner, gw, route, pool).Build()
	r := &InferNexServiceReconciler{Client: cl, Scheme: s}

	res, err := r.reconcileInferNexServiceDeletion(ctx, owner)
	if err != nil {
		t.Fatalf("reconcileInferNexServiceDeletion error: %v", err)
	}
	if res.Requeue {
		t.Fatalf("unexpected requeue: %#v", res)
	}
	mustNotFound(t, cl, types.NamespacedName{Namespace: "ns-a", Name: "demo-infernex-gateway"}, &gwapiv1.Gateway{})
	mustNotFound(t, cl, types.NamespacedName{Namespace: "ns-a", Name: "demo-infernex-route"}, &gwapiv1.HTTPRoute{})
	mustNotFound(t, cl, types.NamespacedName{Namespace: "ns-a", Name: "demo-inference-pool"}, &igwapiv1.InferencePool{})
	fresh := &infernexv1alpha1.InferNexService{}
	if err := cl.Get(ctx, types.NamespacedName{Namespace: "ns-a", Name: "demo"}, fresh); err != nil {
		t.Fatalf("get infernexservice after deletion reconcile: %v", err)
	}
	if len(fresh.Finalizers) != 0 {
		t.Fatalf("expected finalizer removed, got %v", fresh.Finalizers)
	}
}

func TestComputeInferNexServiceStatus_NotReadyWhenDeploymentPending(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := gatewayTestScheme(t)
	owner := "demo"
	replicas := int32(1)
	dep := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: owner + "-cache-indexer", Namespace: "ns-a"},
		Spec:       appsv1.DeploymentSpec{Replicas: &replicas},
		Status: appsv1.DeploymentStatus{
			ObservedGeneration:  1,
			Replicas:            1,
			ReadyReplicas:       0,
			AvailableReplicas:   0,
			UpdatedReplicas:     0,
		},
	}
	cl := fake.NewClientBuilder().WithScheme(s).WithObjects(dep).Build()
	r := &InferNexServiceReconciler{Client: cl, Scheme: s}
	insvc := &infernexv1alpha1.InferNexService{
		ObjectMeta: metav1.ObjectMeta{Name: owner, Namespace: "ns-a", Generation: 4},
		Spec: infernexv1alpha1.InferNexServiceSpec{
			SourceRef: &infernexv1alpha1.SourceRef{Kind: "LLMInferenceService", Name: "llm"},
		},
	}
	desired := map[string]componentPlan{
		cacheIndexerComponent: {ServicePort: 8080, WorkloadKind: workloadKindDeployment},
	}
	st, err := r.computeInferNexServiceStatus(ctx, insvc, desired, infernexv1alpha1.InferNexServiceSpec{}, "aggregate")
	if err != nil {
		t.Fatalf("computeInferNexServiceStatus error: %v", err)
	}
	if st.Ready {
		t.Fatalf("expected overall not ready when deployment has 0 ready replicas, got %#v", st)
	}
	if st.Components == nil || st.Components.CacheIndexer == nil || st.Components.CacheIndexer.Ready {
		t.Fatalf("expected cache-indexer component not ready, got %#v", st.Components)
	}
	var avail metav1.Condition
	for _, c := range st.Conditions {
		if c.Type == "Available" {
			avail = c
		}
	}
	if avail.Status != metav1.ConditionFalse || avail.Reason != "DeploymentsNotReady" {
		t.Fatalf("expected Available=false DeploymentsNotReady, got %#v", avail)
	}
}

