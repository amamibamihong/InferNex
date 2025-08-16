package discovery

import (
	"hermes-router/pkg/router/model"
)

// ServiceDiscovery 服务发现接口
type ServiceDiscovery interface {
	// Start 启动服务发现
	Start() error

	// Stop 停止服务发现
	Stop() error

	// GetServices 获取服务列表
	GetServices() []model.Service

	// IsRunning 检查是否正在运行
	IsRunning() bool
}

// DiscoveryConfig 服务发现配置
type DiscoveryConfig struct {
	Namespace string            // Kubernetes命名空间
	Labels    map[string]string // 标签选择器
	Interval  int               // 刷新间隔（秒）
}
