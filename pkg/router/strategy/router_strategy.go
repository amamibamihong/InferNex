package strategy

import (
	"hermes-router/pkg/router/model"
	"hermes-router/pkg/utils/zlog"

	"github.com/pkg/errors"
)

// IRouteStrategy 定义路由策略接口
type IRouteStrategy interface {
	selectService(serviceList []model.Service) (*model.Service, error)
}

type RouteStrategyFactory struct{}

func (rsf RouteStrategyFactory) CreateStrategy(strategy string) (IRouteStrategy, error) {
	switch strategy {
	case "kv-aware":
		return NewKVAwareStrategy(), nil // TODO: implement kv-aware strategy
	default:
		return nil, errors.New("unknown strategy")
	}
}

// 全局策略实例，在服务启动时初始化
var globalStrategy IRouteStrategy

// InitializeGlobalStrategy 初始化全局路由策略
func InitializeGlobalStrategy(config *model.Config) error {
	// 创建策略工厂
	factory := RouteStrategyFactory{}

	// 根据配置创建策略
	strategy, err := factory.CreateStrategy(config.BaseConfig.GetStrategyType())
	if err != nil {
		zlog.LogError("创建路由策略失败: " + err.Error())
		return err
	}

	globalStrategy = strategy
	zlog.LogInfo("全局路由策略初始化成功，策略类型: " + config.BaseConfig.GetStrategyType())
	return nil
}

// GetGlobalStrategy 获取全局策略实例
func GetGlobalStrategy() IRouteStrategy {
	return globalStrategy
}

// SelectService 使用全局策略选择服务
func SelectService(serviceList []model.Service) (*model.Service, error) {
	if globalStrategy == nil {
		return nil, errors.New("全局路由策略未初始化")
	}

	return globalStrategy.selectService(serviceList)
}

// IsStrategyInitialized 检查策略是否已初始化
func IsStrategyInitialized() bool {
	return globalStrategy != nil
}
