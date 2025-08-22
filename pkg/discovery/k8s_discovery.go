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

// Package discovery provides the discovery for the router service.
package discovery

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"hermes-router/pkg/router/model"
	"hermes-router/pkg/utils/zlog"

	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/client-go/util/homedir"
)

// K8sServiceDiscovery K8s服务发现实现
type K8sServiceDiscovery struct {
	Namespace     string            // Kubernetes命名空间
	Labels        map[string]string // 标签选择器
	Interval      int               // 刷新间隔（秒）
	InferencePort int               // 推理服务端口
	client        *kubernetes.Clientset
	services      []model.Service
	mu            sync.RWMutex
	running       bool
	stopChan      chan struct{}
	ctx           context.Context
	cancel        context.CancelFunc
}

// UpdateServiceMetric 更新指定 host 的某个指标
func (k *K8sServiceDiscovery) UpdateServiceMetric(ip, metricName string, value float64) {
	k.mu.Lock()
	defer k.mu.Unlock()
	for i := range k.services {
		if k.services[i].IP == ip {
			if k.services[i].Metrics == nil {
				k.services[i].Metrics = make(map[string]float64)
			}
			k.services[i].Metrics[metricName] = value
			return
		}
	}
}

// NewK8sServiceDiscovery 创建K8s服务发现实例
func NewK8sServiceDiscovery(config *model.DiscoveryConfig, namespace string) (*K8sServiceDiscovery, error) {
	// 获取K8s配置：优先使用集群内配置；失败则回退到本地 kubeconfig
	k8sConfig, err := rest.InClusterConfig()
	if err != nil {
		var kubeconfigPath string
		if envPath := os.Getenv("KUBECONFIG"); envPath != "" {
			kubeconfigPath = envPath
		} else if home := homedir.HomeDir(); home != "" {
			kubeconfigPath = filepath.Join(home, ".kube", "config")
		}
		if kubeconfigPath == "" {
			return nil, fmt.Errorf("获取K8s配置失败: %w", err)
		}
		k8sConfig, err = clientcmd.BuildConfigFromFlags("", kubeconfigPath)
		if err != nil {
			return nil, fmt.Errorf("通过kubeconfig加载K8s配置失败: %w", err)
		}
	}

	// 创建K8s客户端
	clientset, err := kubernetes.NewForConfig(k8sConfig)
	if err != nil {
		return nil, fmt.Errorf("创建K8s客户端失败: %w", err)
	}

	ctx, cancel := context.WithCancel(context.Background())

	return &K8sServiceDiscovery{
		Namespace:     namespace,
		Labels:        config.LabelSelector,
		Interval:      config.GetServiceDiscoveryInterval(),
		InferencePort: config.InferencePort,
		client:        clientset,
		services:      make([]model.Service, 0),
		stopChan:      make(chan struct{}),
		ctx:           ctx,
		cancel:        cancel,
	}, nil
}

// Start 启动服务发现
func (k *K8sServiceDiscovery) Start() error {
	k.mu.Lock()
	defer k.mu.Unlock()

	if k.running {
		return fmt.Errorf("服务发现已经在运行")
	}

	k.running = true
	zlog.LogInfo("启动K8s服务发现，命名空间: " + k.Namespace)

	// 异步执行一次初始服务发现，避免阻塞启动流程
	go func() {
		if err := k.discoverServices(); err != nil {
			zlog.LogError("初始服务发现失败: " + err.Error())
		}
	}()

	// 启动后台协程
	go k.runDiscoveryLoop()

	return nil
}

// Stop 停止服务发现
func (k *K8sServiceDiscovery) Stop() error {
	k.mu.Lock()
	defer k.mu.Unlock()

	if !k.running {
		return nil
	}

	k.running = false
	k.cancel()
	close(k.stopChan)
	zlog.LogInfo("停止K8s服务发现")

	return nil
}

// GetServices 获取服务列表
func (k *K8sServiceDiscovery) GetServices() []model.Service {
	k.mu.RLock()
	defer k.mu.RUnlock()

	// 返回副本，避免并发修改
	services := make([]model.Service, len(k.services))
	copy(services, k.services)
	return services
}

// IsRunning 检查是否正在运行
func (k *K8sServiceDiscovery) IsRunning() bool {
	k.mu.RLock()
	defer k.mu.RUnlock()
	return k.running
}

// runDiscoveryLoop 运行服务发现循环
func (k *K8sServiceDiscovery) runDiscoveryLoop() {
	ticker := time.NewTicker(time.Duration(k.Interval) * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-k.ctx.Done():
			zlog.LogInfo("服务发现循环已停止")
			return
		case <-k.stopChan:
			zlog.LogInfo("服务发现循环已停止")
			return
		case <-ticker.C:
			if err := k.discoverServices(); err != nil {
				zlog.LogError("服务发现失败: " + err.Error())
			}
		}
	}
}

// discoverServices 发现服务
func (k *K8sServiceDiscovery) discoverServices() error {
	// 构建标签选择器
	// 为每次发现设置超时，避免长时间阻塞
	ctx, cancel := context.WithTimeout(k.ctx, 10*time.Second)
	defer cancel()
	labelSelector := ""
	if len(k.Labels) > 0 {
		for key, value := range k.Labels {
			if labelSelector != "" {
				labelSelector += ","
			}
			labelSelector += fmt.Sprintf("%s=%s", key, value)
		}
	}

	// 获取服务列表
	services, err := k.client.CoreV1().Services(k.Namespace).List(
		ctx,
		v1.ListOptions{
			LabelSelector: labelSelector,
		},
	)
	if err != nil {
		return fmt.Errorf("获取K8s服务列表失败: %w", err)
	}

	// 转换为内部服务模型
	var discoveredServices []model.Service
	for _, svc := range services.Items {
		// 获取服务的端点信息
		endpoints, err := k.client.CoreV1().Endpoints(k.Namespace).Get(
			ctx,
			svc.Name,
			v1.GetOptions{},
		)
		if err != nil {
			zlog.LogError(fmt.Sprintf("获取服务 %s 的端点失败: %v", svc.Name, err))
			continue
		}

		// 检查是否有可用的端点
		if len(endpoints.Subsets) == 0 {
			zlog.LogInfo(fmt.Sprintf("服务 %s 没有可用的端点", svc.Name))
			continue
		}

		// 为每个端口创建服务实例
		for _, port := range svc.Spec.Ports {
			// 端口过滤：若配置了 InferencePort，则仅采纳该端口
			if k.InferencePort > 0 && int(port.Port) != k.InferencePort {
				continue
			}
			resolvedPort := int(port.Port)
			if k.InferencePort > 0 {
				resolvedPort = k.InferencePort
			}
			// 使用Service的ClusterIP
			serviceIP := svc.Spec.ClusterIP
			if serviceIP == "" || serviceIP == "None" {
				// TODO:如果没有ClusterIP（如Headless Service），则使用服务名称
				zlog.LogInfo(fmt.Sprintf("服务 %s 没有ClusterIP，使用服务名称", svc.Name))
				service := model.Service{
					Name:      svc.Name,
					NameSpace: k.Namespace,
					IP:        svc.Name,
					Port:      resolvedPort,
					Metrics:   map[string]float64{},
					Score:     0,
				}
				discoveredServices = append(discoveredServices, service)
			} else {
				// 使用Service的ClusterIP
				service := model.Service{
					Name:      svc.Name,
					NameSpace: k.Namespace,
					IP:        serviceIP,
					Port:      resolvedPort,
					Metrics:   map[string]float64{},
					Score:     0,
				}
				discoveredServices = append(discoveredServices, service)
			}
		}
	}

	// 更新服务列表
	k.mu.Lock()
	k.services = discoveredServices
	k.mu.Unlock()

	zlog.LogInfo(fmt.Sprintf("发现 %d 个服务", len(discoveredServices)))
	for i, svc := range discoveredServices {
		zlog.LogInfo(fmt.Sprintf("服务[%d]: name=%s namespace=%s ip=%s port=%d url=%s",
			i, svc.Name, svc.NameSpace, svc.IP, svc.Port, svc.GetURL()))
	}
	return nil
}

// GetServiceCount 获取服务数量
func (k *K8sServiceDiscovery) GetServiceCount() int {
	k.mu.RLock()
	defer k.mu.RUnlock()
	return len(k.services)
}

// GetServiceByHost 根据主机名获取服务
func (k *K8sServiceDiscovery) GetServiceByHost(ip string) *model.Service {
	k.mu.RLock()
	defer k.mu.RUnlock()

	for _, service := range k.services {
		if service.IP == ip {
			return &service
		}
	}
	return nil
}
