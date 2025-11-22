package picker

import (
	"context"
	"encoding/json"
	"errors"
	"hermes-router/pkg/plugins/common"

	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/plugins"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/framework"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/types"
	logutil "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/util/logging"
)

const (
	PickerPDKVCacheAwareType = "picker-pd-kv-cache-aware"
)

type PickerPDKVCacheAware struct {
	typedName plugins.TypedName
}

var _ framework.Picker = &PickerPDKVCacheAware{}

func PickerPDKVCacheAwareFactory(name string, rawParameters json.RawMessage, handle plugins.Handle) (plugins.Plugin, error) {
	return NewPickerPDKVCacheAware(name, handle.Context()), nil
}

func NewPickerPDKVCacheAware(name string, ctx context.Context) *PickerPDKVCacheAware {
	return &PickerPDKVCacheAware{
		typedName: plugins.TypedName{Type: PickerPDKVCacheAwareType, Name: name},
	}
}

func (p *PickerPDKVCacheAware) TypedName() plugins.TypedName {
	return p.typedName
}

func (p *PickerPDKVCacheAware) WithName(name string) *PickerPDKVCacheAware {
	p.typedName.Name = name
	return p
}

// Pick 从podGroupList中选择最佳得分的PodGroup作为路由目标，并将该pdGroup中的leader、prefill、decode pod依次写入ProfileRunResult
func (p *PickerPDKVCacheAware) Pick(ctx context.Context, cycleState *types.CycleState, scoredPods []*types.ScoredPod) *types.ProfileRunResult {
	logger := log.FromContext(ctx)
	logger.V(logutil.DEBUG).Info("Pick: starting")

	pdGroupList, err := types.ReadCycleStateKey[*common.PDGroupList](cycleState, common.PDGroupsCycleStateKey)
	if err != nil {
		log.FromContext(ctx).Error(err, "failed to read pd group list from state")
		return nil
	}
	logger.V(logutil.DEBUG).Info("Pick: Read pd group list from state successfully")

	if len(pdGroupList.Groups) == 0 {
		log.FromContext(ctx).Error(errors.New("pd group list is empty"), "pd group list", pdGroupList)
		return nil
	}

	bestPDGroup := pdGroupList.Groups[0]
	for _, pdGroup := range pdGroupList.Groups {
		if pdGroup.LeaderPod.Score < bestPDGroup.LeaderPod.Score {
			bestPDGroup = pdGroup
		}
	}

	logger.V(logutil.DEBUG).Info("Pick: Select best pd group successfully")

	return &types.ProfileRunResult{
		TargetPods: []types.Pod{
			bestPDGroup.LeaderPod.Pod,
			bestPDGroup.SelectedPrefillPod.Pod,
			bestPDGroup.SelectedDecodePod.Pod},
	}
}
