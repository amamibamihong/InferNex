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

// Package service provides the router service for the router service.
package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"hermes-router/pkg/config/global"
	"hermes-router/pkg/discovery"
	"hermes-router/pkg/router/model"
	"hermes-router/pkg/router/strategy"
	"hermes-router/pkg/utils/httputil"
	"hermes-router/pkg/utils/zlog"
)

// HermesService 是hermes服务的实现
type HermesService struct {
	config *model.Config
}

// NewHermesService 创建一个HermesService实例
func NewHermesService(config *model.Config) *HermesService {
	return &HermesService{config: config}
}

// ChatCompletions 统一的聊天完成处理函数
func (s *HermesService) ChatCompletions(request *model.ChatCompletionRequest,
	w http.ResponseWriter) (*httputil.ResponseJson, int) {
	stream := request.Stream != nil && *request.Stream

	// 获取目标服务
	targetService, err := s.getTargetService(request)
	if err != nil {
		return s.handleError(err, stream, w)
	}

	// 创建并发送HTTP请求
	resp, err := s.createAndSendRequest(request, targetService, stream)
	if err != nil {
		return s.handleError(err, stream, w)
	}
	defer resp.Body.Close()

	// 检查响应状态码
	if err := s.checkResponseStatus(resp, stream, w); err != nil {
		return s.handleError(err, stream, w)
	}

	// 处理响应
	return s.handleResponse(resp, targetService, stream, w)
}

// getTargetService 获取目标服务
func (s *HermesService) getTargetService(request *model.ChatCompletionRequest) (*model.Service, error) {
	globalDiscovery := discovery.GetGlobalDiscovery()
	serviceList := globalDiscovery.GetServices()
	if len(serviceList) == 0 {
		return nil, fmt.Errorf("后端没有服务可用")
	}

	globalStrategy := strategy.GetGlobalStrategy()
	if globalStrategy == nil {
		return nil, fmt.Errorf("路由策略未初始化")
	}

	targetService, err := globalStrategy.SelectService(serviceList, request)
	if err != nil || targetService == nil {
		return nil, fmt.Errorf("没有找到可用的目标服务")
	}

	return targetService, nil
}

// createAndSendRequest 创建并发送HTTP请求
func (s *HermesService) createAndSendRequest(request *model.ChatCompletionRequest,
	targetService *model.Service, stream bool) (*http.Response, error) {
	// 构建目标URL
	targetURL := targetService.GetURL() + "/v1/chat/completions"

	// 序列化请求
	requestBody, err := json.Marshal(request)
	if err != nil {
		return nil, fmt.Errorf("序列化请求失败: %w", err)
	}

	// 创建HTTP请求
	httpReq, err := http.NewRequest("POST", targetURL, bytes.NewBuffer(requestBody))
	if err != nil {
		return nil, fmt.Errorf("创建HTTP请求失败: %w", err)
	}

	// 设置请求头
	s.setRequestHeaders(httpReq, stream)

	// 创建HTTP客户端并发送请求
	client := s.createHTTPClient(stream)
	return client.Do(httpReq)
}

// setRequestHeaders 设置请求头
func (s *HermesService) setRequestHeaders(req *http.Request, stream bool) {
	req.Header.Set("Content-Type", "application/json")
	if stream {
		req.Header.Set("Accept", "text/event-stream")
		req.Header.Set("Cache-Control", "no-cache")
		req.Header.Set("Connection", "keep-alive")
	} else {
		req.Header.Set("Accept", "application/json")
	}
}

// createHTTPClient 创建HTTP客户端
func (s *HermesService) createHTTPClient(stream bool) *http.Client {
	if stream {
		return &http.Client{Timeout: 0} // 流式请求不设置超时
	} else {
		timeout := time.Duration(s.config.Timeout) * time.Second
		return &http.Client{Timeout: timeout}
	}
}

// checkResponseStatus 检查响应状态码
func (s *HermesService) checkResponseStatus(resp *http.Response, stream bool, w http.ResponseWriter) error {
	if resp.StatusCode != http.StatusOK {
		errorMsg := fmt.Sprintf("目标服务返回错误状态码: %d", resp.StatusCode)
		zlog.LogError(errorMsg)
		return fmt.Errorf("目标服务返回错误")
	}
	return nil
}

// handleResponse 处理响应
func (s *HermesService) handleResponse(resp *http.Response, targetService *model.Service,
	stream bool, w http.ResponseWriter) (*httputil.ResponseJson, int) {
	if stream {
		return s.handleStreamResponse(resp, targetService, w)
	} else {
		return s.handleNonStreamResponse(resp, targetService)
	}
}

// handleStreamResponse 处理流式响应
func (s *HermesService) handleStreamResponse(resp *http.Response,
	targetService *model.Service, w http.ResponseWriter) (*httputil.ResponseJson, int) {
	// 设置响应头
	s.setStreamResponseHeaders(w)

	// 流式转发响应
	buffer := make([]byte, 4096)
	zlog.LogInfo("开始流式转发请求到目标服务: " + targetService.IP)

	for {
		n, err := resp.Body.Read(buffer)
		if n > 0 {
			if err := s.writeStreamData(w, buffer[:n]); err != nil {
				return nil, http.StatusInternalServerError
			}
		}

		if err != nil {
			s.handleStreamEnd(err)
			break
		}
	}

	return nil, http.StatusOK
}

// setStreamResponseHeaders 设置流式响应头
func (s *HermesService) setStreamResponseHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Headers", "Cache-Control")
}

// writeStreamData 写入流式数据
func (s *HermesService) writeStreamData(w http.ResponseWriter, data []byte) error {
	_, writeErr := w.Write(data)
	if writeErr != nil {
		zlog.LogError("写入流式响应失败: " + writeErr.Error())
		return writeErr
	}

	// 刷新缓冲区
	if flusher, ok := w.(http.Flusher); ok {
		flusher.Flush()
	}

	return nil
}

// handleStreamEnd 处理流式响应结束
func (s *HermesService) handleStreamEnd(err error) {
	if err.Error() == "EOF" {
		zlog.LogInfo("流式响应完成")
	} else {
		zlog.LogError("读取流式响应失败: " + err.Error())
	}
}

// handleNonStreamResponse 处理非流式响应
func (s *HermesService) handleNonStreamResponse(resp *http.Response,
	targetService *model.Service) (*httputil.ResponseJson, int) {
	var response model.ChatCompletionResponse
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		errorMsg := "解析响应失败: " + err.Error()
		zlog.LogError(errorMsg)
		return &httputil.ResponseJson{
			Code: global.ServerError,
			Msg:  errorMsg,
			Data: "",
		}, http.StatusInternalServerError
	}

	zlog.LogInfo("成功转发请求到目标服务: " + targetService.IP)

	return &httputil.ResponseJson{
		Code: global.Success,
		Msg:  "successfully processed chat completion",
		Data: response,
	}, http.StatusOK
}

// handleError 统一错误处理
func (s *HermesService) handleError(err error, stream bool, w http.ResponseWriter) (*httputil.ResponseJson, int) {
	errorMsg := err.Error()
	zlog.LogError(errorMsg)

	if stream {
		http.Error(w, errorMsg, http.StatusInternalServerError)
		return nil, http.StatusInternalServerError
	}

	// 根据错误类型返回不同的错误码
	var code int
	switch {
	case strings.Contains(errorMsg, "后端没有服务可用"):
		code = global.NoServiceAvailable
	case strings.Contains(errorMsg, "路由策略未初始化") || strings.Contains(errorMsg, "没有找到可用的目标服务"):
		code = global.CanNotGetTargetService
	default:
		code = global.ServerError
	}

	return &httputil.ResponseJson{
		Code: int32(code),
		Msg:  errorMsg,
		Data: "",
	}, http.StatusInternalServerError
}
