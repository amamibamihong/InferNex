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

package prediction

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	metav1types "k8s.io/apimachinery/pkg/types"
	fwkdl "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/datalayer"
	fwkscheduling "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/scheduling"
	latencyattr "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/plugins/datalayer/attribute/latency"

	predictioninputattr "hermes-router/pkg/epp/framework/plugins/datalayer/attribute/predictioninput"
	shadowlatencyattr "hermes-router/pkg/epp/framework/plugins/datalayer/attribute/shadowlatency"
	"hermes-router/pkg/epp/internal/predictiondata"
)

func TestPrepareRequestDataPublishesActivePredictions(t *testing.T) {
	client := &mockPredictorClient{
		outputs: []PredictOutput{
			{InputID: 0, ServerIP: "10.0.50.2", PredictedTTFTMillis: 12, PredictedTPOTMillis: 0.8},
			{InputID: 1, ServerIP: "10.0.50.3", PredictedTTFTMillis: 20, PredictedTPOTMillis: 1.2},
		},
	}
	producer := newProducer(t, PredictionProducerConfig{Mode: ModeActive, PredictorClient: client})
	prefill := newTestEndpointWithInput("prefill-a", "10.0.50.2", predictiondata.Input{PodType: predictiondata.PodTypePrefill, InputTokenLength: 5, ServerIP: "10.0.50.2"})
	decode := newTestEndpointWithInput("decode-a", "10.0.50.3", predictiondata.Input{PodType: predictiondata.PodTypeDecode, InputTokenLength: 5, ServerIP: "10.0.50.3"})

	if err := producer.PrepareRequestData(context.Background(), targetedRequest("test-model"), []fwkscheduling.Endpoint{prefill, decode}); err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if client.calls != 1 {
		t.Fatalf("expected one predict call, got %d", client.calls)
	}
	assertActivePrediction(t, prefill, 12, 0.8)
	assertActivePrediction(t, decode, 20, 1.2)
	assertShadowAbsent(t, prefill)
	assertShadowAbsent(t, decode)
}

func TestPrepareRequestDataPublishesShadowPredictionsWhenModeIsShadow(t *testing.T) {
	client := &mockPredictorClient{
		outputs: []PredictOutput{{InputID: 0, ServerIP: "10.0.51.1", PredictedTTFTMillis: 22, PredictedTPOTMillis: 1.4}},
	}
	producer := newProducer(t, PredictionProducerConfig{Mode: ModeShadow, PredictorClient: client})
	endpoint := newTestEndpointWithInput("shadow-a", "10.0.51.1", predictiondata.Input{ServerIP: "10.0.51.1"})

	if err := producer.PrepareRequestData(context.Background(), targetedRequest("test-model"), []fwkscheduling.Endpoint{endpoint}); err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	assertShadowPrediction(t, endpoint, 22, 1.4)
	if _, ok := endpoint.Get(latencyattr.LatencyPredictionInfoKey); ok {
		t.Fatal("shadow mode must not write the active latency attribute key; the scorer would pick it up")
	}
}

func TestPrepareRequestDataSkipsEndpointsWithoutInputSnapshot(t *testing.T) {
	client := &mockPredictorClient{
		outputs: []PredictOutput{{InputID: 0, ServerIP: "10.0.52.2", PredictedTTFTMillis: 10, PredictedTPOTMillis: 1}},
	}
	producer := newProducer(t, PredictionProducerConfig{PredictorClient: client})
	withInput := newTestEndpointWithInput("with-input", "10.0.52.2", predictiondata.Input{ServerIP: "10.0.52.2"})
	withoutInput := newTestEndpoint("no-input", "10.0.52.3")

	if err := producer.PrepareRequestData(context.Background(), targetedRequest("test-model"), []fwkscheduling.Endpoint{withoutInput, withInput}); err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if got, want := len(client.inputs), 1; got != want {
		t.Fatalf("expected %d input forwarded to client, got %d", want, got)
	}
	if client.inputs[0].ServerIP != "10.0.52.2" {
		t.Fatalf("expected only the endpoint with a snapshot to be predicted, got %q", client.inputs[0].ServerIP)
	}
}

func TestPrepareRequestDataReassignsInputIDsSoBatchPositionsMatch(t *testing.T) {
	client := &mockPredictorClient{
		outputs: []PredictOutput{
			{InputID: 0, PredictedTTFTMillis: 10, PredictedTPOTMillis: 1},
			{InputID: 1, PredictedTTFTMillis: 20, PredictedTPOTMillis: 2},
		},
	}
	producer := newProducer(t, PredictionProducerConfig{PredictorClient: client})
	// Both extractor-written InputIDs are 42 to verify the producer renumbers
	// rather than trusting an upstream value that may collide across endpoints.
	first := newTestEndpointWithInput("a", "10.0.53.1", predictiondata.Input{InputID: 42, ServerIP: "10.0.53.1"})
	second := newTestEndpointWithInput("b", "10.0.53.2", predictiondata.Input{InputID: 42, ServerIP: "10.0.53.2"})

	if err := producer.PrepareRequestData(context.Background(), targetedRequest("test-model"), []fwkscheduling.Endpoint{first, second}); err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if got := client.inputs[0].InputID; got != 0 {
		t.Fatalf("expected first input renumbered to 0, got %d", got)
	}
	if got := client.inputs[1].InputID; got != 1 {
		t.Fatalf("expected second input renumbered to 1, got %d", got)
	}
	assertActivePrediction(t, first, 10, 1)
	assertActivePrediction(t, second, 20, 2)
}

func TestPrepareRequestDataFailsOpenOnPredictError(t *testing.T) {
	client := &mockPredictorClient{err: errors.New("sidecar exploded")}
	producer := newProducer(t, PredictionProducerConfig{PredictorClient: client})
	endpoint := newTestEndpointWithInput("err", "10.0.54.1", predictiondata.Input{ServerIP: "10.0.54.1"})

	if err := producer.PrepareRequestData(context.Background(), targetedRequest("test-model"), []fwkscheduling.Endpoint{endpoint}); err != nil {
		t.Fatalf("expected fail-open behavior (nil error) when predictor fails, got %v", err)
	}
	if _, ok := endpoint.Get(latencyattr.LatencyPredictionInfoKey); ok {
		t.Fatal("expected no latency attribute when predictor failed")
	}
}

func TestPrepareRequestDataSkipsOutputsForUnknownInputIDs(t *testing.T) {
	client := &mockPredictorClient{
		outputs: []PredictOutput{
			{InputID: 0, ServerIP: "10.0.55.1", PredictedTTFTMillis: 5, PredictedTPOTMillis: 0.5},
			{InputID: 99, ServerIP: "ghost", PredictedTTFTMillis: 999, PredictedTPOTMillis: 999},
		},
	}
	producer := newProducer(t, PredictionProducerConfig{PredictorClient: client})
	endpoint := newTestEndpointWithInput("only-real", "10.0.55.1", predictiondata.Input{ServerIP: "10.0.55.1"})

	if err := producer.PrepareRequestData(context.Background(), targetedRequest("test-model"), []fwkscheduling.Endpoint{endpoint}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertActivePrediction(t, endpoint, 5, 0.5)
}

func TestPrepareRequestDataSkipsInvalidPredictionOutputs(t *testing.T) {
	client := &mockPredictorClient{
		outputs: []PredictOutput{
			{InputID: 0, ServerIP: "10.0.56.1", PredictedTTFTMillis: math.NaN(), PredictedTPOTMillis: 1},
			{InputID: 1, ServerIP: "10.0.56.2", PredictedTTFTMillis: -1, PredictedTPOTMillis: 1},
			{InputID: 2, ServerIP: "10.0.56.3", PredictedTTFTMillis: 10, PredictedTPOTMillis: 1},
		},
	}
	producer := newProducer(t, PredictionProducerConfig{PredictorClient: client})
	bad1 := newTestEndpointWithInput("bad1", "10.0.56.1", predictiondata.Input{ServerIP: "10.0.56.1"})
	bad2 := newTestEndpointWithInput("bad2", "10.0.56.2", predictiondata.Input{ServerIP: "10.0.56.2"})
	good := newTestEndpointWithInput("good", "10.0.56.3", predictiondata.Input{ServerIP: "10.0.56.3"})

	if err := producer.PrepareRequestData(context.Background(), targetedRequest("test-model"), []fwkscheduling.Endpoint{bad1, bad2, good}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := bad1.Get(latencyattr.LatencyPredictionInfoKey); ok {
		t.Fatal("NaN output should be rejected by validation")
	}
	if _, ok := bad2.Get(latencyattr.LatencyPredictionInfoKey); ok {
		t.Fatal("negative output should be rejected by validation")
	}
	assertActivePrediction(t, good, 10, 1)
}

func TestPrepareRequestDataSkipsPredictWhenTargetModelMissing(t *testing.T) {
	client := &mockPredictorClient{outputs: []PredictOutput{{InputID: 0}}}
	producer := newProducer(t, PredictionProducerConfig{PredictorClient: client})
	endpoint := newTestEndpointWithInput("any", "10.0.57.1", predictiondata.Input{ServerIP: "10.0.57.1"})

	if err := producer.PrepareRequestData(context.Background(), targetedRequest(""), []fwkscheduling.Endpoint{endpoint}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if client.calls != 0 {
		t.Fatalf("expected zero predict calls when target model is empty, got %d", client.calls)
	}
}

func TestPrepareRequestDataSplitsLargeInputListIntoBatches(t *testing.T) {
	client := &mockPredictorClient{}
	for i := 0; i < 5; i++ {
		client.outputs = append(client.outputs, PredictOutput{InputID: i, PredictedTTFTMillis: float64(i + 1), PredictedTPOTMillis: 1})
	}
	producer := newProducer(t, PredictionProducerConfig{MaxBatchSize: 2, PredictorClient: client})
	endpoints := make([]fwkscheduling.Endpoint, 0, 5)
	for i := 0; i < 5; i++ {
		endpoints = append(endpoints, newTestEndpointWithInput("ep", "10.0.58.1", predictiondata.Input{ServerIP: "10.0.58.1"}))
	}

	if err := producer.PrepareRequestData(context.Background(), targetedRequest("test-model"), endpoints); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Batches: [0,1], [2,3], [4] — three batches total.
	if got := len(client.batches); got != 3 {
		t.Fatalf("expected 3 batches for 5 inputs at maxBatchSize=2, got %d", got)
	}
	for index, batch := range client.batches {
		expectedLen := 2
		if index == 2 {
			expectedLen = 1
		}
		if len(batch) != expectedLen {
			t.Fatalf("batch %d expected size %d, got %d", index, expectedLen, len(batch))
		}
	}
}

func TestPrepareRequestDataSkipsWhenNoEndpointsProvided(t *testing.T) {
	client := &mockPredictorClient{}
	producer := newProducer(t, PredictionProducerConfig{PredictorClient: client})

	if err := producer.PrepareRequestData(context.Background(), targetedRequest("test-model"), nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if client.calls != 0 {
		t.Fatalf("expected zero predict calls when endpoint list is empty, got %d", client.calls)
	}
}

func TestPrepareRequestDataSkipsWhenNoEndpointCarriesInputAttribute(t *testing.T) {
	client := &mockPredictorClient{}
	producer := newProducer(t, PredictionProducerConfig{PredictorClient: client})
	endpoint := newTestEndpoint("no-input", "10.0.59.1")

	if err := producer.PrepareRequestData(context.Background(), targetedRequest("test-model"), []fwkscheduling.Endpoint{endpoint}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if client.calls != 0 {
		t.Fatalf("expected zero predict calls when no input snapshots are present, got %d", client.calls)
	}
}

func TestFactoryRequiresPredictorAddress(t *testing.T) {
	_, err := Factory("producer", json.RawMessage(`{}`), nil)
	if err == nil {
		t.Fatal("expected Factory to reject empty predictorAddress")
	}
	if !strings.Contains(err.Error(), "predictorAddress is required") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestFactoryParsesShadowMode(t *testing.T) {
	raw := json.RawMessage(`{"predictorAddress":"unix:///tmp/predict.sock","mode":"shadow"}`)
	plugin, err := Factory("producer", raw, nil)
	if err != nil {
		t.Fatalf("unexpected factory error: %v", err)
	}
	producer, ok := plugin.(*PredictionProducer)
	if !ok {
		t.Fatalf("expected *PredictionProducer, got %T", plugin)
	}
	if producer.mode != ModeShadow {
		t.Fatalf("expected shadow mode, got %q", producer.mode)
	}
	if _, ok := producer.Produces()[shadowlatencyattr.Key]; !ok {
		t.Fatalf("expected Produces to include shadow key in shadow mode")
	}
	if _, ok := producer.Produces()[latencyattr.LatencyPredictionInfoKey]; ok {
		t.Fatalf("expected shadow mode Produces to omit active key so scorer dependency stays off")
	}
}

func TestFactoryDefaultsModeToActive(t *testing.T) {
	raw := json.RawMessage(`{"predictorAddress":"unix:///tmp/predict.sock"}`)
	plugin, err := Factory("producer", raw, nil)
	if err != nil {
		t.Fatalf("unexpected factory error: %v", err)
	}
	producer, ok := plugin.(*PredictionProducer)
	if !ok {
		t.Fatalf("expected *PredictionProducer, got %T", plugin)
	}
	if producer.mode != ModeActive {
		t.Fatalf("expected active mode default, got %q", producer.mode)
	}
}

func TestFactoryRejectsUnknownMode(t *testing.T) {
	raw := json.RawMessage(`{"predictorAddress":"unix:///tmp/predict.sock","mode":"observe"}`)
	if _, err := Factory("producer", raw, nil); err == nil {
		t.Fatal("expected Factory to reject unknown mode value")
	}
}

func TestFactoryRejectsNonUnixAddress(t *testing.T) {
	raw := json.RawMessage(`{"predictorAddress":"tcp://localhost:9000"}`)
	if _, err := Factory("producer", raw, nil); err == nil {
		t.Fatal("expected Factory to reject non-unix predictor addresses")
	}
}

func TestFactoryRejectsInvalidTimeout(t *testing.T) {
	raw := json.RawMessage(`{"predictorAddress":"unix:///tmp/p.sock","timeout":"0s"}`)
	if _, err := Factory("producer", raw, nil); err == nil {
		t.Fatal("expected Factory to reject zero timeout")
	}
}

func TestFactoryRejectsNegativeMaxBatchSize(t *testing.T) {
	raw := json.RawMessage(`{"predictorAddress":"unix:///tmp/p.sock","maxBatchSize":-1}`)
	if _, err := Factory("producer", raw, nil); err == nil {
		t.Fatal("expected Factory to reject negative maxBatchSize")
	}
}

func TestFactoryRejectsUnknownJSONFields(t *testing.T) {
	raw := json.RawMessage(`{"predictorAddress":"unix:///tmp/p.sock","unknownField":"oops"}`)
	if _, err := Factory("producer", raw, nil); err == nil {
		t.Fatal("expected Factory to reject unknown JSON fields")
	}
}

func TestProducesAndConsumesDeclarations(t *testing.T) {
	producer := newProducer(t, PredictionProducerConfig{Mode: ModeActive, PredictorClient: &mockPredictorClient{}})

	consumes := producer.Consumes()
	if _, ok := consumes[predictioninputattr.PredictionInputKey]; !ok {
		t.Fatalf("expected Consumes to require %q so DAG ordering binds to the feature extractor", predictioninputattr.PredictionInputKey)
	}
	if got := len(consumes); got != 1 {
		t.Fatalf("expected exactly one consumed key after the producer was slimmed down, got %d", got)
	}

	produces := producer.Produces()
	if _, ok := produces[latencyattr.LatencyPredictionInfoKey]; !ok {
		t.Fatalf("active mode must Produce the active latency key")
	}
	if _, ok := produces[predictioninputattr.PredictionInputKey]; ok {
		t.Fatalf("producer must not Produce the input key anymore — that is the extractor's contract")
	}
}

func TestPrepareRequestDataIsSafeOnNilReceiverOrNilClient(t *testing.T) {
	var nilProducer *PredictionProducer
	if err := nilProducer.PrepareRequestData(context.Background(), targetedRequest("test-model"), nil); err != nil {
		t.Fatalf("nil receiver guard should fail open, got %v", err)
	}
	clientlessProducer := &PredictionProducer{}
	if err := clientlessProducer.PrepareRequestData(context.Background(), targetedRequest("test-model"), nil); err != nil {
		t.Fatalf("nil client guard should fail open, got %v", err)
	}
}

type mockPredictorClient struct {
	outputs []PredictOutput
	err     error
	inputs  []PredictInput
	batches [][]PredictInput
	models  []string
	calls   int
}

func (m *mockPredictorClient) Predict(_ context.Context, targetModel string, inputs []PredictInput) ([]PredictOutput, error) {
	m.calls++
	m.models = append(m.models, targetModel)
	batch := append([]PredictInput(nil), inputs...)
	m.batches = append(m.batches, batch)
	m.inputs = append(m.inputs, inputs...)
	if m.err != nil {
		return nil, m.err
	}
	return append([]PredictOutput(nil), m.outputs...), nil
}

func newProducer(t *testing.T, config PredictionProducerConfig) *PredictionProducer {
	t.Helper()
	if config.Timeout == 0 {
		config.Timeout = 3 * time.Second
	}
	return NewPredictionProducer("producer", config)
}

func targetedRequest(targetModel string) *fwkscheduling.LLMRequest {
	return &fwkscheduling.LLMRequest{TargetModel: targetModel}
}

func newTestEndpoint(name, address string) fwkscheduling.Endpoint {
	return fwkscheduling.NewEndpoint(
		&fwkdl.EndpointMetadata{
			NamespacedName: metav1types.NamespacedName{Namespace: "default", Name: name},
			PodName:        name,
			Address:        address,
			Port:           "8000",
		},
		fwkdl.NewMetrics(),
		fwkdl.NewAttributes(),
	)
}

func newTestEndpointWithInput(name, address string, input predictiondata.Input) fwkscheduling.Endpoint {
	endpoint := newTestEndpoint(name, address)
	endpoint.Put(predictioninputattr.PredictionInputKey, &predictioninputattr.InputSnapshot{Input: input})
	return endpoint
}

func assertActivePrediction(t *testing.T, endpoint fwkscheduling.Endpoint, wantTTFT, wantTPOT float64) {
	t.Helper()
	assertLatencyAttribute(t, endpoint, latencyattr.LatencyPredictionInfoKey, wantTTFT, wantTPOT)
}

func assertShadowPrediction(t *testing.T, endpoint fwkscheduling.Endpoint, wantTTFT, wantTPOT float64) {
	t.Helper()
	assertLatencyAttribute(t, endpoint, shadowlatencyattr.Key, wantTTFT, wantTPOT)
}

func assertShadowAbsent(t *testing.T, endpoint fwkscheduling.Endpoint) {
	t.Helper()
	if _, ok := endpoint.Get(shadowlatencyattr.Key); ok {
		t.Fatalf("expected no shadow attribute in active mode")
	}
}

func assertLatencyAttribute(t *testing.T, endpoint fwkscheduling.Endpoint, key string, wantTTFT, wantTPOT float64) {
	t.Helper()
	value, ok := endpoint.Get(key)
	if !ok {
		t.Fatalf("expected attribute %q to be written", key)
	}
	info, ok := value.(*latencyattr.LatencyPredictionInfo)
	if !ok || info == nil {
		t.Fatalf("expected *LatencyPredictionInfo at key %q, got %T", key, value)
	}
	if !info.TTFTValid() || !info.TPOTValid() {
		t.Fatalf("expected valid TTFT/TPOT flags at key %q, got %+v", key, info)
	}
	if info.TTFT() != wantTTFT || info.TPOT() != wantTPOT {
		t.Fatalf("unexpected prediction at key %q: ttft=%v tpot=%v (want %v / %v)", key, info.TTFT(), info.TPOT(), wantTTFT, wantTPOT)
	}
}
