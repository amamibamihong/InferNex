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

package model

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestChatCompletionRequest(t *testing.T) {
	t.Run("json_marshal_valid_request", testChatCompletionRequestJSONMarshalValidRequest)
	t.Run("json_unmarshal_valid_request", testChatCompletionRequestJSONUnmarshalValidRequest)
	t.Run("json_unmarshal_minimal_request", testChatCompletionRequestJSONUnmarshalMinimalRequest)
	t.Run("json_unmarshal_invalid_json", testChatCompletionRequestJSONUnmarshalInvalidJSON)
	t.Run("json_unmarshal_missing_required_fields", testChatCompletionRequestJSONUnmarshalMissingRequiredFields)
}

func testChatCompletionRequestJSONMarshalValidRequest(t *testing.T) {
	t.Helper()
	// given
	maxTokens := 1000
	temperature := 0.7
	topP := 0.9
	n := 1
	stream := false
	presencePenalty := 0.0
	frequencyPenalty := 0.0

	request := ChatCompletionRequest{
		Model: "gpt-3.5-turbo",
		Messages: []ChatMessage{
			{Role: "system", Content: "You are a helpful assistant."},
			{Role: "user", Content: "Hello, world!"},
		},
		MaxTokens:        &maxTokens,
		Temperature:      &temperature,
		TopP:             &topP,
		N:                &n,
		Stream:           &stream,
		Stop:             []string{"stop1", "stop2"},
		PresencePenalty:  &presencePenalty,
		FrequencyPenalty: &frequencyPenalty,
		LogitBias:        map[string]interface{}{"token1": 0.5},
		User:             "test-user",
	}

	// when
	jsonData, err := json.Marshal(request)

	// then
	if err != nil {
		t.Fatalf("json.Marshal() failed: %v", err)
	}
	if len(jsonData) == 0 {
		t.Error("json.Marshal() returned empty data")
	}

	jsonString := string(jsonData)
	expectedSubstrings := []string{
		`"model":"gpt-3.5-turbo"`,
		`"messages":[`,
		`"role":"system"`,
		`"content":"You are a helpful assistant."`,
		`"role":"user"`,
		`"content":"Hello, world!"`,
		`"max_tokens":1000`,
		`"temperature":0.7`,
		`"user":"test-user"`,
	}

	for _, expected := range expectedSubstrings {
		if !strings.Contains(jsonString, expected) {
			t.Errorf("JSON output should contain %s, got: %s", expected, jsonString)
		}
	}
}

func testChatCompletionRequestJSONUnmarshalValidRequest(t *testing.T) {
	t.Helper()
	// given
	jsonData := `{
		 "model": "gpt-4",
		 "messages": [
			 {"role": "system", "content": "System message"},
			 {"role": "user", "content": "User message", "name": "test-user"}
		 ],
		 "max_tokens": 2000,
		 "temperature": 0.8,
		 "top_p": 0.95,
		 "n": 2,
		 "stream": true,
		 "stop": "END",
		 "presence_penalty": 0.1,
		 "frequency_penalty": 0.2,
		 "logit_bias": {"token1": 1.0},
		 "user": "test-user-id"
	 }`

	// when
	var request ChatCompletionRequest
	err := json.Unmarshal([]byte(jsonData), &request)

	// then
	if err != nil {
		t.Fatalf("json.Unmarshal() failed: %v", err)
	}

	assertChatCompletionRequestFields(t, request)
}

func assertChatCompletionRequestFields(t *testing.T, request ChatCompletionRequest) {
	t.Helper()

	expectedModel := "gpt-4"
	if request.Model != expectedModel {
		t.Errorf("Model = %s, expected %s", request.Model, expectedModel)
	}

	expectedMessagesLength := 2
	if len(request.Messages) != expectedMessagesLength {
		t.Errorf("Messages length = %d, expected %d", len(request.Messages), expectedMessagesLength)
	}

	expectedSystemRole := "system"
	if request.Messages[0].Role != expectedSystemRole {
		t.Errorf("Messages[0].Role = %s, expected %s", request.Messages[0].Role, expectedSystemRole)
	}

	expectedUserName := "test-user"
	if request.Messages[1].Name != expectedUserName {
		t.Errorf("Messages[1].Name = %s, expected %s", request.Messages[1].Name, expectedUserName)
	}

	expectedMaxTokens := 2000
	if request.MaxTokens == nil || *request.MaxTokens != expectedMaxTokens {
		t.Errorf("MaxTokens = %v, expected %d", request.MaxTokens, expectedMaxTokens)
	}

	expectedTemperature := 0.8
	if request.Temperature == nil || *request.Temperature != expectedTemperature {
		t.Errorf("Temperature = %v, expected %f", request.Temperature, expectedTemperature)
	}

	expectedUserID := "test-user-id"
	if request.User != expectedUserID {
		t.Errorf("User = %s, expected %s", request.User, expectedUserID)
	}
}

func testChatCompletionRequestJSONUnmarshalMinimalRequest(t *testing.T) {
	t.Helper()
	// given
	jsonData := `{
		 "model": "gpt-3.5-turbo",
		 "messages": [
			 {"role": "user", "content": "Hello"}
		 ]
	 }`

	// when
	var request ChatCompletionRequest
	err := json.Unmarshal([]byte(jsonData), &request)

	// then
	if err != nil {
		t.Fatalf("json.Unmarshal() failed: %v", err)
	}

	if request.Model != "gpt-3.5-turbo" {
		t.Errorf("Model = %s, expected 'gpt-3.5-turbo'", request.Model)
	}

	if len(request.Messages) != 1 {
		t.Errorf("Messages length = %d, expected 1", len(request.Messages))
	}

	if request.MaxTokens != nil {
		t.Errorf("MaxTokens should be nil for minimal request, got %v", request.MaxTokens)
	}

	if request.Temperature != nil {
		t.Errorf("Temperature should be nil for minimal request, got %v", request.Temperature)
	}
}

func testChatCompletionRequestJSONUnmarshalInvalidJSON(t *testing.T) {
	t.Helper()
	// given
	invalidJSON := `{
		 "model": "gpt-3.5-turbo",
		 "messages": [
			 {"role": "user", "content": "Hello"
		 // 缺少闭合括号
	 `

	// when
	var request ChatCompletionRequest
	err := json.Unmarshal([]byte(invalidJSON), &request)

	// then
	if err == nil {
		t.Error("json.Unmarshal() should return error for invalid JSON")
	}

	if !strings.Contains(err.Error(), "unexpected end of JSON input") &&
		!strings.Contains(err.Error(), "invalid character") {
		t.Errorf("Error should indicate JSON parsing issue, got: %s", err.Error())
	}
}

func testChatCompletionRequestJSONUnmarshalMissingRequiredFields(t *testing.T) {
	t.Helper()
	// given - JSON缺少必需的messages字段
	jsonDataMissingMessages := `{
		 "model": "gpt-3.5-turbo"
	 }`

	// when
	var request ChatCompletionRequest
	err := json.Unmarshal([]byte(jsonDataMissingMessages), &request)

	// then - JSON解析不会失败，但会得到零值
	if err != nil {
		t.Errorf("json.Unmarshal() returned unexpected error: %v", err)
	}

	if request.Model != "gpt-3.5-turbo" {
		t.Errorf("Model = %s, expected 'gpt-3.5-turbo'", request.Model)
	}

	if len(request.Messages) != 0 {
		t.Errorf("Messages should be empty when not provided, got %v", request.Messages)
	}
}

func TestChatMessage(t *testing.T) {
	t.Run("json_marshal_complete_message", testChatMessageJSONMarshalCompleteMessage)
	t.Run("json_marshal_minimal_message", testChatMessageJSONMarshalMinimalMessage)
	t.Run("json_unmarshal_complete_message", testChatMessageJSONUnmarshalCompleteMessage)
	t.Run("json_unmarshal_minimal_message", testChatMessageJSONUnmarshalMinimalMessage)
}

func testChatMessageJSONMarshalCompleteMessage(t *testing.T) {
	t.Helper()
	// given
	message := ChatMessage{
		Role:    "assistant",
		Content: "I'm here to help you.",
		Name:    "assistant-bot",
	}

	// when
	jsonData, err := json.Marshal(message)

	// then
	if err != nil {
		t.Fatalf("json.Marshal() failed: %v", err)
	}

	jsonString := string(jsonData)
	expectedSubstrings := []string{
		`"role":"assistant"`,
		`"content":"I'm here to help you."`,
		`"name":"assistant-bot"`,
	}

	for _, expected := range expectedSubstrings {
		if !strings.Contains(jsonString, expected) {
			t.Errorf("JSON output should contain %s, got: %s", expected, jsonString)
		}
	}
}

func testChatMessageJSONMarshalMinimalMessage(t *testing.T) {
	t.Helper()
	// given
	message := ChatMessage{
		Role:    "user",
		Content: "Hello",
	}

	// when
	jsonData, err := json.Marshal(message)

	// then
	if err != nil {
		t.Fatalf("json.Marshal() failed: %v", err)
	}

	jsonString := string(jsonData)
	if !strings.Contains(jsonString, `"role":"user"`) {
		t.Errorf("JSON should contain role, got: %s", jsonString)
	}
	if !strings.Contains(jsonString, `"content":"Hello"`) {
		t.Errorf("JSON should contain content, got: %s", jsonString)
	}
	// name字段应该被omitempty忽略
	if strings.Contains(jsonString, `"name"`) {
		t.Errorf("JSON should not contain empty name field, got: %s", jsonString)
	}
}

func testChatMessageJSONUnmarshalCompleteMessage(t *testing.T) {
	t.Helper()
	// given
	jsonData := `{
		 "role": "assistant",
		 "content": "How can I assist you today?",
		 "name": "ai-assistant"
	 }`

	// when
	var message ChatMessage
	err := json.Unmarshal([]byte(jsonData), &message)

	// then
	if err != nil {
		t.Fatalf("json.Unmarshal() failed: %v", err)
	}

	if message.Role != "assistant" {
		t.Errorf("Role = %s, expected 'assistant'", message.Role)
	}

	if message.Content != "How can I assist you today?" {
		t.Errorf("Content = %s, expected 'How can I assist you today?'", message.Content)
	}

	if message.Name != "ai-assistant" {
		t.Errorf("Name = %s, expected 'ai-assistant'", message.Name)
	}
}

func testChatMessageJSONUnmarshalMinimalMessage(t *testing.T) {
	t.Helper()
	// given
	jsonData := `{
		 "role": "user",
		 "content": "Test message"
	 }`

	// when
	var message ChatMessage
	err := json.Unmarshal([]byte(jsonData), &message)

	// then
	if err != nil {
		t.Fatalf("json.Unmarshal() failed: %v", err)
	}

	if message.Role != "user" {
		t.Errorf("Role = %s, expected 'user'", message.Role)
	}

	if message.Content != "Test message" {
		t.Errorf("Content = %s, expected 'Test message'", message.Content)
	}

	if message.Name != "" {
		t.Errorf("Name should be empty when not provided, got %s", message.Name)
	}
}

func TestChatCompletionResponse(t *testing.T) {
	t.Run("json_marshal_complete_response", testChatCompletionResponseJSONMarshalCompleteResponse)
	t.Run("json_unmarshal_complete_response", testChatCompletionResponseJSONUnmarshalCompleteResponse)
}

func testChatCompletionResponseJSONMarshalCompleteResponse(t *testing.T) {
	t.Helper()
	// given
	response := ChatCompletionResponse{
		ID:      "chatcmpl-123",
		Object:  "chat.completion",
		Created: 1677858242,
		Model:   "gpt-3.5-turbo-0301",
		Choices: []Choice{
			{
				Index: 0,
				Message: ChatMessage{
					Role:    "assistant",
					Content: "Hello! How can I assist you today?",
				},
				FinishReason: "stop",
			},
		},
		Usage: Usage{
			PromptTokens:     13,
			CompletionTokens: 7,
			TotalTokens:      20,
		},
	}

	// when
	jsonData, err := json.Marshal(response)

	// then
	if err != nil {
		t.Fatalf("json.Marshal() failed: %v", err)
	}

	jsonString := string(jsonData)
	expectedSubstrings := []string{
		`"id":"chatcmpl-123"`,
		`"object":"chat.completion"`,
		`"created":1677858242`,
		`"model":"gpt-3.5-turbo-0301"`,
		`"choices":[`,
		`"index":0`,
		`"finish_reason":"stop"`,
		`"usage":{`,
		`"prompt_tokens":13`,
		`"completion_tokens":7`,
		`"total_tokens":20`,
	}

	for _, expected := range expectedSubstrings {
		if !strings.Contains(jsonString, expected) {
			t.Errorf("JSON output should contain %s, got: %s", expected, jsonString)
		}
	}
}

func testChatCompletionResponseJSONUnmarshalCompleteResponse(t *testing.T) {
	t.Helper()
	// given
	jsonData := `{
		 "id": "chatcmpl-456",
		 "object": "chat.completion",
		 "created": 1677858300,
		 "model": "gpt-4",
		 "choices": [
			 {
				 "index": 0,
				 "message": {
					 "role": "assistant",
					 "content": "I'm here to help!"
				 },
				 "finish_reason": "stop"
			 }
		 ],
		 "usage": {
			 "prompt_tokens": 10,
			 "completion_tokens": 5,
			 "total_tokens": 15
		 }
	 }`

	// when
	var response ChatCompletionResponse
	err := json.Unmarshal([]byte(jsonData), &response)

	// then
	if err != nil {
		t.Fatalf("json.Unmarshal() failed: %v", err)
	}

	assertChatCompletionResponseFields(t, response)
}

func assertChatCompletionResponseFields(t *testing.T, response ChatCompletionResponse) {
	t.Helper()

	if response.ID != "chatcmpl-456" {
		t.Errorf("ID = %s, expected 'chatcmpl-456'", response.ID)
	}

	if response.Object != "chat.completion" {
		t.Errorf("Object = %s, expected 'chat.completion'", response.Object)
	}

	expectedCreated := int64(1677858300)
	if response.Created != expectedCreated {
		t.Errorf("Created = %d, expected %d", response.Created, expectedCreated)
	}

	expectedModel := "gpt-4"
	if response.Model != expectedModel {
		t.Errorf("Model = %s, expected %s", response.Model, expectedModel)
	}

	expectedChoicesLength := 1
	if len(response.Choices) != expectedChoicesLength {
		t.Errorf("Choices length = %d, expected %d", len(response.Choices), expectedChoicesLength)
	}

	expectedChoiceIndex := 0
	if response.Choices[0].Index != expectedChoiceIndex {
		t.Errorf("Choices[0].Index = %d, expected %d", response.Choices[0].Index, expectedChoiceIndex)
	}

	expectedRole := "assistant"
	if response.Choices[0].Message.Role != expectedRole {
		t.Errorf("Choices[0].Message.Role = %s, expected %s", response.Choices[0].Message.Role, expectedRole)
	}

	expectedPromptTokens := 10
	if response.Usage.PromptTokens != expectedPromptTokens {
		t.Errorf("Usage.PromptTokens = %d, expected %d", response.Usage.PromptTokens, expectedPromptTokens)
	}

	expectedTotalTokens := 15
	if response.Usage.TotalTokens != expectedTotalTokens {
		t.Errorf("Usage.TotalTokens = %d, expected %d", response.Usage.TotalTokens, expectedTotalTokens)
	}
}

func TestChoice(t *testing.T) {
	t.Run("json_marshal_choice_with_message", testChoiceJSONMarshalChoiceWithMessage)
	t.Run("json_marshal_choice_with_delta", testChoiceJSONMarshalChoiceWithDelta)
	t.Run("json_unmarshal_choice", testChoiceJSONUnmarshalChoice)
}

func testChoiceJSONMarshalChoiceWithMessage(t *testing.T) {
	t.Helper()
	// given
	choice := Choice{
		Index: 1,
		Message: ChatMessage{
			Role:    "assistant",
			Content: "Response message",
		},
		FinishReason: "length",
	}

	// when
	jsonData, err := json.Marshal(choice)

	// then
	if err != nil {
		t.Fatalf("json.Marshal() failed: %v", err)
	}

	jsonString := string(jsonData)
	expectedSubstrings := []string{
		`"index":1`,
		`"message":{`,
		`"role":"assistant"`,
		`"content":"Response message"`,
		`"finish_reason":"length"`,
	}

	for _, expected := range expectedSubstrings {
		if !strings.Contains(jsonString, expected) {
			t.Errorf("JSON output should contain %s, got: %s", expected, jsonString)
		}
	}
}

func testChoiceJSONMarshalChoiceWithDelta(t *testing.T) {
	t.Helper()
	// given
	choice := Choice{
		Index: 0,
		Delta: ChatMessage{
			Role:    "assistant",
			Content: "Delta content",
		},
		FinishReason: "stop",
	}

	// when
	jsonData, err := json.Marshal(choice)

	// then
	if err != nil {
		t.Fatalf("json.Marshal() failed: %v", err)
	}

	jsonString := string(jsonData)
	if !strings.Contains(jsonString, `"delta":{`) {
		t.Errorf("JSON should contain delta field, got: %s", jsonString)
	}
	if !strings.Contains(jsonString, `"content":"Delta content"`) {
		t.Errorf("JSON should contain delta content, got: %s", jsonString)
	}
}

func testChoiceJSONUnmarshalChoice(t *testing.T) {
	t.Helper()
	// given
	jsonData := `{
		 "index": 2,
		 "message": {
			 "role": "assistant",
			 "content": "Unmarshaled message"
		 },
		 "delta": {
			 "role": "assistant",
			 "content": "Delta update"
		 },
		 "finish_reason": "stop"
	 }`

	// when
	var choice Choice
	err := json.Unmarshal([]byte(jsonData), &choice)

	// then
	if err != nil {
		t.Fatalf("json.Unmarshal() failed: %v", err)
	}

	expectedIndex := 2
	if choice.Index != expectedIndex {
		t.Errorf("Index = %d, expected %d", choice.Index, expectedIndex)
	}

	if choice.Message.Content != "Unmarshaled message" {
		t.Errorf("Message.Content = %s, expected 'Unmarshaled message'", choice.Message.Content)
	}

	if choice.Delta.Content != "Delta update" {
		t.Errorf("Delta.Content = %s, expected 'Delta update'", choice.Delta.Content)
	}

	if choice.FinishReason != "stop" {
		t.Errorf("FinishReason = %s, expected 'stop'", choice.FinishReason)
	}
}

func TestUsage(t *testing.T) {
	t.Run("json_marshal_usage", testUsageJSONMarshalUsage)
	t.Run("json_unmarshal_usage", testUsageJSONUnmarshalUsage)
}

func testUsageJSONMarshalUsage(t *testing.T) {
	t.Helper()
	// given
	usage := Usage{
		PromptTokens:     25,
		CompletionTokens: 15,
		TotalTokens:      40,
	}

	// when
	jsonData, err := json.Marshal(usage)

	// then
	if err != nil {
		t.Fatalf("json.Marshal() failed: %v", err)
	}

	jsonString := string(jsonData)
	expectedSubstrings := []string{
		`"prompt_tokens":25`,
		`"completion_tokens":15`,
		`"total_tokens":40`,
	}

	for _, expected := range expectedSubstrings {
		if !strings.Contains(jsonString, expected) {
			t.Errorf("JSON output should contain %s, got: %s", expected, jsonString)
		}
	}
}

func testUsageJSONUnmarshalUsage(t *testing.T) {
	t.Helper()
	// given
	jsonData := `{
		 "prompt_tokens": 50,
		 "completion_tokens": 30,
		 "total_tokens": 80
	 }`

	// when
	var usage Usage
	err := json.Unmarshal([]byte(jsonData), &usage)

	// then
	if err != nil {
		t.Fatalf("json.Unmarshal() failed: %v", err)
	}

	expectedPromptTokens := 50
	expectedCompletionTokens := 30
	expectedTotalTokens := 80

	if usage.PromptTokens != expectedPromptTokens {
		t.Errorf("PromptTokens = %d, expected %d", usage.PromptTokens, expectedPromptTokens)
	}

	if usage.CompletionTokens != expectedCompletionTokens {
		t.Errorf("CompletionTokens = %d, expected %d", usage.CompletionTokens, expectedCompletionTokens)
	}

	if usage.TotalTokens != expectedTotalTokens {
		t.Errorf("TotalTokens = %d, expected %d", usage.TotalTokens, expectedTotalTokens)
	}
}

func TestChatModelsIntegration(t *testing.T) {
	t.Run("complete_chat_flow", testChatModelsIntegrationCompleteChatFlow)
}

func testChatModelsIntegrationCompleteChatFlow(t *testing.T) {
	t.Helper()
	// given
	originalRequest := createTestChatRequest()
	response := createTestChatResponse()

	// when & then - 测试请求的序列化和反序列化
	testChatRequestSerialization(t, originalRequest)

	// when & then - 测试响应的序列化和反序列化
	testChatResponseSerialization(t, response)
}

func createTestChatRequest() ChatCompletionRequest {
	maxTokens := 100
	temperature := 0.7
	stream := false

	return ChatCompletionRequest{
		Model: "gpt-3.5-turbo",
		Messages: []ChatMessage{
			{Role: "system", Content: "You are a helpful assistant."},
			{Role: "user", Content: "What is the weather like?"},
		},
		MaxTokens:   &maxTokens,
		Temperature: &temperature,
		Stream:      &stream,
		User:        "integration-test-user",
	}
}

func createTestChatResponse() ChatCompletionResponse {
	return ChatCompletionResponse{
		ID:      "chatcmpl-integration-test",
		Object:  "chat.completion",
		Created: 1677858242,
		Model:   "gpt-3.5-turbo-0301",
		Choices: []Choice{
			{
				Index: 0,
				Message: ChatMessage{
					Role:    "assistant",
					Content: "The weather is sunny today!",
				},
				FinishReason: "stop",
			},
		},
		Usage: Usage{
			PromptTokens:     20,
			CompletionTokens: 6,
			TotalTokens:      26,
		},
	}
}

func testChatRequestSerialization(t *testing.T, originalRequest ChatCompletionRequest) {
	t.Helper()
	// when - 序列化请求
	requestJSON, err := json.Marshal(originalRequest)
	if err != nil {
		t.Fatalf("Failed to marshal request: %v", err)
	}

	// then - 反序列化请求
	var deserializedRequest ChatCompletionRequest
	err = json.Unmarshal(requestJSON, &deserializedRequest)
	if err != nil {
		t.Fatalf("Failed to unmarshal request: %v", err)
	}

	// then - 验证请求数据一致性
	assertChatRequestIntegrity(t, originalRequest, deserializedRequest)
}

func testChatResponseSerialization(t *testing.T, response ChatCompletionResponse) {
	t.Helper()
	// when - 序列化响应
	responseJSON, err := json.Marshal(response)
	if err != nil {
		t.Fatalf("Failed to marshal response: %v", err)
	}

	// then - 反序列化响应
	var deserializedResponse ChatCompletionResponse
	err = json.Unmarshal(responseJSON, &deserializedResponse)
	if err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	// then - 验证响应数据一致性
	assertChatResponseIntegrity(t, response, deserializedResponse)
}

func assertChatRequestIntegrity(t *testing.T, original, deserialized ChatCompletionRequest) {
	t.Helper()

	if original.Model != deserialized.Model {
		t.Errorf("Model mismatch: original=%s, deserialized=%s", original.Model, deserialized.Model)
	}

	if len(original.Messages) != len(deserialized.Messages) {
		t.Errorf("Messages length mismatch: original=%d, deserialized=%d",
			len(original.Messages), len(deserialized.Messages))
		return
	}

	for i, originalMsg := range original.Messages {
		deserializedMsg := deserialized.Messages[i]
		if originalMsg.Role != deserializedMsg.Role {
			t.Errorf("Message[%d] role mismatch: original=%s, deserialized=%s",
				i, originalMsg.Role, deserializedMsg.Role)
		}
		if originalMsg.Content != deserializedMsg.Content {
			t.Errorf("Message[%d] content mismatch: original=%s, deserialized=%s",
				i, originalMsg.Content, deserializedMsg.Content)
		}
	}

	if (original.MaxTokens == nil) != (deserialized.MaxTokens == nil) {
		t.Error("MaxTokens nil mismatch")
	} else if original.MaxTokens != nil && *original.MaxTokens != *deserialized.MaxTokens {
		t.Errorf("MaxTokens value mismatch: original=%d, deserialized=%d",
			*original.MaxTokens, *deserialized.MaxTokens)
	}

	if original.User != deserialized.User {
		t.Errorf("User mismatch: original=%s, deserialized=%s", original.User, deserialized.User)
	}
}

func assertChatResponseIntegrity(t *testing.T, original, deserialized ChatCompletionResponse) {
	t.Helper()

	if original.ID != deserialized.ID {
		t.Errorf("ID mismatch: original=%s, deserialized=%s", original.ID, deserialized.ID)
	}

	if original.Model != deserialized.Model {
		t.Errorf("Model mismatch: original=%s, deserialized=%s", original.Model, deserialized.Model)
	}

	if len(original.Choices) != len(deserialized.Choices) {
		t.Errorf("Choices length mismatch: original=%d, deserialized=%d",
			len(original.Choices), len(deserialized.Choices))
		return
	}

	for i, originalChoice := range original.Choices {
		deserializedChoice := deserialized.Choices[i]
		if originalChoice.Index != deserializedChoice.Index {
			t.Errorf("Choice[%d] index mismatch: original=%d, deserialized=%d",
				i, originalChoice.Index, deserializedChoice.Index)
		}
		if originalChoice.FinishReason != deserializedChoice.FinishReason {
			t.Errorf("Choice[%d] finish_reason mismatch: original=%s, deserialized=%s",
				i, originalChoice.FinishReason, deserializedChoice.FinishReason)
		}
	}

	if original.Usage.TotalTokens != deserialized.Usage.TotalTokens {
		t.Errorf("Usage.TotalTokens mismatch: original=%d, deserialized=%d",
			original.Usage.TotalTokens, deserialized.Usage.TotalTokens)
	}
}
