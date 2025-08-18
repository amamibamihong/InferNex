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

	// TODO: 检查config.yaml中是否指定了服务发现的配置，有的话使用

	return NewK8sServiceDiscovery(config)
}
