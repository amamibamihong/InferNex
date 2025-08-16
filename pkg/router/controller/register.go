package controller

import (
	"hermes-router/pkg/router/service"
	"hermes-router/pkg/utils/zlog"

	"github.com/gin-gonic/gin"
	"k8s.io/client-go/rest"
)

func BindRouterRoute(routerGroup *gin.RouterGroup, kubeConfig *rest.Config) {
	zlog.LogInfo("routerGroup base path: ", routerGroup.BasePath())
	routerService, err := service.NewRouterOperation(kubeConfig)
	if err != nil {
		zlog.LogErrorLine("new monitor operation failed, err: %s", err)
	}
	handler := newHandler(routerService)

	routerGroup.GET("/hello", handler.helloWorld)
	routerGroup.POST("/v1/chat/completions", handler.chatCompletions)
}
