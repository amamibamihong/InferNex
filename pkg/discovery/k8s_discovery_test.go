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

package discovery

import (
	"context"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	"hermes-router/pkg/router/model"
)

const (
	testNamespace           = "test-namespace"
	testServiceName         = "test-service"
	testServiceIP           = "10.96.1.100"
	testInferencePort       = 8080
	testInterval            = 30
	testTimeout             = 10
	testLabelKey            = "app"
	testLabelValue          = "inference"
	testMetricName          = "requests_per_second"
	testMetricValue         = 100.5
	testDiscoveryTimeout    = time.Duration(testTimeout) * time.Second
	testServiceCount        = 1
	testExpectedServicesLen = 1
	testEmptyServicesLen    = 0
	testInvalidIP           = "invalid-ip"
	testPortInt32           = int32(testInferencePort)
)

func TestK8sServiceDiscoveryUpdateServiceMetric(t *testing.T) {
	t.Run("update_existing_service_metric", testK8sServiceDiscoveryUpdateServiceMetricUpdateExistingServiceMetric)
	t.Run("update_non_existing_service_metric", testK8sServiceDiscoveryUpdateServiceMetricUpdateNonExistingServiceMetric)
	t.Run("update_service_with_nil_metrics", testK8sServiceDiscoveryUpdateServiceMetricUpdateServiceWithNilMetrics)
}

func testK8sServiceDiscoveryUpdateServiceMetricUpdateExistingServiceMetric(t *testing.T) {
	t.Helper()

	// given
	discovery := createTestK8sServiceDiscoveryWithServices()

	// when
	discovery.UpdateServiceMetric(testServiceIP, testMetricName, testMetricValue)

	// then
	services := discovery.GetServices()
	if len(services) != testExpectedServicesLen {
		t.Fatalf("Expected %d services, got %d", testExpectedServicesLen, len(services))
	}

	service := services[0]
	if service.Metrics == nil {
		t.Fatal("Service metrics should not be nil")
	}

	if service.Metrics[testMetricName] != testMetricValue {
		t.Errorf("Expected metric value %f, got %f", testMetricValue, service.Metrics[testMetricName])
	}
}

func testK8sServiceDiscoveryUpdateServiceMetricUpdateNonExistingServiceMetric(t *testing.T) {
	t.Helper()

	// given
	discovery := createTestK8sServiceDiscoveryWithServices()
	originalServices := discovery.GetServices()

	// when
	discovery.UpdateServiceMetric(testInvalidIP, testMetricName, testMetricValue)

	// then
	updatedServices := discovery.GetServices()
	if len(updatedServices) != len(originalServices) {
		t.Error("Service count should not change when updating non-existing service")
	}

	// 验证原有服务的指标没有被修改
	if len(updatedServices) > 0 {
		service := updatedServices[0]
		if service.Metrics != nil && service.Metrics[testMetricName] == testMetricValue {
			t.Error("Non-existing service update should not affect existing services")
		}
	}
}

func testK8sServiceDiscoveryUpdateServiceMetricUpdateServiceWithNilMetrics(t *testing.T) {
	t.Helper()

	// given
	discovery := createTestK8sServiceDiscoveryWithNilMetrics()

	// when
	discovery.UpdateServiceMetric(testServiceIP, testMetricName, testMetricValue)

	// then
	services := discovery.GetServices()
	if len(services) != testExpectedServicesLen {
		t.Fatalf("Expected %d services, got %d", testExpectedServicesLen, len(services))
	}

	service := services[0]
	if service.Metrics == nil {
		t.Fatal("Service metrics should be initialized")
	}

	if service.Metrics[testMetricName] != testMetricValue {
		t.Errorf("Expected metric value %f, got %f", testMetricValue, service.Metrics[testMetricName])
	}
}

func TestK8sServiceDiscoveryStart(t *testing.T) {
	t.Run("start_discovery_successfully", testK8sServiceDiscoveryStartStartDiscoverySuccessfully)
	t.Run("start_already_running_discovery", testK8sServiceDiscoveryStartStartAlreadyRunningDiscovery)
}

func testK8sServiceDiscoveryStartStartDiscoverySuccessfully(t *testing.T) {
	t.Helper()

	// given
	discovery := createTestK8sServiceDiscoveryWithFakeClient()

	// when
	err := discovery.Start()

	// then
	if err != nil {
		t.Errorf("Start should not return error, got: %v", err)
	}

	if !discovery.IsRunning() {
		t.Error("Discovery should be running after Start")
	}

	// cleanup
	cleanupDiscovery(t, discovery)
}

func testK8sServiceDiscoveryStartStartAlreadyRunningDiscovery(t *testing.T) {
	t.Helper()

	// given
	discovery := createTestK8sServiceDiscoveryWithFakeClient()
	err := discovery.Start()
	if err != nil {
		t.Fatalf("Initial start failed: %v", err)
	}

	// when
	err = discovery.Start()

	// then
	if err == nil {
		t.Error("Start should return error when already running")
	}

	if !strings.Contains(err.Error(), "已经在运行") {
		t.Errorf("Error message should indicate already running, got: %v", err)
	}

	// cleanup
	cleanupDiscovery(t, discovery)
}

func TestK8sServiceDiscoveryStop(t *testing.T) {
	t.Run("stop_running_discovery", testK8sServiceDiscoveryStopStopRunningDiscovery)
	t.Run("stop_not_running_discovery", testK8sServiceDiscoveryStopStopNotRunningDiscovery)
}

func testK8sServiceDiscoveryStopStopRunningDiscovery(t *testing.T) {
	t.Helper()

	// given
	discovery := createTestK8sServiceDiscoveryWithFakeClient()
	err := discovery.Start()
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}

	// when
	err = discovery.Stop()

	// then
	if err != nil {
		t.Errorf("Stop should not return error, got: %v", err)
	}

	if discovery.IsRunning() {
		t.Error("Discovery should not be running after Stop")
	}
}

func testK8sServiceDiscoveryStopStopNotRunningDiscovery(t *testing.T) {
	t.Helper()

	// given
	discovery := createTestK8sServiceDiscoveryWithFakeClient()

	// when
	err := discovery.Stop()

	// then
	if err != nil {
		t.Errorf("Stop should not return error for non-running discovery, got: %v", err)
	}

	if discovery.IsRunning() {
		t.Error("Discovery should not be running")
	}
}

func TestK8sServiceDiscoveryGetServices(t *testing.T) {
	t.Run("get_services_with_data", testK8sServiceDiscoveryGetServicesGetServicesWithData)
	t.Run("get_services_empty", testK8sServiceDiscoveryGetServicesGetServicesEmpty)
	t.Run("get_services_returns_copy", testK8sServiceDiscoveryGetServicesGetServicesReturnsCopy)
}

func testK8sServiceDiscoveryGetServicesGetServicesWithData(t *testing.T) {
	t.Helper()

	// given
	discovery := createTestK8sServiceDiscoveryWithServices()

	// when
	services := discovery.GetServices()

	// then
	if len(services) != testExpectedServicesLen {
		t.Errorf("Expected %d services, got %d", testExpectedServicesLen, len(services))
	}

	if len(services) > 0 {
		service := services[0]
		if service.Name != testServiceName {
			t.Errorf("Expected service name %s, got %s", testServiceName, service.Name)
		}
		if service.IP != testServiceIP {
			t.Errorf("Expected service IP %s, got %s", testServiceIP, service.IP)
		}
		if service.Port != testInferencePort {
			t.Errorf("Expected service port %d, got %d", testInferencePort, service.Port)
		}
	}
}

func testK8sServiceDiscoveryGetServicesGetServicesEmpty(t *testing.T) {
	t.Helper()

	// given
	discovery := createTestK8sServiceDiscoveryWithFakeClient()

	// when
	services := discovery.GetServices()

	// then
	if len(services) != testEmptyServicesLen {
		t.Errorf("Expected %d services, got %d", testEmptyServicesLen, len(services))
	}
}

func testK8sServiceDiscoveryGetServicesGetServicesReturnsCopy(t *testing.T) {
	t.Helper()

	// given
	discovery := createTestK8sServiceDiscoveryWithServices()
	originalServices := discovery.GetServices()

	// when
	modifiedServices := discovery.GetServices()
	if len(modifiedServices) > 0 {
		modifiedServices[0].Name = "modified-name"
	}

	// then
	newServices := discovery.GetServices()
	if len(originalServices) > 0 && len(newServices) > 0 {
		if newServices[0].Name != originalServices[0].Name {
			t.Error("GetServices should return a copy, not the original slice")
		}
	}
}

func TestK8sServiceDiscoveryProcessService(t *testing.T) {
	t.Run("process_service_with_cluster_ip", testK8sServiceDiscoveryProcessServiceProcessServiceWithClusterIP)
	t.Run("process_service_without_endpoints", testK8sServiceDiscoveryProcessServiceProcessServiceWithoutEndpoints)
	t.Run("process_service_with_invalid_port", testK8sServiceDiscoveryProcessServiceProcessServiceWithInvalidPort)
}

func testK8sServiceDiscoveryProcessServiceProcessServiceWithClusterIP(t *testing.T) {
	t.Helper()

	// given
	fakeClient := fake.NewSimpleClientset()

	// 创建测试用的 Endpoints
	testEndpoints := &corev1.Endpoints{
		ObjectMeta: metav1.ObjectMeta{
			Name:      testServiceName,
			Namespace: testNamespace,
		},
		Subsets: []corev1.EndpointSubset{
			{
				Addresses: []corev1.EndpointAddress{
					{IP: testServiceIP},
				},
				Ports: []corev1.EndpointPort{
					{Port: testPortInt32},
				},
			},
		},
	}

	_, err := fakeClient.CoreV1().Endpoints(testNamespace).Create(
		context.Background(),
		testEndpoints,
		metav1.CreateOptions{},
	)
	if err != nil {
		t.Fatalf("Failed to create test endpoints: %v", err)
	}

	discovery := &K8sServiceDiscovery{
		client:        fakeClient,
		Namespace:     testNamespace,
		InferencePort: testInferencePort,
	}
	k8sService := createTestK8sService()
	ctx := context.Background()

	// when
	services := discovery.processService(k8sService, ctx)

	// then
	if len(services) != testServiceCount {
		t.Errorf("Expected %d services, got %d", testServiceCount, len(services))
	}

	if len(services) > 0 {
		service := services[0]
		if service.Name != testServiceName {
			t.Errorf("Expected service name %s, got %s", testServiceName, service.Name)
		}
		if service.IP != testServiceIP {
			t.Errorf("Expected service IP %s, got %s", testServiceIP, service.IP)
		}
		if service.Port != testInferencePort {
			t.Errorf("Expected service port %d, got %d", testInferencePort, service.Port)
		}
	}
}

func testK8sServiceDiscoveryProcessServiceProcessServiceWithoutEndpoints(t *testing.T) {
	t.Helper()

	// given
	discovery := createTestK8sServiceDiscoveryWithFakeClient()
	k8sService := createTestK8sService()
	ctx := context.Background()

	// when
	services := discovery.processService(k8sService, ctx)

	// then
	if len(services) != testEmptyServicesLen {
		t.Errorf("Expected %d services when no endpoints, got %d", testEmptyServicesLen, len(services))
	}
}

func testK8sServiceDiscoveryProcessServiceProcessServiceWithInvalidPort(t *testing.T) {
	t.Helper()

	// given
	fakeClient := fake.NewSimpleClientset()
	discovery := &K8sServiceDiscovery{
		client:        fakeClient,
		Namespace:     testNamespace,
		InferencePort: 9999, // 不匹配的端口
	}
	k8sService := createTestK8sService()
	ctx := context.Background()

	// when
	services := discovery.processService(k8sService, ctx)

	// then
	if len(services) != testEmptyServicesLen {
		t.Errorf("Expected %d services with invalid port, got %d", testEmptyServicesLen, len(services))
	}
}

func TestK8sServiceDiscoveryGetServiceCount(t *testing.T) {
	t.Run("get_service_count_with_services", testK8sServiceDiscoveryGetServiceCountGetServiceCountWithServices)
	t.Run("get_service_count_empty", testK8sServiceDiscoveryGetServiceCountGetServiceCountEmpty)
}

func testK8sServiceDiscoveryGetServiceCountGetServiceCountWithServices(t *testing.T) {
	t.Helper()

	// given
	discovery := createTestK8sServiceDiscoveryWithServices()

	// when
	count := discovery.GetServiceCount()

	// then
	if count != testExpectedServicesLen {
		t.Errorf("Expected service count %d, got %d", testExpectedServicesLen, count)
	}
}

func testK8sServiceDiscoveryGetServiceCountGetServiceCountEmpty(t *testing.T) {
	t.Helper()

	// given
	discovery := createTestK8sServiceDiscoveryWithFakeClient()

	// when
	count := discovery.GetServiceCount()

	// then
	if count != testEmptyServicesLen {
		t.Errorf("Expected service count %d, got %d", testEmptyServicesLen, count)
	}
}

func TestK8sServiceDiscoveryGetServiceByHost(t *testing.T) {
	t.Run("get_existing_service_by_host", testK8sServiceDiscoveryGetServiceByHostGetExistingServiceByHost)
	t.Run("get_non_existing_service_by_host", testK8sServiceDiscoveryGetServiceByHostGetNonExistingServiceByHost)
}

func testK8sServiceDiscoveryGetServiceByHostGetExistingServiceByHost(t *testing.T) {
	t.Helper()

	// given
	discovery := createTestK8sServiceDiscoveryWithServices()

	// when
	service := discovery.GetServiceByHost(testServiceIP)

	// then
	if service == nil {
		t.Fatal("Expected to find service by host")
	}

	if service.IP != testServiceIP {
		t.Errorf("Expected service IP %s, got %s", testServiceIP, service.IP)
	}

	if service.Name != testServiceName {
		t.Errorf("Expected service name %s, got %s", testServiceName, service.Name)
	}
}

func testK8sServiceDiscoveryGetServiceByHostGetNonExistingServiceByHost(t *testing.T) {
	t.Helper()

	// given
	discovery := createTestK8sServiceDiscoveryWithServices()

	// when
	service := discovery.GetServiceByHost(testInvalidIP)

	// then
	if service != nil {
		t.Error("Expected nil for non-existing service host")
	}
}

// 辅助函数
func createTestK8sServiceDiscoveryWithFakeClient() *K8sServiceDiscovery {
	ctx, cancel := context.WithCancel(context.Background())
	fakeClient := fake.NewSimpleClientset()

	return &K8sServiceDiscovery{
		Namespace:     testNamespace,
		Labels:        map[string]string{testLabelKey: testLabelValue},
		Interval:      testInterval,
		InferencePort: testInferencePort,
		client:        fakeClient,
		services:      make([]model.Service, 0),
		stopChan:      make(chan struct{}),
		ctx:           ctx,
		cancel:        cancel,
		Timeout:       testDiscoveryTimeout,
	}
}

func createTestK8sServiceDiscoveryWithServices() *K8sServiceDiscovery {
	discovery := createTestK8sServiceDiscoveryWithFakeClient()

	// 添加测试服务
	testService := model.Service{
		Name:      testServiceName,
		NameSpace: testNamespace,
		IP:        testServiceIP,
		Port:      testInferencePort,
		Metrics:   make(map[string]float64),
		Score:     0,
	}

	discovery.services = []model.Service{testService}
	return discovery
}

func createTestK8sServiceDiscoveryWithNilMetrics() *K8sServiceDiscovery {
	discovery := createTestK8sServiceDiscoveryWithFakeClient()

	// 添加测试服务（Metrics 为 nil）
	testService := model.Service{
		Name:      testServiceName,
		NameSpace: testNamespace,
		IP:        testServiceIP,
		Port:      testInferencePort,
		Metrics:   nil, // 显式设置为 nil
		Score:     0,
	}

	discovery.services = []model.Service{testService}
	return discovery
}

func createTestK8sService() corev1.Service {
	return corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      testServiceName,
			Namespace: testNamespace,
			Labels:    map[string]string{testLabelKey: testLabelValue},
		},
		Spec: corev1.ServiceSpec{
			ClusterIP: testServiceIP,
			Ports: []corev1.ServicePort{
				{
					Port: testPortInt32,
				},
			},
		},
	}
}

func cleanupDiscovery(t *testing.T, discovery *K8sServiceDiscovery) {
	t.Helper()

	if discovery.IsRunning() {
		err := discovery.Stop()
		if err != nil {
			t.Errorf("Failed to stop discovery during cleanup: %v", err)
		}
	}
}
