package controller

import (
	"github.com/gin-gonic/gin"
	"hermes-router/pkg/router/service"
	"hermes-router/pkg/utils/zlog"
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
}
