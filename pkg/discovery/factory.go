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
	"fmt"

	"hermes-router/pkg/router/model"
)

// DiscoveryFactory 服务发现工厂结构体，在创建服务发现实例时使用
type DiscoveryFactory struct{}

// NewDiscoveryFactory 创建服务发现工厂实例，返回一个DiscoveryFactory结构体指针
func NewDiscoveryFactory() *DiscoveryFactory {
	return &DiscoveryFactory{}
}

// CreateDiscovery 根据配置创建服务发现实例
func (df *DiscoveryFactory) CreateDiscovery(config *model.Config) (ServiceDiscovery, error) {
	switch config.Discovery.GetServiceDiscoveryType() {
	case "k8s-service":
		return df.createK8sDiscovery(config)
	default:
		return nil, fmt.Errorf("不支持的服务发现类型: %s", config.Discovery.GetServiceDiscoveryType())
	}
}

// createK8sDiscovery 创建K8s服务发现
func (df *DiscoveryFactory) createK8sDiscovery(config *model.Config) (ServiceDiscovery, error) {
	return NewK8sServiceDiscovery(&config.Discovery, config.Namespace)
}
