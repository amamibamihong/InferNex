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

package epp

import (
	"reflect"
	"testing"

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

func TestRegisterAllPluginsRegistersFactories(t *testing.T) {
	original := make(map[string]fwkplugin.FactoryFunc, len(fwkplugin.Registry))
	for pluginType, factory := range fwkplugin.Registry {
		original[pluginType] = factory
		delete(fwkplugin.Registry, pluginType)
	}
	t.Cleanup(func() {
		for pluginType := range fwkplugin.Registry {
			delete(fwkplugin.Registry, pluginType)
		}
		for pluginType, factory := range original {
			fwkplugin.Registry[pluginType] = factory
		}
	})

	RegisterAllPlugins()

	expected := map[string]fwkplugin.FactoryFunc{
		schedulingpicker.PickerMinRandomType:  schedulingpicker.MinRandomFactory,
		schedulingscorer.AggKVCacheAwareType:  schedulingscorer.AggKVCacheAwareFactory,
		schedulingscorer.PDKVCacheAwareType:   schedulingscorer.PDKVCacheAwareFactory,
		schedulingpicker.PDKVCacheAwareType:   schedulingpicker.PDKVCacheAwareFactory,
		schedulingfilter.ByPDLabelType:        schedulingfilter.ByPDLabelFactory,
		inflightproducer.PluginType:           inflightproducer.Factory,
		tokenizerproducer.PluginType:          tokenizerproducer.Factory,
		requestlifecycle.PluginType:           requestlifecycle.Factory,
		requestprerequest.HeaderHandlerType:   requestprerequest.HeaderHandlerFactory,
		schedulingscorer.PDBucketType:         schedulingscorer.PDBucketFactory,
		schedulingpicker.RandomPDType:         schedulingpicker.RandomPDFactory,
		sourceNPU.NPUExporterSourceType:       sourceNPU.Factory,
		extractorNPU.NPUExporterExtractorType: extractorNPU.Factory,
	}

	if got, want := len(fwkplugin.Registry), len(expected); got != want {
		t.Fatalf("expected %d registered plugin types, got %d", want, got)
	}

	for pluginType, factory := range expected {
		registered, ok := fwkplugin.Registry[pluginType]
		if !ok {
			t.Fatalf("expected plugin type %q to be registered", pluginType)
		}
		if reflect.ValueOf(registered).Pointer() != reflect.ValueOf(factory).Pointer() {
			t.Fatalf("expected plugin type %q to register the correct factory", pluginType)
		}
	}
}
