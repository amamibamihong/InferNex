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
	"net/http"

	"hermes-router/pkg/router/model"
	"hermes-router/pkg/utils/httputil"
)

// RouterService 是路由服务的接口
type RouterService interface {
	ChatCompletions(request *model.ChatCompletionRequest, w http.ResponseWriter, stream bool) (*httputil.ResponseJson, int)
}
