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

package predictioninput

import (
	fwkdl "sigs.k8s.io/gateway-api-inference-extension/pkg/epp/framework/interface/datalayer"

	"hermes-router/pkg/epp/internal/predictiondata"
)

const (
	PredictionInputKey      = "prediction_input"
	MissingFeatureReasonKey = "prediction_missing_feature_reason"
)

type InputSnapshot struct {
	Input predictiondata.Input
}

func (s *InputSnapshot) Clone() fwkdl.Cloneable {
	if s == nil {
		return (*InputSnapshot)(nil)
	}
	cloned := *s
	return &cloned
}

type MissingFeatureReason struct {
	Reason string
}

func (r *MissingFeatureReason) Clone() fwkdl.Cloneable {
	if r == nil {
		return (*MissingFeatureReason)(nil)
	}
	cloned := *r
	return &cloned
}
