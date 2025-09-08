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

// Package model provides the router model for the router service.
package model

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// DiscoveryConfig 对应 config.yaml 中的 discovery 段
type DiscoveryConfig struct {
	Type            string            `yaml:"type"`
	Interval        int               `yaml:"interval"`
	LabelSelector   map[string]string `yaml:"labelSelector"`
	InferenceEngine string            `yaml:"inferenceEngine"`
	InferencePort   int               `yaml:"inferencePort"`
	ModelName       string            `yaml:"modelName"`
	Timeout         int               `yaml:"timeout"`
}

// CollectorConfig 对应 config.yaml 中的 collector 段
type CollectorConfig struct {
	Type     string   `yaml:"type"`
	Interval int      `yaml:"interval"`
	Metrics  []string `yaml:"metrics"`
	Timeout  int      `yaml:"timeout"`
}

// KVManagerConfig 对应 config.yaml 中的 kvmanager 段
type KVManagerConfig struct {
	URL               string  `yaml:"url"`
	Port              int     `yaml:"port"`
	MatchPath         string  `yaml:"matchPath"`
	Timeout           int     `yaml:"timeout"`
	KVHitRateWeight   float64 `yaml:"kvHitRateWeight"`   // KV命中率权重
	GPUUsageWeight    float64 `yaml:"gpuUsageWeight"`    // GPU使用率权重
	WaitingReqsWeight float64 `yaml:"waitingReqsWeight"` // 等待请求数权重
}

// Config 根配置结构体
type Config struct {
	Namespace string          `yaml:"namespace"`
	Strategy  string          `yaml:"strategy"`
	Discovery DiscoveryConfig `yaml:"discovery"`
	Collector CollectorConfig `yaml:"collector"`
	KVManager KVManagerConfig `yaml:"kvmanager"`
	Timeout   int             `yaml:"timeout"`
}

// LoadConfigFromFile 从指定文件路径加载配置
func LoadConfigFromFile(filePath string) (*Config, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("读取配置文件失败: %w", err)
	}

	var config Config
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("解析YAML配置失败: %w", err)
	}
	return &config, nil
}

// GetStrategyType 获取策略类型
func (c *Config) GetStrategyType() string { return c.Strategy }

// GetServiceDiscoveryType 获取服务发现类型
func (d *DiscoveryConfig) GetServiceDiscoveryType() string { return d.Type }

// GetServiceDiscoveryInterval 获取服务发现间隔
func (d *DiscoveryConfig) GetServiceDiscoveryInterval() int { return d.Interval }

// GetMetricCollectorInterval 获取指标收集间隔
func (c *CollectorConfig) GetMetricCollectorInterval() int { return c.Interval }

// GetMetricCollectorType 获取指标收集类型
func (c *CollectorConfig) GetMetricCollectorType() string { return c.Type }

// GetKVManagerURL 获取KV管理器URL
func (k *KVManagerConfig) GetKVManagerURL() string { return k.URL }

// GetKVManagerPort 获取KV管理器端口
func (k *KVManagerConfig) GetKVManagerPort() int { return k.Port }

// GetKVManagerMatchPath 获取KV管理器匹配路径
func (k *KVManagerConfig) GetKVManagerMatchPath() string { return k.MatchPath }

// Validate 验证配置的有效性
func (c *Config) Validate() error {
	if c.Strategy == "" {
		return fmt.Errorf("策略类型不能为空")
	}
	if c.Discovery.Type == "" {
		return fmt.Errorf("服务发现类型不能为空")
	}
	if c.Discovery.Interval <= 0 {
		return fmt.Errorf("服务发现间隔必须大于0")
	}
	if c.Collector.Interval <= 0 {
		return fmt.Errorf("指标收集间隔必须大于0")
	}
	if c.KVManager.URL == "" {
		return fmt.Errorf("KV管理器URL不能为空")
	}
	if c.KVManager.Port <= 0 {
		return fmt.Errorf("KV管理器端口必须大于0")
	}
	if c.KVManager.MatchPath == "" {
		return fmt.Errorf("KV管理器匹配路径不能为空")
	}
	return nil
}
