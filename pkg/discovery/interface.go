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
