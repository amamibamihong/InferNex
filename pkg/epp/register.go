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

// Package epp provides the factory functions of all plugins in this repository.
package epp

import (
	fwkplugin "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/plugin"

	extractorNPU "hermes-router/pkg/epp/framework/plugins/datalayer/extractor/npu"
	sourceNPU "hermes-router/pkg/epp/framework/plugins/datalayer/source/npu"
	inflightproducer "hermes-router/pkg/epp/framework/plugins/requestcontrol/dataproducer/inflight"
	tokenizerproducer "hermes-router/pkg/epp/framework/plugins/requestcontrol/dataproducer/tokenizer"
	requestlifecycle "hermes-router/pkg/epp/framework/plugins/requestcontrol/lifecycle"
	requestprerequest "hermes-router/pkg/epp/framework/plugins/requestcontrol/prerequest"
	schedulingfilter "hermes-router/pkg/epp/framework/plugins/scheduling/filter"
	schedulingpicker "hermes-router/pkg/epp/framework/plugins/scheduling/picker"
	schedulingscorer "hermes-router/pkg/epp/framework/plugins/scheduling/scorer"
)

// RegisterAllPlugins registers the factory functions of all plugins in this repository.
func RegisterAllPlugins() {
	// Scheduling plugins.
	fwkplugin.Register(schedulingpicker.PickerMinRandomType, schedulingpicker.MinRandomFactory)
	fwkplugin.Register(schedulingscorer.AggKVCacheAwareType, schedulingscorer.AggKVCacheAwareFactory)
	fwkplugin.Register(schedulingscorer.PDKVCacheAwareType, schedulingscorer.PDKVCacheAwareFactory)
	fwkplugin.Register(schedulingpicker.PDKVCacheAwareType, schedulingpicker.PDKVCacheAwareFactory)
	fwkplugin.Register(schedulingfilter.ByPDLabelType, schedulingfilter.ByPDLabelFactory)
	fwkplugin.Register(schedulingscorer.PDBucketType, schedulingscorer.PDBucketFactory)
	fwkplugin.Register(schedulingpicker.RandomPDType, schedulingpicker.RandomPDFactory)

	// Request control plugins.
	fwkplugin.Register(inflightproducer.PluginType, inflightproducer.Factory)
	fwkplugin.Register(tokenizerproducer.PluginType, tokenizerproducer.Factory)
	fwkplugin.Register(requestlifecycle.PluginType, requestlifecycle.Factory)
	fwkplugin.Register(requestprerequest.HeaderHandlerType, requestprerequest.HeaderHandlerFactory)

	// Datalayer plugins.
	fwkplugin.Register(sourceNPU.NPUExporterSourceType, sourceNPU.Factory)
	fwkplugin.Register(extractorNPU.NPUExporterExtractorType, extractorNPU.Factory)
}
