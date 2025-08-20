package strategy

import (
	"hermes-router/pkg/router/model"
	"hermes-router/pkg/utils/zlog"

	"github.com/pkg/errors"
)

// IRouteStrategy 定义路由策略接口
type IRouteStrategy interface {
	SelectService(serviceList []model.Service) (*model.Service, error)
}

type RouteStrategyFactory struct{}

func (rsf RouteStrategyFactory) CreateStrategy(config *model.Config) (IRouteStrategy, error) {
	switch config.GetStrategyType() {
	case "kv-aware":
		return NewKVAwareStrategy(config), nil // TODO: implement kv-aware strategy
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
