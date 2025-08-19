package metrics

import (
	"hermes-router/pkg/router/model"
	"hermes-router/pkg/utils/zlog"
)

var globalCollector MetricCollector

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

func GetGlobalCollector() MetricCollector { return globalCollector }
