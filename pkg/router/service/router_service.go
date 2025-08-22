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
	"net/http"
	"strconv"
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
func (s *HermesService) ChatCompletions(request *model.ChatCompletionRequest, w http.ResponseWriter) (*httputil.ResponseJson, int) {
	stream := request.Stream != nil && *request.Stream
	globalDiscovery := discovery.GetGlobalDiscovery()
	serviceList := globalDiscovery.GetServices()
	if len(serviceList) == 0 {
		errorMsg := "后端没有服务可用"
		if stream {
			http.Error(w, errorMsg, http.StatusInternalServerError)
			return nil, http.StatusInternalServerError
		}
		return &httputil.ResponseJson{
			Code: global.NoServiceAvailable,
			Msg:  errorMsg,
			Data: "",
		}, http.StatusInternalServerError
	}

	globalStrategy := strategy.GetGlobalStrategy()
	if globalStrategy == nil {
		errorMsg := "路由策略未初始化"
		zlog.LogError(errorMsg)
		if stream {
			http.Error(w, errorMsg, http.StatusInternalServerError)
			return nil, http.StatusInternalServerError
		}
		return &httputil.ResponseJson{
			Code: global.CanNotGetTargetService,
			Msg:  errorMsg,
			Data: "",
		}, http.StatusInternalServerError
	}

	targetService, err := globalStrategy.SelectService(serviceList, request)
	if err != nil || targetService == nil {
		errorMsg := "没有找到可用的目标服务"
		if stream {
			http.Error(w, errorMsg, http.StatusInternalServerError)
			return nil, http.StatusInternalServerError
		}
		return &httputil.ResponseJson{
			Code: global.CanNotGetTargetService,
			Msg:  errorMsg,
			Data: "",
		}, http.StatusInternalServerError
	}

	// 将请求转发到目标服务
	targetURL := targetService.GetURL() + "/v1/chat/completions"

	// 将请求序列化为JSON
	requestBody, err := json.Marshal(request)
	if err != nil {
		errorMsg := "序列化请求失败: " + err.Error()
		zlog.LogError(errorMsg)
		if stream {
			http.Error(w, errorMsg, http.StatusInternalServerError)
			return nil, http.StatusInternalServerError
		}
		return &httputil.ResponseJson{
			Code: global.ServerError,
			Msg:  errorMsg,
			Data: "",
		}, http.StatusInternalServerError
	}

	// 创建HTTP请求
	httpReq, err := http.NewRequest("POST", targetURL, bytes.NewBuffer(requestBody))
	if err != nil {
		errorMsg := "创建HTTP请求失败: " + err.Error()
		zlog.LogError(errorMsg)
		if stream {
			http.Error(w, errorMsg, http.StatusInternalServerError)
			return nil, http.StatusInternalServerError
		}
		return &httputil.ResponseJson{
			Code: global.ServerError,
			Msg:  errorMsg,
			Data: "",
		}, http.StatusInternalServerError
	}

	// 设置请求头
	httpReq.Header.Set("Content-Type", "application/json")
	if stream {
		httpReq.Header.Set("Accept", "text/event-stream")
		httpReq.Header.Set("Cache-Control", "no-cache")
		httpReq.Header.Set("Connection", "keep-alive")
	} else {
		httpReq.Header.Set("Accept", "application/json")
	}

	// 发送请求
	var client *http.Client
	if stream {
		timeout := time.Duration(0) * time.Second
		client = &http.Client{Timeout: timeout} // 使用配置的流式请求超时时间
	} else {
		timeout := time.Duration(s.config.Timeout) * time.Second
		client = &http.Client{Timeout: timeout} // 使用配置的非流式请求超时时间
	}

	resp, err := client.Do(httpReq)
	if err != nil {
		errorMsg := "转发请求失败: " + err.Error()
		zlog.LogError(errorMsg)
		if stream {
			http.Error(w, errorMsg, http.StatusInternalServerError)
			return nil, http.StatusInternalServerError
		}
		return &httputil.ResponseJson{
			Code: global.ServerError,
			Msg:  errorMsg,
			Data: "",
		}, http.StatusInternalServerError
	}
	defer resp.Body.Close()

	// 检查响应状态码
	if resp.StatusCode != http.StatusOK {
		errorMsg := "目标服务返回错误状态码: " + strconv.Itoa(resp.StatusCode)
		zlog.LogError(errorMsg)
		if stream {
			http.Error(w, "目标服务返回错误", resp.StatusCode)
			return nil, resp.StatusCode
		}
		return &httputil.ResponseJson{
			Code: global.ServerError,
			Msg:  "目标服务返回错误",
			Data: "",
		}, resp.StatusCode
	}

	// 仅在转发后端服务时进行分支处理
	if stream {
		// 流式响应处理
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Cache-Control")

		buffer := make([]byte, 4096)
		zlog.LogInfo("开始流式转发请求到目标服务: " + targetService.IP)

		for {
			n, err := resp.Body.Read(buffer)
			if n > 0 {
				_, writeErr := w.Write(buffer[:n])
				if writeErr != nil {
					zlog.LogError("写入流式响应失败: " + writeErr.Error())
					return nil, http.StatusInternalServerError
				}

				if flusher, ok := w.(http.Flusher); ok {
					flusher.Flush()
				}
			}

			if err != nil {
				if err.Error() == "EOF" {
					zlog.LogInfo("流式响应完成")
				} else {
					zlog.LogError("读取流式响应失败: " + err.Error())
				}
				break
			}
		}
		return nil, http.StatusOK
	} else {
		// 非流式响应处理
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
}
