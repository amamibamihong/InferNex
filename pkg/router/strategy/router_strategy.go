package strategy

import (
	"hermes-router/pkg/router/model"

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
