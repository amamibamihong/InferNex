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

package model

import (
	"os"
	"strings"
	"testing"
)

func TestLoadConfigFromFile(t *testing.T) {
	t.Run("loads_valid_yaml_config", testLoadConfigFromFileLoadsValidYAMLConfig)
	t.Run("handles_non_existent_file", testLoadConfigFromFileHandlesNonExistentFile)
	t.Run("handles_invalid_yaml", testLoadConfigFromFileHandlesInvalidYAML)
	t.Run("handles_empty_file", testLoadConfigFromFileHandlesEmptyFile)
}

func testLoadConfigFromFileLoadsValidYAMLConfig(t *testing.T) {
	t.Helper()
	// given
	validYAML := `
namespace: test-namespace
strategy: round-robin
discovery:
  type: k8s
  interval: 30
  labelSelector:
    app: test
  inferenceEngine: vllm
  inferencePort: 8080
  modelName: test-model
  timeout: 10
collector:
  type: prometheus
  interval: 15
  metrics:
    - cpu_usage
    - memory_usage
  timeout: 5
kvmanager:
  url: http://localhost
  port: 6379
  matchPath: /kv
  timeout: 10
  kvHitRateWeight: 0.4
  gpuUsageWeight: 0.3
  waitingReqsWeight: 0.3
timeout: 30
`
	tempFile, err := os.CreateTemp("", "test-config-*.yaml")
	if err != nil {
		t.Fatalf("Failed to create temp file: %v", err)
	}
	defer os.Remove(tempFile.Name())

	_, err = tempFile.WriteString(validYAML)
	if err != nil {
		t.Fatalf("Failed to write to temp file: %v", err)
	}
	if err := tempFile.Close(); err != nil {
		t.Fatalf("Failed to close temp file: %v", err)
	}

	// when
	config, err := LoadConfigFromFile(tempFile.Name())

	// then
	assertValidConfigLoaded(t, config, err)
}

func assertValidConfigLoaded(t *testing.T, config *Config, err error) {
	t.Helper()

	if err != nil {
		t.Errorf("LoadConfigFromFile() returned error: %v", err)
	}
	if config == nil {
		t.Errorf("LoadConfigFromFile() returned nil config")
		return
	}
	if config.Namespace != "test-namespace" {
		t.Errorf("config.Namespace = %s, expected 'test-namespace'", config.Namespace)
	}
	if config.Strategy != "round-robin" {
		t.Errorf("config.Strategy = %s, expected 'round-robin'", config.Strategy)
	}
	if config.Discovery.Type != "k8s" {
		t.Errorf("config.Discovery.Type = %s, expected 'k8s'", config.Discovery.Type)
	}
	expectedDiscoveryInterval := 30
	if config.Discovery.Interval != expectedDiscoveryInterval {
		t.Errorf("config.Discovery.Interval = %d, expected %d", config.Discovery.Interval, expectedDiscoveryInterval)
	}
	if config.Collector.Type != "prometheus" {
		t.Errorf("config.Collector.Type = %s, expected 'prometheus'", config.Collector.Type)
	}
	if config.KVManager.URL != "http://localhost" {
		t.Errorf("config.KVManager.URL = %s, expected 'http://localhost'", config.KVManager.URL)
	}
}

func testLoadConfigFromFileHandlesNonExistentFile(t *testing.T) {
	t.Helper()
	// given
	nonExistentFile := "/non/existent/config.yaml"

	// when
	config, err := LoadConfigFromFile(nonExistentFile)

	// then
	if err == nil {
		t.Errorf("LoadConfigFromFile() should return error for non-existent file")
	}
	if config != nil {
		t.Errorf("LoadConfigFromFile() should return nil config for non-existent file")
	}
	if err != nil && !strings.Contains(err.Error(), "读取配置文件失败") {
		t.Errorf("Error message should contain '读取配置文件失败', got: %s", err.Error())
	}
}

func testLoadConfigFromFileHandlesInvalidYAML(t *testing.T) {
	t.Helper()
	// given
	invalidYAML := `
namespace: test
strategy: test
discovery:
  type: k8s
  interval: 30
  invalid_yaml_structure: [
    - missing_closing_bracket
`
	tempFile, err := os.CreateTemp("", "test-invalid-*.yaml")
	if err != nil {
		t.Fatalf("Failed to create temp file: %v", err)
	}
	defer os.Remove(tempFile.Name())

	_, err = tempFile.WriteString(invalidYAML)
	if err != nil {
		t.Fatalf("Failed to write to temp file: %v", err)
	}
	if err := tempFile.Close(); err != nil {
		t.Fatalf("Failed to close temp file: %v", err)
	}

	// when
	config, err := LoadConfigFromFile(tempFile.Name())

	// then
	if err == nil {
		t.Errorf("LoadConfigFromFile() should return error for invalid YAML")
	}
	if config != nil {
		t.Errorf("LoadConfigFromFile() should return nil config for invalid YAML")
	}
	if err != nil && !strings.Contains(err.Error(), "解析YAML配置失败") {
		t.Errorf("Error message should contain '解析YAML配置失败', got: %s", err.Error())
	}
}

func testLoadConfigFromFileHandlesEmptyFile(t *testing.T) {
	t.Helper()
	// given
	tempFile, err := os.CreateTemp("", "test-empty-*.yaml")
	if err != nil {
		t.Fatalf("Failed to create temp file: %v", err)
	}
	defer os.Remove(tempFile.Name())
	if err := tempFile.Close(); err != nil {
		t.Fatalf("Failed to close temp file: %v", err)
	}

	// when
	config, err := LoadConfigFromFile(tempFile.Name())

	// then
	if err != nil {
		t.Errorf("LoadConfigFromFile() returned error for empty file: %v", err)
	}
	if config == nil {
		t.Errorf("LoadConfigFromFile() returned nil config for empty file")
		return
	}
	// 空文件应该产生零值的配置
	if config.Strategy != "" {
		t.Errorf("Empty file should result in empty Strategy, got: %s", config.Strategy)
	}
}

func TestConfigValidateValidConfig(t *testing.T) {
	// given
	config := &Config{
		Strategy: "round-robin",
		Discovery: DiscoveryConfig{
			Type:     "k8s",
			Interval: 30,
		},
		Collector: CollectorConfig{
			Interval: 15,
		},
		KVManager: KVManagerConfig{
			URL:       "http://localhost",
			Port:      6379,
			MatchPath: "/kv",
		},
	}

	// when
	err := config.Validate()

	// then
	if err != nil {
		t.Errorf("Validate() returned unexpected error: %v", err)
	}
}

func TestConfigValidateEmptyStrategy(t *testing.T) {
	// given
	config := &Config{
		Strategy: "",
		Discovery: DiscoveryConfig{
			Type:     "k8s",
			Interval: 30,
		},
		Collector: CollectorConfig{
			Interval: 15,
		},
		KVManager: KVManagerConfig{
			URL:       "http://localhost",
			Port:      6379,
			MatchPath: "/kv",
		},
	}

	// when
	err := config.Validate()

	// then
	if err == nil {
		t.Error("Validate() should return error when strategy is empty")
	}
	if err != nil && !strings.Contains(err.Error(), "策略类型不能为空") {
		t.Errorf("Error message should contain '策略类型不能为空', got: %s", err.Error())
	}
}

func TestConfigValidateEmptyDiscoveryType(t *testing.T) {
	// given
	config := &Config{
		Strategy: "round-robin",
		Discovery: DiscoveryConfig{
			Type:     "",
			Interval: 30,
		},
		Collector: CollectorConfig{
			Interval: 15,
		},
		KVManager: KVManagerConfig{
			URL:       "http://localhost",
			Port:      6379,
			MatchPath: "/kv",
		},
	}

	// when
	err := config.Validate()

	// then
	if err == nil {
		t.Error("Validate() should return error when discovery type is empty")
	}
	if err != nil && !strings.Contains(err.Error(), "服务发现类型不能为空") {
		t.Errorf("Error message should contain '服务发现类型不能为空', got: %s", err.Error())
	}
}

func TestConfigValidateZeroDiscoveryInterval(t *testing.T) {
	// given
	config := &Config{
		Strategy: "round-robin",
		Discovery: DiscoveryConfig{
			Type:     "k8s",
			Interval: 0,
		},
		Collector: CollectorConfig{
			Interval: 15,
		},
		KVManager: KVManagerConfig{
			URL:       "http://localhost",
			Port:      6379,
			MatchPath: "/kv",
		},
	}

	// when
	err := config.Validate()

	// then
	if err == nil {
		t.Error("Validate() should return error when discovery interval is zero")
	}
	if err != nil && !strings.Contains(err.Error(), "服务发现间隔必须大于0") {
		t.Errorf("Error message should contain '服务发现间隔必须大于0', got: %s", err.Error())
	}
}

func TestConfigValidateNegativeDiscoveryInterval(t *testing.T) {
	// given
	const (
		negativeInterval         = -5
		validStrategy            = "round-robin"
		k8sDiscoveryType         = "k8s"
		defaultCollectorInterval = 15
		localhostURL             = "http://localhost"
		redisPort                = 6379
		kvMatchPath              = "/kv"
	)

	config := &Config{
		Strategy: validStrategy,
		Discovery: DiscoveryConfig{
			Type:     k8sDiscoveryType,
			Interval: negativeInterval,
		},
		Collector: CollectorConfig{
			Interval: defaultCollectorInterval,
		},
		KVManager: KVManagerConfig{
			URL:       localhostURL,
			Port:      redisPort,
			MatchPath: kvMatchPath,
		},
	}

	// when
	err := config.Validate()

	// then
	if err == nil {
		t.Error("Validate() should return error when discovery interval is negative")
	}
	if err != nil && !strings.Contains(err.Error(), "服务发现间隔必须大于0") {
		t.Errorf("Error message should contain '服务发现间隔必须大于0', got: %s", err.Error())
	}
}

func TestConfigValidateZeroCollectorInterval(t *testing.T) {
	// given
	config := &Config{
		Strategy: "round-robin",
		Discovery: DiscoveryConfig{
			Type:     "k8s",
			Interval: 30,
		},
		Collector: CollectorConfig{
			Interval: 0,
		},
		KVManager: KVManagerConfig{
			URL:       "http://localhost",
			Port:      6379,
			MatchPath: "/kv",
		},
	}

	// when
	err := config.Validate()

	// then
	if err == nil {
		t.Error("Validate() should return error when collector interval is zero")
	}
	if err != nil && !strings.Contains(err.Error(), "指标收集间隔必须大于0") {
		t.Errorf("Error message should contain '指标收集间隔必须大于0', got: %s", err.Error())
	}
}

func TestConfigValidateEmptyKVManagerURL(t *testing.T) {
	// given
	config := &Config{
		Strategy: "round-robin",
		Discovery: DiscoveryConfig{
			Type:     "k8s",
			Interval: 30,
		},
		Collector: CollectorConfig{
			Interval: 15,
		},
		KVManager: KVManagerConfig{
			URL:       "",
			Port:      6379,
			MatchPath: "/kv",
		},
	}

	// when
	err := config.Validate()

	// then
	if err == nil {
		t.Error("Validate() should return error when kvmanager url is empty")
	}
	if err != nil && !strings.Contains(err.Error(), "KV管理器URL不能为空") {
		t.Errorf("Error message should contain 'KV管理器URL不能为空', got: %s", err.Error())
	}
}

func TestConfigValidateZeroKVManagerPort(t *testing.T) {
	// given
	config := &Config{
		Strategy: "round-robin",
		Discovery: DiscoveryConfig{
			Type:     "k8s",
			Interval: 30,
		},
		Collector: CollectorConfig{
			Interval: 15,
		},
		KVManager: KVManagerConfig{
			URL:       "http://localhost",
			Port:      0,
			MatchPath: "/kv",
		},
	}

	// when
	err := config.Validate()

	// then
	if err == nil {
		t.Error("Validate() should return error when kvmanager port is zero")
	}
	if err != nil && !strings.Contains(err.Error(), "KV管理器端口必须大于0") {
		t.Errorf("Error message should contain 'KV管理器端口必须大于0', got: %s", err.Error())
	}
}

func TestConfigValidateNegativeKVManagerPort(t *testing.T) {
	// given
	config := &Config{
		Strategy: "round-robin",
		Discovery: DiscoveryConfig{
			Type:     "k8s",
			Interval: 30,
		},
		Collector: CollectorConfig{
			Interval: 15,
		},
		KVManager: KVManagerConfig{
			URL:       "http://localhost",
			Port:      -1,
			MatchPath: "/kv",
		},
	}

	// when
	err := config.Validate()

	// then
	if err == nil {
		t.Error("Validate() should return error when kvmanager port is negative")
	}
	if err != nil && !strings.Contains(err.Error(), "KV管理器端口必须大于0") {
		t.Errorf("Error message should contain 'KV管理器端口必须大于0', got: %s", err.Error())
	}
}

func TestConfigValidateEmptyKVManagerMatchPath(t *testing.T) {
	// given
	config := &Config{
		Strategy: "round-robin",
		Discovery: DiscoveryConfig{
			Type:     "k8s",
			Interval: 30,
		},
		Collector: CollectorConfig{
			Interval: 15,
		},
		KVManager: KVManagerConfig{
			URL:       "http://localhost",
			Port:      6379,
			MatchPath: "",
		},
	}

	// when
	err := config.Validate()

	// then
	if err == nil {
		t.Error("Validate() should return error when kvmanager match path is empty")
	}
	if err != nil && !strings.Contains(err.Error(), "KV管理器匹配路径不能为空") {
		t.Errorf("Error message should contain 'KV管理器匹配路径不能为空', got: %s", err.Error())
	}
}

func TestConfigGetStrategyType(t *testing.T) {
	// given
	config := &Config{Strategy: "test-strategy"}

	// when
	result := config.GetStrategyType()

	// then
	if result != "test-strategy" {
		t.Errorf("GetStrategyType() = %s, expected 'test-strategy'", result)
	}
}

func TestDiscoveryConfigGetterMethods(t *testing.T) {
	t.Run("get_service_discovery_type", func(t *testing.T) {
		// given
		discovery := &DiscoveryConfig{Type: "k8s"}

		// when
		result := discovery.GetServiceDiscoveryType()

		// then
		if result != "k8s" {
			t.Errorf("GetServiceDiscoveryType() = %s, expected 'k8s'", result)
		}
	})

	t.Run("get_service_discovery_interval", func(t *testing.T) {
		// given
		discovery := &DiscoveryConfig{Interval: 60}

		// when
		result := discovery.GetServiceDiscoveryInterval()

		// then
		expectedInterval := 60
		if result != expectedInterval {
			t.Errorf("GetServiceDiscoveryInterval() = %d, expected %d", result, expectedInterval)
		}
	})
}

func TestCollectorConfigGetterMethods(t *testing.T) {
	t.Run("get_metric_collector_interval", func(t *testing.T) {
		// given
		collector := &CollectorConfig{Interval: 30}

		// when
		result := collector.GetMetricCollectorInterval()

		// then
		expectedInterval := 30
		if result != expectedInterval {
			t.Errorf("GetMetricCollectorInterval() = %d, expected %d", result, expectedInterval)
		}
	})

	t.Run("get_metric_collector_type", func(t *testing.T) {
		// given
		collector := &CollectorConfig{Type: "prometheus"}

		// when
		result := collector.GetMetricCollectorType()

		// then
		if result != "prometheus" {
			t.Errorf("GetMetricCollectorType() = %s, expected 'prometheus'", result)
		}
	})
}

func TestKVManagerConfigGetterMethods(t *testing.T) {
	t.Run("get_kv_manager_url", func(t *testing.T) {
		// given
		kvManager := &KVManagerConfig{URL: "http://test.com"}

		// when
		result := kvManager.GetKVManagerURL()

		// then
		if result != "http://test.com" {
			t.Errorf("GetKVManagerURL() = %s, expected 'http://test.com'", result)
		}
	})

	t.Run("get_kv_manager_port", func(t *testing.T) {
		// given
		kvManager := &KVManagerConfig{Port: 8080}

		// when
		result := kvManager.GetKVManagerPort()

		// then
		expectedPort := 8080
		if result != expectedPort {
			t.Errorf("GetKVManagerPort() = %d, expected %d", result, expectedPort)
		}
	})

	t.Run("get_kv_manager_match_path", func(t *testing.T) {
		// given
		kvManager := &KVManagerConfig{MatchPath: "/api/kv"}

		// when
		result := kvManager.GetKVManagerMatchPath()

		// then
		if result != "/api/kv" {
			t.Errorf("GetKVManagerMatchPath() = %s, expected '/api/kv'", result)
		}
	})
}

func TestConfigIntegration(t *testing.T) {
	t.Run("load_and_validate_config_flow", testConfigIntegrationLoadAndValidateConfigFlow)
}

func testConfigIntegrationLoadAndValidateConfigFlow(t *testing.T) {
	t.Helper()
	// given
	tempFile := createIntegrationTestConfigFile(t)
	defer os.Remove(tempFile.Name())

	// when
	config, err := LoadConfigFromFile(tempFile.Name())

	// then
	assertIntegrationConfigLoadedSuccessfully(t, config, err)
	assertIntegrationConfigValidation(t, config)
	assertIntegrationConfigGetterMethods(t, config)
}

func createIntegrationTestConfigFile(t *testing.T) *os.File {
	t.Helper()

	const integrationTestYAML = `
namespace: integration-test
strategy: test-strategy
discovery:
  type: test
  interval: 45
collector:
  type: test
  interval: 20
kvmanager:
  url: http://integration-test
  port: 9999
  matchPath: /test
timeout: 60
`
	tempFile, err := os.CreateTemp("", "integration-test-*.yaml")
	if err != nil {
		t.Fatalf("Failed to create temp file: %v", err)
	}

	_, err = tempFile.WriteString(integrationTestYAML)
	if err != nil {
		t.Fatalf("Failed to write to temp file: %v", err)
	}
	if err := tempFile.Close(); err != nil {
		t.Fatalf("Failed to close temp file: %v", err)
	}

	return tempFile
}

func assertIntegrationConfigLoadedSuccessfully(t *testing.T, config *Config, err error) {
	t.Helper()

	if err != nil {
		t.Errorf("LoadConfigFromFile() failed: %v", err)
	}

	if config == nil {
		t.Fatalf("LoadConfigFromFile() returned nil config")
	}
}

func assertIntegrationConfigValidation(t *testing.T, config *Config) {
	t.Helper()

	err := config.Validate()
	if err != nil {
		t.Errorf("Config validation failed: %v", err)
	}
}

func assertIntegrationConfigGetterMethods(t *testing.T, config *Config) {
	t.Helper()

	const expectedStrategy = "test-strategy"
	if config.GetStrategyType() != expectedStrategy {
		t.Errorf("GetStrategyType() = %s, expected %s", config.GetStrategyType(), expectedStrategy)
	}

	const expectedDiscoveryType = "test"
	if config.Discovery.GetServiceDiscoveryType() != expectedDiscoveryType {
		t.Errorf("GetServiceDiscoveryType() = %s, expected %s",
			config.Discovery.GetServiceDiscoveryType(), expectedDiscoveryType)
	}

	const expectedDiscoveryInterval = 45
	if config.Discovery.GetServiceDiscoveryInterval() != expectedDiscoveryInterval {
		t.Errorf("GetServiceDiscoveryInterval() = %d, expected %d",
			config.Discovery.GetServiceDiscoveryInterval(), expectedDiscoveryInterval)
	}

	const expectedCollectorType = "test"
	if config.Collector.GetMetricCollectorType() != expectedCollectorType {
		t.Errorf("GetMetricCollectorType() = %s, expected %s",
			config.Collector.GetMetricCollectorType(), expectedCollectorType)
	}

	const expectedCollectorInterval = 20
	if config.Collector.GetMetricCollectorInterval() != expectedCollectorInterval {
		t.Errorf("GetMetricCollectorInterval() = %d, expected %d",
			config.Collector.GetMetricCollectorInterval(), expectedCollectorInterval)
	}

	const expectedKVManagerURL = "http://integration-test"
	if config.KVManager.GetKVManagerURL() != expectedKVManagerURL {
		t.Errorf("GetKVManagerURL() = %s, expected %s",
			config.KVManager.GetKVManagerURL(), expectedKVManagerURL)
	}

	const expectedKVManagerPort = 9999
	if config.KVManager.GetKVManagerPort() != expectedKVManagerPort {
		t.Errorf("GetKVManagerPort() = %d, expected %d",
			config.KVManager.GetKVManagerPort(), expectedKVManagerPort)
	}

	const expectedKVManagerMatchPath = "/test"
	if config.KVManager.GetKVManagerMatchPath() != expectedKVManagerMatchPath {
		t.Errorf("GetKVManagerMatchPath() = %s, expected %s",
			config.KVManager.GetKVManagerMatchPath(), expectedKVManagerMatchPath)
	}
}
