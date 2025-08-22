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

// Package controller provides the handler for the router service.
package controller

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"hermes-router/pkg/router/model"
	"hermes-router/pkg/router/service"
)

// Handler 是路由服务的处理程序
type Handler struct {
	routerService service.RouterService
}

// newHandler 创建一个Handler实例
func newHandler(handler service.RouterService) *Handler {
	return &Handler{routerService: handler}
}

// chatCompletions 处理聊天完成请求
func (h *Handler) chatCompletions(ctx *gin.Context) {
	var request model.ChatCompletionRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid request body: " + err.Error(),
		})
		return
	}

	// 检查是否为流式请求
	isStream := request.Stream != nil && *request.Stream

	// 调用统一的ChatCompletions函数
	result, status := h.routerService.ChatCompletions(&request, ctx.Writer, isStream)

	// 如果是流式请求，不需要返回JSON响应，因为已经直接写入到ctx.Writer
	if !isStream {
		ctx.JSON(status, result)
	}
}
