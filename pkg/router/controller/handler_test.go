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

package controller

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"hermes-router/pkg/router/model"
	"hermes-router/pkg/router/service"
)

const (
	testHandlerModelName       = "gpt-3.5-turbo"
	testHandlerUserRole        = "user"
	testHandlerSystemRole      = "system"
	testHandlerUserMessage     = "Hello, how are you?"
	testHandlerSystemMessage   = "You are a helpful assistant."
	testHandlerResponseContent = "I'm doing well, thank you!"
	testHandlerServiceName     = "test-service"
	testHandlerServiceIP       = "192.168.1.100"
	testHandlerServicePort     = 8080
	testHandlerNamespace       = "test-namespace"
	testHandlerTimeout         = 30
	chatCompletionsEndpoint    = "/v1/chat/completions"
	expectedContentType        = "application/json; charset=utf-8"
	expectedErrorPrefix        = "Invalid request body:"
	expectedInvalidJSONError   = "invalid character"
	testGinMode                = gin.TestMode
)

func TestNewHandler(t *testing.T) {
	t.Run("creates_handler_successfully", testNewHandlerCreatesHandlerSuccessfully)
	t.Run("creates_handler_with_nil_service", testNewHandlerCreatesHandlerWithNilService)
}

func testNewHandlerCreatesHandlerSuccessfully(t *testing.T) {
	t.Helper()
	// given
	routerService := createMockRouterService()

	// when
	handler := newHandler(routerService)

	// then
	if handler == nil {
		t.Fatal("newHandler() should not return nil")
	}

	if handler.routerService != routerService {
		t.Error("Handler should contain the provided router service")
	}
}

func testNewHandlerCreatesHandlerWithNilService(t *testing.T) {
	t.Helper()
	// given
	var routerService service.RouterService

	// when
	handler := newHandler(routerService)

	// then
	if handler == nil {
		t.Fatal("newHandler() should not return nil even with nil service")
	}

	if handler.routerService != nil {
		t.Error("Handler should contain nil service when provided with nil")
	}
}

func TestHandlerChatCompletions(t *testing.T) {
	t.Run("handle_valid_non_stream_request", testHandlerChatCompletionsHandleValidNonStreamRequest)
	t.Run("handle_valid_stream_request", testHandlerChatCompletionsHandleValidStreamRequest)
	t.Run("handle_invalid_json_request", testHandlerChatCompletionsHandleInvalidJSONRequest)
	t.Run("handle_empty_request_body", testHandlerChatCompletionsHandleEmptyRequestBody)
	t.Run("handle_missing_required_fields", testHandlerChatCompletionsHandleMissingRequiredFields)
}

func testHandlerChatCompletionsHandleValidNonStreamRequest(t *testing.T) {
	t.Helper()
	// given
	mockService := &mockRouterService{
		expectedStatusCode: http.StatusOK,
	}
	handler := newHandler(mockService)

	request := createTestChatRequest(false)
	requestBody := marshalRequest(t, request)

	ginContext, responseRecorder := createTestGinContext("POST", chatCompletionsEndpoint, requestBody)

	// when
	handler.chatCompletions(ginContext)

	// then
	if responseRecorder.Code != http.StatusOK {
		t.Errorf("Response status = %d, expected %d", responseRecorder.Code, http.StatusOK)
	}

	if !mockService.chatCompletionsCalled {
		t.Error("ChatCompletions should have been called")
	}

	if mockService.lastRequest == nil {
		t.Fatal("Request should have been passed to service")
	}

	if mockService.lastRequest.Model != testHandlerModelName {
		t.Errorf("Request model = %s, expected %s", mockService.lastRequest.Model, testHandlerModelName)
	}

	if mockService.lastStreamFlag {
		t.Error("Stream flag should be false for non-stream request")
	}
}

func testHandlerChatCompletionsHandleValidStreamRequest(t *testing.T) {
	t.Helper()
	// given
	mockService := &mockRouterService{
		expectedStatusCode: http.StatusOK,
	}
	handler := newHandler(mockService)

	request := createTestChatRequest(true)
	requestBody := marshalRequest(t, request)

	ginContext, responseRecorder := createTestGinContext("POST", chatCompletionsEndpoint, requestBody)

	// when
	handler.chatCompletions(ginContext)

	// then
	if responseRecorder.Code != http.StatusOK {
		t.Errorf("Response status = %d, expected %d", responseRecorder.Code, http.StatusOK)
	}

	if !mockService.chatCompletionsCalled {
		t.Error("ChatCompletions should have been called")
	}

	if !mockService.lastStreamFlag {
		t.Error("Stream flag should be true for stream request")
	}
}

func testHandlerChatCompletionsHandleInvalidJSONRequest(t *testing.T) {
	t.Helper()
	// given
	mockService := &mockRouterService{}
	handler := newHandler(mockService)

	invalidJSON := []byte(`{"model": "gpt-3.5-turbo", "messages": [invalid json}`)
	ginContext, responseRecorder := createTestGinContext("POST", chatCompletionsEndpoint, invalidJSON)

	// when
	handler.chatCompletions(ginContext)

	// then
	if responseRecorder.Code != http.StatusBadRequest {
		t.Errorf("Response status = %d, expected %d", responseRecorder.Code, http.StatusBadRequest)
	}

	if mockService.chatCompletionsCalled {
		t.Error("ChatCompletions should not have been called for invalid JSON")
	}

	responseBody := responseRecorder.Body.String()
	if !strings.Contains(responseBody, expectedErrorPrefix) {
		t.Errorf("Response should contain error prefix '%s', got: %s", expectedErrorPrefix, responseBody)
	}

	if !strings.Contains(responseBody, expectedInvalidJSONError) {
		t.Errorf("Response should contain JSON error indicator, got: %s", responseBody)
	}
}

func testHandlerChatCompletionsHandleEmptyRequestBody(t *testing.T) {
	t.Helper()
	// given
	mockService := &mockRouterService{}
	handler := newHandler(mockService)

	emptyBody := []byte(`{}`)
	ginContext, responseRecorder := createTestGinContext("POST", chatCompletionsEndpoint, emptyBody)

	// when
	handler.chatCompletions(ginContext)

	// then
	if responseRecorder.Code != http.StatusBadRequest {
		t.Errorf("Response status = %d, expected %d", responseRecorder.Code, http.StatusBadRequest)
	}

	if mockService.chatCompletionsCalled {
		t.Error("ChatCompletions should not have been called for empty body")
	}
}

func testHandlerChatCompletionsHandleMissingRequiredFields(t *testing.T) {
	t.Helper()
	// given
	mockService := &mockRouterService{}
	handler := newHandler(mockService)

	incompleteRequest := []byte(`{"model": "gpt-3.5-turbo"}`) // 缺少 messages 字段
	ginContext, responseRecorder := createTestGinContext("POST", chatCompletionsEndpoint, incompleteRequest)

	// when
	handler.chatCompletions(ginContext)

	// then
	if responseRecorder.Code != http.StatusBadRequest {
		t.Errorf("Response status = %d, expected %d", responseRecorder.Code, http.StatusBadRequest)
	}

	if mockService.chatCompletionsCalled {
		t.Error("ChatCompletions should not have been called for incomplete request")
	}
}

func TestHandlerStreamFlagDetection(t *testing.T) {
	t.Run("detect_stream_flag_true", testHandlerStreamFlagDetectionDetectStreamFlagTrue)
	t.Run("detect_stream_flag_false", testHandlerStreamFlagDetectionDetectStreamFlagFalse)
	t.Run("detect_stream_flag_nil", testHandlerStreamFlagDetectionDetectStreamFlagNil)
}

func testHandlerStreamFlagDetectionDetectStreamFlagTrue(t *testing.T) {
	t.Helper()
	// given
	mockService := &mockRouterService{expectedStatusCode: http.StatusOK}
	handler := newHandler(mockService)

	streamFlag := true
	request := &model.ChatCompletionRequest{
		Model:    testHandlerModelName,
		Messages: createTestMessages(),
		Stream:   &streamFlag,
	}
	requestBody := marshalRequest(t, request)

	ginContext, _ := createTestGinContext("POST", chatCompletionsEndpoint, requestBody)

	// when
	handler.chatCompletions(ginContext)

	// then
	if !mockService.lastStreamFlag {
		t.Error("Stream flag should be detected as true")
	}
}

func testHandlerStreamFlagDetectionDetectStreamFlagFalse(t *testing.T) {
	t.Helper()
	// given
	mockService := &mockRouterService{expectedStatusCode: http.StatusOK}
	handler := newHandler(mockService)

	streamFlag := false
	request := &model.ChatCompletionRequest{
		Model:    testHandlerModelName,
		Messages: createTestMessages(),
		Stream:   &streamFlag,
	}
	requestBody := marshalRequest(t, request)

	ginContext, _ := createTestGinContext("POST", chatCompletionsEndpoint, requestBody)

	// when
	handler.chatCompletions(ginContext)

	// then
	if mockService.lastStreamFlag {
		t.Error("Stream flag should be detected as false")
	}
}

func testHandlerStreamFlagDetectionDetectStreamFlagNil(t *testing.T) {
	t.Helper()
	// given
	mockService := &mockRouterService{expectedStatusCode: http.StatusOK}
	handler := newHandler(mockService)

	request := &model.ChatCompletionRequest{
		Model:    testHandlerModelName,
		Messages: createTestMessages(),
		Stream:   nil, // nil 指针
	}
	requestBody := marshalRequest(t, request)

	ginContext, _ := createTestGinContext("POST", chatCompletionsEndpoint, requestBody)

	// when
	handler.chatCompletions(ginContext)

	// then
	if mockService.lastStreamFlag {
		t.Error("Stream flag should be false when nil")
	}
}

func TestHandlerIntegration(t *testing.T) {
	t.Run("complete_handler_workflow", testHandlerIntegrationCompleteHandlerWorkflow)
}

func testHandlerIntegrationCompleteHandlerWorkflow(t *testing.T) {
	t.Helper()
	// given
	mockService := &mockRouterService{expectedStatusCode: http.StatusOK}
	handler := newHandler(mockService)

	// then - 验证处理程序创建
	assertHandlerCreation(t, handler, mockService)

	// given - 创建各种类型的请求
	testCases := []struct {
		name              string
		request           *model.ChatCompletionRequest
		expectedStatus    int
		shouldCallService bool
	}{
		{
			name:              "non_stream_request",
			request:           createTestChatRequest(false),
			expectedStatus:    http.StatusOK,
			shouldCallService: true,
		},
		{
			name:              "stream_request",
			request:           createTestChatRequest(true),
			expectedStatus:    http.StatusOK,
			shouldCallService: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			mockService.reset()
			requestBody := marshalRequest(t, tc.request)
			ginContext, responseRecorder := createTestGinContext("POST", chatCompletionsEndpoint, requestBody)

			// when
			handler.chatCompletions(ginContext)

			// then
			assertHandlerResponse(t, responseRecorder, tc.expectedStatus)
			assertServiceCalled(t, mockService, tc.shouldCallService)
		})
	}
}

// 辅助函数
func createTestChatRequest(stream bool) *model.ChatCompletionRequest {
	request := &model.ChatCompletionRequest{
		Model:    testHandlerModelName,
		Messages: createTestMessages(),
	}

	if stream {
		streamFlag := true
		request.Stream = &streamFlag
	} else {
		streamFlag := false
		request.Stream = &streamFlag
	}

	return request
}

func createTestMessages() []model.ChatMessage {
	return []model.ChatMessage{
		{Role: testHandlerSystemRole, Content: testHandlerSystemMessage},
		{Role: testHandlerUserRole, Content: testHandlerUserMessage},
	}
}

func createTestConfig() *model.Config {
	return &model.Config{
		Namespace: testHandlerNamespace,
		Strategy:  "round-robin",
		Discovery: model.DiscoveryConfig{
			Type:     "k8s",
			Interval: 30,
		},
		Collector: model.CollectorConfig{
			Type:     "vllm",
			Interval: 15,
		},
		KVManager: model.KVManagerConfig{
			URL:       "http://localhost",
			Port:      6379,
			MatchPath: "/kv",
		},
		Timeout: testHandlerTimeout,
	}
}

func createMockRouterService() service.RouterService {
	config := createTestConfig()
	return service.NewHermesService(config)
}

func createTestGinContext(method, url string, body []byte) (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(testGinMode)

	responseRecorder := httptest.NewRecorder()
	ginContext, _ := gin.CreateTestContext(responseRecorder)

	request := httptest.NewRequest(method, url, bytes.NewReader(body))
	request.Header.Set("Content-Type", expectedContentType)

	ginContext.Request = request

	return ginContext, responseRecorder
}

func marshalRequest(t *testing.T, request *model.ChatCompletionRequest) []byte {
	t.Helper()

	data, err := json.Marshal(request)
	if err != nil {
		t.Fatalf("Failed to marshal request: %v", err)
	}

	return data
}

func assertHandlerCreation(t *testing.T, handler *Handler, expectedService service.RouterService) {
	t.Helper()

	if handler == nil {
		t.Fatal("Handler should not be nil")
	}

	if handler.routerService != expectedService {
		t.Error("Handler should contain the expected service")
	}
}

func assertHandlerResponse(t *testing.T, recorder *httptest.ResponseRecorder, expectedStatus int) {
	t.Helper()

	if recorder.Code != expectedStatus {
		t.Errorf("Response status = %d, expected %d", recorder.Code, expectedStatus)
	}
}

func assertServiceCalled(t *testing.T, mockService *mockRouterService, shouldBeCalled bool) {
	t.Helper()

	if mockService.chatCompletionsCalled != shouldBeCalled {
		if shouldBeCalled {
			t.Error("Service should have been called")
		} else {
			t.Error("Service should not have been called")
		}
	}
}

// Mock 类型定义
type mockRouterService struct {
	chatCompletionsCalled bool
	lastRequest           *model.ChatCompletionRequest
	lastStreamFlag        bool
	expectedStatusCode    int
}

func (m *mockRouterService) ChatCompletions(request *model.ChatCompletionRequest,
	w http.ResponseWriter, stream bool) int {
	m.chatCompletionsCalled = true
	m.lastRequest = request
	m.lastStreamFlag = stream

	// 非 200 场景，不写入响应体，交由 handler 统一设置状态码
	if m.expectedStatusCode != http.StatusOK {
		return m.expectedStatusCode
	}

	// 仅在 200 场景下写入响应
	if stream {
		w.Header().Set("Content-Type", "text/event-stream")
		_, err := w.Write([]byte(`data: {"id":"test"}`))
		if err != nil {
			panic("Failed to write stream response: " + err.Error())
		}
	} else {
		w.Header().Set("Content-Type", expectedContentType)
		response := map[string]interface{}{
			"id":      "test-id",
			"object":  "chat.completion",
			"model":   request.Model,
			"choices": []map[string]interface{}{},
		}
		jsonData, err := json.Marshal(response)
		if err != nil {
			panic(err)
		}
		_, err = w.Write(jsonData)
		if err != nil {
			panic("Failed to write response: " + err.Error())
		}
	}

	return m.expectedStatusCode
}

func (m *mockRouterService) reset() {
	m.chatCompletionsCalled = false
	m.lastRequest = nil
	m.lastStreamFlag = false
}
