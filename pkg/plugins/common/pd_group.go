package common

import (
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/plugins"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/types"
)

const (
	// PDGroupsCycleStateKey 是pd组状态在CycleState中的键
	PDGroupsCycleStateKey plugins.StateKey = "filter-by-pd-label/pd-groups"
)

// PDGroup 表示一个PD（Prefill-Decode）架构的Pod组
type PDGroup struct {
	ID                 string
	PrefillPods        []types.Pod
	DecodePods         []types.Pod
	LeaderPod          types.Pod
	Score              float64   // PD组的整体得分
	SelectedPrefillPod types.Pod // PD组最佳Prefill
	SelectedDecodePod  types.Pod // PD组最佳Decode
}

// PDGroupList 表示多个PD组的列表
type PDGroupList struct {
	Groups []PDGroup
}

// Clone 实现 plugins.StateData 接口，创建 PDGroupList 的深拷贝
func (p *PDGroupList) Clone() plugins.StateData {
	if p == nil {
		return &PDGroupList{}
	}

	cloned := make([]PDGroup, len(p.Groups))
	for i, group := range p.Groups {
		cloned[i] = PDGroup{
			ID:                 group.ID,
			PrefillPods:        append([]types.Pod(nil), group.PrefillPods...),
			DecodePods:         append([]types.Pod(nil), group.DecodePods...),
			LeaderPod:          group.LeaderPod,
			Score:              group.Score,
			SelectedPrefillPod: group.SelectedPrefillPod,
			SelectedDecodePod:  group.SelectedDecodePod,
		}
	}
	return &PDGroupList{Groups: cloned}
}
