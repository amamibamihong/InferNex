package controller

import (
	"github.com/emicklei/go-restful/v3"
	"hermes-router/pkg/router/service"
	"hermes-router/pkg/utils/zlog"
	"k8s.io/client-go/rest"
)

func BindRouterRoute(webService *restful.WebService, kubeConfig *rest.Config) {
	routerService, err := service.NewMonitorOperation(kubeConfig)
	if err != nil {
		zlog.LogErrorLine("new monitor operation failed, err: %s", err)
	}
	handler := newHandler(routerService)

	webService.Route(webService.GET("/hello").To(handler.helloWorld))
}
