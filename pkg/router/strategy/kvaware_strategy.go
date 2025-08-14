package strategy

import "hermes-router/pkg/router/model"

type KVAwareStrategy struct{}

func NewKVAwareStrategy() *KVAwareStrategy {
	return &KVAwareStrategy{}
}

func (kvs *KVAwareStrategy) selectService(serviceList []model.Service) (*model.Service, error) {
	// TODO 实现kv aware 路由策略
	return nil, nil
}
