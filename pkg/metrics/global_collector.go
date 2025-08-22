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

// Package metrics provides the metrics for the router service.
package metrics

import (
	"hermes-router/pkg/router/model"
	"hermes-router/pkg/utils/zlog"
)

var globalCollector MetricCollector

// InitializeGlobalCollector 初始化全局指标采集
func InitializeGlobalCollector(config *model.Config) error {
	factory := NewMetricCollectorFactory()
	collector, err := factory.CreateCollector(config)
	if err != nil {
		zlog.LogError("创建指标采集失败: " + err.Error())
		return err
	}

	// 启动服务发现
	if err := collector.Start(); err != nil {
		zlog.LogError("启动指标采集失败: " + err.Error())
		return err
	}

	globalCollector = collector
	zlog.LogInfo("全局指标采集初始化成功，类型: " + config.Collector.GetMetricCollectorType())
	return nil
}

// GetGlobalCollector 获取全局指标采集
func GetGlobalCollector() MetricCollector { return globalCollector }
