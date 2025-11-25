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

// Package scorer provides scoring plugins for various routing strategies.
package scorer

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sync"

	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/backend"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/plugins"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/requestcontrol"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/framework"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/types"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/util/logging"
<<<<<<< HEAD
=======

	"hermes-router/pkg/plugins/common"
	"hermes-router/pkg/plugins/prerequest"
>>>>>>> origin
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
	logger := log.FromContext(ctx).WithName("PDBucket.NewPDBucket")

	if params == nil {
		logger.V(logging.DEFAULT).Error(fmt.Errorf("parameters are nil"), "failed to create PDBucket")
		return nil
	}

	if params.Alpha <= 0 || params.Alpha > 1 {
		logger.V(logging.DEFAULT).Error(fmt.Errorf("alpha must be between 0 and 1"), "failed to create PDBucket")
		return nil
	}

	if params.Beta <= 0 || params.Beta > 1 {
		logger.V(logging.DEFAULT).Error(fmt.Errorf("beta must be between 0 and 1"), "failed to create PDBucket")
		return nil
	}

	if params.DecayFactor <= 0 || params.DecayFactor > 1 {
		logger.V(logging.DEFAULT).Error(fmt.Errorf("decayFactor must be between 0 and 1"), "failed to create PDBucket")
		return nil
	}

	if params.BucketSeperateLength <= 0 {
		logger.V(logging.DEFAULT).Error(fmt.Errorf("bucketSeperateLength must be positive"), "failed to create PDBucket")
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
<<<<<<< HEAD
	logger := log.FromContext(ctx).WithName("PDBucket.PreRequest")
=======
	logger := log.FromContext(ctx).V(logging.DEFAULT)
>>>>>>> origin

	route := prerequest.ExtractPrimaryPDRoute(ctx, schedulingResult)
	if route == nil {
		logger.V(logging.DEFAULT).Info("no primary pd route found")
		return
	}

	requestLength, err := common.RequestLengthOf(request)
	if err != nil {
		logger.V(logging.DEFAULT).Error(err, "failed to get request length")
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
	logger.V(logging.DEFAULT).Info("injected PD prefill/decode headers", "prefill", route.Prefill, "decode", route.Decode)
}

func (pdb *PDBucket) ResponseComplete(ctx context.Context, request *types.LLMRequest, response *requestcontrol.Response, targetPod *backend.Pod) {
<<<<<<< HEAD
	logger := log.FromContext(ctx).WithName("PDBucket.ResponseComplete")
=======
	logger := log.FromContext(ctx).V(logging.DEBUG).WithName("PDBucket.ResponseComplete")
>>>>>>> origin
	if request == nil {
		logger.V(logging.DEFAULT).Info("request is nil on ResponseComplete")
		return
	}
	reqID := request.RequestId
	if reqID == "" {
		logger.V(logging.DEFAULT).Info("request id is empty on ResponseComplete")
		return
	}

	// look up inflight record and release tokens
	pdb.mutex.Lock()
	defer pdb.mutex.Unlock()
	route, ok := pdb.inflight[reqID]
	if !ok {
		logger.V(logging.DEFAULT).Info("inflight route not found on completion", "requestID", reqID)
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

func (pdb *PDBucket) scorePDGroupList(pdGroupList common.PDGroupList, requestLength int) *common.PDGroupList {
	groupLoads, groupPrefillTP, bucketSeperateLength := pdb.calculateGroupLoadsAndPrefillTP(pdGroupList)

	activeFactors, minActiveFactor, maxActiveFactor := pdb.calculateActiveFactors(groupLoads)

	var finalScores []float64
	if pdb.isNotLoadBalance(minActiveFactor, maxActiveFactor) {
		finalScores = activeFactors
	} else {
		totalPrefillTP := 0.0
		for _, sum := range groupPrefillTP {
			totalPrefillTP += sum
		}
		tpFactors := pdb.calculateTPFactors(groupPrefillTP, totalPrefillTP, bucketSeperateLength, requestLength)
		finalScores = pdb.calculateFinalScores(activeFactors, tpFactors)
	}

	for i := range pdGroupList.Groups {
		if i < len(finalScores) {
			pdGroupList.Groups[i].LeaderPod.Score = finalScores[i]
		}
	}

	return &pdGroupList
}

// calculateGroupLoadsAndPrefillTP calculates the load and prefill TP size
// for each PD group in a thread-safe manner.
func (pdb *PDBucket) calculateGroupLoadsAndPrefillTP(pdGroupList common.PDGroupList) ([]float64, []float64, float64) {
	groupLoads := make([]float64, len(pdGroupList.Groups))
	groupPrefillTP := make([]float64, len(pdGroupList.Groups))

	pdb.mutex.Lock()
	defer pdb.mutex.Unlock()

	bucketSeperateLength := pdb.bucketSeperateLength

	for i := range pdGroupList.Groups {
		group := pdGroupList.Groups[i]

		load := 0.0
		tpSum := 0.0

		for _, pod := range group.PrefillPods {
			if pod.Pod == nil || pod.GetPod() == nil {
				continue
			}
			podName := pod.GetPod().PodName
			load += pdb.activeTokens[podName]
			if tpSize, ok := pdb.prefillTPSize[podName]; ok && tpSize > 0 {
				tpSum += float64(tpSize)
			} else {
				tpSum += 1.0
			}
		}

		for _, pod := range group.DecodePods {
			if pod.Pod == nil || pod.GetPod() == nil {
				continue
			}
			load += pdb.activeTokens[pod.GetPod().PodName]
		}

		decodeCount := len(group.DecodePods)
		if decodeCount == 0 {
			decodeCount = 1
		}

		groupLoads[i] = load / float64(decodeCount)
		groupPrefillTP[i] = tpSum
	}

	return groupLoads, groupPrefillTP, bucketSeperateLength
}

// active factor = groupLoad / (sum(groupLoads) + epsilon)
func (pdb *PDBucket) calculateActiveFactors(groupLoads []float64) ([]float64, float64, float64) {
	activeFactors := make([]float64, len(groupLoads))
	if len(groupLoads) == 0 {
		return activeFactors, 0, 0
	}

	totalLoad := 0.0
	for _, load := range groupLoads {
		totalLoad += load
	}

	minActiveFactor := math.MaxFloat64
	maxActiveFactor := -math.MaxFloat64
	denominator := totalLoad + 1e-6

	for i, load := range groupLoads {
		activeFactor := load / denominator
		activeFactors[i] = activeFactor

		if activeFactor < minActiveFactor {
			minActiveFactor = activeFactor
		}
		if activeFactor > maxActiveFactor {
			maxActiveFactor = activeFactor
		}
	}

	return activeFactors, minActiveFactor, maxActiveFactor
}

func (pdb *PDBucket) isNotLoadBalance(minActiveFactor, maxActiveFactor float64) bool {
	return maxActiveFactor-minActiveFactor > 0.5
}

func (pdb *PDBucket) calculateTPFactors(groupPrefillTP []float64, totalPrefillTP float64, bucketSeperateLength float64, requestLength int) []float64 {
	tpFactors := make([]float64, len(groupPrefillTP))
	if len(groupPrefillTP) == 0 {
		return tpFactors
	}

	avgTPShare := 1.0 / float64(len(groupPrefillTP))
	requestLengthFactor := 1.0
	if bucketSeperateLength > 0 {
		requestLengthFactor -= float64(requestLength) / bucketSeperateLength
	}

	for i, tpSum := range groupPrefillTP {
		tpShare := 0.0
		if totalPrefillTP > 0 {
			tpShare = tpSum / totalPrefillTP
		}
		tpAtom := tpShare - avgTPShare
		tpFactors[i] = tpAtom * requestLengthFactor
	}

	return tpFactors
}

func (pdb *PDBucket) calculateFinalScores(activeFactors, tpFactors []float64) []float64 {
	finalScores := make([]float64, len(activeFactors))
	for i := range activeFactors {
		tpFactor := 0.0
		if i < len(tpFactors) {
			tpFactor = tpFactors[i]
		}
		finalScores[i] = pdb.alpha*activeFactors[i] + pdb.beta*tpFactor
	}
	return finalScores
}

func (pdb *PDBucket) updateBucketSeperateLength(requestLength int) {
	pdb.mutex.Lock()
	defer pdb.mutex.Unlock()
	pdb.bucketSeperateLength = pdb.bucketSeperateLength + (1-pdb.decayFactor)*(float64(requestLength)-pdb.bucketSeperateLength)
}

func (pdb *PDBucket) Score(ctx context.Context, cycleState *types.CycleState, request *types.LLMRequest, pods []types.Pod) map[types.Pod]float64 {
	logger := log.FromContext(ctx).WithName("PDBucket.Score")
	// This scorer updates PDGroup scores in cycleState and does not produce per-pod scores.
	// For consistency with other scorers, always return a non-nil (possibly empty) map.
	podScoreMap := make(map[types.Pod]float64, len(pods))

	pdGroupList, err := types.ReadCycleStateKey[*common.PDGroupList](cycleState, common.PDGroupsCycleStateKey)
	if err != nil {
		logger.V(logging.DEFAULT).Error(err, "failed to read PDGroupList from cycleState")
		return podScoreMap
	}

	requestLength, err := common.RequestLengthOf(request)
	if err != nil {
		logger.V(logging.DEFAULT).Error(err, "failed to get request length")
		return podScoreMap
	}

	pdb.updateBucketSeperateLength(requestLength)
	// calculate every pd group's score
	pdGroupList = pdb.scorePDGroupList(*pdGroupList, requestLength)

	for i := range pdGroupList.Groups {
		logger.V(logging.DEBUG).Info("pdGroup", "groupID", pdGroupList.Groups[i].ID, "groupScore", pdGroupList.Groups[i].LeaderPod.Score)
	}

	cycleState.Write(common.PDGroupsCycleStateKey, pdGroupList)
	return podScoreMap
}

func (pdb *PDBucket) Pick(ctx context.Context, cycleState *types.CycleState, scoredPods []*types.ScoredPod) *types.ProfileRunResult {
<<<<<<< HEAD
	logger := log.FromContext(ctx).WithName("PDBucket.Pick")
=======
	logger := log.FromContext(ctx).V(logging.DEBUG).WithName("PickerPDBucket.Pick")
>>>>>>> origin

	pdGroupList, err := types.ReadCycleStateKey[*common.PDGroupList](cycleState, common.PDGroupsCycleStateKey)
	if err != nil {
		logger.V(logging.DEFAULT).Error(err, "failed to read PDGroupList from cycleState")
		return &types.ProfileRunResult{}
	}

	if pdGroupList == nil || len(pdGroupList.Groups) == 0 {
		logger.V(logging.DEFAULT).Info("PDGroupList is empty")
		return &types.ProfileRunResult{}
	}

	minGroupScore := math.MaxFloat64
	minGroupIndex := -1
	for i := range pdGroupList.Groups {
		if pdGroupList.Groups[i].LeaderPod.Score < minGroupScore {
			minGroupScore = pdGroupList.Groups[i].LeaderPod.Score
			minGroupIndex = i
		}
	}

	if minGroupIndex == -1 {
		logger.V(logging.DEFAULT).Info("no valid PDGroup found")
		return &types.ProfileRunResult{}
	}

	selectedGroup := &pdGroupList.Groups[minGroupIndex]

	if selectedGroup.LeaderPod.Pod == nil || selectedGroup.LeaderPod.GetPod() == nil {
		logger.V(logging.DEFAULT).Info("selected PDGroup has no valid LeaderPod")
		return &types.ProfileRunResult{}
	}

	minPrefillPod, minPrefillTokens := pdb.pickMinActiveTokenPod(selectedGroup.PrefillPods)
	if minPrefillPod == nil || minPrefillPod.GetPod() == nil {
		logger.V(logging.DEFAULT).Info("selected PDGroup has no valid Prefill Pod")
		return &types.ProfileRunResult{}
	}

	minDecodePod, minDecodeTokens := pdb.pickMinActiveTokenPod(selectedGroup.DecodePods)
	if minDecodePod == nil || minDecodePod.GetPod() == nil {
		logger.V(logging.DEFAULT).Info("selected PDGroup has no valid Decode Pod")
		return &types.ProfileRunResult{}
	}

	logger.V(logging.DEFAULT).Info("selected PDGroup and pods",
		"groupID", selectedGroup.ID,
		"groupScore", selectedGroup.LeaderPod.Score,
		"leaderPod", selectedGroup.LeaderPod.GetPod().PodName,
		"prefillPod", minPrefillPod.GetPod().PodName,
		"prefillTokens", minPrefillTokens,
		"decodePod", minDecodePod.GetPod().PodName,
		"decodeTokens", minDecodeTokens)

	return &types.ProfileRunResult{
		TargetPods: []types.Pod{
			selectedGroup.LeaderPod.Pod,
			minPrefillPod.Pod,
			minDecodePod.Pod,
		},
	}
}

func (pdb *PDBucket) pickMinActiveTokenPod(pods []types.ScoredPod) (*types.ScoredPod, float64) {
	pdb.mutex.Lock()
	defer pdb.mutex.Unlock()
	var selected *types.ScoredPod
	minTokens := math.MaxFloat64

	for i := range pods {
		pod := &pods[i]
		if pod.Pod == nil || pod.GetPod() == nil {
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
