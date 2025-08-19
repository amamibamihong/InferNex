package metrics

import (
	"fmt"
	"hermes-router/pkg/router/model"
)

// MetricCollectorFactory 根据配置创建采集器
type MetricCollectorFactory struct{}

func NewMetricCollectorFactory() *MetricCollectorFactory { return &MetricCollectorFactory{} }

// Create 根据配置创建采集器
func (f *MetricCollectorFactory) CreateCollector(config *model.Config) (MetricCollector, error) {
	switch config.Collector.Type {
	case "vllm":
		return NewVLLMCollector(config), nil
	default:
		return nil, fmt.Errorf("不支持的采集器类型: %s", config.Collector.Type)
	}
}
