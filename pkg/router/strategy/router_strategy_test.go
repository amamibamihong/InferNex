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

package strategy

import (
	"strings"
	"testing"

	"hermes-router/pkg/router/model"
)

const (
	roundRobinStrategyType = "round-robin"
	kvAwareStrategyType    = "kv-aware"
	unknownStrategyType    = "unknown-strategy"
	unknownStrategyMsg     = "unknown strategy"
)

func TestRouteStrategyFactoryCreateStrategy(t *testing.T) {
	t.Run("create_round_robin_strategy", testRouteStrategyFactoryCreateStrategyCreateRoundRobinStrategy)
	t.Run("create_kv_aware_strategy", testRouteStrategyFactoryCreateStrategyCreateKVAwareStrategy)
	t.Run("create_unknown_strategy", testRouteStrategyFactoryCreateStrategyCreateUnknownStrategy)
}

func testRouteStrategyFactoryCreateStrategyCreateRoundRobinStrategy(t *testing.T) {
	t.Helper()

	// given
	factory := RouteStrategyFactory{}
	config := createRoundRobinConfig()

	// when
	strategy, err := factory.CreateStrategy(config)

	// then
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if strategy == nil {
		t.Fatal("Strategy should not be nil")
	}

	// 验证返回的策略类型
	_, ok := strategy.(*RoundRobinStrategy)
	if !ok {
		t.Error("Expected RoundRobinStrategy type")
	}
}

func testRouteStrategyFactoryCreateStrategyCreateKVAwareStrategy(t *testing.T) {
	t.Helper()

	// given
	factory := RouteStrategyFactory{}
	config := createKVAwareConfig()

	// when
	strategy, err := factory.CreateStrategy(config)

	// then
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if strategy == nil {
		t.Fatal("Strategy should not be nil")
	}

	// 验证返回的策略类型
	_, ok := strategy.(*KVAwareStrategy)
	if !ok {
		t.Error("Expected KVAwareStrategy type")
	}
}

func testRouteStrategyFactoryCreateStrategyCreateUnknownStrategy(t *testing.T) {
	t.Helper()

	// given
	factory := RouteStrategyFactory{}
	config := createUnknownStrategyConfig()

	// when
	strategy, err := factory.CreateStrategy(config)

	// then
	if err == nil {
		t.Error("Expected error for unknown strategy, got nil")
	}
	if !strings.Contains(err.Error(), unknownStrategyMsg) {
		t.Errorf("Expected error message to contain %q, got %q", unknownStrategyMsg, err.Error())
	}
	if strategy != nil {
		t.Errorf("Expected nil strategy, got %v", strategy)
	}
}

func TestInitializeGlobalStrategy(t *testing.T) {
	t.Run("initialize_with_round_robin_config", testInitializeGlobalStrategyInitializeWithRoundRobinConfig)
	t.Run("initialize_with_kv_aware_config", testInitializeGlobalStrategyInitializeWithKVAwareConfig)
	t.Run("initialize_with_invalid_config", testInitializeGlobalStrategyInitializeWithInvalidConfig)
	t.Run("reinitialize_strategy", testInitializeGlobalStrategyReinitializeStrategy)
}

func testInitializeGlobalStrategyInitializeWithRoundRobinConfig(t *testing.T) {
	t.Helper()

	// given
	resetGlobalStrategy()
	config := createRoundRobinConfig()

	// when
	err := InitializeGlobalStrategy(config)

	// then
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if !IsStrategyInitialized() {
		t.Error("Strategy should be initialized")
	}

	strategy := GetGlobalStrategy()
	if strategy == nil {
		t.Fatal("Global strategy should not be nil")
	}

	_, ok := strategy.(*RoundRobinStrategy)
	if !ok {
		t.Error("Expected RoundRobinStrategy type")
	}
}

func testInitializeGlobalStrategyInitializeWithKVAwareConfig(t *testing.T) {
	t.Helper()

	// given
	resetGlobalStrategy()
	config := createKVAwareConfig()

	// when
	err := InitializeGlobalStrategy(config)

	// then
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if !IsStrategyInitialized() {
		t.Error("Strategy should be initialized")
	}

	strategy := GetGlobalStrategy()
	if strategy == nil {
		t.Fatal("Global strategy should not be nil")
	}

	_, ok := strategy.(*KVAwareStrategy)
	if !ok {
		t.Error("Expected KVAwareStrategy type")
	}
}

func testInitializeGlobalStrategyInitializeWithInvalidConfig(t *testing.T) {
	t.Helper()

	// given
	resetGlobalStrategy()
	config := createUnknownStrategyConfig()

	// when
	err := InitializeGlobalStrategy(config)

	// then
	if err == nil {
		t.Error("Expected error for invalid config, got nil")
	}
	if !strings.Contains(err.Error(), unknownStrategyMsg) {
		t.Errorf("Expected error message to contain %q, got %q", unknownStrategyMsg, err.Error())
	}
	if IsStrategyInitialized() {
		t.Error("Strategy should not be initialized after error")
	}
	if GetGlobalStrategy() != nil {
		t.Error("Global strategy should be nil after initialization failure")
	}
}

func testInitializeGlobalStrategyReinitializeStrategy(t *testing.T) {
	t.Helper()

	// given
	resetGlobalStrategy()
	roundRobinConfig := createRoundRobinConfig()
	kvAwareConfig := createKVAwareConfig()

	// 首次初始化
	err := InitializeGlobalStrategy(roundRobinConfig)
	if err != nil {
		t.Fatalf("First initialization failed: %v", err)
	}

	// when - 重新初始化
	err = InitializeGlobalStrategy(kvAwareConfig)

	// then
	if err != nil {
		t.Fatalf("Re-initialization failed: %v", err)
	}
	if !IsStrategyInitialized() {
		t.Error("Strategy should remain initialized after re-initialization")
	}

	strategy := GetGlobalStrategy()
	_, ok := strategy.(*KVAwareStrategy)
	if !ok {
		t.Error("Expected strategy to be updated to KVAwareStrategy after re-initialization")
	}
}

func TestGetGlobalStrategy(t *testing.T) {
	t.Run("get_strategy_when_initialized", testGetGlobalStrategyGetStrategyWhenInitialized)
	t.Run("get_strategy_when_not_initialized", testGetGlobalStrategyGetStrategyWhenNotInitialized)
}

func testGetGlobalStrategyGetStrategyWhenInitialized(t *testing.T) {
	t.Helper()

	// given
	resetGlobalStrategy()
	config := createRoundRobinConfig()
	err := InitializeGlobalStrategy(config)
	if err != nil {
		t.Fatalf("Initialization failed: %v", err)
	}

	// when
	strategy := GetGlobalStrategy()

	// then
	if strategy == nil {
		t.Error("Expected strategy to be non-nil when initialized")
	}
}

func testGetGlobalStrategyGetStrategyWhenNotInitialized(t *testing.T) {
	t.Helper()

	// given
	resetGlobalStrategy()

	// when
	strategy := GetGlobalStrategy()

	// then
	if strategy != nil {
		t.Error("Expected strategy to be nil when not initialized")
	}
}

func TestIsStrategyInitialized(t *testing.T) {
	t.Run("check_when_initialized", testIsStrategyInitializedCheckWhenInitialized)
	t.Run("check_when_not_initialized", testIsStrategyInitializedCheckWhenNotInitialized)
	t.Run("check_after_failed_initialization", testIsStrategyInitializedCheckAfterFailedInitialization)
}

func testIsStrategyInitializedCheckWhenInitialized(t *testing.T) {
	t.Helper()

	// given
	resetGlobalStrategy()
	config := createRoundRobinConfig()
	err := InitializeGlobalStrategy(config)
	if err != nil {
		t.Fatalf("Initialization failed: %v", err)
	}

	// when
	isInitialized := IsStrategyInitialized()

	// then
	if !isInitialized {
		t.Error("Expected strategy to be initialized")
	}
}

func testIsStrategyInitializedCheckWhenNotInitialized(t *testing.T) {
	t.Helper()

	// given
	resetGlobalStrategy()

	// when
	isInitialized := IsStrategyInitialized()

	// then
	if isInitialized {
		t.Error("Expected strategy to not be initialized")
	}
}

func testIsStrategyInitializedCheckAfterFailedInitialization(t *testing.T) {
	t.Helper()

	// given
	resetGlobalStrategy()
	invalidConfig := createUnknownStrategyConfig()
	InitializeGlobalStrategy(invalidConfig) // 故意失败

	// when
	isInitialized := IsStrategyInitialized()

	// then
	if isInitialized {
		t.Error("Expected strategy to not be initialized after failed initialization")
	}
}

func TestStrategyIntegration(t *testing.T) {
	t.Run("end_to_end_round_robin_selection", testStrategyIntegrationEndToEndRoundRobinSelection)
}

func testStrategyIntegrationEndToEndRoundRobinSelection(t *testing.T) {
	t.Helper()

	// given
	resetGlobalStrategy()
	config := createRoundRobinConfig()
	err := InitializeGlobalStrategy(config)
	if err != nil {
		t.Fatalf("Initialization failed: %v", err)
	}

	strategy := GetGlobalStrategy()
	serviceList := createTestServiceList()
	request := createTestRequest()

	// when
	selectedService, err := strategy.SelectService(serviceList, request)

	// then
	if err != nil {
		t.Fatalf("Service selection failed: %v", err)
	}
	if selectedService == nil {
		t.Fatal("Selected service should not be nil")
	}

	// 验证选择的服务在服务列表中
	isValidService := false
	for _, service := range serviceList {
		if selectedService.IP == service.IP && selectedService.Port == service.Port {
			isValidService = true
			break
		}
	}
	if !isValidService {
		t.Error("Selected service is not in the provided service list")
	}
}

// 辅助函数
func createRoundRobinConfig() *model.Config {
	return &model.Config{
		Strategy: roundRobinStrategyType,
	}
}

func createKVAwareConfig() *model.Config {
	return &model.Config{
		Strategy: kvAwareStrategyType,
	}
}

func createUnknownStrategyConfig() *model.Config {
	return &model.Config{
		Strategy: unknownStrategyType,
	}
}

func createTestServiceList() []model.Service {
	return []model.Service{
		{
			Name: "test-service-1",
			IP:   "192.168.1.100",
			Port: 8080,
		},
		{
			Name: "test-service-2",
			IP:   "192.168.1.101",
			Port: 8080,
		},
	}
}

func createTestRequest() *model.ChatCompletionRequest {
	return &model.ChatCompletionRequest{
		Model: "test-model",
		Messages: []model.ChatMessage{
			{
				Role:    "user",
				Content: "test message",
			},
		},
	}
}

func resetGlobalStrategy() {
	globalStrategy = nil
}
