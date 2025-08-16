package discovery

import (
	"fmt"
	"hermes-router/pkg/router/model"
)

// DiscoveryFactory 服务发现工厂
type DiscoveryFactory struct{}

// NewDiscoveryFactory 创建服务发现工厂
func NewDiscoveryFactory() *DiscoveryFactory {
	return &DiscoveryFactory{}
}

// CreateDiscovery 根据配置创建服务发现实例
func (df *DiscoveryFactory) CreateDiscovery(config *model.BaseConfig) (ServiceDiscovery, error) {
	switch config.GetServiceDiscoveryType() {
	case "k8s-service":
		return df.createK8sDiscovery(config)
	default:
		return nil, fmt.Errorf("不支持的服务发现类型: %s", config.GetServiceDiscoveryType())
	}
}

// createK8sDiscovery 创建K8s服务发现
func (df *DiscoveryFactory) createK8sDiscovery(config *model.BaseConfig) (ServiceDiscovery, error) {
	// 从配置中提取K8s相关配置
	// 这里可以根据需要扩展配置结构
	discoveryConfig := &DiscoveryConfig{
		Namespace: "default", // 默认命名空间，可以从配置中获取
		Labels: map[string]string{
			"app": "vllm", // 默认标签，可以从配置中获取
		},
		Interval: config.GetServiceDiscoveryInterval(),
	}

	// TODO: 检查config.yaml中是否指定了服务发现的配置，有的话使用

	return NewK8sServiceDiscovery(discoveryConfig)
}
