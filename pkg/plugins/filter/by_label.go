package filter

import (
	"context"
	"encoding/json"

	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/plugins"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/framework"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/types"
)

const (
	ByLabelType = "by-label"
)

var _ framework.Filter = &ByLabel{}

func ByLabelFactory(name string, rawParameters json.RawMessage, handle plugins.Handle) (plugins.Plugin, error) {
	return NewByLabel(handle.Context(), name, rawParameters), nil
}

func NewByLabel(ctx context.Context, name string, rawParameters json.RawMessage) *ByLabel {
	return &ByLabel{
		typedName: plugins.TypedName{Type: ByLabelType, Name: name},
	}
}

type ByLabel struct {
	typedName plugins.TypedName
}

func (b *ByLabel) TypedName() plugins.TypedName {
	return b.typedName
}

func (b *ByLabel) WithName(name string) *ByLabel {
	return &ByLabel{typedName: plugins.TypedName{Type: ByLabelType, Name: name}}
}

func (b *ByLabel) Filter(ctx context.Context, state *types.CycleState, request *types.LLMRequest, pods []types.Pod) []types.Pod {
	return pods
}
