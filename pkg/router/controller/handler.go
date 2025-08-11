package controller

import (
	"github.com/emicklei/go-restful/v3"
	"hermes-router/pkg/router/service"
)

type Handler struct {
	routerService service.RouterService
}

func newHandler(handler service.RouterService) *Handler {
	return &Handler{routerService: handler}
}

func (h *Handler) helloWorld(request *restful.Request, response *restful.Response) {
	result, status := h.routerService.HelloWorld()
	_ = response.WriteHeaderAndEntity(status, result)
}
