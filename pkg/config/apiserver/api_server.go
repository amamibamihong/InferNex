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

// Package apiserver provides the API server for the monitoring monitor service.
package apiserver

import (
	"context"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/pkg/errors"

	"hermes-router/pkg/config/k8s"
	"hermes-router/pkg/config/runtime"
	"hermes-router/pkg/router/controller"
	"hermes-router/pkg/router/model"
	"hermes-router/pkg/utils/zlog"
)

// RestfulAPIServer encapsulates an HTTP server and a container for RESTful services,
// facilitating the setup and management of API endpoints.
type RestfulAPIServer struct {
	// server
	Server *http.Server

	// Container 表示一个 Web Server（服务器），由多个 WebServices 组成，此外还包含了若干个 Filters（过滤器）
	// container *restful.Container
	engine *gin.Engine

	// helm用到的k8s client
	KubernetesClient k8s.Client
}

// NewAPIServer creates a new RestfulAPIServer instance with the given configuration.
func NewAPIServer(cfg *runtime.RunConfig) (*RestfulAPIServer, error) {
	httpServer, err := initServer(cfg)
	if err != nil {
		errorMessage := fmt.Sprintf("LogError creating a new ApiServer: %s", err)
		zlog.LogError(errorMessage)
		return nil, errors.New(errorMessage)
	}

	// 初始化k8s
	kubernetesClient, err := k8s.NewKubernetesClient(cfg.KubernetesCfg)
	if err != nil {
		return nil, err
	}

	ginEngine := gin.Default()

	return &RestfulAPIServer{
		Server:           httpServer,
		engine:           ginEngine,
		KubernetesClient: kubernetesClient,
	}, nil

}

// initServer initializes and returns an HTTP server. used in NewAPIServer.
func initServer(cfg *runtime.RunConfig) (*http.Server, error) {
	httpServer := &http.Server{
		Addr: fmt.Sprintf(":%d", cfg.Server.InsecurePort),
	}
	return httpServer, nil
}

// Run starts the RestfulAPIServer, registering API endpoints and handling requests.
// It supports graceful shutdown on context cancellation.
func (s *RestfulAPIServer) Run(ctx context.Context, config *model.Config) error {
	s.registerAPI(config)
	s.Server.Handler = s.engine

	zlog.LogInfo(fmt.Sprintf("HTTP 服务器启动，监听端口: %s", s.Server.Addr))

	shutdownCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-ctx.Done()
		err := s.Server.Shutdown(shutdownCtx)
		if err != nil {
			errorMessage := fmt.Sprintf("ApiServer shutdown error: %s", err)
			zlog.LogError(errorMessage)
		}
	}()

	out := s.Server.ListenAndServe()
	return out
}

// registerAPI registers API endpoints. used in Run.
func (s *RestfulAPIServer) registerAPI(config *model.Config) {
	runtime.InitHermesRouterGroup(s.engine)

	baseRouter := runtime.GetHermesRouterGroup()

	controller.BindRouterRoute(baseRouter, config)

}
