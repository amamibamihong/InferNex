package service

import (
	"hermes-router/pkg/config/global"
	"hermes-router/pkg/router/model"
	"hermes-router/pkg/utils/httputil"
	"net/http"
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
	// 从服务发现模块获取服务列表
	// 根据请求中的模型名筛选一次服务列表
	// 调用路由策略获取目标服务
	// 将请求转发到目标服务
	// 获取目标服务的响应
	// 将响应返回给客户端

	// 示例响应
	response := &model.ChatCompletionResponse{
		ID:      "chatcmpl-" + time.Now().Format("20060102150405"),
		Object:  "chat.completion",
		Created: time.Now().Unix(),
		Model:   request.Model,
		Choices: []model.Choice{
			{
				Index: 0,
				Message: model.ChatMessage{
					Role:    "assistant",
					Content: "这是一个示例回复，实际实现中应该根据路由策略转发到相应的后端服务。",
				},
				FinishReason: "stop",
			},
		},
		Usage: model.Usage{
			PromptTokens:     10,
			CompletionTokens: 20,
			TotalTokens:      30,
		},
	}

	return &httputil.ResponseJson{
		Code: global.Success,
		Msg:  "successfully processed chat completion",
		Data: response,
	}, http.StatusOK
}
