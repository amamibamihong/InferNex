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
	"testing"
)

func TestService(t *testing.T) {
	t.Run("create_service_with_all_fields", testServiceCreateServiceWithAllFields)
	t.Run("create_service_with_minimal_fields", testServiceCreateServiceWithMinimalFields)
}

func testServiceCreateServiceWithAllFields(t *testing.T) {
	t.Helper()
	// given
	metrics := map[string]float64{
		"cpu_usage":    75.5,
		"memory_usage": 60.2,
		"gpu_usage":    85.0,
	}

	service := Service{
		Name:           "llm-service",
		NameSpace:      "ai-models",
		IP:             "192.168.1.100",
		Port:           8080,
		Metrics:        metrics,
		KVCacheHitRate: 0.85,
		Score:          92.5,
	}

	// then
	if service.Name != "llm-service" {
		t.Errorf("Name = %s, expected 'llm-service'", service.Name)
	}

	if service.NameSpace != "ai-models" {
		t.Errorf("NameSpace = %s, expected 'ai-models'", service.NameSpace)
	}

	if service.IP != "192.168.1.100" {
		t.Errorf("IP = %s, expected '192.168.1.100'", service.IP)
	}

	expectedPort := 8080
	if service.Port != expectedPort {
		t.Errorf("Port = %d, expected %d", service.Port, expectedPort)
	}

	expectedMetricsCount := 3
	if len(service.Metrics) != expectedMetricsCount {
		t.Errorf("Metrics length = %d, expected %d", len(service.Metrics), expectedMetricsCount)
	}

	expectedCPUUsage := 75.5
	if service.Metrics["cpu_usage"] != expectedCPUUsage {
		t.Errorf("Metrics['cpu_usage'] = %f, expected %f", service.Metrics["cpu_usage"], expectedCPUUsage)
	}

	expectedKVCacheHitRate := 0.85
	if service.KVCacheHitRate != expectedKVCacheHitRate {
		t.Errorf("KVCacheHitRate = %f, expected %f", service.KVCacheHitRate, expectedKVCacheHitRate)
	}

	expectedScore := 92.5
	if service.Score != expectedScore {
		t.Errorf("Score = %f, expected %f", service.Score, expectedScore)
	}
}

func testServiceCreateServiceWithMinimalFields(t *testing.T) {
	t.Helper()
	// given
	service := Service{
		IP:   "10.0.0.1",
		Port: 9000,
	}

	// then
	if service.Name != "" {
		t.Errorf("Name should be empty, got %s", service.Name)
	}

	if service.NameSpace != "" {
		t.Errorf("NameSpace should be empty, got %s", service.NameSpace)
	}

	if service.IP != "10.0.0.1" {
		t.Errorf("IP = %s, expected '10.0.0.1'", service.IP)
	}

	expectedPort := 9000
	if service.Port != expectedPort {
		t.Errorf("Port = %d, expected %d", service.Port, expectedPort)
	}

	if service.Metrics != nil {
		t.Errorf("Metrics should be nil, got %v", service.Metrics)
	}

	if service.KVCacheHitRate != 0.0 {
		t.Errorf("KVCacheHitRate should be 0.0, got %f", service.KVCacheHitRate)
	}

	if service.Score != 0.0 {
		t.Errorf("Score should be 0.0, got %f", service.Score)
	}
}

func TestServiceGetURL(t *testing.T) {
	t.Run("get_url_with_standard_port", testServiceGetURLWithStandardPort)
	t.Run("get_url_with_custom_port", testServiceGetURLWithCustomPort)
	t.Run("get_url_with_ipv6_address", testServiceGetURLWithIPv6Address)
	t.Run("get_url_with_localhost", testServiceGetURLWithLocalhost)
}

func testServiceGetURLWithStandardPort(t *testing.T) {
	t.Helper()
	// given
	service := Service{
		IP:   "192.168.1.10",
		Port: 8080,
	}

	// when
	url := service.GetURL()

	// then
	expectedURL := "http://192.168.1.10:8080"
	if url != expectedURL {
		t.Errorf("GetURL() = %s, expected %s", url, expectedURL)
	}
}

func testServiceGetURLWithCustomPort(t *testing.T) {
	t.Helper()
	// given
	service := Service{
		IP:   "10.0.0.5",
		Port: 9999,
	}

	// when
	url := service.GetURL()

	// then
	expectedURL := "http://10.0.0.5:9999"
	if url != expectedURL {
		t.Errorf("GetURL() = %s, expected %s", url, expectedURL)
	}
}

func testServiceGetURLWithIPv6Address(t *testing.T) {
	t.Helper()
	// given
	service := Service{
		IP:   "::1",
		Port: 8000,
	}

	// when
	url := service.GetURL()

	// then
	expectedURL := "http://::1:8000"
	if url != expectedURL {
		t.Errorf("GetURL() = %s, expected %s", url, expectedURL)
	}
}

func testServiceGetURLWithLocalhost(t *testing.T) {
	t.Helper()
	// given
	service := Service{
		IP:   "localhost",
		Port: 3000,
	}

	// when
	url := service.GetURL()

	// then
	expectedURL := "http://localhost:3000"
	if url != expectedURL {
		t.Errorf("GetURL() = %s, expected %s", url, expectedURL)
	}
}

func TestServiceGetHost(t *testing.T) {
	t.Run("get_host_with_ip_address", testServiceGetHostWithIPAddress)
	t.Run("get_host_with_hostname", testServiceGetHostWithHostname)
	t.Run("get_host_with_empty_ip", testServiceGetHostWithEmptyIP)
}

func testServiceGetHostWithIPAddress(t *testing.T) {
	t.Helper()
	// given
	service := Service{
		IP: "172.16.0.100",
	}

	// when
	host := service.GetHost()

	// then
	expectedHost := "172.16.0.100"
	if host != expectedHost {
		t.Errorf("GetHost() = %s, expected %s", host, expectedHost)
	}
}

func testServiceGetHostWithHostname(t *testing.T) {
	t.Helper()
	// given
	service := Service{
		IP: "api.example.com",
	}

	// when
	host := service.GetHost()

	// then
	expectedHost := "api.example.com"
	if host != expectedHost {
		t.Errorf("GetHost() = %s, expected %s", host, expectedHost)
	}
}

func testServiceGetHostWithEmptyIP(t *testing.T) {
	t.Helper()
	// given
	service := Service{
		IP: "",
	}

	// when
	host := service.GetHost()

	// then
	if host != "" {
		t.Errorf("GetHost() should return empty string for empty IP, got %s", host)
	}
}

func TestServiceMetricsHandling(t *testing.T) {
	t.Run("metrics_modification", testServiceMetricsModification)
	t.Run("metrics_nil_handling", testServiceMetricsNilHandling)
}

func testServiceMetricsModification(t *testing.T) {
	t.Helper()
	// given
	service := Service{
		Metrics: make(map[string]float64),
	}

	// when - 添加指标
	service.Metrics["cpu_usage"] = 50.0
	service.Metrics["memory_usage"] = 70.0

	// then
	expectedCPUUsage := 50.0
	if service.Metrics["cpu_usage"] != expectedCPUUsage {
		t.Errorf("Metrics['cpu_usage'] = %f, expected %f", service.Metrics["cpu_usage"], expectedCPUUsage)
	}

	expectedMemoryUsage := 70.0
	if service.Metrics["memory_usage"] != expectedMemoryUsage {
		t.Errorf("Metrics['memory_usage'] = %f, expected %f", service.Metrics["memory_usage"], expectedMemoryUsage)
	}

	// when - 修改指标
	service.Metrics["cpu_usage"] = 60.0

	// then
	expectedUpdatedCPUUsage := 60.0
	if service.Metrics["cpu_usage"] != expectedUpdatedCPUUsage {
		t.Errorf("Updated Metrics['cpu_usage'] = %f, expected %f", service.Metrics["cpu_usage"], expectedUpdatedCPUUsage)
	}

	expectedMetricsCount := 2
	if len(service.Metrics) != expectedMetricsCount {
		t.Errorf("Metrics count = %d, expected %d", len(service.Metrics), expectedMetricsCount)
	}
}

func testServiceMetricsNilHandling(t *testing.T) {
	t.Helper()
	// given
	service := Service{
		Metrics: nil,
	}

	// then - 验证 nil map 的行为
	if service.Metrics != nil {
		t.Errorf("Metrics should be nil, got %v", service.Metrics)
	}

	if len(service.Metrics) != 0 {
		t.Errorf("len(nil map) should be 0, got %d", len(service.Metrics))
	}

	// when - 初始化 map
	service.Metrics = make(map[string]float64)
	service.Metrics["test_metric"] = 100.0

	// then
	expectedTestMetric := 100.0
	if service.Metrics["test_metric"] != expectedTestMetric {
		t.Errorf("Metrics['test_metric'] = %f, expected %f", service.Metrics["test_metric"], expectedTestMetric)
	}
}

func TestServiceFieldValidation(t *testing.T) {
	t.Run("negative_port_handling", testServiceNegativePortHandling)
	t.Run("zero_port_handling", testServiceZeroPortHandling)
	t.Run("negative_scores_handling", testServiceNegativeScoresHandling)
}

func testServiceNegativePortHandling(t *testing.T) {
	t.Helper()
	// given
	service := Service{
		IP:   "127.0.0.1",
		Port: -1,
	}

	// when
	url := service.GetURL()

	// then - 即使端口为负数，GetURL 也会正常执行
	expectedURL := "http://127.0.0.1:-1"
	if url != expectedURL {
		t.Errorf("GetURL() with negative port = %s, expected %s", url, expectedURL)
	}
}

func testServiceZeroPortHandling(t *testing.T) {
	t.Helper()
	// given
	service := Service{
		IP:   "127.0.0.1",
		Port: 0,
	}

	// when
	url := service.GetURL()

	// then
	expectedURL := "http://127.0.0.1:0"
	if url != expectedURL {
		t.Errorf("GetURL() with zero port = %s, expected %s", url, expectedURL)
	}
}

func testServiceNegativeScoresHandling(t *testing.T) {
	t.Helper()
	// given
	const (
		testNegativeScore          = -10.5
		testNegativeKVCacheHitRate = -0.5
	)

	service := Service{
		Score:          testNegativeScore,
		KVCacheHitRate: testNegativeKVCacheHitRate,
	}

	// then - 负值应该被正确存储
	if service.Score != testNegativeScore {
		t.Errorf("Score = %f, expected %f", service.Score, testNegativeScore)
	}

	if service.KVCacheHitRate != testNegativeKVCacheHitRate {
		t.Errorf("KVCacheHitRate = %f, expected %f", service.KVCacheHitRate, testNegativeKVCacheHitRate)
	}
}

func TestServiceIntegration(t *testing.T) {
	t.Run("complete_service_workflow", testServiceIntegrationCompleteServiceWorkflow)
}

func testServiceIntegrationCompleteServiceWorkflow(t *testing.T) {
	t.Helper()
	// given - 创建一个完整的服务实例
	service := Service{
		Name:      "ai-inference-service",
		NameSpace: "production",
		IP:        "10.0.1.50",
		Port:      8080,
		Metrics:   make(map[string]float64),
	}

	// when - 设置指标数据
	service.Metrics["cpu_usage"] = 45.2
	service.Metrics["memory_usage"] = 67.8
	service.Metrics["request_count"] = 1500.0
	service.KVCacheHitRate = 0.92
	service.Score = 88.5

	// then - 验证服务基本信息
	assertServiceBasicInfo(t, service)

	// then - 验证方法调用
	assertServiceMethods(t, service)

	// then - 验证指标数据
	assertServiceMetrics(t, service)
}

func assertServiceBasicInfo(t *testing.T, service Service) {
	t.Helper()

	if service.Name != "ai-inference-service" {
		t.Errorf("Name = %s, expected 'ai-inference-service'", service.Name)
	}

	if service.NameSpace != "production" {
		t.Errorf("NameSpace = %s, expected 'production'", service.NameSpace)
	}

	if service.IP != "10.0.1.50" {
		t.Errorf("IP = %s, expected '10.0.1.50'", service.IP)
	}

	expectedPort := 8080
	if service.Port != expectedPort {
		t.Errorf("Port = %d, expected %d", service.Port, expectedPort)
	}
}

func assertServiceMethods(t *testing.T, service Service) {
	t.Helper()

	expectedURL := "http://10.0.1.50:8080"
	actualURL := service.GetURL()
	if actualURL != expectedURL {
		t.Errorf("GetURL() = %s, expected %s", actualURL, expectedURL)
	}

	expectedHost := "10.0.1.50"
	actualHost := service.GetHost()
	if actualHost != expectedHost {
		t.Errorf("GetHost() = %s, expected %s", actualHost, expectedHost)
	}
}

func assertServiceMetrics(t *testing.T, service Service) {
	t.Helper()

	expectedMetricsCount := 3
	if len(service.Metrics) != expectedMetricsCount {
		t.Errorf("Metrics count = %d, expected %d", len(service.Metrics), expectedMetricsCount)
	}

	expectedCPUUsage := 45.2
	if service.Metrics["cpu_usage"] != expectedCPUUsage {
		t.Errorf("Metrics['cpu_usage'] = %f, expected %f", service.Metrics["cpu_usage"], expectedCPUUsage)
	}

	expectedMemoryUsage := 67.8
	if service.Metrics["memory_usage"] != expectedMemoryUsage {
		t.Errorf("Metrics['memory_usage'] = %f, expected %f", service.Metrics["memory_usage"], expectedMemoryUsage)
	}

	expectedRequestCount := 1500.0
	if service.Metrics["request_count"] != expectedRequestCount {
		t.Errorf("Metrics['request_count'] = %f, expected %f", service.Metrics["request_count"], expectedRequestCount)
	}

	expectedKVCacheHitRate := 0.92
	if service.KVCacheHitRate != expectedKVCacheHitRate {
		t.Errorf("KVCacheHitRate = %f, expected %f", service.KVCacheHitRate, expectedKVCacheHitRate)
	}

	expectedScore := 88.5
	if service.Score != expectedScore {
		t.Errorf("Score = %f, expected %f", service.Score, expectedScore)
	}
}
