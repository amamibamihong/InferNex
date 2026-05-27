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
	logutil "sigs.k8s.io/gateway-api-inference-extension/pkg/common/observability/logging"
	fwkdl "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/datalayer"
	fwkplugin "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/plugin"
	requestcontrol "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/requestcontrol"
	fwkscheduling "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/scheduling"

	"hermes-router/pkg/epp/internal/endpointmeta"
	"hermes-router/pkg/epp/internal/pd"
	"hermes-router/pkg/epp/internal/requestutil"
	prerequest "hermes-router/pkg/epp/framework/plugins/requestcontrol/prerequest"
)

const (
	PDBucketType = "scorer-pd-bucket"

	requestLenDivisor = 4.0
	prefillCoeff      = 0.0345
	prefillOffset     = 120.0745
	epsilon           = 1e-6
	balanceThreshold  = 0.5
	defaultDecodeCount = 1
	defaultTPSum       = 1.0
	minParamValue      = 0.0
	initialZeroTokens  = 0.0
)

type scorerPDBucketParameters struct {
	Alpha                float64 `json:"alpha"`
	Beta                 float64 `json:"beta"`
	DecayFactor          float64 `json:"decayFactor"`
	BucketSeperateLength float64 `json:"bucketSeperateLength"`
}

var _ fwkscheduling.Scorer = &PDBucket{}
var _ fwkscheduling.Picker = &PDBucket{}
var _ requestcontrol.PreRequest = &PDBucket{}
var _ requestcontrol.ResponseBody = &PDBucket{}

func PDBucketFactory(name string, rawParameters json.RawMessage, handle fwkplugin.Handle) (fwkplugin.Plugin, error) {
	parameters := scorerPDBucketParameters{}
	if rawParameters != nil {
		if err := json.Unmarshal(rawParameters, &parameters); err != nil {
			return nil, fmt.Errorf("failed to parse the parameters of the '%s' scorer - %w", PDBucketType, err)
		}
	}
	if err := validateParams(&parameters); err != nil {
		return nil, fmt.Errorf("invalid parameters for the '%s' scorer - %w", PDBucketType, err)
	}

	return NewPDBucket(handle.Context(), &parameters).WithName(name), nil
}

func (pdb *PDBucket) TypedName() fwkplugin.TypedName {
	return pdb.typedName
}

func (pdb *PDBucket) Category() fwkscheduling.ScorerCategory {
	return fwkscheduling.Balance
}

func (pdb *PDBucket) WithName(name string) *PDBucket {
	pdb.typedName.Name = name
	return pdb
}

func NewPDBucket(ctx context.Context, params *scorerPDBucketParameters) *PDBucket {
	logger := log.FromContext(ctx).WithName("PDBucket.NewPDBucket")

	if err := validateParams(params); err != nil {
		logger.V(logutil.DEFAULT).Error(err, "failed to create PDBucket")
		return nil
	}

	return &PDBucket{
		typedName:            fwkplugin.TypedName{Type: PDBucketType},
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

func validateParams(params *scorerPDBucketParameters) error {
	if params == nil {
		return fmt.Errorf("parameters are nil")
	}
	if params.Alpha <= minParamValue {
		return fmt.Errorf("alpha must be between 0 and 1")
	}
	if params.Beta <= minParamValue {
		return fmt.Errorf("beta must be between 0 and 1")
	}
	if params.DecayFactor <= minParamValue {
		return fmt.Errorf("decayFactor must be between 0 and 1")
	}
	if params.BucketSeperateLength <= minParamValue {
		return fmt.Errorf("bucketSeperateLength must be positive")
	}
	return nil
}

type PDBucket struct {
	typedName            fwkplugin.TypedName
	alpha                float64
	beta                 float64
	decayFactor          float64
	bucketSeperateLength float64

	activeTokens map[string]float64
	prefillTPSize map[string]int
	inflight map[string]*requestRoute

	mutex sync.Mutex
}

type requestRoute struct {
	leaderPodName      string
	prefillPodName     string
	decodePodName      string
	prefillTokensAdded float64
	decodeTokensAdded  float64
}

func (pdb *PDBucket) PreRequest(
	ctx context.Context,
	request *fwkscheduling.LLMRequest,
	schedulingResult *fwkscheduling.SchedulingResult,
) {
	logger := log.FromContext(ctx).WithName("PDBucket.PreRequest")

	route := prerequest.ExtractPrimaryRoute(ctx, schedulingResult)
	if route == nil {
		logger.V(logutil.DEFAULT).Info("no primary pd route found")
		return
	}

	requestLength, err := requestutil.RequestLengthOf(request)
	if err != nil {
		logger.V(logutil.DEFAULT).Error(err, "failed to get request length")
		return
	}
	if request.RequestId == "" {
		prerequest.InjectHeadersFromRoute(ctx, request, route)
		logger.V(logutil.DEFAULT).Info("request id is empty, skip inflight tracking",
			"prefill", route.Prefill, "decode", route.Decode)
		return
	}

	pdb.updateInflightState(request, route, requestLength)

	prerequest.InjectHeadersFromRoute(ctx, request, route)
	logger.V(logutil.DEFAULT).Info("injected PD prefill/decode headers",
		"prefill", route.Prefill, "decode", route.Decode)
}

func (pdb *PDBucket) updateInflightState(
	request *fwkscheduling.LLMRequest,
	route *prerequest.Route,
	requestLength int,
) {
	pdb.mutex.Lock()
	defer pdb.mutex.Unlock()

	lengthScore := float64(requestLength) / requestLenDivisor
	prefillScore := lengthScore*prefillCoeff + prefillOffset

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
}

func (pdb *PDBucket) ResponseBody(
	ctx context.Context,
	request *fwkscheduling.LLMRequest,
	response *requestcontrol.Response,
	targetEndpoint *fwkdl.EndpointMetadata,
) {
	_ = targetEndpoint
	logger := log.FromContext(ctx).WithName("PDBucket.ResponseBody")
	if request == nil {
		logger.V(logutil.DEFAULT).Info("request is nil on ResponseBody")
		return
	}
	if request.RequestId == "" {
		logger.V(logutil.DEFAULT).Info("request id is empty on ResponseBody")
		return
	}
	if response != nil && !response.EndOfStream {
		return
	}

	pdb.releaseInflightTokens(ctx, request.RequestId)
}

func (pdb *PDBucket) releaseInflightTokens(ctx context.Context, reqID string) {
	pdb.mutex.Lock()
	defer pdb.mutex.Unlock()

	logger := log.FromContext(ctx)
	route, ok := pdb.inflight[reqID]
	if !ok {
		logger.V(logutil.DEFAULT).Info("inflight route not found on completion", "requestID", reqID)
		return
	}

	if route.prefillPodName != "" {
		pdb.activeTokens[route.prefillPodName] -= route.prefillTokensAdded
		if pdb.activeTokens[route.prefillPodName] < initialZeroTokens {
			pdb.activeTokens[route.prefillPodName] = initialZeroTokens
		}
	}
	if route.decodePodName != "" {
		pdb.activeTokens[route.decodePodName] -= route.decodeTokensAdded
		if pdb.activeTokens[route.decodePodName] < initialZeroTokens {
			pdb.activeTokens[route.decodePodName] = initialZeroTokens
		}
	}
	delete(pdb.inflight, reqID)
}

func (pdb *PDBucket) scorePDGroupList(pdGroupList pd.PDGroupList, requestLength int) *pd.PDGroupList {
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

func (pdb *PDBucket) calculateGroupLoadsAndPrefillTP(
	pdGroupList pd.PDGroupList,
) ([]float64, []float64, float64) {
	groupLoads := make([]float64, len(pdGroupList.Groups))
	groupPrefillTP := make([]float64, len(pdGroupList.Groups))

	pdb.mutex.Lock()
	defer pdb.mutex.Unlock()
	bucketSeperateLength := pdb.bucketSeperateLength

	for i := range pdGroupList.Groups {
		if i >= len(groupLoads) || i >= len(groupPrefillTP) {
			continue
		}
		group := pdGroupList.Groups[i]
		load, tpSum := pdb.calculateSingleGroupMetrics(group)
		groupLoads[i] = load
		groupPrefillTP[i] = tpSum
	}

	return groupLoads, groupPrefillTP, bucketSeperateLength
}

func (pdb *PDBucket) calculateSingleGroupMetrics(group pd.PDGroup) (float64, float64) {
	load := 0.0
	tpSum := 0.0

	for _, pod := range group.PrefillPods {
		if pod.Endpoint == nil {
			continue
		}
		podName := endpointmeta.EndpointPodName(pod.Endpoint)
		if podName == "" {
			continue
		}
		load += pdb.activeTokens[podName]
		if tpSize, ok := pdb.prefillTPSize[podName]; ok && tpSize > 0 {
			tpSum += float64(tpSize)
		} else {
			tpSum += defaultTPSum
		}
	}

	for _, pod := range group.DecodePods {
		if pod.Endpoint == nil {
			continue
		}
		podName := endpointmeta.EndpointPodName(pod.Endpoint)
		if podName == "" {
			continue
		}
		load += pdb.activeTokens[podName]
	}

	decodeCount := len(group.DecodePods)
	if decodeCount == 0 {
		decodeCount = defaultDecodeCount
	}

	return load / float64(decodeCount), tpSum
}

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
	denominator := totalLoad + epsilon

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
	return maxActiveFactor-minActiveFactor > balanceThreshold
}

func (pdb *PDBucket) calculateTPFactors(
	groupPrefillTP []float64,
	totalPrefillTP float64,
	bucketSeperateLength float64,
	requestLength int,
) []float64 {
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
	diff := float64(requestLength) - pdb.bucketSeperateLength
	pdb.bucketSeperateLength = pdb.bucketSeperateLength + (1-pdb.decayFactor)*diff
}

func (pdb *PDBucket) Score(
	ctx context.Context,
	cycleState *fwkscheduling.CycleState,
	request *fwkscheduling.LLMRequest,
	pods []fwkscheduling.Endpoint,
) map[fwkscheduling.Endpoint]float64 {
	logger := log.FromContext(ctx).WithName("PDBucket.Score")
	podScoreMap := make(map[fwkscheduling.Endpoint]float64, len(pods))

	pdGroupList, err := fwkscheduling.ReadCycleStateKey[*pd.PDGroupList](cycleState, pd.PDGroupsCycleStateKey)
	if err != nil {
		logger.V(logutil.DEFAULT).Error(err, "failed to read PDGroupList from cycleState")
		return podScoreMap
	}

	requestLength, err := requestutil.RequestLengthOf(request)
	if err != nil {
		logger.V(logutil.DEFAULT).Error(err, "failed to get request length")
		return podScoreMap
	}

	pdb.updateBucketSeperateLength(requestLength)
	pdGroupList = pdb.scorePDGroupList(*pdGroupList, requestLength)

	for i := range pdGroupList.Groups {
		logger.V(logutil.DEBUG).Info("pdGroup",
			"groupID", pdGroupList.Groups[i].ID,
			"groupScore", pdGroupList.Groups[i].LeaderPod.Score)
	}

	cycleState.Write(pd.PDGroupsCycleStateKey, pdGroupList)
	return podScoreMap
}

func (pdb *PDBucket) Pick(
	ctx context.Context,
	cycleState *fwkscheduling.CycleState,
	scoredPods []*fwkscheduling.ScoredEndpoint,
) *fwkscheduling.ProfileRunResult {
	_ = scoredPods
	logger := log.FromContext(ctx).WithName("PDBucket.Pick")

	pdGroupList, err := fwkscheduling.ReadCycleStateKey[*pd.PDGroupList](cycleState, pd.PDGroupsCycleStateKey)
	if err != nil {
		logger.V(logutil.DEFAULT).Error(err, "failed to read PDGroupList from cycleState")
		return &fwkscheduling.ProfileRunResult{}
	}

	if pdGroupList == nil || len(pdGroupList.Groups) == 0 {
		logger.V(logutil.DEFAULT).Info("PDGroupList is empty")
		return &fwkscheduling.ProfileRunResult{}
	}

	selectedGroup := pdb.findBestPDGroup(pdGroupList)
	if selectedGroup == nil {
		logger.V(logutil.DEFAULT).Info("no valid PDGroup found")
		return &fwkscheduling.ProfileRunResult{}
	}

	return pdb.constructProfileResult(ctx, selectedGroup)
}

func (pdb *PDBucket) findBestPDGroup(list *pd.PDGroupList) *pd.PDGroup {
	minGroupScore := math.MaxFloat64
	var selectedGroup *pd.PDGroup

	for i := range list.Groups {
		group := &list.Groups[i]
		if group.LeaderPod.Score < minGroupScore {
			minGroupScore = group.LeaderPod.Score
			selectedGroup = group
		}
	}
	return selectedGroup
}

func (pdb *PDBucket) constructProfileResult(
	ctx context.Context,
	group *pd.PDGroup,
) *fwkscheduling.ProfileRunResult {
	logger := log.FromContext(ctx)

	if group.LeaderPod.Endpoint == nil {
		logger.V(logutil.DEFAULT).Info("selected PDGroup has no valid leader endpoint")
		return &fwkscheduling.ProfileRunResult{}
	}

	minPrefillPod, minPrefillTokens := pdb.pickMinActiveTokenPod(group.PrefillPods)
	if minPrefillPod == nil || minPrefillPod.Endpoint == nil {
		logger.V(logutil.DEFAULT).Info("selected PDGroup has no valid prefill endpoint")
		return &fwkscheduling.ProfileRunResult{}
	}

	minDecodePod, minDecodeTokens := pdb.pickMinActiveTokenPod(group.DecodePods)
	if minDecodePod == nil || minDecodePod.Endpoint == nil {
		logger.V(logutil.DEFAULT).Info("selected PDGroup has no valid decode endpoint")
		return &fwkscheduling.ProfileRunResult{}
	}

	logger.V(logutil.DEFAULT).Info("selected PDGroup and pods",
		"groupID", group.ID,
		"groupScore", group.LeaderPod.Score,
		"leaderPod", endpointmeta.EndpointPodName(group.LeaderPod.Endpoint),
		"prefillPod", endpointmeta.EndpointPodName(minPrefillPod.Endpoint),
		"prefillTokens", minPrefillTokens,
		"decodePod", endpointmeta.EndpointPodName(minDecodePod.Endpoint),
		"decodeTokens", minDecodeTokens)

	return &fwkscheduling.ProfileRunResult{
		TargetEndpoints: []fwkscheduling.Endpoint{
			group.LeaderPod.Endpoint,
			minPrefillPod.Endpoint,
			minDecodePod.Endpoint,
		},
	}
}

func (pdb *PDBucket) pickMinActiveTokenPod(pods []fwkscheduling.ScoredEndpoint) (*fwkscheduling.ScoredEndpoint, float64) {
	pdb.mutex.Lock()
	defer pdb.mutex.Unlock()
	var selected *fwkscheduling.ScoredEndpoint
	minTokens := math.MaxFloat64

	for i := range pods {
		pod := &pods[i]
		if pod.Endpoint == nil {
			continue
		}
		podName := endpointmeta.EndpointPodName(pod.Endpoint)
		if podName == "" {
			continue
		}
		tokens := pdb.activeTokens[podName]
		if tokens < minTokens {
			minTokens = tokens
			selected = pod
		}
	}

	return selected, minTokens
}