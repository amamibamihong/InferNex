package picker

import (
	"context"
	"math/rand"
	"testing"

	backend "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/backend"
	backendmetrics "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/backend/metrics"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/plugins"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/types"
)

const (
	testPickerName              = "test-picker"
	testSeed                    = 123
	testScoreLow                = 0.5
	testScoreLowAlternative     = 0.5
	testScoreHigh               = 1.5
	testPodNameLowPrimary       = "pod-low-primary"
	testPodNameLowAlternative   = "pod-low-alternative"
	testPodNameHigh             = "pod-high"
	testPodNameSingle           = "pod-single"
	testPodAddressPlaceholder   = "127.0.0.1"
	testPodWaitingQueueSizeZero = 0
)

func newScoredPod(name string, score float64) *types.ScoredPod {
	return &types.ScoredPod{
		Pod: &types.PodMetrics{
			Pod: &backend.Pod{
				PodName: name,
				Address: testPodAddressPlaceholder,
			},
			MetricsState: &backendmetrics.MetricsState{
				WaitingQueueSize: testPodWaitingQueueSizeZero,
			},
		},
		Score: score,
	}
}

func TestPickerMinRandomPickEmptyList(t *testing.T) {
	picker := &PickerMinRandom{
		typedName: plugins.TypedName{Type: PickerMinRandomType, Name: testPickerName},
		rng:       rand.New(rand.NewSource(testSeed)),
	}

	result := picker.Pick(context.Background(), &types.CycleState{}, nil)

	if len(result.TargetPods) != 0 {
		t.Fatalf("expected zero target pods, got %d", len(result.TargetPods))
	}
}

func TestPickerMinRandomPickSinglePod(t *testing.T) {
	picker := &PickerMinRandom{
		typedName: plugins.TypedName{Type: PickerMinRandomType, Name: testPickerName},
		rng:       rand.New(rand.NewSource(testSeed)),
	}

	scoredPod := newScoredPod(testPodNameSingle, testScoreLow)
	result := picker.Pick(context.Background(), &types.CycleState{}, []*types.ScoredPod{scoredPod})

	if len(result.TargetPods) != 1 {
		t.Fatalf("expected one target pod, got %d", len(result.TargetPods))
	}

	if result.TargetPods[0] != scoredPod.Pod {
		t.Fatalf("expected target pod %v, got %v", scoredPod.Pod, result.TargetPods[0])
	}
}

func TestPickerMinRandomPickRandomAmongLowestScore(t *testing.T) {
	rng := rand.New(rand.NewSource(testSeed))
	picker := &PickerMinRandom{
		typedName: plugins.TypedName{Type: PickerMinRandomType, Name: testPickerName},
		rng:       rng,
	}

	podHigh := newScoredPod(testPodNameHigh, testScoreHigh)
	podLowPrimary := newScoredPod(testPodNameLowPrimary, testScoreLow)
	podLowAlternative := newScoredPod(testPodNameLowAlternative, testScoreLowAlternative)

	scoredPods := []*types.ScoredPod{podHigh, podLowPrimary, podLowAlternative}

	result := picker.Pick(context.Background(), &types.CycleState{}, scoredPods)

	if len(result.TargetPods) != 1 {
		t.Fatalf("expected one target pod, got %d", len(result.TargetPods))
	}

	expectedCandidates := []types.Pod{podLowPrimary.Pod, podLowAlternative.Pod}
	expectedIndex := rand.New(rand.NewSource(testSeed)).Intn(len(expectedCandidates))
	expectedTarget := expectedCandidates[expectedIndex]

	if result.TargetPods[0] != expectedTarget {
		t.Fatalf("expected target pod %v, got %v", expectedTarget, result.TargetPods[0])
	}
}
