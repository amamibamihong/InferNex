package common

import (
	"fmt"
	"unicode/utf8"

	"sigs.k8s.io/gateway-api-inference-extension/pkg/epp/scheduling/types"
)

const (
	PrefillPodHeader = "x-openfuyao-prefill-pod-address-port"
	DecodePodHeader  = "x-openfuyao-decode-pod-address-port"
)

func RequestLengthOf(req *types.LLMRequest) (int, error) {
	if req == nil || req.Body == nil {
		return 0, fmt.Errorf("nil request/body")
	}
	if c := req.Body.Completions; c != nil {
		return utf8.RuneCountInString(c.Prompt), nil
	}
	if cc := req.Body.ChatCompletions; cc != nil {
		total := 0
		for _, m := range cc.Messages {
			total += utf8.RuneCountInString(m.Content.PlainText())
		}
		return total, nil
	}
	return 0, fmt.Errorf("unsupported request body")
}
