package strategy

import "hermes-router/pkg/router/model"

type KVAwareStrategy struct {
	config *model.Config
}

func NewKVAwareStrategy(config *model.Config) *KVAwareStrategy {
	return &KVAwareStrategy{
		config: config,
	}
}

func (kvs *KVAwareStrategy) SelectService(serviceList []model.Service) (*model.Service, error) {
	bestService := &model.Service{
		Score: 0.0,
	}
	// 列举要用到所有参数
	a := 1.0
	b := 1.0
	c := 1.0
	kvHitRate := 0.0
	maxWaiting := 0.0
	// 浅拷贝serviceList
	services := make([]model.Service, len(serviceList))
	for i, service := range serviceList {
		services[i] = service
	}

	// 获取最大的等待请求数
	for _, service := range services {
		if waiting := service.Metrics["vllm:num_requests_waiting"]; waiting > maxWaiting {
			maxWaiting = waiting
		}
	}

	// 计算kv aware score
	for _, service := range services {
		service.Score = kvs.getKvAwareScore(&service, a, b, c, kvHitRate, maxWaiting)
		if bestService.Score == 0.0 || service.Score < bestService.Score {
			bestService = &service
		}
	}

	// 排序

	return nil, nil
}

func (kvs *KVAwareStrategy) getKvAwareScore(service *model.Service, a float64, b float64, c float64, kvHitRate float64, maxWaiting float64) float64 {
	score := 0.0
	score += a * (1.0 - kvHitRate)
	score += b * service.Metrics["vllm:gpu_cache_usage_perc"]
	score += c * (service.Metrics["vllm:num_requests_waiting"] / maxWaiting)
	return score
}
