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

// Package main is the entry of hermes router service
package main

import (
	"context"
	"fmt"
	"hermes-router/pkg/metrics"

	"hermes-router/pkg/config/apiserver"
	"hermes-router/pkg/config/global"
	"hermes-router/pkg/config/runtime"
	"hermes-router/pkg/discovery"
	"hermes-router/pkg/router/model"
	"hermes-router/pkg/router/strategy"
	"hermes-router/pkg/utils/zlog"
)

// 项目启动时要先加载配置文件
// 先将config/config.yaml文件的配置信息加载到内存
func main() {
	zlog.LogInfo("hermes router start")

	// 加载配置
	config, err := model.LoadConfigFromFile(global.ConfigFilePath)
	if err != nil {
		zlog.LogError("加载配置失败: " + err.Error())
		return
	}

	// 验证配置
	if err := config.Validate(); err != nil {
		zlog.LogError("配置验证失败: " + err.Error())
		return
	}

	// 打印配置信息
	zlog.LogInfo("策略类型: " + config.GetStrategyType())
	zlog.LogInfo("服务发现类型: " + config.Discovery.GetServiceDiscoveryType())
	zlog.LogInfo("推理引擎: " + config.Discovery.InferenceEngine)
	zlog.LogInfo(fmt.Sprintf("服务发现间隔: %d秒", config.Discovery.GetServiceDiscoveryInterval()))
	zlog.LogInfo(fmt.Sprintf("指标收集间隔: %d秒", config.Collector.GetMetricCollectorInterval()))
	zlog.LogInfo("KV管理器URL: " + config.KVManager.GetKVManagerURL())
	zlog.LogInfo(fmt.Sprintf("KV管理器端口: %d", config.KVManager.GetKVManagerPort()))
	zlog.LogInfo("KV管理器匹配路径: " + config.KVManager.GetKVManagerMatchPath())

	// 初始化全局路由策略
	if err := strategy.InitializeGlobalStrategy(config); err != nil {
		zlog.LogError("初始化全局路由策略失败: " + err.Error())
		return
	}

	// 初始化全局服务发现
	if err := discovery.InitializeGlobalDiscovery(config); err != nil {
		zlog.LogError("初始化全局服务发现失败: " + err.Error())
		return
	}

	// 启动全局指标采集
	if err := metrics.InitializeGlobalCollector(config); err != nil {
		zlog.LogError("初始化全局指标采集失败: " + err.Error())
		return
	}

	runOptions := runtime.NewRunConfig()

	ctx := context.TODO()

	apiServer, err := apiserver.NewAPIServer(runOptions)
	if err != nil {
		errorMessage := fmt.Sprintf("LogError build apiServer: %s", err)
		zlog.LogError(errorMessage)
	}

	err = apiServer.Run(ctx)
	if err != nil {
		errorMessage := fmt.Sprintf("LogError running apiServer: %s", err)
		zlog.LogError(errorMessage)
	}
}
