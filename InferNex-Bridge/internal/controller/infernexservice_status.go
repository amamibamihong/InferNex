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
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	infernexv1alpha1 "gitcode.com/openFuyao/InferNex/api/v1alpha1"
)

var infernexComponentGroups = struct {
	ProxyServer    []string
	CacheIndexer   []string
	Mooncake       []string
	PDOrchestrator []string
	EagleEye       []string
}{
	ProxyServer:    []string{"proxy-server"},
	CacheIndexer:   []string{"cache-indexer"},
	Mooncake:       []string{"mooncake-master", "mooncake-metadata"},
	PDOrchestrator: []string{"pd-orchestrator-elastic-scaler", "pd-orchestrator-tidal", "pd-orchestrator-rsg"},
	EagleEye:       []string{"eagle-eye-hardware-monitor", "eagle-eye-hardware-diagnosis"},
}

func keysPresentInDesired(desired map[string]componentPlan, keys []string) []string {
	var out []string
	for _, k := range keys {
		if _, ok := desired[k]; ok {
			out = append(out, k)
		}
	}
	return out
}

func deploymentRolloutReady(d *appsv1.Deployment) (bool, string) {
	for i := range d.Status.Conditions {
		c := d.Status.Conditions[i]
		if c.Type == appsv1.DeploymentProgressing && c.Status == corev1.ConditionFalse {
			return false, strings.TrimSpace(c.Message)
		}
	}
	if d.Spec.Replicas == nil || *d.Spec.Replicas == 0 {
		return true, ""
	}
	want := *d.Spec.Replicas
	if d.Generation > d.Status.ObservedGeneration {
		return false, "waiting for controller to observe latest spec"
	}
	if d.Status.AvailableReplicas < want {
		return false, fmt.Sprintf("available replicas %d/%d", d.Status.AvailableReplicas, want)
	}
	if d.Status.UpdatedReplicas < want {
		return false, fmt.Sprintf("updated replicas %d/%d", d.Status.UpdatedReplicas, want)
	}
	if d.Status.Replicas != want {
		return false, fmt.Sprintf("current replicas %d, want %d", d.Status.Replicas, want)
	}
	return true, ""
}

func (r *InferNexServiceReconciler) statusForDeploymentKeys(
	ctx context.Context,
	ns, owner string,
	keys []string,
) (*infernexv1alpha1.ComponentStatus, error) {
	if len(keys) == 0 {
		return nil, nil
	}
	var msgs []string
	allReady := true
	for _, k := range keys {
		dep := &appsv1.Deployment{}
		name := fmt.Sprintf("%s-%s", owner, k)
		if err := r.Get(ctx, types.NamespacedName{Namespace: ns, Name: name}, dep); err != nil {
			if apierrors.IsNotFound(err) {
				allReady = false
				msgs = append(msgs, fmt.Sprintf("%s: Deployment %q not found", k, name))
				continue
			}
			return nil, err
		}
		ok, msg := deploymentRolloutReady(dep)
		if !ok {
			allReady = false
			if msg != "" {
				msgs = append(msgs, fmt.Sprintf("%s: %s", k, msg))
			} else {
				msgs = append(msgs, fmt.Sprintf("%s: not ready", k))
			}
		}
	}
	out := &infernexv1alpha1.ComponentStatus{Ready: allReady}
	if len(msgs) > 0 {
		out.Message = strings.Join(msgs, "; ")
	}
	return out, nil
}

func (r *InferNexServiceReconciler) computeInferNexServiceStatus(
	ctx context.Context,
	infsvc *infernexv1alpha1.InferNexService,
	desired map[string]componentPlan,
	mode string,
) (infernexv1alpha1.InferNexServiceStatus, error) {
	ns := infsvc.Namespace
	owner := infsvc.Name

	proxyKeys := keysPresentInDesired(desired, infernexComponentGroups.ProxyServer)
	cacheKeys := keysPresentInDesired(desired, infernexComponentGroups.CacheIndexer)
	moonKeys := keysPresentInDesired(desired, infernexComponentGroups.Mooncake)
	pdKeys := keysPresentInDesired(desired, infernexComponentGroups.PDOrchestrator)
	eagleKeys := keysPresentInDesired(desired, infernexComponentGroups.EagleEye)

	comp := &infernexv1alpha1.InferNexComponentStatuses{}
	var err error
	if comp.ProxyServer, err = r.statusForDeploymentKeys(ctx, ns, owner, proxyKeys); err != nil {
		return infernexv1alpha1.InferNexServiceStatus{}, err
	}
	if comp.CacheIndexer, err = r.statusForDeploymentKeys(ctx, ns, owner, cacheKeys); err != nil {
		return infernexv1alpha1.InferNexServiceStatus{}, err
	}
	if comp.Mooncake, err = r.statusForDeploymentKeys(ctx, ns, owner, moonKeys); err != nil {
		return infernexv1alpha1.InferNexServiceStatus{}, err
	}
	if comp.PDOrchestrator, err = r.statusForDeploymentKeys(ctx, ns, owner, pdKeys); err != nil {
		return infernexv1alpha1.InferNexServiceStatus{}, err
	}
	if comp.EagleEye, err = r.statusForDeploymentKeys(ctx, ns, owner, eagleKeys); err != nil {
		return infernexv1alpha1.InferNexServiceStatus{}, err
	}

	overall := len(desired) == 0
	if !overall {
		overall = true
		for _, st := range []*infernexv1alpha1.ComponentStatus{
			comp.ProxyServer, comp.CacheIndexer, comp.Mooncake, comp.PDOrchestrator, comp.EagleEye,
		} {
			if st != nil && !st.Ready {
				overall = false
				break
			}
		}
	}

	conditions := make([]metav1.Condition, len(infsvc.Status.Conditions))
	copy(conditions, infsvc.Status.Conditions)
	summary := statusSummaryFromComponents(comp, overall, len(desired))
	avail := metav1.Condition{
		Type:               "Available",
		Status:             metav1.ConditionTrue,
		Reason:             "AllDeploymentsReady",
		Message:            summary,
		LastTransitionTime: metav1.Now(),
		ObservedGeneration: infsvc.Generation,
	}
	if !overall {
		avail.Status = metav1.ConditionFalse
		avail.Reason = "DeploymentsNotReady"
		avail.Message = summary
	}
	apimeta.SetStatusCondition(&conditions, avail)

	st := infernexv1alpha1.InferNexServiceStatus{
		Mode:               mode,
		Ready:              overall,
		ObservedGeneration: infsvc.Generation,
		Conditions:         conditions,
	}
	if comp.ProxyServer != nil || comp.CacheIndexer != nil || comp.Mooncake != nil ||
		comp.PDOrchestrator != nil || comp.EagleEye != nil {
		st.Components = comp
	}
	return st, nil
}

func statusSummaryFromComponents(comp *infernexv1alpha1.InferNexComponentStatuses, overall bool, nDesired int) string {
	if comp == nil {
		if nDesired == 0 {
			return "no component Deployments configured"
		}
		if overall {
			return "all managed Deployments are available"
		}
		return "one or more managed Deployments are not fully available"
	}
	if nDesired == 0 {
		return "no component Deployments configured"
	}
	if overall {
		return "all managed Deployments are available"
	}
	var parts []string
	appendNotReady := func(name string, s *infernexv1alpha1.ComponentStatus) {
		if s != nil && !s.Ready && s.Message != "" {
			parts = append(parts, name+": "+s.Message)
		}
	}
	appendNotReady("proxyServer", comp.ProxyServer)
	appendNotReady("cacheIndexer", comp.CacheIndexer)
	appendNotReady("mooncake", comp.Mooncake)
	appendNotReady("pdOrchestrator", comp.PDOrchestrator)
	appendNotReady("eagleEye", comp.EagleEye)
	if len(parts) == 0 {
		return "one or more managed Deployments are not fully available"
	}
	return strings.Join(parts, " | ")
}
