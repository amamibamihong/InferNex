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

	ginkgo "github.com/onsi/ginkgo/v2"
	gomega "github.com/onsi/gomega"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	infernexv1alpha1 "gitcode.com/openFuyao/InferNex/api/v1alpha1"
)

var _ = ginkgo.Describe("InferNexService Controller", func() {
	ginkgo.Context("When reconciling a resource", func() {
		const resourceName = "test-resource"

		ctx := context.Background()

		typeNamespacedName := types.NamespacedName{
			Name:      resourceName,
			Namespace: "default", // TODO(user):Modify as needed
		}
		infernexservice := &infernexv1alpha1.InferNexService{}

		ginkgo.BeforeEach(func() {
			ginkgo.By("ensuring default InferNexServiceConfig template exists (required for reconcile)")
			cfgNN := types.NamespacedName{Name: defaultAggregateTemplateName, Namespace: "default"}
			cfg := &infernexv1alpha1.InferNexServiceConfig{}
			if err := k8sClient.Get(ctx, cfgNN, cfg); err != nil && errors.IsNotFound(err) {
				gomega.Expect(k8sClient.Create(ctx, &infernexv1alpha1.InferNexServiceConfig{
					ObjectMeta: metav1.ObjectMeta{Name: defaultAggregateTemplateName, Namespace: "default"},
					Spec:       infernexv1alpha1.InferNexServiceConfigSpec{},
				})).To(gomega.Succeed())
			} else {
				gomega.Expect(err).NotTo(gomega.HaveOccurred())
			}

			ginkgo.By("creating the custom resource for the Kind InferNexService")
			err := k8sClient.Get(ctx, typeNamespacedName, infernexservice)
			if err != nil && errors.IsNotFound(err) {
				resource := &infernexv1alpha1.InferNexService{
					ObjectMeta: metav1.ObjectMeta{
						Name:      resourceName,
						Namespace: "default",
					},
					// TODO(user): Specify other spec details if needed.
				}
				gomega.Expect(k8sClient.Create(ctx, resource)).To(gomega.Succeed())
			}
		})

		ginkgo.AfterEach(func() {
			// TODO(user): Cleanup logic after each test, like removing the resource instance.
			resource := &infernexv1alpha1.InferNexService{}
			err := k8sClient.Get(ctx, typeNamespacedName, resource)
			gomega.Expect(err).NotTo(gomega.HaveOccurred())

			ginkgo.By("Cleanup the specific resource instance InferNexService")
			gomega.Expect(k8sClient.Delete(ctx, resource)).To(gomega.Succeed())

			cfg := &infernexv1alpha1.InferNexServiceConfig{}
			cfgNN := types.NamespacedName{Name: defaultAggregateTemplateName, Namespace: "default"}
			if err := k8sClient.Get(ctx, cfgNN, cfg); err == nil {
				gomega.Expect(k8sClient.Delete(ctx, cfg)).To(gomega.Succeed())
			}
		})
		ginkgo.It("should successfully reconcile the resource", func() {
			ginkgo.By("Reconciling the created resource")
			controllerReconciler := &InferNexServiceReconciler{
				Client: k8sClient,
				Scheme: k8sClient.Scheme(),
			}

			_, err := controllerReconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: typeNamespacedName,
			})
			gomega.Expect(err).NotTo(gomega.HaveOccurred())
			// TODO(user): Add more specific assertions depending on your controller's reconciliation logic.
			// Example: If you expect a certain status condition after reconciliation, verify it here.
		})
	})
})
