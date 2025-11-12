package picker

import (
	"context"
	"encoding/json"
	"math/rand"
	"time"

	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/plugins"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/framework"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/types"
)

const (
	PickerMinRandomType = "picker-min-random"
)

type PickerMinRandom struct {
	typedName plugins.TypedName
	rng       *rand.Rand
}

var _ framework.Picker = &PickerMinRandom{}

func PickerMinRandomFactory(name string, rawParameters json.RawMessage, handle plugins.Handle) (plugins.Plugin, error) {
	return NewPickerMinRandom(name, handle.Context()), nil
}

func NewPickerMinRandom(name string, ctx context.Context) *PickerMinRandom {
	return &PickerMinRandom{
		typedName: plugins.TypedName{Type: PickerMinRandomType, Name: name},
		rng:       rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

func (p *PickerMinRandom) TypedName() plugins.TypedName {
	return p.typedName
}

func (p *PickerMinRandom) WithName(name string) *PickerMinRandom {
	p.typedName.Name = name
	return p
}

func (p *PickerMinRandom) Pick(ctx context.Context, cycleState *types.CycleState, scoredPods []*types.ScoredPod) *types.ProfileRunResult {
	if len(scoredPods) == 0 {
		return &types.ProfileRunResult{}
	}

	if p.rng == nil {
		p.rng = rand.New(rand.NewSource(time.Now().UnixNano()))
	}

	minScore := scoredPods[0].Score
	candidates := []*types.ScoredPod{scoredPods[0]}

	for _, sp := range scoredPods[1:] {
		switch {
		case sp.Score < minScore:
			minScore = sp.Score
			candidates = []*types.ScoredPod{sp}
		case sp.Score == minScore:
			candidates = append(candidates, sp)
		}
	}

	selected := candidates[p.rng.Intn(len(candidates))]

	return &types.ProfileRunResult{
		TargetPods: []types.Pod{selected.Pod},
	}
}
