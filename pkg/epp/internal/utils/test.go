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

package utils

// Package utils provides shared test-only constructors and runtime utilities for EPP plugins.

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"sync"
	"testing"

	"github.com/go-logr/logr"
	metav1types "k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/log"
	fwkdl "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/datalayer"
	fwkplugin "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/plugin"
	fwkreq "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/requestcontrol"
	fwkscheduling "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/scheduling"
)

const (
	TestNamespace     = "default"
	TestInferencePort = "8000"
	TestMetricsPort   = "9090"
)

type RecordedLogEntry struct {
	Message string
	Error   string
	Keys    map[string]any
}

type RecordingSink struct {
	mu     sync.Mutex
	infos  []RecordedLogEntry
	errors []RecordedLogEntry
}

func ContextWithRecordingLogger() (context.Context, *RecordingSink) {
	sink := &RecordingSink{}
	logger := logr.New(sink)
	return log.IntoContext(context.Background(), logger), sink
}

func (s *RecordingSink) Init(logr.RuntimeInfo) {}

func (s *RecordingSink) Enabled(int) bool { return true }

func (s *RecordingSink) Info(_ int, msg string, keysAndValues ...any) {
	s.record(&s.infos, RecordedLogEntry{Message: msg, Keys: keyValuesMap(keysAndValues)})
}

func (s *RecordingSink) Error(err error, msg string, keysAndValues ...any) {
	entry := RecordedLogEntry{Message: msg, Keys: keyValuesMap(keysAndValues)}
	if err != nil {
		entry.Error = err.Error()
	}
	s.record(&s.errors, entry)
}

func (s *RecordingSink) WithValues(...any) logr.LogSink { return s }

func (s *RecordingSink) WithName(string) logr.LogSink { return s }

func (s *RecordingSink) LastInfo(message string) RecordedLogEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	for index := len(s.infos) - 1; index >= 0; index-- {
		if s.infos[index].Message == message {
			return s.infos[index]
		}
	}
	return RecordedLogEntry{}
}

func (s *RecordingSink) LastError(message string) RecordedLogEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	for index := len(s.errors) - 1; index >= 0; index-- {
		if s.errors[index].Message == message {
			return s.errors[index]
		}
	}
	return RecordedLogEntry{}
}

func NewHandle() fwkplugin.Handle {
	return fwkplugin.NewEppHandle(context.Background(), func() []metav1types.NamespacedName { return nil })
}

func NewEndpoint(name, address, port string, labels map[string]string) fwkscheduling.Endpoint {
	metrics := fwkdl.NewMetrics()
	metadata := &fwkdl.EndpointMetadata{
		NamespacedName: metav1types.NamespacedName{Namespace: TestNamespace, Name: name},
		PodName:        name,
		Address:        address,
		Port:           port,
		MetricsHost:    address + ":" + TestMetricsPort,
		Labels:         cloneLabels(labels),
	}
	return fwkscheduling.NewEndpoint(metadata, metrics, fwkdl.NewAttributes())
}

func NewScoredEndpoint(
	name, address, port string,
	score float64,
	waiting int,
	kvUsage float64,
	running int,
	labels map[string]string,
) fwkscheduling.ScoredEndpoint {
	metrics := fwkdl.NewMetrics()
	metrics.WaitingQueueSize = waiting
	metrics.KVCacheUsagePercent = kvUsage
	metrics.RunningRequestsSize = running
	metadata := &fwkdl.EndpointMetadata{
		NamespacedName: metav1types.NamespacedName{Namespace: TestNamespace, Name: name},
		PodName:        name,
		Address:        address,
		Port:           port,
		MetricsHost:    address + ":" + TestMetricsPort,
		Labels:         cloneLabels(labels),
	}
	return fwkscheduling.ScoredEndpoint{
		Endpoint: fwkscheduling.NewEndpoint(metadata, metrics, fwkdl.NewAttributes()),
		Score:    score,
	}
}

func NewCompletionsRequest(requestID, model, prompt string) *fwkscheduling.LLMRequest {
	return &fwkscheduling.LLMRequest{
		RequestId:   requestID,
		TargetModel: model,
		Headers:     map[string]string{},
		Body: &fwkscheduling.LLMRequestBody{
			Completions: &fwkscheduling.CompletionsRequest{Prompt: fwkscheduling.Prompt{Raw: prompt}},
		},
	}
}

func NewChatRequest(requestID, model string, messages ...string) *fwkscheduling.LLMRequest {
	chatMessages := make([]fwkscheduling.Message, 0, len(messages))
	for _, message := range messages {
		chatMessages = append(chatMessages, fwkscheduling.Message{Content: fwkscheduling.Content{Raw: message}})
	}
	return &fwkscheduling.LLMRequest{
		RequestId:   requestID,
		TargetModel: model,
		Headers:     map[string]string{},
		Body: &fwkscheduling.LLMRequestBody{
			ChatCompletions: &fwkscheduling.ChatCompletionsRequest{Messages: chatMessages},
		},
	}
}

func MustSplitHostPort(t *testing.T, rawURL string) (string, int) {
	t.Helper()
	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	hostname := parsed.Hostname()
	port := 0
	if parsed.Port() != "" {
		_, err = fmt.Sscanf(parsed.Port(), "%d", &port)
		if err != nil {
			t.Fatalf("parse port: %v", err)
		}
	}
	return hostname, port
}

func NewSchedulingResult(targets ...fwkscheduling.Endpoint) *fwkscheduling.SchedulingResult {
	return &fwkscheduling.SchedulingResult{
		PrimaryProfileName: "primary",
		ProfileResults: map[string]*fwkscheduling.ProfileRunResult{
			"primary": {
				TargetEndpoints: targets,
			},
		},
	}
}

func EndOfStreamResponse() *fwkreq.Response {
	return &fwkreq.Response{EndOfStream: true}
}

func AssertFloatClose(t *testing.T, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("expected %v, got %v", want, got)
	}
}

func cloneLabels(labels map[string]string) map[string]string {
	if labels == nil {
		return map[string]string{}
	}
	cloned := make(map[string]string, len(labels))
	for key, value := range labels {
		cloned[key] = value
	}
	return cloned
}

func (s *RecordingSink) record(target *[]RecordedLogEntry, entry RecordedLogEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	*target = append(*target, entry)
}

func keyValuesMap(keysAndValues []any) map[string]any {
	result := map[string]any{}
	for index := 0; index+1 < len(keysAndValues); index += 2 {
		key, ok := keysAndValues[index].(string)
		if !ok {
			continue
		}
		result[key] = keysAndValues[index+1]
	}
	return result
}
