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

package httputil

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"hermes-router/pkg/config/global"
)

const (
	testCode              = int32(200)
	testMsg               = "success"
	testKey               = "test_key"
	testInvalidKey        = "invalid_key"
	testValidJSONResponse = `{"data": {"nested": "value"}, "list": [{"item1": "value1"}, {"item2": "value2"}], ` +
		`"array": ["string1", "string2"]}`
	testInvalidJSONResponse = `{"invalid": json}`
	testEmptyResponse       = ``
	serverBusyMessage       = "remote server busy"
)

func TestGetDefaultServerFailureResponseJson(t *testing.T) {
	t.Run("create_default_failure_response", testGetDefaultServerFailureResponseJsonCreateDefaultFailureResponse)
}

func testGetDefaultServerFailureResponseJsonCreateDefaultFailureResponse(t *testing.T) {
	t.Helper()

	// when
	response := GetDefaultServerFailureResponseJson()

	// then
	if response == nil {
		t.Fatal("Response should not be nil")
	}
	if response.Code != global.ServerError {
		t.Errorf("Expected code %d, got %d", global.ServerError, response.Code)
	}
	if response.Msg != serverBusyMessage {
		t.Errorf("Expected message %q, got %q", serverBusyMessage, response.Msg)
	}
	if response.Data != nil {
		t.Errorf("Expected data to be nil, got %v", response.Data)
	}
}

func TestResponseJson(t *testing.T) {
	t.Run("json_marshalling", testResponseJsonJSONMarshalling)
	t.Run("json_unmarshalling", testResponseJsonJSONUnmarshalling)
}

func testResponseJsonJSONMarshalling(t *testing.T) {
	t.Helper()

	// given
	testData := map[string]interface{}{
		"key": "value",
	}
	response := &ResponseJson{
		Code: testCode,
		Msg:  testMsg,
		Data: testData,
	}

	// when
	jsonBytes, err := json.Marshal(response)

	// then
	if err != nil {
		t.Fatalf("Failed to marshal ResponseJson: %v", err)
	}

	var result map[string]interface{}
	err = json.Unmarshal(jsonBytes, &result)
	if err != nil {
		t.Fatalf("Failed to unmarshal result: %v", err)
	}

	codeValue, exists := result["code"]
	if !exists {
		t.Fatal("Expected 'code' field to exist in result")
	}
	codeFloat, ok := codeValue.(float64)
	if !ok {
		t.Fatalf("Expected 'code' to be float64, got %T", codeValue)
	}
	if int32(codeFloat) != testCode {
		t.Errorf("Expected code %d, got %v", testCode, codeValue)
	}

	msgValue, msgExists := result["msg"]
	if !msgExists {
		t.Fatal("Expected 'msg' field to exist in result")
	}
	if msgValue != testMsg {
		t.Errorf("Expected msg %q, got %v", testMsg, msgValue)
	}
}

func testResponseJsonJSONUnmarshalling(t *testing.T) {
	t.Helper()

	// given
	jsonStr := `{"code":200,"msg":"success","data":{"key":"value"}}`

	// when
	var response ResponseJson
	err := json.Unmarshal([]byte(jsonStr), &response)

	// then
	if err != nil {
		t.Fatalf("Failed to unmarshal JSON: %v", err)
	}
	if response.Code != testCode {
		t.Errorf("Expected code %d, got %d", testCode, response.Code)
	}
	if response.Msg != testMsg {
		t.Errorf("Expected msg %q, got %q", testMsg, response.Msg)
	}
}

func TestGetResponseJSONFromHTTPGet(t *testing.T) {
	t.Run("successful_request", testGetResponseJSONFromHTTPGetSuccessfulRequest)
	t.Run("invalid_json_response", testGetResponseJSONFromHTTPGetInvalidJSONResponse)
	t.Run("empty_response", testGetResponseJSONFromHTTPGetEmptyResponse)
	t.Run("invalid_url", testGetResponseJSONFromHTTPGetInvalidURL)
}

func testGetResponseJSONFromHTTPGetSuccessfulRequest(t *testing.T) {
	t.Helper()

	// given
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, err := w.Write([]byte(testValidJSONResponse))
		if err != nil {
			t.Errorf("Failed to write response: %v", err)
		}
	}))
	defer server.Close()

	// when
	result, err := GetResponseJSONFromHTTPGet(server.URL)

	// then
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if result == nil {
		t.Fatal("Result should not be nil")
	}

	data, exists := result["data"]
	if !exists {
		t.Error("Expected 'data' key to exist in result")
	}

	dataMap, ok := data.(map[string]interface{})
	if !ok {
		t.Error("Expected 'data' to be a map")
	}

	if dataMap["nested"] != "value" {
		t.Errorf("Expected nested value to be 'value', got %v", dataMap["nested"])
	}
}

func testGetResponseJSONFromHTTPGetInvalidJSONResponse(t *testing.T) {
	t.Helper()

	// given
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, err := w.Write([]byte(testInvalidJSONResponse))
		if err != nil {
			t.Errorf("Failed to write response: %v", err)
		}
	}))
	defer server.Close()

	// when
	result, err := GetResponseJSONFromHTTPGet(server.URL)

	// then
	if err == nil {
		t.Error("Expected error for invalid JSON, got nil")
	}
	if result != nil {
		t.Errorf("Expected result to be nil, got %v", result)
	}
}

func testGetResponseJSONFromHTTPGetEmptyResponse(t *testing.T) {
	t.Helper()

	// given
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, err := w.Write([]byte(testEmptyResponse))
		if err != nil {
			t.Errorf("Failed to write response: %v", err)
		}
	}))
	defer server.Close()

	// when
	result, err := GetResponseJSONFromHTTPGet(server.URL)

	// then
	if err == nil {
		t.Error("Expected error for empty response, got nil")
	}
	if result != nil {
		t.Errorf("Expected result to be nil, got %v", result)
	}
}

func testGetResponseJSONFromHTTPGetInvalidURL(t *testing.T) {
	t.Helper()

	// given
	invalidURL := "http://invalid-url-that-does-not-exist.local"

	// when
	result, err := GetResponseJSONFromHTTPGet(invalidURL)

	// then
	if err == nil {
		t.Error("Expected error for invalid URL, got nil")
	}
	if result != nil {
		t.Errorf("Expected result to be nil, got %v", result)
	}
}

func TestGetMapFromMapByKey(t *testing.T) {
	t.Run("valid_key_returns_map", testGetMapFromMapByKeyValidKeyReturnsMap)
	t.Run("nonexistent_key_returns_nil", testGetMapFromMapByKeyNonexistentKeyReturnsNil)
	t.Run("nil_value_returns_nil", testGetMapFromMapByKeyNilValueReturnsNil)
	t.Run("wrong_type_returns_nil", testGetMapFromMapByKeyWrongTypeReturnsNil)
}

func testGetMapFromMapByKeyValidKeyReturnsMap(t *testing.T) {
	t.Helper()

	// given
	body := map[string]interface{}{
		testKey: map[string]interface{}{
			"nested": "value",
			"number": 42,
		},
	}

	// when
	result := GetMapFromMapByKey(body, testKey)

	// then
	if result == nil {
		t.Fatal("Result should not be nil")
	}

	expectedValue := "value"
	if result["nested"] != expectedValue {
		t.Errorf("Expected nested value %q, got %v", expectedValue, result["nested"])
	}

	expectedNumber := 42
	if result["number"].(int) != expectedNumber {
		t.Errorf("Expected number %d, got %v", expectedNumber, result["number"])
	}
}

func testGetMapFromMapByKeyNonexistentKeyReturnsNil(t *testing.T) {
	t.Helper()

	// given
	body := map[string]interface{}{
		"other_key": "value",
	}

	// when
	result := GetMapFromMapByKey(body, testInvalidKey)

	// then
	if result != nil {
		t.Errorf("Expected nil result, got %v", result)
	}
}

func testGetMapFromMapByKeyNilValueReturnsNil(t *testing.T) {
	t.Helper()

	// given
	body := map[string]interface{}{
		testKey: nil,
	}

	// when
	result := GetMapFromMapByKey(body, testKey)

	// then
	if result != nil {
		t.Errorf("Expected nil result, got %v", result)
	}
}

func testGetMapFromMapByKeyWrongTypeReturnsNil(t *testing.T) {
	t.Helper()

	// given
	body := map[string]interface{}{
		testKey: "not a map",
	}

	// when
	result := GetMapFromMapByKey(body, testKey)

	// then
	if result != nil {
		t.Errorf("Expected nil result, got %v", result)
	}
}

func TestGetMapListFromMapByKey(t *testing.T) {
	t.Run("valid_key_returns_map_list", testGetMapListFromMapByKeyValidKeyReturnsMapList)
	t.Run("nonexistent_key_returns_nil", testGetMapListFromMapByKeyNonexistentKeyReturnsNil)
	t.Run("wrong_type_returns_nil", testGetMapListFromMapByKeyWrongTypeReturnsNil)
	t.Run("empty_array_returns_nil", testGetMapListFromMapByKeyEmptyArrayReturnsNil)
	t.Run("non_map_items_returns_nil", testGetMapListFromMapByKeyNonMapItemsReturnsNil)
	t.Run("mixed_array_returns_nil", testGetMapListFromMapByKeyMixedArrayReturnsNil)
}

func testGetMapListFromMapByKeyValidKeyReturnsMapList(t *testing.T) {
	t.Helper()

	// given
	body := map[string]interface{}{
		testKey: []interface{}{
			map[string]interface{}{"item1": "value1"},
			map[string]interface{}{"item2": "value2"},
		},
	}

	// when
	result := GetMapListFromMapByKey(body, testKey)

	// then
	if result == nil {
		t.Fatal("Result should not be nil")
	}

	expectedLength := 2
	if len(result) != expectedLength {
		t.Errorf("Expected length %d, got %d", expectedLength, len(result))
	}

	if result[0]["item1"] != "value1" {
		t.Errorf("Expected first item value1, got %v", result[0]["item1"])
	}

	if result[1]["item2"] != "value2" {
		t.Errorf("Expected second item value2, got %v", result[1]["item2"])
	}
}

func testGetMapListFromMapByKeyNonexistentKeyReturnsNil(t *testing.T) {
	t.Helper()

	// given
	body := map[string]interface{}{
		"other_key": []interface{}{},
	}

	// when
	result := GetMapListFromMapByKey(body, testInvalidKey)

	// then
	if result != nil {
		t.Errorf("Expected nil result, got %v", result)
	}
}

func testGetMapListFromMapByKeyWrongTypeReturnsNil(t *testing.T) {
	t.Helper()

	// given
	body := map[string]interface{}{
		testKey: "not an array",
	}

	// when
	result := GetMapListFromMapByKey(body, testKey)

	// then
	if result != nil {
		t.Errorf("Expected nil result, got %v", result)
	}
}

func testGetMapListFromMapByKeyEmptyArrayReturnsNil(t *testing.T) {
	t.Helper()

	// given
	body := map[string]interface{}{
		testKey: []interface{}{},
	}

	// when
	result := GetMapListFromMapByKey(body, testKey)

	// then
	if result != nil {
		t.Errorf("Expected nil result for empty array, got %v", result)
	}
}

func testGetMapListFromMapByKeyNonMapItemsReturnsNil(t *testing.T) {
	t.Helper()

	// given
	body := map[string]interface{}{
		testKey: []interface{}{"string1", "string2"},
	}

	// when
	result := GetMapListFromMapByKey(body, testKey)

	// then
	if result != nil {
		t.Errorf("Expected nil result for non-map items, got %v", result)
	}
}

func testGetMapListFromMapByKeyMixedArrayReturnsNil(t *testing.T) {
	t.Helper()

	// given
	body := map[string]interface{}{
		testKey: []interface{}{
			map[string]interface{}{"valid": "map"},
			"invalid_string",
		},
	}

	// when
	result := GetMapListFromMapByKey(body, testKey)

	// then
	if result != nil {
		t.Errorf("Expected nil result for mixed array, got %v", result)
	}
}

func TestGetInterfaceListFromMapByKey(t *testing.T) {
	t.Run("valid_key_returns_interface_list", testGetInterfaceListFromMapByKeyValidKeyReturnsInterfaceList)
	t.Run("nonexistent_key_returns_nil", testGetInterfaceListFromMapByKeyNonexistentKeyReturnsNil)
	t.Run("wrong_type_returns_nil", testGetInterfaceListFromMapByKeyWrongTypeReturnsNil)
	t.Run("nil_value_returns_nil", testGetInterfaceListFromMapByKeyNilValueReturnsNil)
	t.Run("empty_array_returns_empty_list", testGetInterfaceListFromMapByKeyEmptyArrayReturnsEmptyList)
}

func testGetInterfaceListFromMapByKeyValidKeyReturnsInterfaceList(t *testing.T) {
	t.Helper()

	// given
	body := map[string]interface{}{
		testKey: []interface{}{"string1", "string2", 42, true},
	}

	// when
	result := GetInterfaceListFromMapByKey(body, testKey)

	// then
	if result == nil {
		t.Fatal("Result should not be nil")
	}

	expectedLength := 4
	if len(result) != expectedLength {
		t.Errorf("Expected length %d, got %d", expectedLength, len(result))
	}

	if result[0] != "string1" {
		t.Errorf("Expected first item 'string1', got %v", result[0])
	}

	if result[1] != "string2" {
		t.Errorf("Expected second item 'string2', got %v", result[1])
	}

	if result[2].(int) != 42 {
		t.Errorf("Expected third item 42, got %v", result[2])
	}

	if result[3] != true {
		t.Errorf("Expected fourth item true, got %v", result[3])
	}
}

func testGetInterfaceListFromMapByKeyNonexistentKeyReturnsNil(t *testing.T) {
	t.Helper()

	// given
	body := map[string]interface{}{
		"other_key": []interface{}{"value"},
	}

	// when
	result := GetInterfaceListFromMapByKey(body, testInvalidKey)

	// then
	if result != nil {
		t.Errorf("Expected nil result, got %v", result)
	}
}

func testGetInterfaceListFromMapByKeyWrongTypeReturnsNil(t *testing.T) {
	t.Helper()

	// given
	body := map[string]interface{}{
		testKey: "not an array",
	}

	// when
	result := GetInterfaceListFromMapByKey(body, testKey)

	// then
	if result != nil {
		t.Errorf("Expected nil result, got %v", result)
	}
}

func testGetInterfaceListFromMapByKeyNilValueReturnsNil(t *testing.T) {
	t.Helper()

	// given
	body := map[string]interface{}{
		testKey: nil,
	}

	// when
	result := GetInterfaceListFromMapByKey(body, testKey)

	// then
	if result != nil {
		t.Errorf("Expected nil result, got %v", result)
	}
}

func testGetInterfaceListFromMapByKeyEmptyArrayReturnsEmptyList(t *testing.T) {
	t.Helper()

	// given
	body := map[string]interface{}{
		testKey: []interface{}{},
	}

	// when
	result := GetInterfaceListFromMapByKey(body, testKey)

	// then
	if result == nil {
		t.Fatal("Result should not be nil for empty array")
	}

	if len(result) != 0 {
		t.Errorf("Expected empty array, got length %d", len(result))
	}
}
