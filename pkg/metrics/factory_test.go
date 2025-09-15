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

package metrics

import (
	"strings"
	"testing"

	"hermes-router/pkg/router/model"
)

func TestNewMetricCollectorFactory(t *testing.T) {
	t.Run("creates_factory_instance", testNewMetricCollectorFactoryCreatesFactoryInstance)
}

func testNewMetricCollectorFactoryCreatesFactoryInstance(t *testing.T) {
	t.Helper()
	// when
	factory := NewMetricCollectorFactory()

	// then
	if factory == nil {
		t.Error("NewMetricCollectorFactory() should not return nil")
	}

}

func TestMetricCollectorFactoryCreateCollector(t *testing.T) {
	t.Run("create_vllm_collector", testMetricCollectorFactoryCreateVLLMCollector)
	t.Run("create_collector_with_unsupported_type", testMetricCollectorFactoryCreateCollectorWithUnsupportedType)
	t.Run("create_collector_with_empty_type", testMetricCollectorFactoryCreateCollectorWithEmptyType)
	t.Run("create_collector_with_nil_config", testMetricCollectorFactoryCreateCollectorWithNilConfig)
}

func testMetricCollectorFactoryCreateVLLMCollector(t *testing.T) {
	t.Helper()
	// given
	factory := NewMetricCollectorFactory()
	config := &model.Config{
		Collector: model.CollectorConfig{
			Type:     "vllm",
			Interval: 30,
			Metrics:  []string{"cpu_usage", "memory_usage"},
			Timeout:  10,
		},
		Timeout: 60,
	}

	// when
	collector, err := factory.CreateCollector(config)

	// then
	if err != nil {
		t.Fatalf("CreateCollector() returned unexpected error: %v", err)
	}

	if collector == nil {
		t.Fatal("CreateCollector() should not return nil collector")
	}

	// 验证返回的是VLLM采集器类型
	vllmCollector, ok := collector.(*VLLMCollector)
	if !ok {
		t.Errorf("CreateCollector() should return *VLLMCollector, got %T", collector)
	}

	if vllmCollector == nil {
		t.Error("VLLM collector should not be nil")
	}

	// 验证采集器实现了MetricCollector接口
	var _ MetricCollector = collector
}

func testMetricCollectorFactoryCreateCollectorWithUnsupportedType(t *testing.T) {
	t.Helper()
	// given
	factory := NewMetricCollectorFactory()
	config := &model.Config{
		Collector: model.CollectorConfig{
			Type:     "prometheus",
			Interval: 30,
		},
	}

	// when
	collector, err := factory.CreateCollector(config)

	// then
	if err == nil {
		t.Error("CreateCollector() should return error for unsupported type")
	}

	if collector != nil {
		t.Error("CreateCollector() should return nil collector for unsupported type")
	}

	expectedErrorMessage := "不支持的采集器类型: prometheus"
	if !strings.Contains(err.Error(), expectedErrorMessage) {
		t.Errorf("Error message should contain '%s', got: %s", expectedErrorMessage, err.Error())
	}
}

func testMetricCollectorFactoryCreateCollectorWithEmptyType(t *testing.T) {
	t.Helper()
	// given
	factory := NewMetricCollectorFactory()
	config := &model.Config{
		Collector: model.CollectorConfig{
			Type:     "",
			Interval: 30,
		},
	}

	// when
	collector, err := factory.CreateCollector(config)

	// then
	if err == nil {
		t.Error("CreateCollector() should return error for empty type")
	}

	if collector != nil {
		t.Error("CreateCollector() should return nil collector for empty type")
	}

	expectedErrorMessage := "不支持的采集器类型:"
	if !strings.Contains(err.Error(), expectedErrorMessage) {
		t.Errorf("Error message should contain '%s', got: %s", expectedErrorMessage, err.Error())
	}
}

func testMetricCollectorFactoryCreateCollectorWithNilConfig(t *testing.T) {
	t.Helper()
	// given
	factory := NewMetricCollectorFactory()

	// when - 传入nil配置应该会panic或返回错误
	defer func() {
		if r := recover(); r == nil {
			t.Error("CreateCollector() with nil config should panic")
		}
	}()

	factory.CreateCollector(nil)
}

func TestMetricCollectorFactoryCreateCollectorValidation(t *testing.T) {
	t.Run("create_collector_with_different_intervals", testMetricCollectorFactoryCreateCollectorWithDifferentIntervals)
	t.Run("create_collector_with_different_metrics", testMetricCollectorFactoryCreateCollectorWithDifferentMetrics)
	t.Run("create_collector_with_case_sensitivity", testMetricCollectorFactoryCreateCollectorWithCaseSensitivity)
}

func testMetricCollectorFactoryCreateCollectorWithDifferentIntervals(t *testing.T) {
	t.Helper()
	// given
	factory := NewMetricCollectorFactory()
	testCases := []struct {
		name     string
		interval int
	}{
		{"small_interval", 1},
		{"medium_interval", 60},
		{"large_interval", 3600},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			config := &model.Config{
				Collector: model.CollectorConfig{
					Type:     "vllm",
					Interval: tc.interval,
				},
				Timeout: 30,
			}

			// when
			collector, err := factory.CreateCollector(config)

			// then
			if err != nil {
				t.Errorf("CreateCollector() with interval %d returned error: %v", tc.interval, err)
			}

			if collector == nil {
				t.Errorf("CreateCollector() with interval %d returned nil collector", tc.interval)
			}
		})
	}
}

func testMetricCollectorFactoryCreateCollectorWithDifferentMetrics(t *testing.T) {
	t.Helper()
	// given
	factory := NewMetricCollectorFactory()
	testCases := []struct {
		name    string
		metrics []string
	}{
		{"no_metrics", []string{}},
		{"single_metric", []string{"cpu_usage"}},
		{"multiple_metrics", []string{"cpu_usage", "memory_usage", "gpu_usage"}},
		{"nil_metrics", nil},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			config := &model.Config{
				Collector: model.CollectorConfig{
					Type:     "vllm",
					Interval: 30,
					Metrics:  tc.metrics,
				},
				Timeout: 30,
			}

			// when
			collector, err := factory.CreateCollector(config)

			// then
			if err != nil {
				t.Errorf("CreateCollector() with metrics %v returned error: %v", tc.metrics, err)
			}

			if collector == nil {
				t.Errorf("CreateCollector() with metrics %v returned nil collector", tc.metrics)
			}
		})
	}
}

func testMetricCollectorFactoryCreateCollectorWithCaseSensitivity(t *testing.T) {
	t.Helper()
	// given
	factory := NewMetricCollectorFactory()
	testCases := []struct {
		name          string
		collectorType string
		shouldSucceed bool
	}{
		{"lowercase_vllm", "vllm", true},
		{"uppercase_vllm", "VLLM", false},
		{"mixed_case_vllm", "VLlm", false},
		{"lowercase_prometheus", "prometheus", false},
		{"uppercase_prometheus", "PROMETHEUS", false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			config := &model.Config{
				Collector: model.CollectorConfig{
					Type:     tc.collectorType,
					Interval: 30,
				},
				Timeout: 30,
			}

			// when
			collector, err := factory.CreateCollector(config)

			// then
			if tc.shouldSucceed {
				if err != nil {
					t.Errorf("CreateCollector() with type '%s' should succeed, got error: %v", tc.collectorType, err)
				}
				if collector == nil {
					t.Errorf("CreateCollector() with type '%s' should return collector", tc.collectorType)
				}
			} else {
				if err == nil {
					t.Errorf("CreateCollector() with type '%s' should fail", tc.collectorType)
				}
				if collector != nil {
					t.Errorf("CreateCollector() with type '%s' should return nil collector", tc.collectorType)
				}
			}
		})
	}
}

func TestMetricCollectorFactoryIntegration(t *testing.T) {
	t.Run("complete_factory_workflow", testMetricCollectorFactoryIntegrationCompleteFactoryWorkflow)
}

func testMetricCollectorFactoryIntegrationCompleteFactoryWorkflow(t *testing.T) {
	t.Helper()
	// given - 创建工厂并配置
	factory := NewMetricCollectorFactory()
	config := &model.Config{
		Namespace: "production",
		Strategy:  "round-robin",
		Discovery: model.DiscoveryConfig{
			Type:     "k8s",
			Interval: 30,
		},
		Collector: model.CollectorConfig{
			Type:     "vllm",
			Interval: 15,
			Metrics:  []string{"cpu_usage", "memory_usage", "request_latency"},
			Timeout:  10,
		},
		KVManager: model.KVManagerConfig{
			URL:       "http://localhost",
			Port:      6379,
			MatchPath: "/kv",
			Timeout:   5,
		},
		Timeout: 60,
	}

	// when - 创建采集器
	collector, err := factory.CreateCollector(config)

	// then - 验证采集器创建成功
	assertCollectorCreationSuccess(t, collector, err)

	// then - 验证采集器类型和接口实现
	assertCollectorTypeAndInterface(t, collector)

	// then - 验证采集器初始状态
	assertCollectorInitialState(t, collector)
}

func assertCollectorCreationSuccess(t *testing.T, collector MetricCollector, err error) {
	t.Helper()

	if err != nil {
		t.Fatalf("Factory workflow should succeed, got error: %v", err)
	}

	if collector == nil {
		t.Fatal("Factory workflow should return valid collector")
	}
}

func assertCollectorTypeAndInterface(t *testing.T, collector MetricCollector) {
	t.Helper()

	// 验证具体类型
	vllmCollector, ok := collector.(*VLLMCollector)
	if !ok {
		t.Errorf("Collector should be *VLLMCollector, got %T", collector)
		return
	}

	if vllmCollector == nil {
		t.Error("VLLM collector should not be nil")
	}

	// 验证接口方法存在（编译时检查）
	var _ MetricCollector = collector
}

func assertCollectorInitialState(t *testing.T, collector MetricCollector) {
	t.Helper()

	// 验证初始状态
	if collector.IsRunning() {
		t.Error("Newly created collector should not be running")
	}

	// 验证停止未运行的采集器不会出错
	err := collector.Stop()
	if err != nil {
		t.Errorf("Stopping non-running collector should not error, got: %v", err)
	}
}

func TestMetricCollectorFactoryErrorHandling(t *testing.T) {
	t.Run("multiple_unsupported_types", testMetricCollectorFactoryMultipleUnsupportedTypes)
	t.Run("edge_case_type_values", testMetricCollectorFactoryEdgeCaseTypeValues)
}

func testMetricCollectorFactoryMultipleUnsupportedTypes(t *testing.T) {
	t.Helper()
	// given
	factory := NewMetricCollectorFactory()
	unsupportedTypes := []string{
		"influxdb",
		"elasticsearch",
		"datadog",
		"newrelic",
		"grafana",
	}

	for _, unsupportedType := range unsupportedTypes {
		t.Run("type_"+unsupportedType, func(t *testing.T) {
			// given
			config := &model.Config{
				Collector: model.CollectorConfig{
					Type:     unsupportedType,
					Interval: 30,
				},
			}

			// when
			collector, err := factory.CreateCollector(config)

			// then
			if err == nil {
				t.Errorf("CreateCollector() with type '%s' should return error", unsupportedType)
			}

			if collector != nil {
				t.Errorf("CreateCollector() with type '%s' should return nil collector", unsupportedType)
			}

			expectedErrorSubstring := "不支持的采集器类型"
			if !strings.Contains(err.Error(), expectedErrorSubstring) {
				t.Errorf("Error should contain '%s', got: %s", expectedErrorSubstring, err.Error())
			}
		})
	}
}

func testMetricCollectorFactoryEdgeCaseTypeValues(t *testing.T) {
	t.Helper()
	// given
	factory := NewMetricCollectorFactory()
	edgeCaseTypes := []string{
		" vllm ", // 前后有空格
		"vllm\n", // 包含换行符
		"vllm\t", // 包含制表符
		"  ",     // 仅空格
		"\n",     // 仅换行符
		"vLLm",   // 混合大小写
	}

	for _, edgeCaseType := range edgeCaseTypes {
		t.Run("edge_case", func(t *testing.T) {
			// given
			config := &model.Config{
				Collector: model.CollectorConfig{
					Type:     edgeCaseType,
					Interval: 30,
				},
			}

			// when
			collector, err := factory.CreateCollector(config)

			// then - 这些边界情况都应该失败，因为类型不完全匹配"vllm"
			if err == nil {
				t.Errorf("CreateCollector() with edge case type should return error")
			}

			if collector != nil {
				t.Errorf("CreateCollector() with edge case type should return nil collector")
			}
		})
	}
}
