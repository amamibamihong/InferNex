package strategy

import (
	"fmt"
	"hermes-router/pkg/router/model"
	"hermes-router/pkg/utils/zlog"
)

type KVAwareStrategy struct {
	config *model.Config
}

func NewKVAwareStrategy(config *model.Config) *KVAwareStrategy {
	return &KVAwareStrategy{
		config: config,
	}
}

func (kvs *KVAwareStrategy) SelectService(serviceList []model.Service) (*model.Service, error) {
	if len(serviceList) == 0 {
		return nil, nil
	}

	bestService := &serviceList[0] // 初始化为第一个服务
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
		if waiting, exists := service.Metrics["vllm:num_requests_waiting"]; exists && waiting > maxWaiting {
			maxWaiting = waiting
		}
	}

	// 计算kv aware score
	for i := range services {
		services[i].Score = kvs.getKvAwareScore(&services[i], a, b, c, kvHitRate, maxWaiting)
		if i == 0 || services[i].Score < bestService.Score {
			bestService = &services[i]
		}
	}

	// 确保返回的是有效的服务
	if bestService == nil || bestService.Host == "" {
		return nil, nil
	}

	return bestService, nil
}

func (kvs *KVAwareStrategy) getKvAwareScore(service *model.Service, a float64, b float64, c float64, kvHitRate float64, maxWaiting float64) float64 {
	score := 0.0
	score += a * (1.0 - kvHitRate)

	// 获取指标值用于日志显示
	gpuUsage := 0.0
	waiting := 0.0

	// 安全访问指标
	if val, exists := service.Metrics["vllm:gpu_cache_usage_perc"]; exists {
		gpuUsage = val
		score += b * gpuUsage
	}

	if val, exists := service.Metrics["vllm:num_requests_waiting"]; exists && maxWaiting > 0 {
		waiting = val
		score += c * (waiting / maxWaiting)
	}

	// 打印得分计算过程
	zlog.LogInfo(fmt.Sprintf("服务 %s 得分计算: score=%.2f*(1-%.2f)+%.2f*%.2f+%.2f*(%.2f/%.2f)=%.2f",
		service.Host, a, kvHitRate, b, gpuUsage, c, waiting, maxWaiting, score))

	return score
}
