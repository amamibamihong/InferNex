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

package pdgroup

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"strings"

	"sigs.k8s.io/controller-runtime/pkg/log"
	logutil "sigs.k8s.io/gateway-api-inference-extension/pkg/common/observability/logging"
	fwkplugin "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/plugin"
	requestcontrol "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/requestcontrol"
	fwkscheduling "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/scheduling"

	"hermes-router/pkg/epp/internal/endpointmeta"
	"hermes-router/pkg/epp/internal/utils"
)

const PluginType = "pd-group-producer"

type pluginParameters struct {
	PDLabelName      string `json:"pdLabelName"`
	PDGroupLabelName string `json:"pdGroupLabelName"`
	PrefillValue     string `json:"prefillValue"`
	DecodeValue      string `json:"decodeValue"`
	LeaderValue      string `json:"leaderValue"`
}

type Config struct {
	RoleLabelName  string
	GroupLabelName string
	PrefillValue   string
	DecodeValue    string
	LeaderValue    string
}

type PDGroupProducer struct {
	typedName      fwkplugin.TypedName
	roleLabelName  string
	groupLabelName string
	prefillValue   string
	decodeValue    string
	leaderValue    string
}

type groupMembers struct {
	leaders  []fwkscheduling.Endpoint
	prefills []fwkscheduling.ScoredEndpoint
	decodes  []fwkscheduling.ScoredEndpoint
}

var _ requestcontrol.PrepareDataPlugin = (*PDGroupProducer)(nil)

func Factory(name string, raw json.RawMessage, _ fwkplugin.Handle) (fwkplugin.Plugin, error) {
	config, err := parseAndValidateParameters(raw)
	if err != nil {
		return nil, fmt.Errorf("pd group producer %q: %w", name, err)
	}
	return New(name, config), nil
}

func New(name string, config Config) *PDGroupProducer {
	return &PDGroupProducer{
		typedName:      fwkplugin.TypedName{Type: PluginType, Name: name},
		roleLabelName:  config.RoleLabelName,
		groupLabelName: config.GroupLabelName,
		prefillValue:   config.PrefillValue,
		decodeValue:    config.DecodeValue,
		leaderValue:    config.LeaderValue,
	}
}

func (p *PDGroupProducer) TypedName() fwkplugin.TypedName {
	return p.typedName
}

func (p *PDGroupProducer) Produces() map[string]any {
	return map[string]any{
		utils.AttributeKey: &utils.PDGroupInfo{},
	}
}

func (p *PDGroupProducer) Consumes() map[string]any {
	return map[string]any{}
}

func (p *PDGroupProducer) PrepareRequestData(
	ctx context.Context,
	request *fwkscheduling.LLMRequest,
	endpoints []fwkscheduling.Endpoint,
) error {
	_ = request
	logger := log.FromContext(ctx).WithName("PDGroupProducer.PrepareRequestData")
	groups := make(map[string]*groupMembers)

	for _, endpoint := range endpoints {
		roleValue, roleOK := endpointmeta.EndpointLabelValue(endpoint, p.roleLabelName)
		groupID, groupOK := endpointmeta.EndpointLabelValue(endpoint, p.groupLabelName)
		if !roleOK || !groupOK || strings.TrimSpace(groupID) == "" {
			continue
		}

		group := groups[groupID]
		if group == nil {
			group = &groupMembers{}
			groups[groupID] = group
		}

		switch roleValue {
		case p.prefillValue:
			group.prefills = append(group.prefills, fwkscheduling.ScoredEndpoint{Endpoint: endpoint, Score: 0})
		case p.decodeValue:
			group.decodes = append(group.decodes, fwkscheduling.ScoredEndpoint{Endpoint: endpoint, Score: 0})
		case p.leaderValue:
			group.leaders = append(group.leaders, endpoint)
		default:
			logger.V(logutil.DEBUG).Info("endpoint role did not match PD role values, skipping", "groupID", groupID, "roleValue", roleValue)
		}
	}

	for groupID, group := range groups {
		if len(group.leaders) == 0 || len(group.prefills) == 0 || len(group.decodes) == 0 {
			logger.V(logutil.DEFAULT).Info(
				"skipping invalid PD group",
				"groupID", groupID,
				"leaderCount", len(group.leaders),
				"prefillCount", len(group.prefills),
				"decodeCount", len(group.decodes),
			)
			continue
		}

		info := &utils.PDGroupInfo{
			GroupID:     groupID,
			PrefillPods: group.prefills,
			DecodePods:  group.decodes,
		}
		// Store the freshly assembled group without cloning so later PrepareData
		// plugins that add endpoint attributes remain visible when the group is
		// read and cloned by scheduling plugins.
		utils.SetOwned(group.leaders[rand.Intn(len(group.leaders))], info)
	}

	return nil
}

func parseAndValidateParameters(raw json.RawMessage) (Config, error) {
	params := pluginParameters{}
	if len(raw) > 0 {
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&params); err != nil {
			return Config{}, fmt.Errorf("invalid parameters: %w", err)
		}
	}
	config := Config{
		RoleLabelName:  strings.TrimSpace(params.PDLabelName),
		GroupLabelName: strings.TrimSpace(params.PDGroupLabelName),
		PrefillValue:   strings.TrimSpace(params.PrefillValue),
		DecodeValue:    strings.TrimSpace(params.DecodeValue),
		LeaderValue:    strings.TrimSpace(params.LeaderValue),
	}
	if config.RoleLabelName == "" || config.GroupLabelName == "" || config.PrefillValue == "" || config.DecodeValue == "" || config.LeaderValue == "" {
		return Config{}, fmt.Errorf("pdLabelName, pdGroupLabelName, prefillValue, decodeValue, and leaderValue are required")
	}
	return config, nil
}
