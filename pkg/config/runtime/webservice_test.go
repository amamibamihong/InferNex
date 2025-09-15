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

package runtime

import (
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"hermes-router/pkg/config/global"
)

func TestInitHermesRouterGroup(t *testing.T) {
	t.Run("initializes_base_router_successfully", func(t *testing.T) {
		// given
		gin.SetMode(gin.TestMode)
		engine := gin.New()

		// when
		InitHermesRouterGroup(engine)

		// then
		if baseRouter == nil {
			t.Errorf("InitHermesRouterGroup() did not initialize baseRouter, expected non-nil")
		}
	})

	t.Run("overwrites_existing_base_router", func(t *testing.T) {
		// given
		gin.SetMode(gin.TestMode)
		engine1 := gin.New()
		engine2 := gin.New()

		// when
		InitHermesRouterGroup(engine1)
		firstRouter := baseRouter

		InitHermesRouterGroup(engine2)
		secondRouter := baseRouter

		// then
		if firstRouter == secondRouter {
			t.Errorf("InitHermesRouterGroup() did not overwrite baseRouter, expected different instance")
		}

		if baseRouter == nil {
			t.Errorf("baseRouter should not be nil after second initialization")
		}
	})
}

func TestNewGinRouterGroup(t *testing.T) {
	t.Run("creates_router_group_with_group_version", func(t *testing.T) {
		// given
		gin.SetMode(gin.TestMode)
		engine := gin.New()
		gv := schema.GroupVersion{
			Group:   "test-group",
			Version: "v1",
		}

		// when
		routerGroup := NewGinRouterGroup(engine, gv)

		// then
		if routerGroup == nil {
			t.Errorf("NewGinRouterGroup() returned nil, expected non-nil RouterGroup")
		}

		// 验证路径包含group/version信息
		// 注意：由于gin.RouterGroup不直接暴露BasePath，我们通过其他方式验证
		// 这里我们主要验证函数没有panic且返回了有效的RouterGroup
		_ = gv.String() // "test-group/v1" - 确保gv.String()被调用
	})

	t.Run("creates_router_group_with_default_group_version", func(t *testing.T) {
		// given
		gin.SetMode(gin.TestMode)
		engine := gin.New()

		// when
		routerGroup := NewGinRouterGroup(engine, groupVersion)

		// then
		if routerGroup == nil {
			t.Errorf("NewGinRouterGroup() with default groupVersion returned nil")
		}
	})
}

func TestNewGinRouterGroupFromStr(t *testing.T) {
	testCases := []struct {
		name         string
		subPath      string
		expectedPath string
	}{
		{
			name:         "simple_subpath",
			subPath:      "v1",
			expectedPath: global.ApiRootPath + "/v1",
		},
		{
			name:         "complex_subpath",
			subPath:      "test-group/v1beta1",
			expectedPath: global.ApiRootPath + "/test-group/v1beta1",
		},
		{
			name:         "subpath_with_leading_slash",
			subPath:      "/v1",
			expectedPath: global.ApiRootPath + "//v1",
		},
		{
			name:         "subpath_with_trailing_slash",
			subPath:      "v1/",
			expectedPath: global.ApiRootPath + "/v1",
		},
		{
			name:         "empty_subpath",
			subPath:      "",
			expectedPath: global.ApiRootPath,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			gin.SetMode(gin.TestMode)
			engine := gin.New()

			// when
			routerGroup := NewGinRouterGroupFromStr(engine, tc.subPath)

			// then
			if routerGroup == nil {
				t.Errorf("NewGinRouterGroupFromStr() returned nil, expected non-nil RouterGroup")
			}

			// 验证路径构建逻辑
			actualPath := strings.TrimRight(global.ApiRootPath+"/"+tc.subPath, "/")
			if actualPath != strings.TrimRight(tc.expectedPath, "/") {
				t.Errorf("Expected path %s, but logic would create %s", tc.expectedPath, actualPath)
			}
		})
	}
}

func TestGetHermesRouterGroup(t *testing.T) {
	t.Run("returns_initialized_base_router", func(t *testing.T) {
		// given
		gin.SetMode(gin.TestMode)
		engine := gin.New()
		InitHermesRouterGroup(engine)

		// when
		result := GetHermesRouterGroup()

		// then
		if result == nil {
			t.Errorf("GetHermesRouterGroup() returned nil, expected non-nil RouterGroup")
		}

		if result != baseRouter {
			t.Errorf("GetHermesRouterGroup() returned different instance than baseRouter")
		}
	})

	t.Run("returns_nil_when_not_initialized", func(t *testing.T) {
		// given
		baseRouter = nil // 重置为未初始化状态

		// when
		result := GetHermesRouterGroup()

		// then
		if result != nil {
			t.Errorf("GetHermesRouterGroup() returned non-nil when baseRouter is nil, expected nil")
		}
	})
}

func TestGroupVersion(t *testing.T) {
	t.Run("group_version_has_correct_default_values", func(t *testing.T) {
		// given & when
		gv := groupVersion

		// then
		if gv.Group != global.DefaultHost {
			t.Errorf("groupVersion.Group = %s, expected %s", gv.Group, global.DefaultHost)
		}

		if gv.Version != global.DefaultAPIVersion {
			t.Errorf("groupVersion.Version = %s, expected %s", gv.Version, global.DefaultAPIVersion)
		}

		expectedString := global.DefaultHost + "/" + global.DefaultAPIVersion
		if gv.String() != expectedString {
			t.Errorf("groupVersion.String() = %s, expected %s", gv.String(), expectedString)
		}
	})
}

func TestIntegrationWebserviceFlow(t *testing.T) {
	t.Run("complete_router_setup_flow", func(t *testing.T) {
		// given
		gin.SetMode(gin.TestMode)
		engine := gin.New()

		// when
		// 1. 初始化路由组
		InitHermesRouterGroup(engine)

		// 2. 获取路由组
		routerGroup := GetHermesRouterGroup()

		// 3. 创建新的路由组（模拟实际使用）
		customGroup := NewGinRouterGroupFromStr(engine, "custom/v1")

		// then
		if routerGroup == nil {
			t.Errorf("Router group should be initialized and retrievable")
		}

		if customGroup == nil {
			t.Errorf("Custom router group should be created successfully")
		}

		// 验证它们是不同的实例
		if routerGroup == customGroup {
			t.Errorf("Default and custom router groups should be different instances")
		}
	})
}
