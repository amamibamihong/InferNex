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

// Package prediction wraps the latency predictor sidecar as a request-control
// PrepareData plugin. It consumes pre-assembled feature snapshots published by
// the prediction-feature-extractor plugin, calls the predictor over gRPC, and
// publishes the returned latency to either the active or the shadow attribute
// key depending on the configured mode. Shadow mode is the mechanism that lets
// operators evaluate a freshly trained model in production without letting
// its outputs influence routing.
package prediction

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/log"
	logutil "sigs.k8s.io/gateway-api-inference-extension/pkg/common/observability/logging"
	fwkplugin "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/plugin"
	requestcontrol "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/requestcontrol"
	fwkscheduling "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/scheduling"
	latencyattr "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/plugins/datalayer/attribute/latency"

	predictioninputattr "hermes-router/pkg/epp/framework/plugins/datalayer/attribute/predictioninput"
	shadowlatencyattr "hermes-router/pkg/epp/framework/plugins/datalayer/attribute/shadowlatency"
	"hermes-router/pkg/epp/internal/predictiondata"
	"hermes-router/pkg/epp/internal/utils"
)

const (
	PluginType          = "prediction-producer"
	defaultTimeout      = 300 * time.Millisecond
	defaultMaxBatchSize = 128
)

// Mode controls which endpoint attribute the producer writes predictions to.
// Active mode feeds the scorer and steers routing. Shadow mode runs the
// predictor for offline accuracy evaluation but leaves the scorer's view
// untouched. The string values match the lifecycle tracker's PredictionMode
// constants so JSONL records and producer config stay self-consistent.
type Mode string

const (
	ModeActive  Mode = "active"
	ModeShadow  Mode = "shadow"
	defaultMode      = ModeActive
)

type pluginParameters struct {
	PredictorAddress string          `json:"predictorAddress"`
	Mode             string          `json:"mode,omitempty"`
	Timeout          *utils.Duration `json:"timeout,omitempty"`
	MaxBatchSize     int             `json:"maxBatchSize,omitempty"`
}

// PredictionProducerConfig is the resolved producer configuration ready for
// runtime consumption. PredictorClient is exposed so tests can inject a fake
// transport without touching the gRPC stack.
type PredictionProducerConfig struct {
	PredictorAddress string
	Mode             Mode
	Timeout          time.Duration
	MaxBatchSize     int
	PredictorClient  PredictorClient
}

// PredictionProducer sends pre-assembled feature snapshots to the predictor
// sidecar and publishes the response as a latency attribute.
type PredictionProducer struct {
	typedName    fwkplugin.TypedName
	client       PredictorClient
	timeout      time.Duration
	maxBatchSize int
	mode         Mode
}

var _ requestcontrol.PrepareDataPlugin = (*PredictionProducer)(nil)

// Factory parses raw plugin parameters and constructs a producer. An empty
// predictorAddress is rejected on purpose: a producer without a predictor is
// the prediction-feature-extractor's responsibility, not a degenerate
// configuration of this plugin.
func Factory(name string, raw json.RawMessage, _ fwkplugin.Handle) (fwkplugin.Plugin, error) {
	config, err := parseAndValidateParameters(raw)
	if err != nil {
		return nil, fmt.Errorf("prediction producer %q: %w", name, err)
	}
	if config.PredictorAddress == "" {
		return nil, fmt.Errorf("prediction producer %q: predictorAddress is required (omit the plugin from the profile if you only want feature collection)", name)
	}
	return newPredictionProducer(name, config)
}

// NewPredictionProducer constructs a producer from a resolved config. Tests
// inject PredictorClient to bypass the gRPC stack; production callers go
// through Factory and supply only PredictorAddress.
func NewPredictionProducer(name string, config PredictionProducerConfig) *PredictionProducer {
	producer, err := newPredictionProducer(name, config)
	if err != nil {
		panic(fmt.Sprintf("prediction producer %q: %v", name, err))
	}
	return producer
}

func newPredictionProducer(name string, config PredictionProducerConfig) (*PredictionProducer, error) {
	resolved := resolveConfig(config)
	if resolved.PredictorClient == nil {
		if resolved.PredictorAddress == "" {
			return nil, fmt.Errorf("predictorAddress is required when no PredictorClient override is provided")
		}
		client, err := NewGRPCPredictorClient(GRPCPredictorConfig{
			Address:        resolved.PredictorAddress,
			Timeout:        resolved.Timeout,
			MaxMessageSize: defaultMaxMessageSize,
		})
		if err != nil {
			return nil, err
		}
		resolved.PredictorClient = client
	}
	return &PredictionProducer{
		typedName:    fwkplugin.TypedName{Type: PluginType, Name: name},
		client:       resolved.PredictorClient,
		timeout:      resolved.Timeout,
		maxBatchSize: resolved.MaxBatchSize,
		mode:         resolved.Mode,
	}, nil
}

func (p *PredictionProducer) TypedName() fwkplugin.TypedName { return p.typedName }

// Produces advertises exactly one latency attribute key — active or shadow —
// so that the framework's DAG ordering binds the scorer to the active key
// only. Shadow predictions are never seen by the scorer.
func (p *PredictionProducer) Produces() map[string]any {
	if p.mode == ModeShadow {
		return map[string]any{shadowlatencyattr.Key: shadowlatencyattr.Info{}}
	}
	return map[string]any{latencyattr.LatencyPredictionInfoKey: latencyattr.LatencyPredictionInfo{}}
}

// Consumes declares the producer's sole upstream dependency: feature snapshots
// published by the prediction-feature-extractor plugin. Declaring this in the
// DAG guarantees the extractor publishes before the producer reads.
func (p *PredictionProducer) Consumes() map[string]any {
	return map[string]any{
		predictioninputattr.PredictionInputKey: predictioninputattr.InputSnapshot{},
	}
}

// PrepareRequestData reads feature snapshots from each endpoint, batches them
// for the predictor sidecar, and publishes the returned latency under either
// the active or the shadow attribute key. Returning nil even on transport or
// validation errors keeps routing alive when the predictor is unavailable.
func (p *PredictionProducer) PrepareRequestData(
	ctx context.Context,
	request *fwkscheduling.LLMRequest,
	endpoints []fwkscheduling.Endpoint,
) error {
	logger := log.FromContext(ctx).WithName("PredictionProducer.PrepareRequestData")
	if p == nil || p.client == nil {
		return nil
	}
	inputs, endpointByInputID := collectFeatureInputs(endpoints)
	if len(inputs) == 0 {
		logger.V(logutil.DEBUG).Info("Skipping prediction because no endpoint exposed a feature snapshot")
		return nil
	}
	if strings.TrimSpace(request.TargetModel) == "" {
		logger.V(logutil.DEBUG).Info("Skipping prediction call because target model is empty")
		return nil
	}
	// One total-budget context wraps every split batch. The gRPC client honors
	// this deadline directly (see grpc_client.withTimeout), so the last batch
	// can return DeadlineExceeded if earlier batches consumed the budget.
	// That is acceptable because the producer fails open on any error from
	// predictBatches.
	predictCtx, cancel := context.WithTimeout(nonNilContext(ctx), p.timeout)
	defer cancel()
	outputs, err := p.predictBatches(predictCtx, request.TargetModel, inputs)
	if err != nil {
		logger.V(logutil.DEBUG).Info("Skipping prediction because predictor client failed", "error", err.Error())
		return nil
	}
	p.publishOutputs(outputs, endpointByInputID)
	return nil
}

// collectFeatureInputs reads PredictionInputKey from every endpoint and
// renumbers each snapshot's InputID so it matches its position in the batch.
// Renumbering keeps the producer's correlation map self-consistent regardless
// of what InputID the upstream extractor wrote.
func collectFeatureInputs(endpoints []fwkscheduling.Endpoint) ([]predictiondata.Input, map[int]fwkscheduling.Endpoint) {
	inputs := make([]predictiondata.Input, 0, len(endpoints))
	endpointByInputID := make(map[int]fwkscheduling.Endpoint, len(endpoints))
	for _, endpoint := range endpoints {
		if endpoint == nil {
			continue
		}
		snapshot, ok := readInputSnapshot(endpoint)
		if !ok {
			continue
		}
		input := snapshot.Input
		input.InputID = len(inputs)
		inputs = append(inputs, input)
		endpointByInputID[input.InputID] = endpoint
	}
	return inputs, endpointByInputID
}

func readInputSnapshot(endpoint fwkscheduling.Endpoint) (*predictioninputattr.InputSnapshot, bool) {
	value, ok := endpoint.Get(predictioninputattr.PredictionInputKey)
	if !ok {
		return nil, false
	}
	snapshot, ok := value.(*predictioninputattr.InputSnapshot)
	if !ok || snapshot == nil {
		return nil, false
	}
	return snapshot, true
}

func (p *PredictionProducer) publishOutputs(outputs []predictiondata.Output, endpointByInputID map[int]fwkscheduling.Endpoint) {
	key := p.outputAttributeKey()
	for _, output := range outputs {
		endpoint, ok := endpointByInputID[output.InputID]
		if !ok || !validPredictionOutput(output) {
			continue
		}
		endpoint.Put(key, latencyattr.NewLatencyPredictionInfo(true, true, 0, 0, output.PredictedTTFTMillis, output.PredictedTPOTMillis))
	}
}

func (p *PredictionProducer) outputAttributeKey() string {
	if p.mode == ModeShadow {
		return shadowlatencyattr.Key
	}
	return latencyattr.LatencyPredictionInfoKey
}

func (p *PredictionProducer) predictBatches(ctx context.Context, targetModel string, inputs []predictiondata.Input) ([]predictiondata.Output, error) {
	maxBatchSize := p.maxBatchSize
	if maxBatchSize <= 0 {
		maxBatchSize = defaultMaxBatchSize
	}
	outputs := make([]predictiondata.Output, 0, len(inputs))
	for start := 0; start < len(inputs); start += maxBatchSize {
		end := min(start+maxBatchSize, len(inputs))
		batchOutputs, err := p.client.Predict(ctx, targetModel, inputs[start:end])
		if err != nil {
			return nil, err
		}
		outputs = append(outputs, batchOutputs...)
	}
	return outputs, nil
}

func parseAndValidateParameters(raw json.RawMessage) (PredictionProducerConfig, error) {
	params := pluginParameters{}
	if len(raw) > 0 {
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&params); err != nil {
			return PredictionProducerConfig{}, fmt.Errorf("invalid parameters: %w", err)
		}
	}
	mode, err := parseMode(params.Mode)
	if err != nil {
		return PredictionProducerConfig{}, err
	}
	config := PredictionProducerConfig{
		PredictorAddress: strings.TrimSpace(params.PredictorAddress),
		Mode:             mode,
		Timeout:          defaultTimeout,
		MaxBatchSize:     defaultMaxBatchSize,
	}
	if params.Timeout != nil {
		if params.Timeout.Std() <= 0 {
			return PredictionProducerConfig{}, fmt.Errorf("timeout must be greater than 0")
		}
		config.Timeout = params.Timeout.Std()
	}
	if params.MaxBatchSize < 0 {
		return PredictionProducerConfig{}, fmt.Errorf("maxBatchSize must be greater than or equal to 0")
	}
	if params.MaxBatchSize > 0 {
		config.MaxBatchSize = params.MaxBatchSize
	}
	if config.PredictorAddress != "" && !strings.HasPrefix(config.PredictorAddress, "unix://") {
		return PredictionProducerConfig{}, fmt.Errorf("predictorAddress must use unix://")
	}
	return resolveConfig(config), nil
}

func parseMode(raw string) (Mode, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return defaultMode, nil
	}
	switch Mode(value) {
	case ModeActive, ModeShadow:
		return Mode(value), nil
	default:
		return "", fmt.Errorf("mode must be %q or %q, got %q", ModeActive, ModeShadow, value)
	}
}

func resolveConfig(config PredictionProducerConfig) PredictionProducerConfig {
	resolved := config
	if resolved.Mode == "" {
		resolved.Mode = defaultMode
	}
	if resolved.Timeout <= 0 {
		resolved.Timeout = defaultTimeout
	}
	if resolved.MaxBatchSize <= 0 {
		resolved.MaxBatchSize = defaultMaxBatchSize
	}
	return resolved
}

func validPredictionOutput(output predictiondata.Output) bool {
	return predictiondata.ValidateOutput(output) == nil
}

func nonNilContext(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return ctx
}
