package strategy

import (
	"bytes"
	"encoding/json"
	"fmt"
	"hermes-router/pkg/router/model"
	"hermes-router/pkg/utils/zlog"
	"net/http"
	"time"

	"github.com/pkg/errors"
)

type KVAwareStrategy struct {
	config *model.Config
}

func NewKVAwareStrategy(config *model.Config) *KVAwareStrategy {
	return &KVAwareStrategy{
		config: config,
	}
}

func (kvs *KVAwareStrategy) SelectService(serviceList []model.Service, request *model.ChatCompletionRequest) (*model.Service, error) {
	if len(serviceList) == 0 {
		return nil, errors.New("no service available")
	}

	bestService := &serviceList[0] // 初始化为第一个服务
	// 列举要用到所有参数
	a := 1.0
	b := 1.0
	c := 1.0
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
	kvs.getKVCacheHitRate(services, request)

	// 计算kv aware score
	for i := range services {
		services[i].Score = kvs.getKvAwareScore(&services[i], a, b, c, maxWaiting)
		if i == 0 || services[i].Score < bestService.Score {
			bestService = &services[i]
		}
	}

	return bestService, nil
}

func (kvs *KVAwareStrategy) getKvAwareScore(service *model.Service, a float64, b float64, c float64, maxWaiting float64) float64 {
	score := 0.0
	// 使用服务自身的KVCacheHitRate
	serviceKVHitRate := service.KVCacheHitRate
	score += a * (1.0 - serviceKVHitRate)

	// 获取指标值用于日志显示
	gpuUsage := 0.0
	waiting := 0.0

	// 安全访问指标
	if val, exists := service.Metrics["vllm:gpu_cache_usage_perc"]; exists {
		gpuUsage = val
		score += b * gpuUsage
	}

	// maxWaiting为0时，waiting为0
	if val, exists := service.Metrics["vllm:num_requests_waiting"]; exists && maxWaiting > 0 {
		waiting = val
		score += c * (waiting / maxWaiting)
	}

	// 打印得分计算过程
	zlog.LogInfo(fmt.Sprintf("服务 %s 得分计算: score=%.2f*(1-%.6f)+%.2f*%.6f+%.2f*(%.6f/%.6f)=%.6f",
		service.IP, a, serviceKVHitRate, b, gpuUsage, c, waiting, maxWaiting, score))

	return score
}

// KVManagerRequest 发送给kvmanager的请求结构
type KVManagerRequest struct {
	RequestData map[string]interface{} `json:"request_data"`
}

// KVManagerResponse kvmanager的响应结构
type KVManagerResponse struct {
	ServerScoreList []ServerScore `json:"server_score_list"`
}

// ServerScore 服务器得分结构
type ServerScore struct {
	ServerIP string  `json:"serverIP"`
	HitRate  float64 `json:"hitrate"`
}

func (kvs *KVAwareStrategy) getKVCacheHitRate(serviceList []model.Service, request *model.ChatCompletionRequest) error {
	if len(serviceList) == 0 {
		return errors.New("no service available")
	}

	// 构建请求数据
	requestData := make(map[string]interface{})

	// 添加服务器IP列表
	var serverIPs []string
	for _, service := range serviceList {
		serverIPs = append(serverIPs, service.IP)
	}
	requestData["server_ip"] = serverIPs

	requestData["body"] = request

	// 构建完整的请求
	kvRequest := KVManagerRequest{
		RequestData: requestData,
	}

	// 序列化请求
	requestBody, err := json.Marshal(kvRequest)
	if err != nil {
		zlog.LogError(fmt.Sprintf("序列化kvmanager请求失败: %v", err))
		return errors.New("序列化kvmanager请求失败")
	}

	// 构建请求URL
	kvURL := fmt.Sprintf("%s:%d%s",
		kvs.config.KVManager.GetKVManagerURL(),
		kvs.config.KVManager.GetKVManagerPort(),
		kvs.config.KVManager.GetKVManagerMatchPath())

	zlog.LogInfo(fmt.Sprintf("向kvmanager发送请求，URL: %s", kvURL))
	zlog.LogInfo(fmt.Sprintf("请求参数: server_ip=%v, body=%v", requestData["server_ip"], requestData["body"]))

	// 发送HTTP请求
	client := &http.Client{
		Timeout: 10 * time.Second,
	}

	resp, err := client.Post(kvURL, "application/json", bytes.NewBuffer(requestBody))
	if err != nil {
		zlog.LogError(fmt.Sprintf("向kvmanager发送请求失败: %v", err))
		return errors.New("向kvmanager发送请求失败")
	}
	defer resp.Body.Close()

	// 检查响应状态码
	zlog.LogInfo(fmt.Sprintf("kvmanager响应状态码: %d", resp.StatusCode))
	if resp.StatusCode != http.StatusOK {
		zlog.LogError(fmt.Sprintf("kvmanager返回错误状态码: %d", resp.StatusCode))
		return errors.New("kvmanager返回错误状态码")
	}

	// 解析响应
	var kvResponse KVManagerResponse
	if err := json.NewDecoder(resp.Body).Decode(&kvResponse); err != nil {
		zlog.LogError(fmt.Sprintf("解析kvmanager响应失败: %v", err))
		return errors.New("解析kvmanager响应失败")
	}

	// 输出响应结果日志
	zlog.LogInfo(fmt.Sprintf("kvmanager响应解析成功，server_score_list数量: %d", len(kvResponse.ServerScoreList)))

	for _, serverScore := range kvResponse.ServerScoreList {
		// 查找对应的服务并更新KVCacheHitRate
		for i := range serviceList {
			if serviceList[i].IP == serverScore.ServerIP {
				serviceList[i].KVCacheHitRate = serverScore.HitRate
				zlog.LogInfo(fmt.Sprintf("更新服务 %s 的KV cache命中率: %.6f", serviceList[i].Name, serverScore.HitRate))
				break
			}
		}
	}
	return nil

}
