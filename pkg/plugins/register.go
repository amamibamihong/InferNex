/*
 * Copyright (c) 2024 Huawei Technologies Co., Ltd.
 * openFuyao is licensed under Mulan PSL v2.
 * You can use this software according to the terms and conditions of the Mulan PSL v2.
 * You may obtain a copy of Mulan PSL v2 at:
 *          http://license.coscl.org.cn/MulanPSL2
 * THIS SOFTWARE IS PROVIDED ON AN "AS IS" BASIS, WITHOUT WARRANTIES OF ANY KIND,
 * EITHER EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO NON-INFRINGEMENT,
 * MERCHANTABILITY OR FIT FOR A PARTICULAR PURPOSE.
 * See the Mulan PSL v2 for more details.
 */

// Package plugins provides various plugins for the Hermes Router.
package plugins

import (
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/plugins"

	"hermes-router/pkg/plugins/filter"
	"hermes-router/pkg/plugins/picker"
	"hermes-router/pkg/plugins/prerequest"
	"hermes-router/pkg/plugins/scorer"
)

// RegisterAllPlugins registers the factory functions of all plugins in this repository.
func RegisterAllPlugins() {
	plugins.Register(picker.PickerMinRandomType, picker.PickerMinRandomFactory)
	plugins.Register(scorer.AggKVCacheAwareType, scorer.AggKVCacheAwareFactory)
	plugins.Register(scorer.PDKVCacheAwareType, scorer.PDKVCacheAwareFactory)
	plugins.Register(picker.PickerPDKVCacheAwareType, picker.PickerPDKVCacheAwareFactory)
	plugins.Register(filter.FilterByPDLabelType, filter.FilterByPDLabelFactory)
	plugins.Register(prerequest.PDHeaderHandlerType, prerequest.PDHeaderHandlerFactory)
	plugins.Register(scorer.PDBucketType, scorer.PDBucketFactory)
	plugins.Register(picker.RandomPDBucketType, picker.RandomPDBucketFactory)
}
