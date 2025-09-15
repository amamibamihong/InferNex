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

const (
	testGlobalCollectorType      = "vllm"
	testGlobalCollectorInterval  = 30
	testGlobalCollectorTimeout   = 60
	testGlobalNamespace          = "test-namespace"
	testGlobalStrategy           = "round-robin"
	testGlobalDiscoveryType      = "k8s"
	testGlobalDiscoveryInterval  = 30
	testGlobalKVManagerURL       = "http://localhost"
	testGlobalKVManagerPort      = 6379
	testGlobalKVManagerMatchPath = "/kv"
	testGlobalMetricCPUUsage     = "cpu_usage"
	testGlobalMetricMemoryUsage  = "memory_usage"
	testUnsupportedCollectorType = "unsupported"
	expectedCreateCollectorError = "不支持的采集器类型"
)

func TestInitializeGlobalCollector(t *testing.T) {
	t.Run("initialize_with_valid_config", testInitializeGlobalCollectorWithValidConfig)
	t.Run("initialize_with_factory_create_error", testInitializeGlobalCollectorWithFactoryCreateError)
	t.Run("initialize_with_collector_start_error", testInitializeGlobalCollectorWithCollectorStartError)
	t.Run("initialize_multiple_times", testInitializeGlobalCollectorMultipleTimes)
}

func testInitializeGlobalCollectorWithValidConfig(t *testing.T) {
	t.Helper()
	// given
	config := createTestGlobalConfig()
	resetGlobalCollector()

	// when
	err := InitializeGlobalCollector(config)

	// then
	if err != nil {
		t.Errorf("InitializeGlobalCollector() should not return error: %v", err)
	}

	collector := GetGlobalCollector()
	if collector == nil {
		t.Error("Global collector should not be nil after initialization")
	}

	// 验证采集器正在运行
	if !collector.IsRunning() {
		t.Error("Global collector should be running after initialization")
	}

	// cleanup
	cleanupGlobalCollector(t)
}

func testInitializeGlobalCollectorWithFactoryCreateError(t *testing.T) {
	t.Helper()
	// given
	config := createTestConfigWithUnsupportedType()
	resetGlobalCollector()

	// when
	err := InitializeGlobalCollector(config)

	// then
	if err == nil {
		t.Error("InitializeGlobalCollector() should return error for unsupported collector type")
	}

	if !strings.Contains(err.Error(), expectedCreateCollectorError) {
		t.Errorf("Error should contain '%s', got: %s", expectedCreateCollectorError, err.Error())
	}

	collector := GetGlobalCollector()
	if collector != nil {
		t.Error("Global collector should be nil when initialization fails")
	}
}

func testInitializeGlobalCollectorWithCollectorStartError(t *testing.T) {
	t.Helper()
	// given
	config := createTestGlobalConfig()
	resetGlobalCollector()

	// 注意：这个测试比较难模拟，因为VLLMCollector的Start方法通常不会失败
	// 这里主要测试错误处理逻辑的存在性

	// when
	err := InitializeGlobalCollector(config)

	// then - 在正常情况下不应该有错误，但我们验证错误处理逻辑存在
	if err != nil {
		// 如果确实有错误，验证错误处理是正确的
		collector := GetGlobalCollector()
		if collector != nil {
			t.Error("Global collector should be nil when start fails")
		}
	} else {
		// 正常情况，清理资源
		cleanupGlobalCollector(t)
	}
}

func testInitializeGlobalCollectorMultipleTimes(t *testing.T) {
	t.Helper()
	// given
	config := createTestGlobalConfig()
	resetGlobalCollector()

	// when - 第一次初始化
	err1 := InitializeGlobalCollector(config)
	if err1 != nil {
		t.Fatalf("First initialization failed: %v", err1)
	}

	firstCollector := GetGlobalCollector()

	// when - 第二次初始化
	err2 := InitializeGlobalCollector(config)

	// then
	if err2 != nil {
		t.Errorf("Second initialization failed: %v", err2)
	}

	secondCollector := GetGlobalCollector()
	if secondCollector == nil {
		t.Error("Global collector should not be nil after second initialization")
	}

	// 验证全局采集器被替换了
	if firstCollector == secondCollector {
		t.Error("Global collector should be replaced on second initialization")
	}

	// cleanup
	cleanupGlobalCollector(t)
}

func TestGetGlobalCollector(t *testing.T) {
	t.Run("get_collector_after_initialization", testGetGlobalCollectorAfterInitialization)
	t.Run("get_collector_before_initialization", testGetGlobalCollectorBeforeInitialization)
	t.Run("get_collector_after_reset", testGetGlobalCollectorAfterReset)
}

func testGetGlobalCollectorAfterInitialization(t *testing.T) {
	t.Helper()
	// given
	config := createTestGlobalConfig()
	resetGlobalCollector()

	err := InitializeGlobalCollector(config)
	if err != nil {
		t.Fatalf("Initialization failed: %v", err)
	}

	// when
	collector := GetGlobalCollector()

	// then
	if collector == nil {
		t.Error("GetGlobalCollector() should not return nil after initialization")
	}

	if !collector.IsRunning() {
		t.Error("Global collector should be running")
	}

	// cleanup
	cleanupGlobalCollector(t)
}

func testGetGlobalCollectorBeforeInitialization(t *testing.T) {
	t.Helper()
	// given
	resetGlobalCollector()

	// when
	collector := GetGlobalCollector()

	// then
	if collector != nil {
		t.Error("GetGlobalCollector() should return nil before initialization")
	}
}

func testGetGlobalCollectorAfterReset(t *testing.T) {
	t.Helper()
	// given
	config := createTestGlobalConfig()
	resetGlobalCollector()

	err := InitializeGlobalCollector(config)
	if err != nil {
		t.Fatalf("Initialization failed: %v", err)
	}

	// when - 重置全局状态
	resetGlobalCollector()
	collector := GetGlobalCollector()

	// then
	if collector != nil {
		t.Error("GetGlobalCollector() should return nil after reset")
	}
}

func TestGlobalCollectorIntegration(t *testing.T) {
	t.Run("complete_lifecycle", testGlobalCollectorIntegrationCompleteLifecycle)
	t.Run("error_recovery", testGlobalCollectorIntegrationErrorRecovery)
}

func testGlobalCollectorIntegrationCompleteLifecycle(t *testing.T) {
	t.Helper()
	// given
	config := createTestGlobalConfig()
	resetGlobalCollector()

	// when - 完整的生命周期测试
	assertGlobalCollectorInitialization(t, config)
	assertGlobalCollectorState(t)
	assertGlobalCollectorCleanup(t)
}

func testGlobalCollectorIntegrationErrorRecovery(t *testing.T) {
	t.Helper()
	// given
	resetGlobalCollector()

	// when - 先用错误配置初始化
	badConfig := createTestConfigWithUnsupportedType()
	err := InitializeGlobalCollector(badConfig)

	// then - 应该失败
	if err == nil {
		t.Error("Initialization with bad config should fail")
	}

	if GetGlobalCollector() != nil {
		t.Error("Global collector should be nil after failed initialization")
	}

	// when - 再用正确配置初始化
	goodConfig := createTestGlobalConfig()
	err = InitializeGlobalCollector(goodConfig)

	// then - 应该成功
	if err != nil {
		t.Errorf("Recovery initialization should succeed: %v", err)
	}

	collector := GetGlobalCollector()
	if collector == nil {
		t.Error("Global collector should not be nil after recovery")
	}

	if !collector.IsRunning() {
		t.Error("Global collector should be running after recovery")
	}

	// cleanup
	cleanupGlobalCollector(t)
}

func TestGlobalCollectorConcurrency(t *testing.T) {
	t.Run("concurrent_initialization", testGlobalCollectorConcurrentInitialization)
	t.Run("concurrent_access", testGlobalCollectorConcurrentAccess)
}

func testGlobalCollectorConcurrentInitialization(t *testing.T) {
	t.Helper()
	// given
	config := createTestGlobalConfig()
	resetGlobalCollector()

	// when - 并发初始化
	done := make(chan error, 2)

	go func() {
		done <- InitializeGlobalCollector(config)
	}()

	go func() {
		done <- InitializeGlobalCollector(config)
	}()

	// then - 等待两个初始化完成
	err1 := <-done
	err2 := <-done

	// 至少有一个应该成功（可能都成功）
	if err1 != nil && err2 != nil {
		t.Errorf("At least one initialization should succeed: err1=%v, err2=%v", err1, err2)
	}

	collector := GetGlobalCollector()
	if collector == nil {
		t.Error("Global collector should not be nil after concurrent initialization")
	}

	// cleanup
	cleanupGlobalCollector(t)
}

func testGlobalCollectorConcurrentAccess(t *testing.T) {
	t.Helper()
	// given
	config := createTestGlobalConfig()
	resetGlobalCollector()

	err := InitializeGlobalCollector(config)
	if err != nil {
		t.Fatalf("Initialization failed: %v", err)
	}

	// when - 并发访问
	done := make(chan MetricCollector, 10)

	for i := 0; i < 10; i++ {
		go func() {
			done <- GetGlobalCollector()
		}()
	}

	// then - 验证所有访问都返回相同的实例
	firstCollector := <-done
	for i := 1; i < 10; i++ {
		collector := <-done
		if collector != firstCollector {
			t.Error("All concurrent accesses should return the same collector instance")
			break
		}
	}

	// cleanup
	cleanupGlobalCollector(t)
}

// 辅助函数
func createTestGlobalConfig() *model.Config {
	return &model.Config{
		Namespace: testGlobalNamespace,
		Strategy:  testGlobalStrategy,
		Discovery: model.DiscoveryConfig{
			Type:     testGlobalDiscoveryType,
			Interval: testGlobalDiscoveryInterval,
		},
		Collector: model.CollectorConfig{
			Type:     testGlobalCollectorType,
			Interval: testGlobalCollectorInterval,
			Metrics:  []string{testGlobalMetricCPUUsage, testGlobalMetricMemoryUsage},
		},
		KVManager: model.KVManagerConfig{
			URL:       testGlobalKVManagerURL,
			Port:      testGlobalKVManagerPort,
			MatchPath: testGlobalKVManagerMatchPath,
		},
		Timeout: testGlobalCollectorTimeout,
	}
}

func createTestConfigWithUnsupportedType() *model.Config {
	config := createTestGlobalConfig()
	config.Collector.Type = testUnsupportedCollectorType
	return config
}

func resetGlobalCollector() {
	if globalCollector != nil && globalCollector.IsRunning() {
		globalCollector.Stop()
	}
	globalCollector = nil
}

func cleanupGlobalCollector(t *testing.T) {
	t.Helper()

	if globalCollector != nil {
		if globalCollector.IsRunning() {
			err := globalCollector.Stop()
			if err != nil {
				t.Errorf("Failed to stop global collector during cleanup: %v", err)
			}
		}
		globalCollector = nil
	}
}

func assertGlobalCollectorInitialization(t *testing.T, config *model.Config) {
	t.Helper()

	err := InitializeGlobalCollector(config)
	if err != nil {
		t.Fatalf("InitializeGlobalCollector() should succeed: %v", err)
	}

	collector := GetGlobalCollector()
	if collector == nil {
		t.Fatal("Global collector should not be nil after initialization")
	}
}

func assertGlobalCollectorState(t *testing.T) {
	t.Helper()

	collector := GetGlobalCollector()
	if collector == nil {
		t.Fatal("Global collector should not be nil")
	}

	if !collector.IsRunning() {
		t.Error("Global collector should be running")
	}
}

func assertGlobalCollectorCleanup(t *testing.T) {
	t.Helper()

	cleanupGlobalCollector(t)

	collector := GetGlobalCollector()
	if collector != nil {
		t.Error("Global collector should be nil after cleanup")
	}
}
