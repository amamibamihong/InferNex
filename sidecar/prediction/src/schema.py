# Copyright (c) 2024 Huawei Technologies Co., Ltd.
# openFuyao is licensed under Mulan PSL v2.
# You can use this software according to the terms and conditions of the Mulan PSL v2.
# You may obtain a copy of Mulan PSL v2 at:
#         http://license.coscl.org.cn/MulanPSL2
# THIS SOFTWARE IS PROVIDED ON AN "AS IS" BASIS, WITHOUT WARRANTIES OF ANY KIND,
# EITHER EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO NON-INFRINGEMENT,
# MERCHANTABILITY OR FIT FOR A PARTICULAR PURPOSE.
# See the Mulan PSL v2 for more details.

"""Shared schema constants for prediction runtime and training."""

from __future__ import annotations

JSONL_SCHEMA_VERSION = 1

POD_TYPE_AGGREGATE = "aggregate"
POD_TYPE_PREFILL = "prefill"
POD_TYPE_DECODE = "decode"
POD_TYPES = {POD_TYPE_AGGREGATE, POD_TYPE_PREFILL, POD_TYPE_DECODE}

ROLE_LEADER = "leader"
ROLE_PREFILL = "prefill"
ROLE_DECODE = "decode"

TARGET_TTFT = "ttft"
TARGET_TPOT = "tpot"
MODE_AGGREGATE = "aggregate"
MODE_DISAGG = "disagg"

QUEUE_QUEUED = "queued"
QUEUE_NO_QUEUE = "no_queue"

DIRECT_FEATURE_COLUMNS = [
    "inputTokenLength",
    "prefixCacheScore",
    "numRequestWaiting",
    "numRequestRunning",
    "kvCacheUsage",
    "inflightTokens",
    "hbmUtilization",
    "aiCoreUtilization",
    "bandwidthUtilization",
]

DERIVED_FEATURE_COLUMNS = [
    "effectiveInputTokens",
    "prefixCacheBucket",
    "queueBucket",
    "kvCacheUsageBucket",
]

FEATURE_COLUMNS = DIRECT_FEATURE_COLUMNS + DERIVED_FEATURE_COLUMNS

SLOTS = [
    "aggregate_ttft_queued",
    "aggregate_ttft_no_queue",
    "aggregate_tpot_queued",
    "aggregate_tpot_no_queue",
    "disagg_ttft_queued",
    "disagg_ttft_no_queue",
    "disagg_tpot_queued",
    "disagg_tpot_no_queue",
]


def queue_family(num_request_waiting: int) -> str:
    return QUEUE_QUEUED if num_request_waiting > 0 else QUEUE_NO_QUEUE


def slot_name(mode: str, target: str, num_request_waiting: int) -> str:
    return f"{mode}_{target}_{queue_family(num_request_waiting)}"
