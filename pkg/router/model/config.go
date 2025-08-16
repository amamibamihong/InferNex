package model

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// BaseConfig 定义基础配置，对应config.yaml中的baseConfig字段
type BaseConfig struct {
	Strategy                 string `yaml:"strategy"`
	ServiceDiscovery         string `yaml:"serviceDiscovery"`
	InferenceEngine          string `yaml:"inferenceEngine"`
	ServiceDiscoveryInterval int    `yaml:"serviceDiscoveryInterval"`
	MetricCollectorInterval  int    `yaml:"metricCollectorInterval"`
}

// Config 根配置结构体，对应整个config.yaml文件
type Config struct {
	BaseConfig BaseConfig `yaml:"baseConfig"`
}

// NewBaseConfig 创建默认的基础配置
func NewBaseConfig() *BaseConfig {
	return &BaseConfig{
		Strategy:                 "kv-aware",
		ServiceDiscovery:         "k8s-service",
		InferenceEngine:          "vllm",
		ServiceDiscoveryInterval: 1,
		MetricCollectorInterval:  1,
	}
}

// LoadConfigFromFile 从指定文件路径加载配置
func LoadConfigFromFile(filePath string) (*Config, error) {
	// 读取配置文件
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("读取配置文件失败: %w", err)
	}

	// 解析YAML
	var config Config
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("解析YAML配置失败: %w", err)
	}

	return &config, nil
}

// GetStrategyType 获取策略类型
func (c *BaseConfig) GetStrategyType() string {
	return c.Strategy
}

// GetServiceDiscoveryType 获取服务发现类型
func (c *BaseConfig) GetServiceDiscoveryType() string {
	return c.ServiceDiscovery
}

// GetInferenceEngine 获取推理引擎
func (c *BaseConfig) GetInferenceEngine() string {
	return c.InferenceEngine
}

// GetServiceDiscoveryInterval 获取服务发现间隔
func (c *BaseConfig) GetServiceDiscoveryInterval() int {
	return c.ServiceDiscoveryInterval
}

// GetMetricCollectorInterval 获取指标收集间隔
func (c *BaseConfig) GetMetricCollectorInterval() int {
	return c.MetricCollectorInterval
}

// Validate 验证配置的有效性
func (c *BaseConfig) Validate() error {
	if c.Strategy == "" {
		return fmt.Errorf("策略类型不能为空")
	}
	if c.ServiceDiscovery == "" {
		return fmt.Errorf("服务发现类型不能为空")
	}
	if c.InferenceEngine == "" {
		return fmt.Errorf("推理引擎不能为空")
	}
	if c.ServiceDiscoveryInterval <= 0 {
		return fmt.Errorf("服务发现间隔必须大于0")
	}
	if c.MetricCollectorInterval <= 0 {
		return fmt.Errorf("指标收集间隔必须大于0")
	}
	return nil
}
