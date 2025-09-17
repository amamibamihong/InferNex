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
	"sync"
	"sync/atomic"
	"testing"

	"hermes-router/pkg/router/model"
)

const (
	testServiceIP1          = "192.168.1.1"
	testServiceIP2          = "192.168.1.2"
	testServiceIP3          = "192.168.1.3"
	testServicePort         = 8080
	testServiceName1        = "service1"
	testServiceName2        = "service2"
	testServiceName3        = "service3"
	testModel               = "test-model"
	testChatContent         = "test message"
	testUserRole            = "user"
	noServiceAvailableMsg   = "no service available"
	expectedConcurrentCount = 100
	largeIndexOffset        = 1000
)

func TestNewRoundRobinStrategy(t *testing.T) {
	t.Run("create_strategy_with_valid_config", testNewRoundRobinStrategyCreateStrategyWithValidConfig)
	t.Run("create_strategy_with_nil_config", testNewRoundRobinStrategyCreateStrategyWithNilConfig)
}

func testNewRoundRobinStrategyCreateStrategyWithValidConfig(t *testing.T) {
	t.Helper()

	// given
	config := createTestConfig()

	// when
	strategy := NewRoundRobinStrategy(config)

	// then
	if strategy == nil {
		t.Fatal("Strategy should not be nil")
	}
	if strategy.config != config {
		t.Error("Strategy config should match the provided config")
	}
}

func testNewRoundRobinStrategyCreateStrategyWithNilConfig(t *testing.T) {
	t.Helper()

	// when
	strategy := NewRoundRobinStrategy(nil)

	// then
	if strategy == nil {
		t.Fatal("Strategy should not be nil even with nil config")
	}
	if strategy.config != nil {
		t.Error("Strategy config should be nil when nil config is provided")
	}
}

func TestRoundRobinStrategySelectService(t *testing.T) {
	t.Run("select_from_single_service", testRoundRobinStrategySelectServiceSelectFromSingleService)
	t.Run("select_from_multiple_services", testRoundRobinStrategySelectServiceSelectFromMultipleServices)
	t.Run("select_from_empty_service_list", testRoundRobinStrategySelectServiceSelectFromEmptyServiceList)
	t.Run("select_with_nil_request", testRoundRobinStrategySelectServiceSelectWithNilRequest)
	t.Run("round_robin_order_verification", testRoundRobinStrategySelectServiceRoundRobinOrderVerification)
	t.Run("concurrent_selection", testRoundRobinStrategySelectServiceConcurrentSelection)
	t.Run("index_overflow_handling", testRoundRobinStrategySelectServiceIndexOverflowHandling)
}

func testRoundRobinStrategySelectServiceSelectFromSingleService(t *testing.T) {
	t.Helper()

	// given
	resetGlobalIndex()
	config := createTestConfig()
	strategy := NewRoundRobinStrategy(config)
	serviceList := createSingleServiceList()
	request := createTestChatRequest()

	// when
	selectedService, err := strategy.SelectService(serviceList, request)

	// then
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if selectedService == nil {
		t.Fatal("Selected service should not be nil")
	}
	if selectedService.IP != testServiceIP1 {
		t.Errorf("Expected service IP %s, got %s", testServiceIP1, selectedService.IP)
	}
}

func testRoundRobinStrategySelectServiceSelectFromMultipleServices(t *testing.T) {
	t.Helper()

	// given
	resetGlobalIndex()
	config := createTestConfig()
	strategy := NewRoundRobinStrategy(config)
	serviceList := createMultipleServiceList()
	request := createTestChatRequest()

	// when
	selectedService, err := strategy.SelectService(serviceList, request)

	// then
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if selectedService == nil {
		t.Fatal("Selected service should not be nil")
	}

	// 验证选择的服务是列表中的一个
	isValidService := false
	for _, service := range serviceList {
		if selectedService.IP == service.IP {
			isValidService = true
			break
		}
	}
	if !isValidService {
		t.Errorf("Selected service IP %s is not in the service list", selectedService.IP)
	}
}

func testRoundRobinStrategySelectServiceSelectFromEmptyServiceList(t *testing.T) {
	t.Helper()

	// given
	config := createTestConfig()
	strategy := NewRoundRobinStrategy(config)
	var emptyServiceList []model.Service
	request := createTestChatRequest()

	// when
	selectedService, err := strategy.SelectService(emptyServiceList, request)

	// then
	if err == nil {
		t.Error("Expected error for empty service list, got nil")
	}
	if !strings.Contains(err.Error(), noServiceAvailableMsg) {
		t.Errorf("Expected error message to contain %q, got %q", noServiceAvailableMsg, err.Error())
	}
	if selectedService != nil {
		t.Errorf("Expected nil service, got %v", selectedService)
	}
}

func testRoundRobinStrategySelectServiceSelectWithNilRequest(t *testing.T) {
	t.Helper()

	// given
	resetGlobalIndex()
	config := createTestConfig()
	strategy := NewRoundRobinStrategy(config)
	serviceList := createMultipleServiceList()

	// when
	selectedService, err := strategy.SelectService(serviceList, nil)

	// then
	if err != nil {
		t.Fatalf("Expected no error with nil request, got %v", err)
	}
	if selectedService == nil {
		t.Fatal("Selected service should not be nil")
	}
}

func testRoundRobinStrategySelectServiceRoundRobinOrderVerification(t *testing.T) {
	t.Helper()

	// given
	resetGlobalIndex()
	config := createTestConfig()
	strategy := NewRoundRobinStrategy(config)
	serviceList := createMultipleServiceList()
	request := createTestChatRequest()

	// when & then
	expectedIPs := []string{testServiceIP1, testServiceIP2, testServiceIP3}

	for i := 0; i < len(expectedIPs); i++ {
		selectedService, err := strategy.SelectService(serviceList, request)
		if err != nil {
			t.Fatalf("Unexpected error at iteration %d: %v", i, err)
		}
		if selectedService.IP != expectedIPs[i] {
			t.Errorf("Expected service IP %s at iteration %d, got %s", expectedIPs[i], i, selectedService.IP)
		}
	}

	// 验证轮询循环
	selectedService, err := strategy.SelectService(serviceList, request)
	if err != nil {
		t.Fatalf("Unexpected error in next cycle: %v", err)
	}
	if selectedService.IP != expectedIPs[0] {
		t.Errorf("Expected service IP %s in next cycle, got %s", expectedIPs[0], selectedService.IP)
	}
}

func testRoundRobinStrategySelectServiceConcurrentSelection(t *testing.T) {
	t.Helper()

	// given
	resetGlobalIndex()
	config := createTestConfig()
	strategy := NewRoundRobinStrategy(config)
	serviceList := createMultipleServiceList()
	request := createTestChatRequest()

	// when
	var wg sync.WaitGroup
	results := make([]string, expectedConcurrentCount)

	for i := 0; i < expectedConcurrentCount; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			selectedService, err := strategy.SelectService(serviceList, request)
			if err != nil {
				t.Errorf("Unexpected error in goroutine %d: %v", index, err)
				return
			}
			results[index] = selectedService.IP
		}(i)
	}

	wg.Wait()

	// then
	// 验证所有结果都是有效的服务IP
	serviceIPs := map[string]bool{
		testServiceIP1: true,
		testServiceIP2: true,
		testServiceIP3: true,
	}

	ipCounts := make(map[string]int)
	for _, ip := range results {
		if !serviceIPs[ip] {
			t.Errorf("Invalid service IP %s found in concurrent results", ip)
		}
		ipCounts[ip]++
	}

	// 验证负载均衡的合理性（每个服务至少被选择一次）
	for ip := range serviceIPs {
		if ipCounts[ip] == 0 {
			t.Errorf("Service IP %s was never selected in concurrent test", ip)
		}
	}
}

func testRoundRobinStrategySelectServiceIndexOverflowHandling(t *testing.T) {
	t.Helper()

	// given
	config := createTestConfig()
	strategy := NewRoundRobinStrategy(config)
	serviceList := createMultipleServiceList()
	request := createTestChatRequest()

	// 设置一个很大的索引值来模拟溢出情况
	atomic.StoreInt64(&globalRoundRobinIndex, int64(len(serviceList))+largeIndexOffset)

	// when
	selectedService, err := strategy.SelectService(serviceList, request)

	// then
	if err != nil {
		t.Fatalf("Expected no error for index overflow, got %v", err)
	}
	if selectedService == nil {
		t.Fatal("Selected service should not be nil")
	}

	// 验证索引已被重置
	currentIndex := atomic.LoadInt64(&globalRoundRobinIndex)
	if currentIndex != 1 {
		t.Errorf("Expected index to be reset to 1 after overflow, got %d", currentIndex)
	}
}

// 辅助函数
func createTestConfig() *model.Config {
	return &model.Config{
		Strategy: "round-robin",
	}
}

func createSingleServiceList() []model.Service {
	return []model.Service{
		{
			Name: testServiceName1,
			IP:   testServiceIP1,
			Port: testServicePort,
		},
	}
}

func createMultipleServiceList() []model.Service {
	return []model.Service{
		{
			Name: testServiceName1,
			IP:   testServiceIP1,
			Port: testServicePort,
		},
		{
			Name: testServiceName2,
			IP:   testServiceIP2,
			Port: testServicePort,
		},
		{
			Name: testServiceName3,
			IP:   testServiceIP3,
			Port: testServicePort,
		},
	}
}

func createTestChatRequest() *model.ChatCompletionRequest {
	return &model.ChatCompletionRequest{
		Model: testModel,
		Messages: []model.ChatMessage{
			{
				Role:    testUserRole,
				Content: testChatContent,
			},
		},
	}
}

func resetGlobalIndex() {
	atomic.StoreInt64(&globalRoundRobinIndex, 0)
}
