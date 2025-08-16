package discovery

import (
	"context"
	"fmt"
	"sync"
	"time"

	"hermes-router/pkg/router/model"
	"hermes-router/pkg/utils/zlog"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

// K8sServiceDiscovery K8s服务发现实现
type K8sServiceDiscovery struct {
	config   *DiscoveryConfig
	client   *kubernetes.Clientset
	services []model.Service
	mu       sync.RWMutex
	running  bool
	stopChan chan struct{}
	ctx      context.Context
	cancel   context.CancelFunc
}

// NewK8sServiceDiscovery 创建K8s服务发现实例
func NewK8sServiceDiscovery(config *DiscoveryConfig) (*K8sServiceDiscovery, error) {
	// 获取K8s配置
	k8sConfig, err := rest.InClusterConfig()
	if err != nil {
		// 如果不在集群内，尝试使用kubeconfig
		k8sConfig, err = rest.InClusterConfig()
		if err != nil {
			return nil, fmt.Errorf("获取K8s配置失败: %w", err)
		}
	}

	// 创建K8s客户端
	clientset, err := kubernetes.NewForConfig(k8sConfig)
	if err != nil {
		return nil, fmt.Errorf("创建K8s客户端失败: %w", err)
	}

	ctx, cancel := context.WithCancel(context.Background())

	return &K8sServiceDiscovery{
		config:   config,
		client:   clientset,
		services: make([]model.Service, 0),
		stopChan: make(chan struct{}),
		ctx:      ctx,
		cancel:   cancel,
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
	zlog.LogInfo("启动K8s服务发现，命名空间: " + k.config.Namespace)

	// 立即执行一次服务发现
	if err := k.discoverServices(); err != nil {
		zlog.LogError("初始服务发现失败: " + err.Error())
	}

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
	ticker := time.NewTicker(time.Duration(k.config.Interval) * time.Second)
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
	labelSelector := ""
	if len(k.config.Labels) > 0 {
		for key, value := range k.config.Labels {
			if labelSelector != "" {
				labelSelector += ","
			}
			labelSelector += fmt.Sprintf("%s=%s", key, value)
		}
	}

	// 获取服务列表
	services, err := k.client.CoreV1().Services(k.config.Namespace).List(
		k.ctx,
		metav1.ListOptions{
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
		endpoints, err := k.client.CoreV1().Endpoints(k.config.Namespace).Get(
			k.ctx,
			svc.Name,
			metav1.GetOptions{},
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
			service := model.Service{
				Url:  fmt.Sprintf("http://%s.%s.svc.cluster.local:%d", svc.Name, k.config.Namespace, port.Port),
				Host: svc.Name,
				Metrics: map[string]string{
					"namespace": k.config.Namespace,
					"port":      fmt.Sprintf("%d", port.Port),
					"protocol":  string(port.Protocol),
				},
			}

			// 添加标签信息到指标中
			for key, value := range svc.Labels {
				service.Metrics["label_"+key] = value
			}

			discoveredServices = append(discoveredServices, service)
		}
	}

	// 更新服务列表
	k.mu.Lock()
	k.services = discoveredServices
	k.mu.Unlock()

	zlog.LogInfo(fmt.Sprintf("发现 %d 个服务", len(discoveredServices)))
	return nil
}

// GetServiceCount 获取服务数量
func (k *K8sServiceDiscovery) GetServiceCount() int {
	k.mu.RLock()
	defer k.mu.RUnlock()
	return len(k.services)
}

// GetServiceByHost 根据主机名获取服务
func (k *K8sServiceDiscovery) GetServiceByHost(host string) *model.Service {
	k.mu.RLock()
	defer k.mu.RUnlock()

	for _, service := range k.services {
		if service.Host == host {
			return &service
		}
	}
	return nil
}
