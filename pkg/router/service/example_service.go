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
