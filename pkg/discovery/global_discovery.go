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
	"hermes-router/pkg/router/model"
	"hermes-router/pkg/utils/zlog"
)

// 全局服务发现实例
var globalDiscovery ServiceDiscovery

// InitializeGlobalDiscovery 初始化全局服务发现
func InitializeGlobalDiscovery(config *model.Config) error {
	// 创建服务发现工厂
	factory := NewDiscoveryFactory()

	// 根据配置创建服务发现实例
	discovery, err := factory.CreateDiscovery(config)
	if err != nil {
		zlog.LogError("创建服务发现失败: " + err.Error())
		return err
	}

	// 启动服务发现
	if err := discovery.Start(); err != nil {
		zlog.LogError("启动服务发现失败: " + err.Error())
		return err
	}

	globalDiscovery = discovery
	zlog.LogInfo("全局服务发现初始化成功，类型: " + config.Discovery.GetServiceDiscoveryType())
	return nil
}

// GetGlobalDiscovery 获取全局服务发现实例
func GetGlobalDiscovery() ServiceDiscovery { return globalDiscovery }

// UpdateServiceMetric 全局更新服务指标（仅当底层为 K8s 发现时可用）
func UpdateServiceMetric(ip, metricName string, value float64) {
	if k8sDiscovery, ok := globalDiscovery.(*K8sServiceDiscovery); ok {
		k8sDiscovery.UpdateServiceMetric(ip, metricName, value)
	}
}

// GetServices 获取服务列表
func GetServices() []model.Service {
	if globalDiscovery == nil {
		return []model.Service{}
	}
	return globalDiscovery.GetServices()
}

// IsDiscoveryRunning 检查服务发现是否正在运行
func IsDiscoveryRunning() bool {
	if globalDiscovery == nil {
		return false
	}
	return globalDiscovery.IsRunning()
}

// StopGlobalDiscovery 停止全局服务发现
func StopGlobalDiscovery() error {
	if globalDiscovery == nil {
		return nil
	}
	return globalDiscovery.Stop()
}

// GetServiceCount 获取服务数量
func GetServiceCount() int {
	if globalDiscovery == nil {
		return 0
	}

	if k8sDiscovery, ok := globalDiscovery.(*K8sServiceDiscovery); ok {
		return k8sDiscovery.GetServiceCount()
	}

	return len(globalDiscovery.GetServices())
}

// GetServiceByHost 根据主机名获取服务
func GetServiceByHost(host string) *model.Service {
	if globalDiscovery == nil {
		return nil
	}

	if k8sDiscovery, ok := globalDiscovery.(*K8sServiceDiscovery); ok {
		return k8sDiscovery.GetServiceByHost(host)
	}

	// 对于其他类型的服务发现，遍历查找
	services := globalDiscovery.GetServices()
	for _, service := range services {
		if service.IP == host {
			return &service
		}
	}

	return nil
}
