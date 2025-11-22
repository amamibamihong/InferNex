package filter

import (
	"context"
	"encoding/json"
	"sort"

	"hermes-router/pkg/plugins/common"

	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/plugins"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/framework"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/types"
	logutil "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/util/logging"
)

const (
	// FilterByPDLabelType 是filter-by-pd-label插件的类型名称
	FilterByPDLabelType = "filter-by-pd-label"
)

// FilterByPDLabelParameters 是插件的参数，需要用户在配置文件指定
type FilterByPDLabelParameters struct {
	PDLabelName string `json:"pdLabelName"`
	// PDGroupLabelName 是pod所属pd组的名称
	PDGroupLabelName string `json:"pdGroupLabelName"`
	PrefillValue     string `json:"prefillValue"`
	DecodeValue      string `json:"decodeValue"`
	LeaderValue      string `json:"leaderValue"`
}

var _ framework.Filter = &FilterByPDLabel{}

// FilterByPDLabel 是插件的结构体
type FilterByPDLabel struct {
	typedName      plugins.TypedName
	roleLabelName  string
	groupLabelName string
	prefillValue   string
	decodeValue    string
	leaderValue    string
}

// FilterByPDLabelFactory 是插件的工厂函数，用于创建插件实例
func FilterByPDLabelFactory(name string, rawParameters json.RawMessage, handle plugins.Handle) (plugins.Plugin, error) {
	return NewFilterByPDLabel(handle.Context(), name, rawParameters), nil
}

// NewFilterByPDLabel 是插件的构造函数，用于创建插件实例
func NewFilterByPDLabel(ctx context.Context, name string, rawParameters json.RawMessage) *FilterByPDLabel {
	params := FilterByPDLabelParameters{}
	_ = json.Unmarshal(rawParameters, &params)

	return &FilterByPDLabel{
		typedName:      plugins.TypedName{Type: FilterByPDLabelType, Name: name},
		roleLabelName:  params.PDLabelName,
		groupLabelName: params.PDGroupLabelName,
		prefillValue:   params.PrefillValue,
		decodeValue:    params.DecodeValue,
		leaderValue:    params.LeaderValue,
	}
}

// TypedName GIE Filter规定接口，返回插件的类型名称
func (f *FilterByPDLabel) TypedName() plugins.TypedName {
	return f.typedName
}

// WithName GIE Filter规定接口，设置插件的名称
func (f *FilterByPDLabel) WithName(name string) *FilterByPDLabel {
	return &FilterByPDLabel{
		typedName:      plugins.TypedName{Type: FilterByPDLabelType, Name: name},
		roleLabelName:  f.roleLabelName,
		groupLabelName: f.groupLabelName,
		prefillValue:   f.prefillValue,
		decodeValue:    f.decodeValue,
		leaderValue:    f.leaderValue,
	}
}

// Filter GIE Filter规定接口，将pods根据pd组标签进行分组并保存在state中
func (f *FilterByPDLabel) Filter(ctx context.Context, state *types.CycleState, request *types.LLMRequest, pods []types.Pod) []types.Pod {
	logger := log.FromContext(ctx)

	logger.V(logutil.DEBUG).Info("Filter starting")

	if state == nil || len(pods) == 0 {
		return pods
	}

	if f.roleLabelName == "" || f.groupLabelName == "" {
		logger.V(logutil.DEFAULT).Info("pd label filter missing configuration, skip grouping",
			"roleLabelName", f.roleLabelName, "groupLabelName", f.groupLabelName)
		return pods
	}

	// groupMap 是存放pd组信息的map，key为pd组名称，value为pd组结构体PDGroup
	groupMap := make(map[string]*common.PDGroup)

	// 遍历pods，将pods根据pd组标签进行分组
	for _, pod := range pods {
		backendPod := pod.GetPod()
		if backendPod == nil {
			logger.V(logutil.DEFAULT).Info("pod missing backend metadata, skip")
			continue
		}

		roleValue, roleExists := backendPod.Labels[f.roleLabelName]
		groupID, groupExists := backendPod.Labels[f.groupLabelName]

		if !roleExists || !groupExists || groupID == "" {
			logger.V(logutil.DEFAULT).Info("pod missing pd grouping labels, skip",
				"pod", backendPod.PodName, "roleExists", roleExists, "groupExists", groupExists)
			continue
		}

		group := groupMap[groupID]
		if group == nil {
			group = &common.PDGroup{}
			groupMap[groupID] = group
		}

		switch roleValue {
		case f.prefillValue:
			group.PrefillPods = append(group.PrefillPods, types.ScoredPod{
				Pod:   pod,
				Score: 0.0,
			})
		case f.decodeValue:
			group.DecodePods = append(group.DecodePods, types.ScoredPod{
				Pod:   pod,
				Score: 0.0,
			})
		case f.leaderValue:
			group.LeaderPod = types.ScoredPod{
				Pod:   pod,
				Score: 0.0,
			}
		default:
			logger.V(logutil.DEFAULT).Info("pod role does not match any pd role value, skip",
				"pod", backendPod.PodName, "roleValue", roleValue)
		}
	}

	// 如果pd组数量为0，则删除state中的pd组状态
	if len(groupMap) == 0 {
		state.Delete(common.PDGroupsCycleStateKey)
		return pods
	}

	// 将pd组名称按字母顺序排序，避免后续读取state时顺序因map无序导致顺序不一致
	groupIDs := make([]string, 0, len(groupMap))
	for id := range groupMap {
		groupIDs = append(groupIDs, id)
	}
	sort.Strings(groupIDs)

	groups := make([]common.PDGroup, 0, len(groupMap))
	for _, id := range groupIDs {
		g := groupMap[id]
		groups = append(groups, common.PDGroup{
			ID:          id,
			PrefillPods: append([]types.ScoredPod(nil), g.PrefillPods...),
			DecodePods:  append([]types.ScoredPod(nil), g.DecodePods...),
			LeaderPod:   g.LeaderPod,
		})
	}

	state.Write(common.PDGroupsCycleStateKey, &common.PDGroupList{Groups: groups})

	logger.V(logutil.DEBUG).Info("Filter finished", "groupCount", len(groups))

	return pods
}
