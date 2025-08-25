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
	"fmt"

	"hermes-router/pkg/router/model"
)

// MetricCollectorFactory 根据配置创建采集器
type MetricCollectorFactory struct{}

// NewMetricCollectorFactory 创建采集器工厂
func NewMetricCollectorFactory() *MetricCollectorFactory { return &MetricCollectorFactory{} }

// CreateCollector 根据配置创建采集器
func (f *MetricCollectorFactory) CreateCollector(config *model.Config) (MetricCollector, error) {
	switch config.Collector.Type {
	case "vllm":
		return NewVLLMCollector(config), nil
	default:
		return nil, fmt.Errorf("不支持的采集器类型: %s", config.Collector.Type)
	}
}
