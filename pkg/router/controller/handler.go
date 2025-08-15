package controller

import (
	"net/http"

	"hermes-router/pkg/router/model"
	"hermes-router/pkg/router/service"
	"hermes-router/pkg/utils/httputil"

	"github.com/gin-gonic/gin"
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

func (h *Handler) chatCompletions(ctx *gin.Context) {
	var request model.ChatCompletionRequest

	// 绑定并验证请求参数
	if err := ctx.ShouldBindJSON(&request); err != nil {
		response := &httputil.ResponseJson{
			Code: 400,
			Msg:  "Invalid request format: " + err.Error(),
			Data: nil,
		}
		ctx.JSON(http.StatusBadRequest, response)
		return
	}

	// 调用服务层处理请求
	result, status := h.routerService.ChatCompletions(&request)
	ctx.JSON(status, result)
}
