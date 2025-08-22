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
