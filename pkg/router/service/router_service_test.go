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

package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"hermes-router/pkg/router/model"
)

const (
	testServiceIP                    = "192.168.1.100"
	testServicePort                  = 8080
	testServiceName                  = "test-llm-service"
	testNamespace                    = "test-namespace"
	testConfigTimeout                = 30
	testAssistantRole                = "assistant"
	testResponseContent              = "Hello! How can I help you today?"
	testResponseID                   = "chatcmpl-test-123"
	testResponseObject               = "chat.completion"
	testResponseModel                = "gpt-3.5-turbo-0301"
	testFinishReason                 = "stop"
	testStreamChunk                  = `data: {"id":"test","object":"chat.completion.chunk"}`
	testPromptTokens                 = 10
	testCompletionTokens             = 5
	testTotalTokens                  = 15
	testChoiceIndex                  = 0
	expectedContentTypeJSON          = "application/json"
	expectedContentTypeStream        = "text/event-stream"
	expectedAcceptJSON               = "application/json"
	expectedAcceptStream             = "text/event-stream"
	expectedCacheControlNoCache      = "no-cache"
	expectedConnectionKeepAlive      = "keep-alive"
	expectedAccessControlAllowOrigin = "*"
	expectedAccessControlAllowHeader = "Cache-Control"
	errorMessageNoServicesAvailable  = "后端没有服务可用"
	errorMessageStrategyNotInit      = "路由策略未初始化"
	errorMessageNoTargetService      = "没有找到可用的目标服务"
	errorMessageTargetServiceError   = "目标服务返回错误"
)

func TestNewHermesService(t *testing.T) {
	t.Run("creates_hermes_service_successfully", testNewHermesServiceCreatesHermesServiceSuccessfully)
	t.Run("creates_hermes_service_with_nil_config", testNewHermesServiceCreatesHermesServiceWithNilConfig)
}

func testNewHermesServiceCreatesHermesServiceSuccessfully(t *testing.T) {
	t.Helper()
	// given
	config := createTestConfig()

	// when
	service := NewHermesService(config)

	// then
	if service == nil {
		t.Fatal("NewHermesService() should not return nil")
	}

	if service.config != config {
		t.Error("Service config should match input config")
	}

	// 验证接口实现
	var _ RouterService = service
}

func testNewHermesServiceCreatesHermesServiceWithNilConfig(t *testing.T) {
	t.Helper()
	// given
	var config *model.Config

	// when
	service := NewHermesService(config)

	// then
	if service == nil {
		t.Fatal("NewHermesService() should not return nil even with nil config")
	}

	if service.config != nil {
		t.Error("Service config should be nil when input is nil")
	}
}

func TestHermesServiceSetRequestHeaders(t *testing.T) {
	t.Run("set_headers_for_non_stream_request", testHermesServiceSetHeadersForNonStreamRequest)
	t.Run("set_headers_for_stream_request", testHermesServiceSetHeadersForStreamRequest)
}

func testHermesServiceSetHeadersForNonStreamRequest(t *testing.T) {
	t.Helper()
	// given
	service := NewHermesService(createTestConfig())
	req := createTestHTTPRequest()
	streamFlag := false

	// when
	service.setRequestHeaders(req, streamFlag)

	// then
	contentType := req.Header.Get("Content-Type")
	if contentType != expectedContentTypeJSON {
		t.Errorf("Content-Type = %s, expected %s", contentType, expectedContentTypeJSON)
	}

	accept := req.Header.Get("Accept")
	if accept != expectedAcceptJSON {
		t.Errorf("Accept = %s, expected %s", accept, expectedAcceptJSON)
	}

	// 验证流式请求特有的头部不存在
	cacheControl := req.Header.Get("Cache-Control")
	if cacheControl == expectedCacheControlNoCache {
		t.Error("Cache-Control should not be set for non-stream request")
	}

	connection := req.Header.Get("Connection")
	if connection == expectedConnectionKeepAlive {
		t.Error("Connection should not be set for non-stream request")
	}
}

func testHermesServiceSetHeadersForStreamRequest(t *testing.T) {
	t.Helper()
	// given
	service := NewHermesService(createTestConfig())
	req := createTestHTTPRequest()
	streamFlag := true

	// when
	service.setRequestHeaders(req, streamFlag)

	// then
	contentType := req.Header.Get("Content-Type")
	if contentType != expectedContentTypeJSON {
		t.Errorf("Content-Type = %s, expected %s", contentType, expectedContentTypeJSON)
	}

	accept := req.Header.Get("Accept")
	if accept != expectedAcceptStream {
		t.Errorf("Accept = %s, expected %s", accept, expectedAcceptStream)
	}

	cacheControl := req.Header.Get("Cache-Control")
	if cacheControl != expectedCacheControlNoCache {
		t.Errorf("Cache-Control = %s, expected %s", cacheControl, expectedCacheControlNoCache)
	}

	connection := req.Header.Get("Connection")
	if connection != expectedConnectionKeepAlive {
		t.Errorf("Connection = %s, expected %s", connection, expectedConnectionKeepAlive)
	}
}

func TestHermesServiceCreateHTTPClient(t *testing.T) {
	t.Run("create_client_for_non_stream_request", testHermesServiceCreateClientForNonStreamRequest)
	t.Run("create_client_for_stream_request", testHermesServiceCreateClientForStreamRequest)
}

func testHermesServiceCreateClientForNonStreamRequest(t *testing.T) {
	t.Helper()
	// given
	config := createTestConfig()
	service := NewHermesService(config)
	streamFlag := false

	// when
	client := service.createHTTPClient(streamFlag)

	// then
	if client == nil {
		t.Fatal("createHTTPClient() should not return nil")
	}

	expectedTimeout := time.Duration(config.Timeout) * time.Second
	if client.Timeout != expectedTimeout {
		t.Errorf("Client timeout = %v, expected %v", client.Timeout, expectedTimeout)
	}
}

func testHermesServiceCreateClientForStreamRequest(t *testing.T) {
	t.Helper()
	// given
	service := NewHermesService(createTestConfig())
	streamFlag := true

	// when
	client := service.createHTTPClient(streamFlag)

	// then
	if client == nil {
		t.Fatal("createHTTPClient() should not return nil")
	}

	expectedTimeout := time.Duration(0)
	if client.Timeout != expectedTimeout {
		t.Errorf("Client timeout = %v, expected %v for stream request", client.Timeout, expectedTimeout)
	}
}

func TestHermesServiceCheckResponseStatus(t *testing.T) {
	t.Run("check_successful_response", testHermesServiceCheckSuccessfulResponse)
	t.Run("check_error_response", testHermesServiceCheckErrorResponse)
}

func testHermesServiceCheckSuccessfulResponse(t *testing.T) {
	t.Helper()
	// given
	service := NewHermesService(createTestConfig())
	resp := &http.Response{StatusCode: http.StatusOK}
	w := httptest.NewRecorder()
	streamFlag := false

	// when
	err := service.checkResponseStatus(resp, streamFlag, w)

	// then
	if err != nil {
		t.Errorf("checkResponseStatus() should not return error for OK status: %v", err)
	}
}

func testHermesServiceCheckErrorResponse(t *testing.T) {
	t.Helper()
	// given
	service := NewHermesService(createTestConfig())
	resp := &http.Response{StatusCode: http.StatusInternalServerError}
	w := httptest.NewRecorder()
	streamFlag := false

	// when
	err := service.checkResponseStatus(resp, streamFlag, w)

	// then
	if err == nil {
		t.Error("checkResponseStatus() should return error for non-OK status")
	}

	if !strings.Contains(err.Error(), errorMessageTargetServiceError) {
		t.Errorf("Error should contain '%s', got: %s", errorMessageTargetServiceError, err.Error())
	}
}

func TestHermesServiceSetStreamResponseHeaders(t *testing.T) {
	t.Run("set_stream_response_headers", testHermesServiceSetStreamResponseHeaders)
}

func testHermesServiceSetStreamResponseHeaders(t *testing.T) {
	t.Helper()
	// given
	service := NewHermesService(createTestConfig())
	w := httptest.NewRecorder()

	// when
	service.setStreamResponseHeaders(w)

	// then
	assertStreamResponseHeaders(t, w.Header())
}

func TestHermesServiceWriteStreamData(t *testing.T) {
	t.Run("write_stream_data_successfully", testHermesServiceWriteStreamDataSuccessfully)
	t.Run("write_stream_data_with_error", testHermesServiceWriteStreamDataWithError)
}

func testHermesServiceWriteStreamDataSuccessfully(t *testing.T) {
	t.Helper()
	// given
	service := NewHermesService(createTestConfig())
	w := httptest.NewRecorder()
	testData := []byte(testStreamChunk)

	// when
	err := service.writeStreamData(w, testData)

	// then
	if err != nil {
		t.Errorf("writeStreamData() should not return error: %v", err)
	}

	writtenData := w.Body.Bytes()
	if !bytes.Equal(writtenData, testData) {
		t.Errorf("Written data = %s, expected %s", string(writtenData), string(testData))
	}
}

func testHermesServiceWriteStreamDataWithError(t *testing.T) {
	t.Helper()
	// given
	service := NewHermesService(createTestConfig())
	w := &failingResponseWriter{}
	testData := []byte(testStreamChunk)

	// when
	err := service.writeStreamData(w, testData)

	// then
	if err == nil {
		t.Error("writeStreamData() should return error when ResponseWriter fails")
	}
}

func TestHermesServiceHandleStreamEnd(t *testing.T) {
	t.Run("handle_eof_error", testHermesServiceHandleEOFError)
	t.Run("handle_other_error", testHermesServiceHandleOtherError)
}

func testHermesServiceHandleEOFError(t *testing.T) {
	t.Helper()
	// given
	service := NewHermesService(createTestConfig())
	eofErr := io.EOF

	// when - 应该不会panic
	service.handleStreamEnd(eofErr)

	// then - 如果没有panic，测试通过
}

func testHermesServiceHandleOtherError(t *testing.T) {
	t.Helper()
	// given
	service := NewHermesService(createTestConfig())
	otherErr := errors.New("network error")

	// when - 应该不会panic
	service.handleStreamEnd(otherErr)

	// then - 如果没有panic，测试通过
}

func TestHermesServiceHandleNonStreamResponse(t *testing.T) {
	t.Run("handle_successful_response", testHermesServiceHandleSuccessfulResponse)
	t.Run("handle_response_copy_error", testHermesServiceHandleResponseCopyError)
}

func testHermesServiceHandleSuccessfulResponse(t *testing.T) {
	t.Helper()
	// given
	service := NewHermesService(createTestConfig())
	targetService := createTestService()
	responseBody := createTestChatResponse()
	resp := createMockHTTPResponse(responseBody)
	w := httptest.NewRecorder()

	// when
	statusCode := service.handleNonStreamResponse(resp, targetService, w)

	// then
	if statusCode != http.StatusOK {
		t.Errorf("handleNonStreamResponse() = %d, expected %d", statusCode, http.StatusOK)
	}

	// 验证响应头被复制
	if w.Header().Get("Content-Type") == "" {
		t.Error("Response headers should be copied")
	}

	// 验证响应体被复制
	responseData := w.Body.Bytes()
	if len(responseData) == 0 {
		t.Error("Response body should be copied")
	}
}

func testHermesServiceHandleResponseCopyError(t *testing.T) {
	t.Helper()
	// given
	service := NewHermesService(createTestConfig())
	targetService := createTestService()
	resp := createMockHTTPResponseWithError()
	w := httptest.NewRecorder()

	// when
	statusCode := service.handleNonStreamResponse(resp, targetService, w)

	// then
	expectedStatusCode := http.StatusInternalServerError
	if statusCode != expectedStatusCode {
		t.Errorf("handleNonStreamResponse() = %d, expected %d", statusCode, expectedStatusCode)
	}
}

func TestHermesServiceHandleError(t *testing.T) {
	t.Run("handle_no_services_error", testHermesServiceHandleNoServicesError)
	t.Run("handle_strategy_not_init_error", testHermesServiceHandleStrategyNotInitError)
	t.Run("handle_no_target_service_error", testHermesServiceHandleNoTargetServiceError)
	t.Run("handle_generic_error", testHermesServiceHandleGenericError)
	t.Run("handle_stream_error", testHermesServiceHandleStreamError)
}

func testHermesServiceHandleNoServicesError(t *testing.T) {
	t.Helper()
	// given
	service := NewHermesService(createTestConfig())
	err := errors.New(errorMessageNoServicesAvailable)
	w := httptest.NewRecorder()
	streamFlag := false

	// when
	statusCode := service.handleError(err, streamFlag, w)

	// then
	expectedStatusCode := http.StatusServiceUnavailable
	if statusCode != expectedStatusCode {
		t.Errorf("handleError() = %d, expected %d", statusCode, expectedStatusCode)
	}
}

func testHermesServiceHandleStrategyNotInitError(t *testing.T) {
	t.Helper()
	// given
	service := NewHermesService(createTestConfig())
	err := errors.New(errorMessageStrategyNotInit)
	w := httptest.NewRecorder()
	streamFlag := false

	// when
	statusCode := service.handleError(err, streamFlag, w)

	// then
	expectedStatusCode := http.StatusBadGateway
	if statusCode != expectedStatusCode {
		t.Errorf("handleError() = %d, expected %d", statusCode, expectedStatusCode)
	}
}

func testHermesServiceHandleNoTargetServiceError(t *testing.T) {
	t.Helper()
	// given
	service := NewHermesService(createTestConfig())
	err := errors.New(errorMessageNoTargetService)
	w := httptest.NewRecorder()
	streamFlag := false

	// when
	statusCode := service.handleError(err, streamFlag, w)

	// then
	expectedStatusCode := http.StatusBadGateway
	if statusCode != expectedStatusCode {
		t.Errorf("handleError() = %d, expected %d", statusCode, expectedStatusCode)
	}
}

func testHermesServiceHandleGenericError(t *testing.T) {
	t.Helper()
	// given
	service := NewHermesService(createTestConfig())
	err := errors.New("generic error")
	w := httptest.NewRecorder()
	streamFlag := false

	// when
	statusCode := service.handleError(err, streamFlag, w)

	// then
	expectedStatusCode := http.StatusInternalServerError
	if statusCode != expectedStatusCode {
		t.Errorf("handleError() = %d, expected %d", statusCode, expectedStatusCode)
	}
}

func testHermesServiceHandleStreamError(t *testing.T) {
	t.Helper()
	// given
	service := NewHermesService(createTestConfig())
	err := errors.New("stream error")
	w := httptest.NewRecorder()
	streamFlag := true

	// when
	statusCode := service.handleError(err, streamFlag, w)

	// then
	expectedStatusCode := http.StatusInternalServerError
	if statusCode != expectedStatusCode {
		t.Errorf("handleError() = %d, expected %d", statusCode, expectedStatusCode)
	}
}

func TestHermesServiceIntegration(t *testing.T) {
	t.Run("complete_service_workflow", testHermesServiceIntegrationCompleteServiceWorkflow)
}

func testHermesServiceIntegrationCompleteServiceWorkflow(t *testing.T) {
	t.Helper()
	// given
	config := createTestConfig()
	service := NewHermesService(config)

	// then - 验证服务创建
	assertServiceCreation(t, service, config)

	// then - 验证HTTP客户端创建
	assertHTTPClientCreation(t, service)

	// then - 验证请求头设置
	assertRequestHeaderSetting(t, service)

	// then - 验证响应头设置
	assertResponseHeaderSetting(t, service)
}

// 辅助函数
func createTestConfig() *model.Config {
	return &model.Config{
		Namespace: testNamespace,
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
		Timeout: testConfigTimeout,
	}
}

func createTestService() *model.Service {
	return &model.Service{
		Name:      testServiceName,
		NameSpace: testNamespace,
		IP:        testServiceIP,
		Port:      testServicePort,
		Metrics:   make(map[string]float64),
	}
}

func createTestChatResponse() *model.ChatCompletionResponse {
	return &model.ChatCompletionResponse{
		ID:      testResponseID,
		Object:  testResponseObject,
		Created: time.Now().Unix(),
		Model:   testResponseModel,
		Choices: []model.Choice{
			{
				Index: testChoiceIndex,
				Message: model.ChatMessage{
					Role:    testAssistantRole,
					Content: testResponseContent,
				},
				FinishReason: testFinishReason,
			},
		},
		Usage: model.Usage{
			PromptTokens:     testPromptTokens,
			CompletionTokens: testCompletionTokens,
			TotalTokens:      testTotalTokens,
		},
	}
}

func createTestHTTPRequest() *http.Request {
	req, err := http.NewRequest("POST", "http://example.com/test", nil)
	if err != nil {
		// 在测试辅助函数中，如果创建HTTP请求失败，应该panic
		// 因为这表示测试环境配置有严重问题
		panic("failed to create test HTTP request: " + err.Error())
	}
	return req
}

func createMockHTTPResponse(data interface{}) *http.Response {
	jsonData, err := json.Marshal(data)
	if err != nil {
		// 在测试辅助函数中，如果JSON序列化失败，应该panic
		// 因为这表示测试数据有问题，无法继续执行测试
		panic("failed to marshal test data: " + err.Error())
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(bytes.NewReader(jsonData)),
	}
}

func createMockHTTPResponseWithError() *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       &failingReadCloser{},
	}
}

func assertStreamResponseHeaders(t *testing.T, header http.Header) {
	t.Helper()

	contentType := header.Get("Content-Type")
	if contentType != expectedContentTypeStream {
		t.Errorf("Content-Type = %s, expected %s", contentType, expectedContentTypeStream)
	}

	cacheControl := header.Get("Cache-Control")
	if cacheControl != expectedCacheControlNoCache {
		t.Errorf("Cache-Control = %s, expected %s", cacheControl, expectedCacheControlNoCache)
	}

	connection := header.Get("Connection")
	if connection != expectedConnectionKeepAlive {
		t.Errorf("Connection = %s, expected %s", connection, expectedConnectionKeepAlive)
	}

	accessControlOrigin := header.Get("Access-Control-Allow-Origin")
	if accessControlOrigin != expectedAccessControlAllowOrigin {
		t.Errorf("Access-Control-Allow-Origin = %s, expected %s", accessControlOrigin, expectedAccessControlAllowOrigin)
	}

	accessControlHeaders := header.Get("Access-Control-Allow-Headers")
	if accessControlHeaders != expectedAccessControlAllowHeader {
		t.Errorf("Access-Control-Allow-Headers = %s, expected %s", accessControlHeaders, expectedAccessControlAllowHeader)
	}
}

func assertServiceCreation(t *testing.T, service *HermesService, config *model.Config) {
	t.Helper()

	if service == nil {
		t.Fatal("Service should not be nil")
	}

	if service.config != config {
		t.Error("Service config should match input config")
	}
}

func assertHTTPClientCreation(t *testing.T, service *HermesService) {
	t.Helper()

	nonStreamClient := service.createHTTPClient(false)
	if nonStreamClient == nil {
		t.Error("Non-stream HTTP client should not be nil")
	}

	streamClient := service.createHTTPClient(true)
	if streamClient == nil {
		t.Error("Stream HTTP client should not be nil")
	}

	if streamClient != nil && nonStreamClient != nil &&
		streamClient.Timeout == nonStreamClient.Timeout {
		t.Error("Stream and non-stream clients should have different timeouts")
	}
}

func assertRequestHeaderSetting(t *testing.T, service *HermesService) {
	t.Helper()

	req := createTestHTTPRequest()
	service.setRequestHeaders(req, false)

	if req.Header.Get("Content-Type") != expectedContentTypeJSON {
		t.Error("Request headers should be set correctly for non-stream")
	}

	req = createTestHTTPRequest()
	service.setRequestHeaders(req, true)

	if req.Header.Get("Accept") != expectedAcceptStream {
		t.Error("Request headers should be set correctly for stream")
	}
}

func assertResponseHeaderSetting(t *testing.T, service *HermesService) {
	t.Helper()

	w := httptest.NewRecorder()
	service.setStreamResponseHeaders(w)

	assertStreamResponseHeaders(t, w.Header())
}

// Mock类型定义
type failingResponseWriter struct{}

func (f *failingResponseWriter) Header() http.Header {
	return make(http.Header)
}

func (f *failingResponseWriter) Write([]byte) (int, error) {
	return 0, errors.New("write failed")
}

func (f *failingResponseWriter) WriteHeader(statusCode int) {}

type failingReadCloser struct{}

func (f *failingReadCloser) Read([]byte) (int, error) {
	return 0, errors.New("read failed")
}

func (f *failingReadCloser) Close() error {
	return nil
}
