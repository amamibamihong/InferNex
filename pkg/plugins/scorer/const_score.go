package scorer

import (
	"context"
	"encoding/json"
	"fmt"

	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/plugins"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/framework"
	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/types"
	logutil "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/util/logging"
)

const (
	// ConstScoreType is the type name for the constant-score scorer plugin.
	ConstScoreType = "const-score-scorer"

	// defaultConstScore is used when the provided score is missing or invalid.
	defaultConstScore = 0.5
)

type constScoreParameters struct {
	// Score should be in range [0, 1]. Values out of range will be clamped
	// and a warning will be logged.
	Score float64 `json:"score"`
	// Message is an optional free-form text that will be logged on scoring.
	Message string `json:"message"`
}

// compile-time type assertion
var _ framework.Scorer = &ConstScore{}

// ConstScoreFactory creates a constant-score scorer.
func ConstScoreFactory(name string, rawParameters json.RawMessage, handle plugins.Handle) (plugins.Plugin, error) {
	params := constScoreParameters{Score: defaultConstScore}
	if rawParameters != nil {
		if err := json.Unmarshal(rawParameters, &params); err != nil {
			return nil, fmt.Errorf("failed to parse the parameters of the '%s' scorer - %w", ConstScoreType, err)
		}
	}

	return NewConstScore(handle.Context(), params.Score, params.Message).WithName(name), nil
}

// NewConstScore returns a scorer that assigns the same score to all pods.
func NewConstScore(ctx context.Context, score float64, message string) *ConstScore {
	logger := log.FromContext(ctx)
	clamped := clampScore(score)
	if clamped != score {
		logger.V(logutil.DEFAULT).Info("Provided score is out of range, clamped to valid range [0,1]", "provided", score, "clamped", clamped)
	}

	return &ConstScore{
		typedName: plugins.TypedName{Type: ConstScoreType},
		score:     clamped,
		message:   message,
	}
}

// ConstScore assigns the same fixed score to every candidate pod.
type ConstScore struct {
	typedName plugins.TypedName
	score     float64
	message   string
}

// TypedName returns the typed name of the plugin.
func (s *ConstScore) TypedName() plugins.TypedName {
	return s.typedName
}

// WithName sets the name of the plugin.
func (s *ConstScore) WithName(name string) *ConstScore {
	s.typedName.Name = name
	return s
}

// Score returns the same score for all pods.
func (s *ConstScore) Score(ctx context.Context, _ *types.CycleState, _ *types.LLMRequest, pods []types.Pod) map[types.Pod]float64 {
	logger := log.FromContext(ctx).V(logutil.DEFAULT)
	if s.message != "" {
		logger.Info("Assigning constant score", "score", s.score, "podCount", len(pods), "message", s.message)
	} else {
		logger.Info("Assigning constant score", "score", s.score, "podCount", len(pods))
	}

	scored := make(map[types.Pod]float64, len(pods))
	for _, pod := range pods {
		scored[pod] = s.score
	}
	return scored
}

func clampScore(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
