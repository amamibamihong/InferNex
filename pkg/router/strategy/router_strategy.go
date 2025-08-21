package strategy

import (
	"hermes-router/pkg/router/model"
	"hermes-router/pkg/utils/zlog"

	"github.com/pkg/errors"
)

// IRouteStrategy 定义路由策略接口
type IRouteStrategy interface {
	SelectService(serviceList []model.Service, request *model.ChatCompletionRequest) (*model.Service, error)
}

type RouteStrategyFactory struct{}

func (rsf RouteStrategyFactory) CreateStrategy(config *model.Config) (IRouteStrategy, error) {
	strategyType := config.GetStrategyType()
	zlog.LogInfo("创建路由策略，类型: " + strategyType)

	switch strategyType {
	case "kv-aware":
		strategy := NewKVAwareStrategy(config)
		zlog.LogInfo("成功创建KV-Aware策略实例")
		return strategy, nil
	default:
		zlog.LogError("未知的策略类型: " + strategyType)
		return nil, errors.New("unknown strategy: " + strategyType)
	}
}

// 全局策略实例，在服务启动时初始化
var globalStrategy IRouteStrategy

// InitializeGlobalStrategy 初始化全局路由策略
func InitializeGlobalStrategy(config *model.Config) error {
	zlog.LogInfo("开始初始化全局路由策略，策略类型: " + config.GetStrategyType())

	// 创建策略工厂
	factory := RouteStrategyFactory{}

	// 根据配置创建策略
	strategy, err := factory.CreateStrategy(config)
	if err != nil {
		zlog.LogError("创建路由策略失败: " + err.Error())
		return err
	}

	globalStrategy = strategy
	zlog.LogInfo("全局路由策略初始化成功，策略类型: " + config.GetStrategyType())
	return nil
}

// GetGlobalStrategy 获取全局策略实例
func GetGlobalStrategy() IRouteStrategy {
	return globalStrategy
}

// IsStrategyInitialized 检查策略是否已初始化
func IsStrategyInitialized() bool {
	return globalStrategy != nil
}
