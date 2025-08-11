package controller

import (
	"github.com/gin-gonic/gin"
	"hermes-router/pkg/router/service"
)

type Handler struct {
	routerService service.RouterService
}

func newHandler(handler service.RouterService) *Handler {
	return &Handler{routerService: handler}
}

func (h *Handler) helloWorld(ctx *gin.Context) {
	result, status := h.routerService.HelloWorld()
	ctx.JSON(status, result)
}
