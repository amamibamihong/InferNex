package strategy

import (
	"github.com/pkg/errors"
	"hermes-router/pkg/router/model"
)

// IRouteStrategy 定义路由策略接口
type IRouteStrategy interface {
	selectService(serviceList []model.Service) (*model.Service, error)
}

type RouteStrategyFactory struct{}

func (rsf RouteStrategyFactory) CreateStrategy(strategy string) (IRouteStrategy, error) {
	switch strategy {
	case "kvaware":
		return NewKVAwareStrategy(), nil // TODO: implement kvaware strategy
	default:
		return nil, errors.New("unknown strategy")
	}
}
