package scorer

import (
	"context"
	"encoding/json"
	"fmt"
	"hermes-router/pkg/common"
	"hermes-router/pkg/plugins/filter"
	"math"
	"net"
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
	PDBucketType = "scorer-pd-bucket"
)

type scorerPDBucketParameters struct {
	Alpha                float64 `json:"alpha"`
	Beta                 float64 `json:"beta"`
	DecayFactor          float64 `json:"decayFactor"`
	BucketSeperateLength float64 `json:"bucketSeperateLength"`
}

// compile-time type assertion
var _ framework.Scorer = &PDBucket{}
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
	logger := log.FromContext(ctx).V(logutil.DEBUG)

	// 这里的schedulingResult拿到的是被选中的PDGroup中的Prefill Pod,Decode Pod和Leader Pod
	// 需要在依次拿到Prefill Pod,Decode Pod和Leader Pod,并将请求头中填入Prefill和Decode的信息
	for _, profileResult := range schedulingResult.ProfileResults {
		if profileResult == nil || profileResult.TargetPods == nil || len(profileResult.TargetPods) == 0 {
			continue
		}

		// 约定顺序：(leader, prefill, decode)。若数量不足，退化为 (prefill, decode)
		prefillIdx, decodeIdx := 1, 2
		if profileResult.TargetPods[prefillIdx] == nil || profileResult.TargetPods[decodeIdx] == nil {
			log.FromContext(ctx).V(logutil.DEFAULT).Error(fmt.Errorf("nil target pod in profileResult"), "prefillIdx", prefillIdx, "decodeIdx", decodeIdx)
			return
		}
		prefill := profileResult.TargetPods[prefillIdx].GetPod()
		decode := profileResult.TargetPods[decodeIdx].GetPod()
		if prefill == nil || decode == nil {
			log.FromContext(ctx).V(logutil.DEFAULT).Error(fmt.Errorf("GetPod() returned nil"), "prefillIdx", prefillIdx, "decodeIdx", decodeIdx)
			return
		}

		prefillHostPort := net.JoinHostPort(prefill.Address, prefill.Port)
		decodeHostPort := net.JoinHostPort(decode.Address, decode.Port)

		if request.Headers == nil {
			request.Headers = make(map[string]string)
		}
		request.Headers[common.PrefillPodHeader] = prefillHostPort
		request.Headers[common.DecodePodHeader] = decodeHostPort

		logger.Info("injected PD prefill/decode headers", "prefill", prefill, "decode", decode)

		requestLength, err := common.RequestLengthOf(request)
		if err != nil {
			log.FromContext(ctx).Error(err, "failed to get request length")
			return
		}
		// update the active tokens for the prefill and decode pods, and record inflight mapping
		pdb.mutex.Lock()
		defer pdb.mutex.Unlock()
		lengthScore := float64(requestLength) / 4.0
		prefillScore := lengthScore*0.0345 + 120.0745
		pdb.activeTokens[prefill.PodName] += prefillScore
		pdb.activeTokens[decode.PodName] += float64(requestLength)
		leaderName := ""
		if len(profileResult.TargetPods) > 0 && profileResult.TargetPods[0] != nil && profileResult.TargetPods[0].GetPod() != nil {
			leaderName = profileResult.TargetPods[0].GetPod().PodName
		}
		pdb.inflight[request.RequestId] = &requestRoute{
			leaderPodName:      leaderName,
			prefillPodName:     prefill.PodName,
			decodePodName:      decode.PodName,
			prefillTokensAdded: prefillScore,
			decodeTokensAdded:  float64(requestLength),
		}
	}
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

func (pdb *PDBucket) scorePDGroupList(pdGroupList filter.PDGroupList, requestLength int) map[*filter.PDGroup]float64 {
	scoredPDGroups := make(map[*filter.PDGroup]float64)
	totalScore := 0.0
	// calculate every pd group's score
	// the score is the sum of the active tokens of the prefill pods and the decode pods divided by the number of decode pods
	for _, pdGroup := range pdGroupList.Groups {
		activeTokens := 0.0
		for _, pod := range pdGroup.PrefillPods {
			activeTokens += pdb.activeTokens[pod.GetPod().PodName]
		}
		for _, pod := range pdGroup.DecodePods {
			activeTokens += pdb.activeTokens[pod.GetPod().PodName]
		}

		pdGroupScore := activeTokens / float64(len(pdGroup.DecodePods))

		scoredPDGroups[&pdGroup] = pdGroupScore

		totalScore += pdGroupScore
	}

	// calculate the active factors: active tokens / total score, find the min and max
	activeFactors := make(map[*filter.PDGroup]float64)
	minActiveFactor := math.MaxFloat64
	maxActiveFactor := -math.MaxFloat64
	for _, pdGroup := range pdGroupList.Groups {
		activeFactor := scoredPDGroups[&pdGroup] / (totalScore + 1e-6)
		activeFactors[&pdGroup] = activeFactor
		if activeFactor < minActiveFactor {
			minActiveFactor = activeFactor
		}
		if activeFactor > maxActiveFactor {
			maxActiveFactor = activeFactor
		}
	}

	// if max active factors - min active factors > 0.5, scores = active factors
	// tp atom = 每个组内的prefill pods的tp size之和 / 所有组内的prefill pods的tp size之和 - 1 / 组数
	// tp factors = tp atom * (1 - request length / bucketSeperateLength)
	// else, scores = alpha * active factors + beta * tp factors

	// compute min/max of active factors

	finalScores := make(map[*filter.PDGroup]float64, len(pdGroupList.Groups))

	if maxActiveFactor-minActiveFactor > 0.5 {
		// direct use active factors
		for _, pdGroup := range pdGroupList.Groups {
			finalScores[&pdGroup] = activeFactors[&pdGroup]
		}
	} else {
		// compute tp atoms
		totalTP := 0.0
		groupTP := make(map[*filter.PDGroup]float64, len(pdGroupList.Groups))
		for _, pdGroup := range pdGroupList.Groups {
			sumTP := 0.0
			for _, pod := range pdGroup.PrefillPods {
				// fallback to 1 if not present
				if v, ok := pdb.prefillTPSize[pod.GetPod().PodName]; ok && v > 0 {
					sumTP += float64(v)
				} else {
					sumTP += 1.0
				}
			}
			groupTP[&pdGroup] = sumTP
			totalTP += sumTP
		}

		G := float64(len(pdGroupList.Groups))
		avgShare := 0.0
		if G > 0 {
			avgShare = 1.0 / G
		}

		// request length factor
		sep := pdb.bucketSeperateLength
		rl := float64(requestLength)
		reqLenFactor := 1.0
		if sep > 0 {
			reqLenFactor = 1.0 - (rl / sep)
		}
		// clamp to [0,1] to avoid negative amplification
		if reqLenFactor < 0 {
			reqLenFactor = 0
		}
		if reqLenFactor > 1 {
			reqLenFactor = 1
		}

		for _, pdGroup := range pdGroupList.Groups {
			tpShare := 0.0
			if totalTP > 0 {
				tpShare = groupTP[&pdGroup] / totalTP
			}
			tpAtom := tpShare - avgShare
			tpFactor := tpAtom * reqLenFactor

			finalScores[&pdGroup] = pdb.alpha*activeFactors[&pdGroup] + pdb.beta*tpFactor
		}
	}

	return finalScores
}

func (pdb *PDBucket) updateBucketSeperateLength(requestLength int) {
	pdb.mutex.Lock()
	pdb.bucketSeperateLength = pdb.bucketSeperateLength + (1-pdb.decayFactor)*(float64(requestLength)-pdb.bucketSeperateLength)
}

func (pdb *PDBucket) Score(ctx context.Context, cycleState *types.CycleState, request *types.LLMRequest, pods []types.Pod) map[types.Pod]float64 {
	scoredPDGroups := make(map[*filter.PDGroup]float64)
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
	scoredPDGroups = pdb.scorePDGroupList(*pdGroupList, requestLength)

	// 选出分数最小的pdGroup,然后根据active tokens计算每个pod的分数
	// 选出active tokens最小的prefill和decode，然后将分数最小的prefill和decode以及leaderpod分数置为1.0，其余置为0
	// 返回map[types.Pod]float64
	result := make(map[types.Pod]float64, len(pods))
	for _, p := range pods {
		result[p] = 0
	}

	// argmin 选择分数最小的组
	var selected *filter.PDGroup
	minGroupScore := math.MaxFloat64
	for g, s := range scoredPDGroups {
		if s < minGroupScore {
			minGroupScore = s
			selected = g
		}
	}
	if selected == nil {
		return result
	}

	// leader 置为 1.0（若存在）
	if selected.LeaderPod != nil {
		result[selected.LeaderPod] = 1.0
	}

	// 选择组内 active tokens 最小的 prefill 与 decode
	var minPrefill types.Pod
	var minDecode types.Pod
	minPrefillTokens := math.MaxFloat64
	minDecodeTokens := math.MaxFloat64

	for _, p := range selected.PrefillPods {
		name := p.GetPod().PodName
		tokens := pdb.activeTokens[name]
		if tokens < minPrefillTokens {
			minPrefillTokens = tokens
			minPrefill = p
		}
	}
	for _, d := range selected.DecodePods {
		name := d.GetPod().PodName
		tokens := pdb.activeTokens[name]
		if tokens < minDecodeTokens {
			minDecodeTokens = tokens
			minDecode = d
		}
	}

	if minPrefill != nil {
		result[minPrefill] = 1.0
	}
	if minDecode != nil {
		result[minDecode] = 1.0
	}

	return result
}
