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

// Package prerequest provides pre-request plugins for GIE.
package prerequest

import (
	"context"
	"encoding/json"
	"fmt"
	"net"

	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/backend"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/plugins"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/requestcontrol"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/types"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/util/logging"

	"hermes-router/pkg/plugins/common"
)

const (
	// HeaderHandlerType 是 PD 头处理器的插件类型标识。
	HeaderHandlerType = "pd-header-handler"
)

// compile-time type assertion
var _ requestcontrol.PreRequest = &HeaderHandler{}

// HeaderHandlerFactory 创建基于用户 EPP 配置参数的插件实例。
func HeaderHandlerFactory(
	name string,
	_ json.RawMessage,
	_ plugins.Handle,
) (plugins.Plugin, error) {
	return NewHeaderHandler().WithName(name), nil
}

// NewHeaderHandler 初始化新的 HeaderHandler 并返回其指针。
func NewHeaderHandler() *HeaderHandler {
	return &HeaderHandler{
		typedName: plugins.TypedName{Type: HeaderHandlerType},
	}
}

// HeaderHandler 是实现了 PreRequest 接口的插件结构体。
type HeaderHandler struct {
	typedName plugins.TypedName
}

// TypedName 返回插件的类型名称。
func (p *HeaderHandler) TypedName() plugins.TypedName {
	return p.typedName
}

// WithName 设置插件的名称。
func (p *HeaderHandler) WithName(name string) *HeaderHandler {
	p.typedName.Name = name
	return p
}

// Route 描述从 primary profile 中解析出的 PD 三元组。
type Route struct {
	Leader  *backend.Pod
	Prefill *backend.Pod
	Decode  *backend.Pod
}

// ExtractPrimaryRoute 根据 schedulingResult.PrimaryProfileName 解析出 primary profile 的
// (leader, prefill, decode) 三元组。若数据不完整或存在 nil，则记录日志并返回 nil。
func ExtractPrimaryRoute(
	ctx context.Context,
	schedulingResult *types.SchedulingResult,
) *Route {
	logger := log.FromContext(ctx)
	logger.V(logging.DEBUG).Info("prerequest_pd: starting")

	if schedulingResult == nil {
		return nil
	}

	primaryProfileResult := schedulingResult.ProfileResults[schedulingResult.PrimaryProfileName]
	if primaryProfileResult == nil ||
		primaryProfileResult.TargetPods == nil ||
		len(primaryProfileResult.TargetPods) == 0 {
		logger.Error(
			fmt.Errorf("nil target pod in primaryProfileResult"),
			"primaryProfileResult", primaryProfileResult,
		)
		return nil
	}

	logger.V(logging.DEBUG).Info("prerequest_pd: Read scheduling result successfully")

	// 约定顺序：(leader, prefill, decode)。若数量不足，视为配置错误。
	prefillIdx, decodeIdx := 1, 2
	if len(primaryProfileResult.TargetPods) <= decodeIdx ||
		primaryProfileResult.TargetPods[prefillIdx] == nil ||
		primaryProfileResult.TargetPods[decodeIdx] == nil {
		logger.Error(
			fmt.Errorf("nil target pod in primaryProfileResult"),
			"prefillIdx", prefillIdx, "decodeIdx", decodeIdx,
		)
		return nil
	}

	prefill := primaryProfileResult.TargetPods[prefillIdx].GetPod()
	decode := primaryProfileResult.TargetPods[decodeIdx].GetPod()
	if prefill == nil || decode == nil {
		logger.Error(
			fmt.Errorf("GetPod() returned nil"),
			"prefillIdx", prefillIdx, "decodeIdx", decodeIdx,
		)
		return nil
	}

	var leader *backend.Pod
	if len(primaryProfileResult.TargetPods) > 0 &&
		primaryProfileResult.TargetPods[0] != nil {
		leader = primaryProfileResult.TargetPods[0].GetPod()
	}

	logger.V(logging.DEBUG).Info(
		"prerequest_pd: Extract primary pd route successfully",
		"prefill", prefill.Address,
		"decode", decode.Address,
	)
	if leader != nil {
		logger.V(logging.DEBUG).Info("leader", "address", leader.Address)
	}

	return &Route{
		Leader:  leader,
		Prefill: prefill,
		Decode:  decode,
	}
}

// InjectHeadersFromRoute 根据 Route 将 prefill / decode 地址写入请求头。
func InjectHeadersFromRoute(
	ctx context.Context,
	request *types.LLMRequest,
	route *Route,
) {
	if route == nil || route.Prefill == nil || route.Decode == nil {
		return
	}

	logger := log.FromContext(ctx).V(logging.DEBUG)

	prefillHostPort := net.JoinHostPort(route.Prefill.Address, route.Prefill.Port)
	decodeHostPort := net.JoinHostPort(route.Decode.Address, route.Decode.Port)

	if request.Headers == nil {
		request.Headers = make(map[string]string)
	}
	request.Headers[common.PrefillPodHeader] = prefillHostPort
	request.Headers[common.DecodePodHeader] = decodeHostPort

	logger.Info("injected PD prefill/decode headers",
		"prefill", prefillHostPort,
		"decode", decodeHostPort,
		"prefillPod", route.Prefill.Address,
		"decodePod", route.Decode.Address,
	)
}

// InjectHeaders 从 schedulingResult 中解析出 primary profile 的 Route，
// 然后调用 InjectHeadersFromRoute 写入请求头。
func InjectHeaders(
	ctx context.Context,
	request *types.LLMRequest,
	schedulingResult *types.SchedulingResult,
) {
	route := ExtractPrimaryRoute(ctx, schedulingResult)
	InjectHeadersFromRoute(ctx, request, route)
}

// PreRequest 实现 PreRequest 接口，在请求处理前注入 PD 头信息。
func (p *HeaderHandler) PreRequest(
	ctx context.Context,
	request *types.LLMRequest,
	schedulingResult *types.SchedulingResult,
) {
	InjectHeaders(ctx, request, schedulingResult)
}
