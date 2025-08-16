package controller

import (
	"net/http"

	"hermes-router/pkg/discovery"
	"hermes-router/pkg/router/model"
	"hermes-router/pkg/router/service"
	"hermes-router/pkg/router/strategy"
	"hermes-router/pkg/utils/httputil"
	"hermes-router/pkg/utils/zlog"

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

	// 检查策略是否已初始化
	if !strategy.IsStrategyInitialized() {
		zlog.LogError("全局路由策略未初始化")
		response := &httputil.ResponseJson{
			Code: 500,
			Msg:  "Internal server error: routing strategy not initialized",
			Data: nil,
		}
		ctx.JSON(http.StatusInternalServerError, response)
		return
	}

	// 检查服务发现是否正在运行
	if !discovery.IsDiscoveryRunning() {
		zlog.LogError("服务发现未运行")
		response := &httputil.ResponseJson{
			Code: 500,
			Msg:  "Internal server error: service discovery not running",
			Data: nil,
		}
		ctx.JSON(http.StatusInternalServerError, response)
		return
	}

	// 从服务发现获取服务列表
	serviceList := discovery.GetServices()
	if len(serviceList) == 0 {
		zlog.LogError("没有发现可用的服务")
		response := &httputil.ResponseJson{
			Code: 503,
			Msg:  "Service unavailable: no services discovered",
			Data: nil,
		}
		ctx.JSON(http.StatusServiceUnavailable, response)
		return
	}

	// 使用全局策略选择服务
	selectedService, err := strategy.SelectService(serviceList)
	if err != nil {
		zlog.LogError("选择服务失败: " + err.Error())
		response := &httputil.ResponseJson{
			Code: 500,
			Msg:  "Internal server error: failed to select service",
			Data: nil,
		}
		ctx.JSON(http.StatusInternalServerError, response)
		return
	}

	zlog.LogInfo("使用全局路由策略选择服务: " + selectedService.Host)

	// 调用服务层处理请求
	result, status := h.routerService.ChatCompletions(&request)
	ctx.JSON(status, result)
}
