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

// Package strategy provides the router strategy for the router service.
package strategy

import (
	"fmt"
	"sync/atomic"

	"github.com/pkg/errors"

	"hermes-router/pkg/router/model"
	"hermes-router/pkg/utils/zlog"
)

// RoundRobinStrategy 是轮询路由策略的实现
type RoundRobinStrategy struct {
	config *model.Config
}

// 全局轮询索引，使用原子操作保证并发安全
var globalRoundRobinIndex int64 = 0

// NewRoundRobinStrategy 创建一个RoundRobinStrategy实例
func NewRoundRobinStrategy(config *model.Config) *RoundRobinStrategy {
	return &RoundRobinStrategy{
		config: config,
	}
}

// SelectService 使用轮询策略选择一个服务
func (rrs *RoundRobinStrategy) SelectService(serviceList []model.Service,
	request *model.ChatCompletionRequest) (*model.Service, error) {
	if len(serviceList) == 0 {
		return nil, errors.New("no service available")
	}

	// 获取当前索引并原子递增
	currentIndex := atomic.AddInt64(&globalRoundRobinIndex, 1) - 1

	// 处理越界问题：使用取模运算确保索引在有效范围内
	// 同时处理负数情况（虽然理论上不会发生，但为了安全）
	serviceCount := int64(len(serviceList))
	if serviceCount == 0 {
		return nil, errors.New("service list is empty")
	}

	// 当索引超过服务列表长度时，重置为0避免整数溢出
	if currentIndex >= serviceCount {
		atomic.StoreInt64(&globalRoundRobinIndex, 0)
		currentIndex = 0
	}

	// 直接使用currentIndex，因为已经确保在有效范围内
	adjustedIndex := currentIndex

	// 选择目标服务
	targetService := &serviceList[adjustedIndex]

	zlog.LogInfo("轮询策略选择服务: " + targetService.IP +
		", 当前索引: " + fmt.Sprintf("%d", currentIndex) +
		", 服务总数: " + fmt.Sprintf("%d", serviceCount))

	return targetService, nil
}
