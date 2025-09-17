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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_model/go"

	"hermes-router/pkg/router/model"
)

const (
	testIntervalMs         = 100
	testShortIntervalMs    = 50
	testTimeoutSeconds     = 30
	testSleepMs            = 10
	invalidMetricType      = 999
	testCounterValue       = 123.45
	testGaugeValue         = 67.89
	testHistogramSampleSum = 456.78
	testSummarySampleSum   = 789.01
	testUntypedValue       = 234.56
	testExpectedZeroValue  = 0.0
)

func TestNewVLLMCollector(t *testing.T) {
	t.Run("creates_vllm_collector_with_valid_config",
		testNewVLLMCollectorCreatesVLLMCollectorWithValidConfig)
	t.Run("creates_vllm_collector_with_minimal_config",
		testNewVLLMCollectorCreatesVLLMCollectorWithMinimalConfig)
	t.Run("creates_vllm_collector_with_nil_metrics",
		testNewVLLMCollectorCreatesVLLMCollectorWithNilMetrics)
}

func testNewVLLMCollectorCreatesVLLMCollectorWithValidConfig(t *testing.T) {
	t.Helper()
	// given
	config := &model.Config{
		Collector: model.CollectorConfig{
			Type:     "vllm",
			Interval: 30,
			Metrics:  []string{"cpu_usage", "memory_usage", "gpu_usage"},
			Timeout:  10,
		},
		Timeout: 60,
	}

	// when
	collector := NewVLLMCollector(config)

	// then
	if collector == nil {
		t.Fatal("NewVLLMCollector() should not return nil")
	}

	if collector.config != config {
		t.Error("Collector config should match input config")
	}

	const testIntervalSeconds = 30
	expectedInterval := testIntervalSeconds * time.Second
	if collector.interval != expectedInterval {
		t.Errorf("Collector interval = %v, expected %v", collector.interval, expectedInterval)
	}

	expectedMetricsLength := len(config.Collector.Metrics)
	if len(collector.metrics) != expectedMetricsLength {
		t.Errorf("Collector metrics length = %d, expected %d", len(collector.metrics), expectedMetricsLength)
	}

	if collector.stopChan == nil {
		t.Error("Collector stopChan should not be nil")
	}

	if collector.ctx == nil {
		t.Error("Collector context should not be nil")
	}

	if collector.cancel == nil {
		t.Error("Collector cancel function should not be nil")
	}

	if collector.httpCli == nil {
		t.Error("Collector HTTP client should not be nil")
	}

	expectedHTTPTimeout := time.Duration(config.Timeout) * time.Second
	if collector.httpCli.Timeout != expectedHTTPTimeout {
		t.Errorf("HTTP client timeout = %v, expected %v", collector.httpCli.Timeout, expectedHTTPTimeout)
	}
}

func testNewVLLMCollectorCreatesVLLMCollectorWithMinimalConfig(t *testing.T) {
	t.Helper()
	// given
	config := &model.Config{
		Collector: model.CollectorConfig{
			Type:     "vllm",
			Interval: 5,
		},
		Timeout: 10,
	}

	// when
	collector := NewVLLMCollector(config)

	// then
	if collector == nil {
		t.Fatal("NewVLLMCollector() should not return nil")
	}

	configIntervalSeconds := config.Collector.Interval
	expectedInterval := time.Duration(configIntervalSeconds) * time.Second
	if collector.interval != expectedInterval {
		t.Errorf("Collector interval = %v, expected %v", collector.interval, expectedInterval)
	}

	if len(collector.metrics) != 0 {
		t.Errorf("Collector metrics should be empty, got length %d", len(collector.metrics))
	}

	expectedHTTPTimeout := time.Duration(config.Timeout) * time.Second
	if collector.httpCli.Timeout != expectedHTTPTimeout {
		t.Errorf("HTTP client timeout = %v, expected %v", collector.httpCli.Timeout, expectedHTTPTimeout)
	}
}

func testNewVLLMCollectorCreatesVLLMCollectorWithNilMetrics(t *testing.T) {
	t.Helper()
	// given
	config := &model.Config{
		Collector: model.CollectorConfig{
			Type:     "vllm",
			Interval: 15,
			Metrics:  nil,
		},
		Timeout: 30,
	}

	// when
	collector := NewVLLMCollector(config)

	// then
	if collector == nil {
		t.Fatal("NewVLLMCollector() should not return nil")
	}

	if len(collector.metrics) != 0 {
		t.Errorf("Collector metrics should be empty for nil input, got length %d", len(collector.metrics))
	}
}

func TestVLLMCollectorStartStop(t *testing.T) {
	t.Run("start_collector_successfully", testVLLMCollectorStartCollectorSuccessfully)
	t.Run("start_already_running_collector", testVLLMCollectorStartAlreadyRunningCollector)
	t.Run("stop_running_collector", testVLLMCollectorStopRunningCollector)
	t.Run("stop_non_running_collector", testVLLMCollectorStopNonRunningCollector)
}

func testVLLMCollectorStartCollectorSuccessfully(t *testing.T) {
	t.Helper()
	// given
	config := createTestConfig(testIntervalMs) // 使用较短的间隔避免测试等待太久
	collector := NewVLLMCollector(config)

	// when
	err := collector.Start()

	// then
	if err != nil {
		t.Fatalf("Start() should not return error: %v", err)
	}

	if !collector.IsRunning() {
		t.Error("Collector should be running after Start()")
	}

	// cleanup
	err = collector.Stop()
	if err != nil {
		t.Errorf("Stop() returned error during cleanup: %v", err)
	}
}

func testVLLMCollectorStartAlreadyRunningCollector(t *testing.T) {
	t.Helper()
	// given
	config := createTestConfig(testIntervalMs)
	collector := NewVLLMCollector(config)

	err := collector.Start()
	if err != nil {
		t.Fatalf("First Start() failed: %v", err)
	}

	// when
	err = collector.Start()

	// then
	if err == nil {
		t.Error("Start() should return error when collector is already running")
	}

	expectedErrorMessage := "metrics collector already running"
	if !strings.Contains(err.Error(), expectedErrorMessage) {
		t.Errorf("Error message should contain '%s', got: %s", expectedErrorMessage, err.Error())
	}

	// cleanup
	stopErr := collector.Stop()
	if stopErr != nil {
		t.Errorf("Stop() returned error during cleanup: %v", stopErr)
	}
}

func testVLLMCollectorStopRunningCollector(t *testing.T) {
	t.Helper()
	// given
	config := createTestConfig(testIntervalMs)
	collector := NewVLLMCollector(config)

	err := collector.Start()
	if err != nil {
		t.Fatalf("Start() failed: %v", err)
	}

	// when
	err = collector.Stop()

	// then
	if err != nil {
		t.Errorf("Stop() should not return error: %v", err)
	}

	if collector.IsRunning() {
		t.Error("Collector should not be running after Stop()")
	}
}

func testVLLMCollectorStopNonRunningCollector(t *testing.T) {
	t.Helper()
	// given
	config := createTestConfig(testIntervalMs)
	collector := NewVLLMCollector(config)

	// when
	err := collector.Stop()

	// then
	if err != nil {
		t.Errorf("Stop() should not return error for non-running collector: %v", err)
	}

	if collector.IsRunning() {
		t.Error("Collector should not be running")
	}
}

func TestVLLMCollectorIsRunning(t *testing.T) {
	t.Run("is_running_initial_state", testVLLMCollectorIsRunningInitialState)
	t.Run("is_running_after_start", testVLLMCollectorIsRunningAfterStart)
	t.Run("is_running_after_stop", testVLLMCollectorIsRunningAfterStop)
}

func testVLLMCollectorIsRunningInitialState(t *testing.T) {
	t.Helper()
	// given
	config := createTestConfig(testIntervalMs)
	collector := NewVLLMCollector(config)

	// when
	isRunning := collector.IsRunning()

	// then
	if isRunning {
		t.Error("Newly created collector should not be running")
	}
}

func testVLLMCollectorIsRunningAfterStart(t *testing.T) {
	t.Helper()
	// given
	config := createTestConfig(testIntervalMs)
	collector := NewVLLMCollector(config)

	err := collector.Start()
	if err != nil {
		t.Fatalf("Start() failed: %v", err)
	}

	// when
	isRunning := collector.IsRunning()

	// then
	if !isRunning {
		t.Error("Collector should be running after Start()")
	}

	// cleanup
	stopErr := collector.Stop()
	if stopErr != nil {
		t.Errorf("Stop() returned error during cleanup: %v", stopErr)
	}
}

func testVLLMCollectorIsRunningAfterStop(t *testing.T) {
	t.Helper()
	// given
	config := createTestConfig(testIntervalMs)
	collector := NewVLLMCollector(config)

	err := collector.Start()
	if err != nil {
		t.Fatalf("Start() failed: %v", err)
	}

	err = collector.Stop()
	if err != nil {
		t.Fatalf("Stop() failed: %v", err)
	}

	// when
	isRunning := collector.IsRunning()

	// then
	if isRunning {
		t.Error("Collector should not be running after Stop()")
	}
}

func TestBuildMetricsURL(t *testing.T) {
	t.Run("url_without_metrics_suffix", testBuildMetricsURLWithoutMetricsSuffix)
	t.Run("url_with_metrics_suffix", testBuildMetricsURLWithMetricsSuffix)
	t.Run("empty_url", testBuildMetricsURLEmptyURL)
	t.Run("url_with_trailing_slash", testBuildMetricsURLWithTrailingSlash)
}

func testBuildMetricsURLWithoutMetricsSuffix(t *testing.T) {
	t.Helper()
	// given
	serviceURL := "http://localhost:8080"

	// when
	metricsURL := buildMetricsURL(serviceURL)

	// then
	expectedURL := "http://localhost:8080/metrics"
	if metricsURL != expectedURL {
		t.Errorf("buildMetricsURL() = %s, expected %s", metricsURL, expectedURL)
	}
}

func testBuildMetricsURLWithMetricsSuffix(t *testing.T) {
	t.Helper()
	// given
	serviceURL := "http://localhost:8080/metrics"

	// when
	metricsURL := buildMetricsURL(serviceURL)

	// then
	expectedURL := "http://localhost:8080/metrics"
	if metricsURL != expectedURL {
		t.Errorf("buildMetricsURL() = %s, expected %s", metricsURL, expectedURL)
	}
}

func testBuildMetricsURLEmptyURL(t *testing.T) {
	t.Helper()
	// given
	serviceURL := ""

	// when
	metricsURL := buildMetricsURL(serviceURL)

	// then
	expectedURL := "/metrics"
	if metricsURL != expectedURL {
		t.Errorf("buildMetricsURL() = %s, expected %s", metricsURL, expectedURL)
	}
}

func testBuildMetricsURLWithTrailingSlash(t *testing.T) {
	t.Helper()
	// given
	serviceURL := "http://localhost:8080/"

	// when
	metricsURL := buildMetricsURL(serviceURL)

	// then
	expectedURL := "http://localhost:8080//metrics"
	if metricsURL != expectedURL {
		t.Errorf("buildMetricsURL() = %s, expected %s", metricsURL, expectedURL)
	}
}

func TestVLLMCollectorIsTargetMetric(t *testing.T) {
	t.Run("metric_in_target_list", testVLLMCollectorIsTargetMetricInTargetList)
	t.Run("metric_not_in_target_list", testVLLMCollectorIsTargetMetricNotInTargetList)
	t.Run("empty_target_list", testVLLMCollectorIsTargetMetricEmptyTargetList)
	t.Run("case_sensitive_check", testVLLMCollectorIsTargetMetricCaseSensitiveCheck)
}

func testVLLMCollectorIsTargetMetricInTargetList(t *testing.T) {
	t.Helper()
	// given
	config := &model.Config{
		Collector: model.CollectorConfig{
			Metrics: []string{"cpu_usage", "memory_usage", "gpu_usage"},
		},
	}
	collector := NewVLLMCollector(config)

	// when
	isTarget := collector.isTargetMetric("cpu_usage")

	// then
	if !isTarget {
		t.Error("isTargetMetric() should return true for metric in target list")
	}
}

func testVLLMCollectorIsTargetMetricNotInTargetList(t *testing.T) {
	t.Helper()
	// given
	config := &model.Config{
		Collector: model.CollectorConfig{
			Metrics: []string{"cpu_usage", "memory_usage"},
		},
	}
	collector := NewVLLMCollector(config)

	// when
	isTarget := collector.isTargetMetric("disk_usage")

	// then
	if isTarget {
		t.Error("isTargetMetric() should return false for metric not in target list")
	}
}

func testVLLMCollectorIsTargetMetricEmptyTargetList(t *testing.T) {
	t.Helper()
	// given
	config := &model.Config{
		Collector: model.CollectorConfig{
			Metrics: []string{},
		},
	}
	collector := NewVLLMCollector(config)

	// when
	isTarget := collector.isTargetMetric("cpu_usage")

	// then
	if isTarget {
		t.Error("isTargetMetric() should return false when target list is empty")
	}
}

func testVLLMCollectorIsTargetMetricCaseSensitiveCheck(t *testing.T) {
	t.Helper()
	// given
	config := &model.Config{
		Collector: model.CollectorConfig{
			Metrics: []string{"cpu_usage"},
		},
	}
	collector := NewVLLMCollector(config)

	// when
	isTargetUpper := collector.isTargetMetric("CPU_USAGE")
	isTargetMixed := collector.isTargetMetric("Cpu_Usage")

	// then
	if isTargetUpper {
		t.Error("isTargetMetric() should be case sensitive - uppercase should not match")
	}

	if isTargetMixed {
		t.Error("isTargetMetric() should be case sensitive - mixed case should not match")
	}
}

func TestVLLMCollectorExtractMetricValue(t *testing.T) {
	t.Run("extract_counter_value", testVLLMCollectorExtractCounterValue)
	t.Run("extract_gauge_value", testVLLMCollectorExtractGaugeValue)
	t.Run("extract_histogram_value", testVLLMCollectorExtractHistogramValue)
	t.Run("extract_summary_value", testVLLMCollectorExtractSummaryValue)
	t.Run("extract_untyped_value", testVLLMCollectorExtractUntypedValue)
	t.Run("extract_unknown_type_value", testVLLMCollectorExtractUnknownTypeValue)
}

func testVLLMCollectorExtractCounterValue(t *testing.T) {
	t.Helper()
	// given
	config := createTestConfig(testIntervalMs)
	collector := NewVLLMCollector(config)

	counterValue := testCounterValue
	metric := &io_prometheus_client.Metric{
		Counter: &io_prometheus_client.Counter{
			Value: &counterValue,
		},
	}
	metricType := io_prometheus_client.MetricType_COUNTER

	// when
	value := collector.extractMetricValue(metric, metricType)

	// then
	if value != counterValue {
		t.Errorf("extractMetricValue() = %f, expected %f", value, counterValue)
	}
}

func testVLLMCollectorExtractGaugeValue(t *testing.T) {
	t.Helper()
	// given
	config := createTestConfig(testIntervalMs)
	collector := NewVLLMCollector(config)

	gaugeValue := testGaugeValue
	metric := &io_prometheus_client.Metric{
		Gauge: &io_prometheus_client.Gauge{
			Value: &gaugeValue,
		},
	}
	metricType := io_prometheus_client.MetricType_GAUGE

	// when
	value := collector.extractMetricValue(metric, metricType)

	// then
	if value != gaugeValue {
		t.Errorf("extractMetricValue() = %f, expected %f", value, gaugeValue)
	}
}

func testVLLMCollectorExtractHistogramValue(t *testing.T) {
	t.Helper()
	// given
	config := createTestConfig(testIntervalMs)
	collector := NewVLLMCollector(config)

	sampleSum := testHistogramSampleSum
	metric := &io_prometheus_client.Metric{
		Histogram: &io_prometheus_client.Histogram{
			SampleSum: &sampleSum,
		},
	}
	metricType := io_prometheus_client.MetricType_HISTOGRAM

	// when
	value := collector.extractMetricValue(metric, metricType)

	// then
	if value != sampleSum {
		t.Errorf("extractMetricValue() = %f, expected %f", value, sampleSum)
	}
}

func testVLLMCollectorExtractSummaryValue(t *testing.T) {
	t.Helper()
	// given
	config := createTestConfig(testIntervalMs)
	collector := NewVLLMCollector(config)

	sampleSum := testSummarySampleSum
	metric := &io_prometheus_client.Metric{
		Summary: &io_prometheus_client.Summary{
			SampleSum: &sampleSum,
		},
	}
	metricType := io_prometheus_client.MetricType_SUMMARY

	// when
	value := collector.extractMetricValue(metric, metricType)

	// then
	if value != sampleSum {
		t.Errorf("extractMetricValue() = %f, expected %f", value, sampleSum)
	}
}

func testVLLMCollectorExtractUntypedValue(t *testing.T) {
	t.Helper()
	// given
	config := createTestConfig(testIntervalMs)
	collector := NewVLLMCollector(config)

	untypedValue := testUntypedValue
	metric := &io_prometheus_client.Metric{
		Untyped: &io_prometheus_client.Untyped{
			Value: &untypedValue,
		},
	}
	metricType := io_prometheus_client.MetricType_UNTYPED

	// when
	value := collector.extractMetricValue(metric, metricType)

	// then
	if value != untypedValue {
		t.Errorf("extractMetricValue() = %f, expected %f", value, untypedValue)
	}
}

func testVLLMCollectorExtractUnknownTypeValue(t *testing.T) {
	t.Helper()
	// given
	config := createTestConfig(testIntervalMs)
	collector := NewVLLMCollector(config)

	metric := &io_prometheus_client.Metric{}
	// 使用一个不存在的 metric type（通过强制转换）
	metricType := io_prometheus_client.MetricType(invalidMetricType)

	// when
	value := collector.extractMetricValue(metric, metricType)

	// then
	expectedValue := testExpectedZeroValue
	if value != expectedValue {
		t.Errorf("extractMetricValue() = %f, expected %f for unknown type", value, expectedValue)
	}
}

func TestVLLMCollectorFetchMetrics(t *testing.T) {
	t.Run("fetch_metrics_success", testVLLMCollectorFetchMetricsSuccess)
	t.Run("fetch_metrics_http_error", testVLLMCollectorFetchMetricsHTTPError)
	t.Run("fetch_metrics_invalid_response", testVLLMCollectorFetchMetricsInvalidResponse)
}

func testVLLMCollectorFetchMetricsSuccess(t *testing.T) {
	t.Helper()
	// given
	prometheusResponse := `# HELP cpu_usage CPU usage percentage
# TYPE cpu_usage gauge
cpu_usage 75.5
# HELP memory_usage Memory usage percentage
# TYPE memory_usage gauge
memory_usage 60.2
`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		if _, err := w.Write([]byte(prometheusResponse)); err != nil {
			t.Errorf("Failed to write response: %v", err)
		}
	}))
	defer server.Close()

	config := &model.Config{
		Collector: model.CollectorConfig{
			Metrics: []string{"cpu_usage", "memory_usage"},
		},
		Timeout: testTimeoutSeconds,
	}
	collector := NewVLLMCollector(config)

	service := model.Service{
		IP: "test-service",
	}

	// when - 这个测试主要验证HTTP请求和解析不会panic
	// 注意：fetchMetrics 调用了 discovery.UpdateServiceMetric，这是外部依赖
	collector.fetchMetrics(server.URL, service)

	// then - 如果没有panic，测试就通过了
	// 这里我们无法直接验证指标更新，因为那需要mock discovery包
}

func testVLLMCollectorFetchMetricsHTTPError(t *testing.T) {
	t.Helper()
	// given
	config := createTestConfig(testTimeoutSeconds)
	collector := NewVLLMCollector(config)

	service := model.Service{
		IP: "test-service",
	}

	// when - 使用无效的URL
	collector.fetchMetrics("http://invalid-url-that-does-not-exist", service)

	// then - 应该不会panic，错误会被记录到日志
}

func testVLLMCollectorFetchMetricsInvalidResponse(t *testing.T) {
	t.Helper()
	// given
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	config := createTestConfig(testTimeoutSeconds)
	collector := NewVLLMCollector(config)

	service := model.Service{
		IP: "test-service",
	}

	// when
	collector.fetchMetrics(server.URL, service)

	// then - 应该不会panic，错误会被记录到日志
}

func TestVLLMCollectorIntegration(t *testing.T) {
	t.Run("complete_lifecycle", testVLLMCollectorIntegrationCompleteLifecycle)
	t.Run("concurrent_start_stop", testVLLMCollectorIntegrationConcurrentStartStop)
}

func testVLLMCollectorIntegrationCompleteLifecycle(t *testing.T) {
	t.Helper()
	// given
	config := createTestConfig(testShortIntervalMs) // 使用短间隔进行快速测试
	collector := NewVLLMCollector(config)

	// when - 完整的生命周期测试
	assertCollectorInitialState(t, collector)
	assertCollectorStartSuccess(t, collector)
	assertCollectorRunningState(t, collector)
	assertCollectorStopSuccess(t, collector)
	assertCollectorStoppedState(t, collector)
}

func testVLLMCollectorIntegrationConcurrentStartStop(t *testing.T) {
	t.Helper()
	// given
	config := createTestConfig(testIntervalMs)
	collector := NewVLLMCollector(config)

	// when - 并发启动和停止
	startErr := collector.Start()
	if startErr != nil {
		t.Fatalf("Start() failed: %v", startErr)
	}

	// 快速连续调用Stop多次
	go func() {
		collector.Stop()
	}()
	go func() {
		collector.Stop()
	}()

	time.Sleep(testSleepMs * time.Millisecond) // 给goroutine一些时间执行

	// then - 应该正确处理并发操作
	if collector.IsRunning() {
		t.Error("Collector should be stopped after concurrent stop operations")
	}
}

// 辅助函数
func createTestConfig(intervalMs int) *model.Config {
	return &model.Config{
		Collector: model.CollectorConfig{
			Type:     "vllm",
			Interval: intervalMs,
			Metrics:  []string{"cpu_usage", "memory_usage"},
		},
		Timeout: testTimeoutSeconds,
	}
}

func assertCollectorStartSuccess(t *testing.T, collector *VLLMCollector) {
	t.Helper()
	err := collector.Start()
	if err != nil {
		t.Fatalf("Start() should succeed: %v", err)
	}
}

func assertCollectorRunningState(t *testing.T, collector *VLLMCollector) {
	t.Helper()
	if !collector.IsRunning() {
		t.Error("Collector should be running after Start()")
	}
}

func assertCollectorStopSuccess(t *testing.T, collector *VLLMCollector) {
	t.Helper()
	err := collector.Stop()
	if err != nil {
		t.Errorf("Stop() should succeed: %v", err)
	}
}

func assertCollectorStoppedState(t *testing.T, collector *VLLMCollector) {
	t.Helper()
	if collector.IsRunning() {
		t.Error("Collector should not be running after Stop()")
	}
}
