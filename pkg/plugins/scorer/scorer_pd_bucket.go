package scorer

import (
	"context"
	"encoding/json"
	"fmt"
	"hermes-router/pkg/common"
	"hermes-router/pkg/plugins/filter"
	"hermes-router/pkg/plugins/prerequest"
	"math"
	"sync"

	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/backend"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/plugins"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/requestcontrol"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/framework"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/types"
	logutil "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/util/logging"
)

const (
	PDBucketType = "pd-bucket"
)

type scorerPDBucketParameters struct {
	Alpha                float64 `json:"alpha"`
	Beta                 float64 `json:"beta"`
	DecayFactor          float64 `json:"decayFactor"`
	BucketSeperateLength float64 `json:"bucketSeperateLength"`
}

// compile-time type assertion
var _ framework.Scorer = &PDBucket{}
var _ framework.Picker = &PDBucket{}
var _ requestcontrol.PreRequest = &PDBucket{}
var _ requestcontrol.ResponseComplete = &PDBucket{}

// ScorerPDBucketFactory defines the factory function for the ScorerPDBucket
func ScorerPDBucketFactory(name string, rawParameters json.RawMessage, handle plugins.Handle) (plugins.Plugin, error) {
	parameters := scorerPDBucketParameters{}
	if rawParameters != nil {
		if err := json.Unmarshal(rawParameters, &parameters); err != nil {
			return nil, fmt.Errorf("failed to parse the parameters of the '%s' scorer - %w", PDBucketType, err)
		}
	}

	return NewPDBucket(handle.Context(), &parameters).WithName(name), nil
}

func (pdb *PDBucket) TypedName() plugins.TypedName {
	return pdb.typedName
}

func (pdb *PDBucket) WithName(name string) *PDBucket {
	pdb.typedName.Name = name
	return pdb
}

// NewLoadAware creates a new load based scorer
func NewPDBucket(ctx context.Context, params *scorerPDBucketParameters) *PDBucket {
	logger := log.FromContext(ctx)

	if params == nil {
		logger.Error(fmt.Errorf("parameters are nil"), "failed to create PDBucket")
		return nil
	}

	if params.Alpha <= 0 || params.Alpha > 1 {
		logger.Error(fmt.Errorf("alpha must be between 0 and 1"), "failed to create PDBucket")
		return nil
	}

	if params.Beta <= 0 || params.Beta > 1 {
		logger.Error(fmt.Errorf("beta must be between 0 and 1"), "failed to create PDBucket")
		return nil
	}

	if params.DecayFactor <= 0 || params.DecayFactor > 1 {
		logger.Error(fmt.Errorf("decayFactor must be between 0 and 1"), "failed to create PDBucket")
		return nil
	}

	if params.BucketSeperateLength <= 0 {
		logger.Error(fmt.Errorf("bucketSeperateLength must be positive"), "failed to create PDBucket")
		return nil
	}

	return &PDBucket{
		typedName:            plugins.TypedName{Type: PDBucketType},
		alpha:                params.Alpha,
		beta:                 params.Beta,
		decayFactor:          params.DecayFactor,
		bucketSeperateLength: params.BucketSeperateLength,
		activeTokens:         make(map[string]float64),
		prefillTPSize:        make(map[string]int),
		inflight:             make(map[string]*requestRoute),
		mutex:                sync.Mutex{},
	}
}

// PDBucket scorer that is based on request length, active tokens and prefill tensor parallel size
type PDBucket struct {
	typedName            plugins.TypedName
	alpha                float64
	beta                 float64
	decayFactor          float64
	bucketSeperateLength float64

	// store the active tokens for each Prefill Pod and Decode Pod
	activeTokens map[string]float64

	// store the Tensor Parallel size for each Prefill Pod and Decode Pod
	prefillTPSize map[string]int

	// in-flight routing records: requestID -> routed pods and token deltas
	inflight map[string]*requestRoute

	mutex sync.Mutex
}

// requestRoute records the triplet routing and token increments for a request
type requestRoute struct {
	leaderPodName      string
	prefillPodName     string
	decodePodName      string
	prefillTokensAdded float64
	decodeTokensAdded  float64
}

func (pdb *PDBucket) PreRequest(ctx context.Context, request *types.LLMRequest, schedulingResult *types.SchedulingResult) {
	logger := log.FromContext(ctx).V(logutil.DEFAULT)

	route := prerequest.ExtractPrimaryPDRoute(ctx, schedulingResult)
	if route == nil {
		return
	}

	requestLength, err := common.RequestLengthOf(request)
	if err != nil {
		logger.Error(err, "failed to get request length")
		return
	}

	// update the active tokens for the prefill and decode pods, and record inflight mapping
	pdb.mutex.Lock()
	defer pdb.mutex.Unlock()
	lengthScore := float64(requestLength) / 4.0
	prefillScore := lengthScore*0.0345 + 120.0745
	pdb.activeTokens[route.Prefill.PodName] += prefillScore
	pdb.activeTokens[route.Decode.PodName] += float64(requestLength)
	leaderName := ""
	if route.Leader != nil {
		leaderName = route.Leader.PodName
	}
	pdb.inflight[request.RequestId] = &requestRoute{
		leaderPodName:      leaderName,
		prefillPodName:     route.Prefill.PodName,
		decodePodName:      route.Decode.PodName,
		prefillTokensAdded: prefillScore,
		decodeTokensAdded:  float64(requestLength),
	}

	prerequest.InjectPDHeadersFromRoute(ctx, request, route)
	logger.Info("injected PD prefill/decode headers", "prefill", route.Prefill, "decode", route.Decode)
}

func (pdb *PDBucket) ResponseComplete(ctx context.Context, request *types.LLMRequest, response *requestcontrol.Response, targetPod *backend.Pod) {
	logger := log.FromContext(ctx).V(logutil.DEBUG).WithName("PDBucket.ResponseComplete")
	if request == nil {
		return
	}
	reqID := request.RequestId
	if reqID == "" {
		logger.Info("no request id on ResponseComplete")
		return
	}

	// look up inflight record and release tokens
	pdb.mutex.Lock()
	defer pdb.mutex.Unlock()
	route, ok := pdb.inflight[reqID]
	if !ok {
		logger.Info("inflight route not found on completion", "requestID", reqID)
		return
	}
	if route.prefillPodName != "" {
		pdb.activeTokens[route.prefillPodName] -= route.prefillTokensAdded
		if pdb.activeTokens[route.prefillPodName] < 0 {
			pdb.activeTokens[route.prefillPodName] = 0
		}
	}
	if route.decodePodName != "" {
		pdb.activeTokens[route.decodePodName] -= route.decodeTokensAdded
		if pdb.activeTokens[route.decodePodName] < 0 {
			pdb.activeTokens[route.decodePodName] = 0
		}
	}
	delete(pdb.inflight, reqID)
}

func (pdb *PDBucket) scorePDGroupList(pdGroupList filter.PDGroupList, requestLength int) *filter.PDGroupList {
	pdb.mutex.Lock()
	defer pdb.mutex.Unlock()

	totalScore := 0.0
	// calculate every pd group's score
	// the score is the sum of the active tokens of the prefill pods and the decode pods divided by the number of decode pods
	for i := range pdGroupList.Groups {
		activeTokens := 0.0
		for _, pod := range pdGroupList.Groups[i].PrefillPods {
			activeTokens += pdb.activeTokens[pod.GetPod().PodName]
		}
		for _, pod := range pdGroupList.Groups[i].DecodePods {
			activeTokens += pdb.activeTokens[pod.GetPod().PodName]
		}

		numDecodePods := len(pdGroupList.Groups[i].DecodePods)
		pdGroupScore := activeTokens / float64(numDecodePods)

		pdGroupList.Groups[i].Score = pdGroupScore
		totalScore += pdGroupScore
	}

	// calculate the active factors: active tokens / total score, find the min and max
	activeFactors := make([]float64, len(pdGroupList.Groups))
	minActiveFactor := math.MaxFloat64
	maxActiveFactor := -math.MaxFloat64
	for i := range pdGroupList.Groups {
		activeFactor := pdGroupList.Groups[i].Score / (totalScore + 1e-6)
		activeFactors[i] = activeFactor
		if activeFactor < minActiveFactor {
			minActiveFactor = activeFactor
		}
		if activeFactor > maxActiveFactor {
			maxActiveFactor = activeFactor
		}
	}

	if maxActiveFactor-minActiveFactor > 0.5 {
		// direct use active factors
		for i := range pdGroupList.Groups {
			pdGroupList.Groups[i].Score = activeFactors[i]
		}
	} else {
		// compute tp atoms
		totalTP := 0.0
		groupTP := make([]float64, len(pdGroupList.Groups))
		for i := range pdGroupList.Groups {
			sumTP := 0.0
			for _, pod := range pdGroupList.Groups[i].PrefillPods {
				// fallback to 1 if not present
				if v, ok := pdb.prefillTPSize[pod.GetPod().PodName]; ok && v > 0 {
					sumTP += float64(v)
				} else {
					sumTP += 1.0
				}
			}
			groupTP[i] = sumTP
			totalTP += sumTP
		}

		avgShare := 1.0 / float64(len(pdGroupList.Groups))

		// request length factor
		sep := pdb.bucketSeperateLength
		rl := float64(requestLength)
		reqLenFactor := 1.0 - (rl / sep)

		for i := range pdGroupList.Groups {
			tpShare := 0.0
			if totalTP > 0 {
				tpShare = groupTP[i] / totalTP
			}
			tpAtom := tpShare - avgShare
			tpFactor := tpAtom * reqLenFactor

			pdGroupList.Groups[i].Score = pdb.alpha*activeFactors[i] + pdb.beta*tpFactor
		}
	}

	return &pdGroupList
}

func (pdb *PDBucket) updateBucketSeperateLength(requestLength int) {
	pdb.mutex.Lock()
	defer pdb.mutex.Unlock()
	pdb.bucketSeperateLength = pdb.bucketSeperateLength + (1-pdb.decayFactor)*(float64(requestLength)-pdb.bucketSeperateLength)
}

func (pdb *PDBucket) Score(ctx context.Context, cycleState *types.CycleState, request *types.LLMRequest, pods []types.Pod) map[types.Pod]float64 {
	// fetch PDBucket from cycleState
	pdGroupList, err := types.ReadCycleStateKey[*filter.PDGroupList](cycleState, filter.PDGroupsCycleStateKey)
	if err != nil {
		log.FromContext(ctx).Error(err, "failed to read PDGroupList from cycleState")
		return nil
	}

	requestLength, err := common.RequestLengthOf(request)
	if err != nil {
		log.FromContext(ctx).Error(err, "failed to get request length")
		return nil
	}

	pdb.updateBucketSeperateLength(requestLength)
	// calculate every pd group's score
	pdGroupList = pdb.scorePDGroupList(*pdGroupList, requestLength)
	cycleState.Write(filter.PDGroupsCycleStateKey, pdGroupList)
	return map[types.Pod]float64{}
}

// Pick 从 PDGroupList 中选择 Score 最小的 PDGroup，
// 然后从该组中选择 active tokens 最小的 Prefill 和 Decode Pod。
// 返回 ProfileRunResult，TargetPods 顺序为 [Leader, Prefill, Decode]。
func (pdb *PDBucket) Pick(ctx context.Context, cycleState *types.CycleState, scoredPods []*types.ScoredPod) *types.ProfileRunResult {
	logger := log.FromContext(ctx).V(logutil.DEBUG).WithName("PickerPDBucket.Pick")

	// 从 cycleState 读取 PDGroupList
	pdGroupList, err := types.ReadCycleStateKey[*filter.PDGroupList](cycleState, filter.PDGroupsCycleStateKey)
	if err != nil {
		log.FromContext(ctx).Error(err, "failed to read PDGroupList from cycleState")
		return &types.ProfileRunResult{}
	}

	if pdGroupList == nil || len(pdGroupList.Groups) == 0 {
		logger.V(logutil.DEFAULT).Info("PDGroupList is empty")
		return &types.ProfileRunResult{}
	}

	// 选择 Score 最小的 PDGroup
	minGroupScore := math.MaxFloat64
	minGroupIndex := -1
	for i := range pdGroupList.Groups {
		if pdGroupList.Groups[i].Score < minGroupScore {
			minGroupScore = pdGroupList.Groups[i].Score
			minGroupIndex = i
		}
	}

	if minGroupIndex == -1 {
		logger.V(logutil.DEFAULT).Info("no valid PDGroup found")
		return &types.ProfileRunResult{}
	}

	selectedGroup := &pdGroupList.Groups[minGroupIndex]

	// 检查 LeaderPod 是否存在
	if selectedGroup.LeaderPod == nil || selectedGroup.LeaderPod.GetPod() == nil {
		logger.V(logutil.DEFAULT).Info("selected PDGroup has no valid LeaderPod")
		return &types.ProfileRunResult{}
	}

	// 从选中的 PDGroup 中选择 active tokens 最小的 Prefill Pod
	minPrefillPod, minPrefillTokens := pdb.pickMinActiveTokenPod(selectedGroup.PrefillPods, selectedGroup)
	if minPrefillPod == nil || minPrefillPod.GetPod() == nil {
		logger.V(logutil.DEFAULT).Info("selected PDGroup has no valid Prefill Pod")
		return &types.ProfileRunResult{}
	}

	// 从选中的 PDGroup 中选择 active tokens 最小的 Decode Pod
	minDecodePod, minDecodeTokens := pdb.pickMinActiveTokenPod(selectedGroup.DecodePods, selectedGroup)
	if minDecodePod == nil || minDecodePod.GetPod() == nil {
		logger.V(logutil.DEFAULT).Info("selected PDGroup has no valid Decode Pod")
		return &types.ProfileRunResult{}
	}

	logger.Info("selected PDGroup and pods",
		"groupID", selectedGroup.ID,
		"groupScore", selectedGroup.Score,
		"leaderPod", selectedGroup.LeaderPod.GetPod().PodName,
		"prefillPod", minPrefillPod.GetPod().PodName,
		"prefillTokens", minPrefillTokens,
		"decodePod", minDecodePod.GetPod().PodName,
		"decodeTokens", minDecodeTokens)

	// 返回选中的三个 Pod：Leader, Prefill, Decode
	return &types.ProfileRunResult{
		TargetPods: []types.Pod{
			selectedGroup.LeaderPod,
			minPrefillPod,
			minDecodePod,
		},
	}
}

// pickMinActiveTokenPod 在给定 PDGroup 的 Pod 列表中，选择 active tokens 最小的 Pod。
// active tokens 信息来自 PDGroup.PodActiveTokens，由 scorer 计算并写入，picker 侧只读，不涉及并发写。
func (pdb *PDBucket) pickMinActiveTokenPod(pods []types.Pod, group *filter.PDGroup) (types.Pod, float64) {
	var selected types.Pod
	minTokens := math.MaxFloat64

	for _, pod := range pods {
		if pod == nil || pod.GetPod() == nil {
			continue
		}
		podName := pod.GetPod().PodName
		tokens := pdb.activeTokens[podName]
		if tokens < minTokens {
			minTokens = tokens
			selected = pod
		}
	}

	return selected, minTokens
}
