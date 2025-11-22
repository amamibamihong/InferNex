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
	PrefillPods        []types.ScoredPod
	DecodePods         []types.ScoredPod
	LeaderPod          types.ScoredPod // LeaderPod.Score 表示整个PDGroup的得分
	SelectedPrefillPod types.ScoredPod // PD组最佳Prefill
	SelectedDecodePod  types.ScoredPod // PD组最佳Decode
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
		clonedPrefillPods := make([]types.ScoredPod, len(group.PrefillPods))
		for j, pod := range group.PrefillPods {
			clonedPrefillPods[j] = types.ScoredPod{
				Pod:   pod.Pod,
				Score: pod.Score,
			}
		}
		clonedDecodePods := make([]types.ScoredPod, len(group.DecodePods))
		for j, pod := range group.DecodePods {
			clonedDecodePods[j] = types.ScoredPod{
				Pod:   pod.Pod,
				Score: pod.Score,
			}
		}
		cloned[i] = PDGroup{
			ID:          group.ID,
			PrefillPods: clonedPrefillPods,
			DecodePods:  clonedDecodePods,
			LeaderPod: types.ScoredPod{
				Pod:   group.LeaderPod.Pod,
				Score: group.LeaderPod.Score,
			},
			SelectedPrefillPod: types.ScoredPod{
				Pod:   group.SelectedPrefillPod.Pod,
				Score: group.SelectedPrefillPod.Score,
			},
			SelectedDecodePod: types.ScoredPod{
				Pod:   group.SelectedDecodePod.Pod,
				Score: group.SelectedDecodePod.Score,
			},
		}
	}
	return &PDGroupList{Groups: cloned}
}
