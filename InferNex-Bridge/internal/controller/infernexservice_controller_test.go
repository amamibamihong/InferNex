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

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	infernexv1alpha1 "gitcode.com/openFuyao/InferNex/api/v1alpha1"
)

var _ = Describe("InferNexService Controller", func() {
	Context("When reconciling a resource", func() {
		const resourceName = "test-resource"

		ctx := context.Background()

		typeNamespacedName := types.NamespacedName{
			Name:      resourceName,
			Namespace: "default", // TODO(user):Modify as needed
		}
		infernexservice := &infernexv1alpha1.InferNexService{}

		BeforeEach(func() {
			By("ensuring default InferNexServiceConfig template exists (required for reconcile)")
			cfgNN := types.NamespacedName{Name: defaultAggregateTemplateName, Namespace: "default"}
			cfg := &infernexv1alpha1.InferNexServiceConfig{}
			if err := k8sClient.Get(ctx, cfgNN, cfg); err != nil && errors.IsNotFound(err) {
				Expect(k8sClient.Create(ctx, &infernexv1alpha1.InferNexServiceConfig{
					ObjectMeta: metav1.ObjectMeta{Name: defaultAggregateTemplateName, Namespace: "default"},
					Spec:       infernexv1alpha1.InferNexServiceConfigSpec{},
				})).To(Succeed())
			} else {
				Expect(err).NotTo(HaveOccurred())
			}

			By("creating the custom resource for the Kind InferNexService")
			err := k8sClient.Get(ctx, typeNamespacedName, infernexservice)
			if err != nil && errors.IsNotFound(err) {
				resource := &infernexv1alpha1.InferNexService{
					ObjectMeta: metav1.ObjectMeta{
						Name:      resourceName,
						Namespace: "default",
					},
					// TODO(user): Specify other spec details if needed.
				}
				Expect(k8sClient.Create(ctx, resource)).To(Succeed())
			}
		})

		AfterEach(func() {
			// TODO(user): Cleanup logic after each test, like removing the resource instance.
			resource := &infernexv1alpha1.InferNexService{}
			err := k8sClient.Get(ctx, typeNamespacedName, resource)
			Expect(err).NotTo(HaveOccurred())

			By("Cleanup the specific resource instance InferNexService")
			Expect(k8sClient.Delete(ctx, resource)).To(Succeed())

			cfg := &infernexv1alpha1.InferNexServiceConfig{}
			cfgNN := types.NamespacedName{Name: defaultAggregateTemplateName, Namespace: "default"}
			if err := k8sClient.Get(ctx, cfgNN, cfg); err == nil {
				Expect(k8sClient.Delete(ctx, cfg)).To(Succeed())
			}
		})
		It("should successfully reconcile the resource", func() {
			By("Reconciling the created resource")
			controllerReconciler := &InferNexServiceReconciler{
				Client: k8sClient,
				Scheme: k8sClient.Scheme(),
			}

			_, err := controllerReconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: typeNamespacedName,
			})
			Expect(err).NotTo(HaveOccurred())
			// TODO(user): Add more specific assertions depending on your controller's reconciliation logic.
			// Example: If you expect a certain status condition after reconciliation, verify it here.
		})
	})
})
