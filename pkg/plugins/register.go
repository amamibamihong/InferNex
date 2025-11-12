package plugins

import (
	"hermes-router/pkg/plugins/filter"
	"hermes-router/pkg/plugins/scorer"

	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/plugins"
)

// RegisterAllPlugins registers the factory functions of all plugins in this repository.
func RegisterAllPlugins() {
	plugins.Register(filter.ByLabelType, filter.ByLabelFactory)
	plugins.Register(scorer.ConstScoreType, scorer.ConstScoreFactory)
}
