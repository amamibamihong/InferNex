/*
 * Copyright (c) 2026 Huawei Technologies Co., Ltd.
 * openFuyao is licensed under Mulan PSL v2.
 */

package controller

import (
	"fmt"

	"k8s.io/utils/ptr"

	infernexv1alpha1 "gitcode.com/openFuyao/InferNex/api/v1alpha1"
	"gitcode.com/openFuyao/InferNex/internal/assets"
)

func resolveManagedComponent(
	component string,
	spec *infernexv1alpha1.EnabledComponentSpec,
) (*infernexv1alpha1.ComponentSpec, error) {
	if spec == nil || !enabled(spec.Enabled) {
		return nil, nil
	}

	assetSpec, err := assets.LoadManagedComponent(component)
	if err != nil {
		return nil, fmt.Errorf("load built-in component template for %q: %w", component, err)
	}

	return &infernexv1alpha1.ComponentSpec{
		Enabled:     ptr.To(true),
		Replicas:    1,
		ServicePort: assetSpec.ServicePort,
		Template:    assetSpec.Template.DeepCopy(),
	}, nil
}
