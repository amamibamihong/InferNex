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

// Package runtime contains runtime configuration for the server.
package runtime

import (
	"github.com/gin-gonic/gin"
	"strings"

	"k8s.io/apimachinery/pkg/runtime/schema"

	"hermes-router/pkg/config/global"
)

var (
	groupVersion = schema.GroupVersion{
		Group:   global.MonitorServiceDefaultHost,
		Version: global.MonitorServiceDefaultAPIVersion,
	}

	baseRouter *gin.RouterGroup
)

func init() {
	baseRouter = NewGinRouterGroup(groupVersion)
}

// NewRestfulWebService create a webservice with group-version string in root path
func NewGinRouterGroup(gv schema.GroupVersion) *gin.RouterGroup {
	return NewGinRouterGroupFromStr(gv.String())
}

// NewWebServiceFromStr create a webservice with specific string in root path
func NewGinRouterGroupFromStr(subPath string) *gin.RouterGroup {
	// 构建完整基础路径
	fullPath := strings.TrimRight(global.ApiRootPath+"/"+subPath, "/")

	return gin.Default().Group(fullPath)
}

// GetHermesRouterGroup  get helm web service
func GetHermesRouterGroup() *gin.RouterGroup {
	return baseRouter
}
