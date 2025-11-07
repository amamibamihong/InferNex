package filter

import (
	"context"
	"encoding/json"

	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/plugins"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/framework"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/types"
)

const (
	ByPDGroupType = "by-pd-group"
)

var _ framework.Filter = &ByPDGroup{}

func ByPDGroupFactory(name string, rawParameters json.RawMessage, handle plugins.Handle) (plugins.Plugin, error) {
	return NewByPDGroup(handle.Context(), name, rawParameters), nil
}

func NewByPDGroup(ctx context.Context, name string, rawParameters json.RawMessage) *ByPDGroup {
	return &ByPDGroup{
		typedName: plugins.TypedName{Type: ByPDGroupType, Name: name},
	}
}

type ByPDGroup struct {
	typedName plugins.TypedName
}

func (b *ByPDGroup) TypedName() plugins.TypedName {
	return b.typedName
}

func (b *ByPDGroup) WithName(name string) *ByPDGroup {
	return &ByPDGroup{typedName: plugins.TypedName{Type: ByPDGroupType, Name: name}}
}

func (b *ByPDGroup) Filter(ctx context.Context, state *types.CycleState, request *types.LLMRequest, pods []types.Pod) []types.Pod {
	return pods
}
