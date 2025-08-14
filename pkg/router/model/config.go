package model

// BaseConfig 定义基础配置
type BaseConfig struct {
	StrategyType string
	// 服务发现模块配置
	ServiceDiscoveryType            string
	ServiceDiscoveryRefreshInterval float32 // 刷新间隔，数据类型要考虑
	// 指标发现模块配置
	MetricCollectorType            string
	MetricCollectorRefreshInterval float32
}

func NewBaseConfig() *BaseConfig {
	return &BaseConfig{
		// TODO
	}
}

func (c *BaseConfig) GetStrategyType() string {
	return c.StrategyType
}

type KubernetesConfig struct {
	*BaseConfig
	NameSpace string
}

func NewKubernetesConfig() *KubernetesConfig {
	return &KubernetesConfig{
		BaseConfig: NewBaseConfig(),
		NameSpace:  "default", //TODO
	}
}
