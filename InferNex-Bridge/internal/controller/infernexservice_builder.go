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

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"

	infernexv1alpha1 "gitcode.com/openFuyao/InferNex/api/v1alpha1"
)

func (r *InferNexServiceReconciler) buildInferNexServiceFromLLMInferenceService(ctx context.Context, nn types.NamespacedName) error {
	llm := &unstructured.Unstructured{}
	llm.SetAPIVersion("serving.kserve.io/v1alpha1")
	llm.SetKind("LLMInferenceService")

	if err := r.Get(ctx, nn, llm); err != nil {
		if apierrors.IsNotFound(err) {
			if err := r.Delete(ctx, &infernexv1alpha1.InferNexService{
				ObjectMeta: metav1.ObjectMeta{Name: nn.Name, Namespace: nn.Namespace},
			}); err != nil && !apierrors.IsNotFound(err) {
				return err
			}
			return nil
		}
		return err
	}

	if llm.GetLabels()[infernexRuntimeLabel] != infernexRuntimeValue {
		if err := r.Delete(ctx, &infernexv1alpha1.InferNexService{
			ObjectMeta: metav1.ObjectMeta{Name: nn.Name, Namespace: nn.Namespace},
		}); err != nil && !apierrors.IsNotFound(err) {
			return err
		}
		return nil
	}

	infsvc := &infernexv1alpha1.InferNexService{}
	if err := r.Get(ctx, nn, infsvc); err != nil {
		if !apierrors.IsNotFound(err) {
			return err
		}
		infsvc = &infernexv1alpha1.InferNexService{
			ObjectMeta: metav1.ObjectMeta{
				Name:      nn.Name,
				Namespace: nn.Namespace,
				Labels: map[string]string{
					infernexRuntimeLabel: infernexRuntimeValue,
				},
			},
			Spec: infernexv1alpha1.InferNexServiceSpec{
				SourceRef: &infernexv1alpha1.SourceRef{
					APIVersion: "serving.kserve.io/v1alpha1",
					Kind:       "LLMInferenceService",
					Name:       nn.Name,
					Namespace:  nn.Namespace,
				},
			},
		}
		if err := r.Create(ctx, infsvc); err != nil && !apierrors.IsAlreadyExists(err) {
			return err
		}
	}

	return nil
}
