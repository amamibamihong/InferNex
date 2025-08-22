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

// Package controller provides the router controller for the router service.
package controller

import (
	"github.com/gin-gonic/gin"

	"hermes-router/pkg/router/model"
	"hermes-router/pkg/router/service"
	"hermes-router/pkg/utils/zlog"
)

// BindRouterRoute 绑定路由
func BindRouterRoute(routerGroup *gin.RouterGroup, config *model.Config) {
	zlog.LogInfo("routerGroup base path: ", routerGroup.BasePath())

	// 创建hermesService实例，传入配置
	routerService := service.NewHermesService(config)
	handler := newHandler(routerService)

	routerGroup.POST("/v1/chat/completions", handler.chatCompletions)
}
