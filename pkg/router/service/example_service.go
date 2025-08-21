package service

import (
	"bytes"
	"encoding/json"
	"hermes-router/pkg/config/global"
	"hermes-router/pkg/discovery"
	"hermes-router/pkg/router/model"
	"hermes-router/pkg/router/strategy"
	"hermes-router/pkg/utils/httputil"
	"hermes-router/pkg/utils/zlog"
	"net/http"
	"strconv"
	"time"
)

func (s *hermesService) HelloWorld() (*httputil.ResponseJson, int) {
	return &httputil.ResponseJson{
		Code: global.Success,
		Msg:  "successfully get hello reply",
		Data: "",
	}, http.StatusOK
}

func (s *hermesService) ChatCompletions(request *model.ChatCompletionRequest) (*httputil.ResponseJson, int) {
	// 非流式请求，使用原有的处理逻辑
	return s.handleNonStreamRequest(request)
}

// handleNonStreamRequest 处理非流式请求
func (s *hermesService) handleNonStreamRequest(request *model.ChatCompletionRequest) (*httputil.ResponseJson, int) {
	globalDiscovery := discovery.GetGlobalDiscovery()
	serviceList := globalDiscovery.GetServices()
	if len(serviceList) == 0 {
		return &httputil.ResponseJson{
			Code: global.NoServiceAvailable,
			Msg:  "后端没有服务可用",
			Data: "",
		}, http.StatusInternalServerError
	}

	// 根据请求中的模型名筛选一次服务列表
	// 调用路由策略获取目标服务
	globalStrategy := strategy.GetGlobalStrategy()
	if globalStrategy == nil {
		zlog.LogError("全局路由策略未初始化")
		return &httputil.ResponseJson{
			Code: global.CanNotGetTargetService,
			Msg:  "路由策略未初始化",
			Data: "",
		}, http.StatusInternalServerError
	}

	targetService, err := globalStrategy.SelectService(serviceList, request)
	if err != nil || targetService == nil {
		return &httputil.ResponseJson{
			Code: global.CanNotGetTargetService,
			Msg:  "没有找到可用的目标服务",
			Data: "",
		}, http.StatusInternalServerError
	}

	// 将请求转发到目标服务
	targetURL := targetService.GetURL() + "/v1/chat/completions"

	// 将请求序列化为JSON
	requestBody, err := json.Marshal(request)
	if err != nil {
		zlog.LogError("序列化请求失败: " + err.Error())
		return &httputil.ResponseJson{
			Code: global.ServerError,
			Msg:  "序列化请求失败",
			Data: "",
		}, http.StatusInternalServerError
	}

	// 创建HTTP请求
	httpReq, err := http.NewRequest("POST", targetURL, bytes.NewBuffer(requestBody))
	if err != nil {
		zlog.LogError("创建HTTP请求失败: " + err.Error())
		return &httputil.ResponseJson{
			Code: global.ServerError,
			Msg:  "创建HTTP请求失败",
			Data: "",
		}, http.StatusInternalServerError
	}

	// 设置请求头
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")

	// 发送请求
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(httpReq)
	if err != nil {
		zlog.LogError("转发请求失败: " + err.Error())
		return &httputil.ResponseJson{
			Code: global.ServerError,
			Msg:  "转发请求失败",
			Data: "",
		}, http.StatusInternalServerError
	}
	defer resp.Body.Close()

	// 检查响应状态码
	if resp.StatusCode != http.StatusOK {
		zlog.LogError("目标服务返回错误状态码: " + strconv.Itoa(resp.StatusCode))
		return &httputil.ResponseJson{
			Code: global.ServerError,
			Msg:  "目标服务返回错误",
			Data: "",
		}, resp.StatusCode
	}

	// 解析响应
	var response model.ChatCompletionResponse
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		zlog.LogError("解析响应失败: " + err.Error())
		return &httputil.ResponseJson{
			Code: global.ServerError,
			Msg:  "解析响应失败",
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

// ChatCompletionsStream 处理流式聊天完成请求
func (s *hermesService) ChatCompletionsStream(request *model.ChatCompletionRequest, w http.ResponseWriter) {
	globalDiscovery := discovery.GetGlobalDiscovery()
	serviceList := globalDiscovery.GetServices()
	if len(serviceList) == 0 {
		http.Error(w, "后端没有服务可用", http.StatusInternalServerError)
		return
	}

	// 调用路由策略获取目标服务
	globalStrategy := strategy.GetGlobalStrategy()
	if globalStrategy == nil {
		zlog.LogError("全局路由策略未初始化")
		http.Error(w, "路由策略未初始化", http.StatusInternalServerError)
		return
	}

	targetService, err := globalStrategy.SelectService(serviceList, request)
	if err != nil || targetService == nil {
		http.Error(w, "没有找到可用的目标服务", http.StatusInternalServerError)
		return
	}

	// 将请求转发到目标服务
	targetURL := targetService.GetURL() + "/v1/chat/completions"

	// 将请求序列化为JSON
	requestBody, err := json.Marshal(request)
	if err != nil {
		zlog.LogError("序列化请求失败: " + err.Error())
		http.Error(w, "序列化请求失败", http.StatusInternalServerError)
		return
	}

	// 创建HTTP请求
	httpReq, err := http.NewRequest("POST", targetURL, bytes.NewBuffer(requestBody))
	if err != nil {
		zlog.LogError("创建HTTP请求失败: " + err.Error())
		http.Error(w, "创建HTTP请求失败", http.StatusInternalServerError)
		return
	}

	// 设置请求头
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")
	httpReq.Header.Set("Cache-Control", "no-cache")
	httpReq.Header.Set("Connection", "keep-alive")

	// 发送请求
	client := &http.Client{Timeout: 0} // 流式请求不设置超时
	resp, err := client.Do(httpReq)
	if err != nil {
		zlog.LogError("转发流式请求失败: " + err.Error())
		http.Error(w, "转发流式请求失败", http.StatusInternalServerError)
		return
	}
	defer resp.Body.Close()

	// 检查响应状态码
	if resp.StatusCode != http.StatusOK {
		zlog.LogError("目标服务返回错误状态码: " + strconv.Itoa(resp.StatusCode))
		http.Error(w, "目标服务返回错误", resp.StatusCode)
		return
	}

	// 设置响应头
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Headers", "Cache-Control")

	// 创建缓冲区用于读取响应
	buffer := make([]byte, 4096)

	zlog.LogInfo("开始流式转发请求到目标服务: " + targetService.IP)

	// 流式转发响应
	for {
		n, err := resp.Body.Read(buffer)
		if n > 0 {
			// 写入数据到客户端
			_, writeErr := w.Write(buffer[:n])
			if writeErr != nil {
				zlog.LogError("写入流式响应失败: " + writeErr.Error())
				return
			}

			// 刷新缓冲区，确保数据立即发送
			if flusher, ok := w.(http.Flusher); ok {
				flusher.Flush()
			}
		}

		if err != nil {
			// 检查是否是正常结束
			if err.Error() == "EOF" {
				zlog.LogInfo("流式响应完成")
			} else {
				zlog.LogError("读取流式响应失败: " + err.Error())
			}
			break
		}
	}
}
