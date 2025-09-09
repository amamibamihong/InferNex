/*
 * Copyright (c) 2024 Huawei Technologies Co., Ltd.
 * openFuyao is licensed under Mulan PSL v2.
 * You can use this software according to the terms and conditions of the Mulan PSL v2.
 * You may obtain a copy of Mulan PSL v2 at:
 *          http://license.coscl.org.cn/MulanPSL2
 * THIS SOFTWARE IS PROVIDED ON AN "AS IS" BASIS, WITHOUT WARRANTIES OF ANY KIND,
 * EITHER EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO NON-INFRINGEMENT,
 * MERCHANTABILITY OR FIT FOR A PARTICULAR PURPOSE.
 * See the Mulan PSL v2 for more details.
 */

// Package strategy provides the router strategy for the router service.
package strategy

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"time"

	"github.com/pkg/errors"

	"hermes-router/pkg/router/model"
	"hermes-router/pkg/utils/zlog"
)

// KVAwareStrategy 是kv aware策略的实现
type KVAwareStrategy struct {
	config *model.Config
}

// NewKVAwareStrategy 创建一个KVAwareStrategy实例
func NewKVAwareStrategy(config *model.Config) *KVAwareStrategy {
	return &KVAwareStrategy{
		config: config,
	}
}

// SelectService 选择一个服务
func (kvs *KVAwareStrategy) SelectService(serviceList []model.Service,
	request *model.ChatCompletionRequest) (*model.Service, error) {
	if len(serviceList) == 0 {
		return nil, errors.New("no service available")
	}

	bestService := &serviceList[0] // 初始化为第一个服务
	// 从配置中获取权重参数
	kvHitRateWeight := kvs.config.KVManager.KVHitRateWeight
	gpuUsageWeight := kvs.config.KVManager.GPUUsageWeight
	waitingReqsWeight := kvs.config.KVManager.WaitingReqsWeight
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

	// 获取kv manager的kv hit rate
	err := kvs.getKVCacheHitRate(services, request)
	if err != nil {
		zlog.LogError(fmt.Sprintf("获取kv manager的kv hit rate失败: %v", err))
		return nil, err
	}

	// 计算kv aware score并找出最低分数
	minScore := 0.0
	var candidateServices []*model.Service

	for i := range services {
		services[i].Score = kvs.getKvAwareScore(&services[i], kvHitRateWeight, gpuUsageWeight, waitingReqsWeight, maxWaiting)
		if i == 0 || services[i].Score < minScore {
			minScore = services[i].Score
			candidateServices = []*model.Service{&services[i]}
		} else if services[i].Score == minScore {
			candidateServices = append(candidateServices, &services[i])
		}
	}

	// 从候选服务中随机选择一个
	if len(candidateServices) > 0 {
		bestService = candidateServices[rand.Intn(len(candidateServices))]
		if len(candidateServices) > 1 {
			zlog.LogInfo(fmt.Sprintf("发现%d个相同最低分数(%.4f)的服务，随机选择了%s",
				len(candidateServices), minScore, bestService.IP))
		}
	}

	return bestService, nil
}

// getKvAwareScore 计算服务得分
func (kvs *KVAwareStrategy) getKvAwareScore(service *model.Service,
	kvHitRateWeight float64, gpuUsageWeight float64, waitingReqsWeight float64, maxWaiting float64) float64 {
	score := 0.0
	// 使用服务自身的KVCacheHitRate
	serviceKVHitRate := service.KVCacheHitRate
	score += kvHitRateWeight * (1.0 - serviceKVHitRate)

	// 获取指标值用于日志显示
	gpuUsage := 0.0
	waiting := 0.0

	// 安全访问指标
	if val, exists := service.Metrics["vllm:gpu_cache_usage_perc"]; exists {
		gpuUsage = val
		score += gpuUsageWeight * gpuUsage
	}

	// maxWaiting为0时，waiting为0
	if val, exists := service.Metrics["vllm:num_requests_waiting"]; exists && maxWaiting > 0 {
		waiting = val
		score += waitingReqsWeight * (waiting / maxWaiting)
	}

	// 打印得分计算过程
	zlog.LogInfo(fmt.Sprintf("服务 %s 得分计算: score=%.2f*(1-%.4f)+%.2f*%.4f+%.2f*(%.4f/%.4f)=%.4f",
		service.IP, kvHitRateWeight, serviceKVHitRate, gpuUsageWeight, gpuUsage, waitingReqsWeight,
		waiting, maxWaiting, score))

	return score
}

// KVManagerResponse kvmanager的响应结构
type KVManagerResponse struct {
	ServerScoreList []map[string]float64 `json:"server_score_list"`
	Message         string               `json:"message"`
	Status          int                  `json:"status"`
}

// getKVCacheHitRate 获取kv cache命中率
func (kvs *KVAwareStrategy) getKVCacheHitRate(serviceList []model.Service, request *model.ChatCompletionRequest) error {
	if len(serviceList) == 0 {
		return errors.New("no service available")
	}

	// 构建请求数据
	requestData := kvs.buildKVRequestData(serviceList, request)

	// 发送请求并获取响应
	kvResponse, err := kvs.sendKVRequest(requestData)
	if err != nil {
		return err
	}

	// 更新服务的KV cache命中率
	kvs.updateServiceKVCacheHitRate(serviceList, kvResponse)

	return nil
}

// buildKVRequestData 构建kvmanager请求数据
func (kvs *KVAwareStrategy) buildKVRequestData(serviceList []model.Service,
	request *model.ChatCompletionRequest) map[string]interface{} {
	requestData := make(map[string]interface{})

	// 添加服务器IP列表
	var serverIPs []string
	for _, service := range serviceList {
		serverIPs = append(serverIPs, service.IP)
	}
	requestData["server_ip"] = serverIPs
	requestData["body"] = request

	return requestData
}

// sendKVRequest 发送kvmanager请求
func (kvs *KVAwareStrategy) sendKVRequest(requestData map[string]interface{}) (*KVManagerResponse, error) {
	// 序列化请求数据
	requestBody, err := kvs.serializeKVRequest(requestData)
	if err != nil {
		return nil, err
	}

	// 构建请求URL
	kvURL := kvs.buildKVRequestURL()

	// 记录请求日志
	kvs.logKVRequest(kvURL, requestData)

	// 发送HTTP请求
	resp, err := kvs.executeKVRequest(kvURL, requestBody)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	// 检查响应状态码
	if err := kvs.checkKVResponseStatus(resp); err != nil {
		return nil, err
	}

	// 解析响应
	return kvs.parseKVResponse(resp)
}

// serializeKVRequest 序列化kvmanager请求
func (kvs *KVAwareStrategy) serializeKVRequest(requestData map[string]interface{}) ([]byte, error) {
	requestBody, err := json.Marshal(requestData)
	if err != nil {
		zlog.LogError(fmt.Sprintf("序列化kvmanager请求失败: %v", err))
		return nil, errors.New("序列化kvmanager请求失败")
	}
	return requestBody, nil
}

// buildKVRequestURL 构建kvmanager请求URL
func (kvs *KVAwareStrategy) buildKVRequestURL() string {
	return fmt.Sprintf("%s:%d%s",
		kvs.config.KVManager.GetKVManagerURL(),
		kvs.config.KVManager.GetKVManagerPort(),
		kvs.config.KVManager.GetKVManagerMatchPath())
}

// logKVRequest 记录kvmanager请求日志
func (kvs *KVAwareStrategy) logKVRequest(kvURL string, requestData map[string]interface{}) {
	zlog.LogDebug(fmt.Sprintf("向kvmanager发送请求，URL: %s", kvURL))
	zlog.LogDebug(fmt.Sprintf("请求参数: server_ip=%v, body=%v", requestData["server_ip"], requestData["body"]))
}

// executeKVRequest 执行kvmanager HTTP请求
func (kvs *KVAwareStrategy) executeKVRequest(kvURL string, requestBody []byte) (*http.Response, error) {
	client := &http.Client{
		Timeout: time.Duration(kvs.config.Timeout) * time.Second,
	}

	resp, err := client.Post(kvURL, "application/json", bytes.NewBuffer(requestBody))
	if err != nil {
		zlog.LogError(fmt.Sprintf("向kvmanager发送请求失败: %v", err))
		return nil, errors.New("向kvmanager发送请求失败")
	}

	return resp, nil
}

// checkKVResponseStatus 检查kvmanager响应状态码
func (kvs *KVAwareStrategy) checkKVResponseStatus(resp *http.Response) error {
	zlog.LogDebug(fmt.Sprintf("kvmanager HTTP响应状态码: %d", resp.StatusCode))
	if resp.StatusCode != http.StatusOK {
		zlog.LogError(fmt.Sprintf("kvmanager HTTP返回错误状态码: %d", resp.StatusCode))
		return errors.New("kvmanager HTTP返回错误状态码")
	}
	return nil
}

// parseKVResponse 解析kvmanager响应
func (kvs *KVAwareStrategy) parseKVResponse(resp *http.Response) (*KVManagerResponse, error) {
	var kvResponse KVManagerResponse
	if err := json.NewDecoder(resp.Body).Decode(&kvResponse); err != nil {
		zlog.LogError(fmt.Sprintf("解析kvmanager响应失败: %v", err))
		return nil, errors.New("解析kvmanager响应失败")
	}

	// 记录响应日志
	kvs.logKVResponse(&kvResponse)

	return &kvResponse, nil
}

// logKVResponse 记录kvmanager响应日志
func (kvs *KVAwareStrategy) logKVResponse(kvResponse *KVManagerResponse) {
	zlog.LogInfo(fmt.Sprintf("kvmanager响应解析成功，status: %d, message: %s, server_score_list数量: %d",
		kvResponse.Status, kvResponse.Message, len(kvResponse.ServerScoreList)))

	// 打印server_score_list的具体内容
	for i, serverScoreMap := range kvResponse.ServerScoreList {
		zlog.LogInfo(fmt.Sprintf("server_score_list[%d]:", i))
		for serverIP, hitRate := range serverScoreMap {
			zlog.LogInfo(fmt.Sprintf("  %s: %.6f", serverIP, hitRate))
		}
	}
}

// updateServiceKVCacheHitRate 更新服务的KV cache命中率
func (kvs *KVAwareStrategy) updateServiceKVCacheHitRate(serviceList []model.Service, kvResponse *KVManagerResponse) {
	for _, serverScoreMap := range kvResponse.ServerScoreList {
		// 遍历map中的每个键值对
		for serverIP, hitRate := range serverScoreMap {
			// 查找对应的服务并更新KVCacheHitRate
			kvs.updateSingleServiceKVCacheHitRate(serviceList, serverIP, hitRate)
		}
	}
}

// updateSingleServiceKVCacheHitRate 更新单个服务的KV cache命中率
func (kvs *KVAwareStrategy) updateSingleServiceKVCacheHitRate(serviceList []model.Service,
	serverIP string, hitRate float64) {
	for i := range serviceList {
		if serviceList[i].IP == serverIP {
			serviceList[i].KVCacheHitRate = hitRate
			zlog.LogDebug(fmt.Sprintf("更新服务 %s 的KV cache命中率: %.6f", serviceList[i].Name, hitRate))
			break
		}
	}
}
