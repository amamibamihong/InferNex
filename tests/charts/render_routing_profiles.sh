#!/usr/bin/env bash
# Copyright (c) 2024 Huawei Technologies Co., Ltd.
# openFuyao is licensed under Mulan PSL v2.
# You can use this software according to the terms and conditions of the Mulan PSL v2.
# You may obtain a copy of Mulan PSL v2 at:
#         http://license.coscl.org.cn/MulanPSL2
# THIS SOFTWARE IS PROVIDED ON AN "AS IS" BASIS, WITHOUT WARRANTIES OF ANY KIND,
# EITHER EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO NON-INFRINGEMENT,
# MERCHANTABILITY OR FIT FOR A PARTICULAR PURPOSE.
# See the Mulan PSL v2 for more details.

set -euo pipefail

ROOT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
cd "$ROOT_DIR"

helm dependency update charts/hermes-router >/dev/null
helm dependency update charts/standalone >/dev/null

assert_render_contains() {
  local chart_path=$1
  local values_file=$2
  local pattern=$3

  local output
  output=$(helm template smoke "$chart_path" -f "$values_file")
  if ! printf '%s\n' "$output" | rg -U -q -- "$pattern"; then
    echo "[FAIL] $chart_path with $values_file missing pattern: $pattern" >&2
    return 1
  fi
}

assert_render_not_contains() {
  local chart_path=$1
  local values_file=$2
  local pattern=$3

  local output
  output=$(helm template smoke "$chart_path" -f "$values_file")
  if printf '%s\n' "$output" | rg -q "$pattern"; then
    echo "[FAIL] $chart_path with $values_file unexpectedly matched pattern: $pattern" >&2
    return 1
  fi
}

assert_default_contains() {
  local chart_path=$1
  local pattern=$2

  local output
  output=$(helm template smoke "$chart_path")
  if ! printf '%s\n' "$output" | rg -q "$pattern"; then
    echo "[FAIL] $chart_path default render missing pattern: $pattern" >&2
    return 1
  fi
}

assert_render_fails() {
  local chart_path=$1
  local pattern=$2
  shift 2

  if helm template smoke "$chart_path" "$@" 2>"$ROOT_DIR/.routing-fail.log"; then
    echo "[FAIL] $chart_path unexpectedly rendered successfully" >&2
    return 1
  fi

  if ! rg -q "$pattern" "$ROOT_DIR/.routing-fail.log"; then
    echo "[FAIL] missing failure pattern: $pattern" >&2
    cat "$ROOT_DIR/.routing-fail.log" >&2
    return 1
  fi
}

assert_render_contains charts/hermes-router examples/profiles/aggregate-random.yaml 'type: random-picker'
assert_render_contains charts/hermes-router tests/charts/fixtures/inferencepool-name-normalization.yaml 'openfuyao.com/model: "minimax2-7"'
assert_render_not_contains charts/hermes-router tests/charts/fixtures/inferencepool-name-normalization.yaml 'minimax2\.7'
assert_render_contains charts/hermes-router tests/charts/fixtures/inferencepool-explicit-name-normalization.yaml 'openfuyao.com/model: "minimax2-7"'
assert_render_not_contains charts/hermes-router tests/charts/fixtures/inferencepool-explicit-name-normalization.yaml 'minimax2\.7'
assert_render_contains charts/standalone tests/charts/fixtures/routing-enabled-only.yaml 'type: pd-kvcache-aware-scorer'
assert_render_contains charts/hermes-router examples/profiles/pd-random.yaml 'type: pd-group-producer'
assert_render_contains charts/hermes-router examples/profiles/pd-random.yaml 'type: pd-group-filter'
assert_render_contains charts/hermes-router examples/profiles/pd-random.yaml 'type: random-picker'
assert_render_contains charts/hermes-router examples/profiles/pd-random.yaml 'type: pd-header-handler'
assert_render_contains charts/hermes-router examples/profiles/aggregate-kv-cache-aware.yaml 'type: kvcache-aware-scorer'
assert_render_contains charts/hermes-router examples/profiles/aggregate-kv-cache-aware.yaml 'type: min-score-picker'
assert_render_contains charts/hermes-router examples/profiles/pd-kv-cache-aware.yaml 'type: pd-group-producer'
assert_render_contains charts/hermes-router examples/profiles/pd-kv-cache-aware.yaml 'type: pd-group-filter'
assert_render_contains charts/hermes-router examples/profiles/pd-kv-cache-aware.yaml 'type: pd-kvcache-aware-scorer'
assert_render_contains charts/hermes-router examples/profiles/pd-kv-cache-aware.yaml 'type: prefix-cache-producer'
assert_render_contains charts/hermes-router examples/profiles/pd-bucket.yaml 'type: pd-group-producer'
assert_render_contains charts/hermes-router examples/profiles/pd-bucket.yaml 'type: pd-group-filter'
assert_render_contains charts/hermes-router examples/profiles/pd-bucket.yaml 'type: pd-bucket-scorer'
assert_render_contains charts/hermes-router examples/profiles/pd-bucket.yaml 'tpSizeLabelKey: "openfuyao.com/tpSize"'
assert_render_contains charts/standalone examples/profiles/aggregate-prediction.yaml 'type: prediction-scorer'
assert_render_contains charts/standalone examples/profiles/aggregate-prediction.yaml 'type: tokenizer'
assert_render_contains charts/standalone examples/profiles/aggregate-prediction.yaml '--artifact-root\n[[:space:]]+- "/models/hermes"'
assert_render_contains charts/standalone examples/profiles/aggregate-prediction.yaml 'mountPath: /models/hermes\n[[:space:]]+name: prediction-model'
assert_render_contains charts/standalone examples/profiles/aggregate-prediction.yaml 'emptyDir: \{\}\n[[:space:]]+name: prediction-model'
assert_render_contains charts/standalone examples/profiles/pd-prediction.yaml 'type: pd-group-producer'
assert_render_contains charts/standalone examples/profiles/pd-prediction.yaml 'type: pd-group-filter'
assert_render_contains charts/standalone examples/profiles/pd-prediction.yaml 'type: pd-header-handler'
assert_render_contains charts/standalone tests/charts/fixtures/tokenizer-volumes.yaml '/tmp/tokenizer-cache'
assert_default_contains charts/hermes-router '/config/default-plugins.yaml'
assert_default_contains charts/hermes-router 'type: pd-kvcache-aware-scorer'
assert_default_contains charts/standalone '/config/default-plugins.yaml'
assert_default_contains charts/standalone 'type: pd-kvcache-aware-scorer'
assert_render_contains charts/hermes-router tests/charts/fixtures/legacy-pluginscustomconfig.yaml 'type: pd-kvcache-aware-scorer'


assert_render_fails charts/hermes-router 'routing profile "bucket" requires deploymentMode=pd' --set inferenceExtension.pluginsConfigFile=default-plugins.yaml --set inferenceExtension.routing.deploymentMode=aggregate --set inferenceExtension.routing.profile=bucket
assert_render_fails charts/hermes-router 'inferenceExtension.routing.cacheIndexer.address must be set when routing.profile=kv-cache-aware' --set inferenceExtension.pluginsConfigFile=default-plugins.yaml --set inferenceExtension.routing.deploymentMode=pd --set inferenceExtension.routing.profile=kv-cache-aware --set inferenceExtension.routing.cacheIndexer.address=
assert_render_fails charts/standalone 'inferenceExtension.routing.tokenizer.model and tokenizer.socketPath must be set when routing.profile=prediction' --set inferenceExtension.pluginsConfigFile=default-plugins.yaml --set inferenceExtension.routing.deploymentMode=aggregate --set inferenceExtension.routing.profile=prediction --set inferenceExtension.prediction.enabled=true --set inferenceExtension.routing.tokenizer.model= --set inferenceExtension.routing.tokenizer.socketPath=
assert_render_fails charts/standalone 'inferenceExtension.routing.cacheIndexer.address must be set when routing.profile=prediction because prefix-cache-filter requires prefix-cache-producer' --set inferenceExtension.pluginsConfigFile=default-plugins.yaml --set inferenceExtension.routing.deploymentMode=aggregate --set inferenceExtension.routing.profile=prediction --set inferenceExtension.prediction.enabled=true --set inferenceExtension.routing.cacheIndexer.address=
assert_render_fails charts/standalone 'inferenceExtension.routing.npuExporter.exporterNamespace, exporterPodLabelSelector, exporterPort, path, cacheTTL, scrapeTimeout, and staleAfter must be set when routing.profile=prediction' --set inferenceExtension.pluginsConfigFile=default-plugins.yaml --set inferenceExtension.routing.deploymentMode=aggregate --set inferenceExtension.routing.profile=prediction --set inferenceExtension.prediction.enabled=true
assert_render_fails charts/standalone 'inferenceExtension.latencyPredictor and inferenceExtension.routing cannot be enabled together' --set inferenceExtension.pluginsConfigFile=default-plugins.yaml --set inferenceExtension.routing.deploymentMode=aggregate --set inferenceExtension.routing.profile=prediction --set inferenceExtension.prediction.enabled=true --set inferenceExtension.latencyPredictor.enabled=true
assert_render_fails charts/standalone 'inferenceExtension.prediction.enabled must be true when routing.profile=prediction' --set inferenceExtension.pluginsConfigFile=default-plugins.yaml --set inferenceExtension.routing.deploymentMode=aggregate --set inferenceExtension.routing.profile=prediction --set inferenceExtension.prediction.enabled=false
rm -f "$ROOT_DIR/.routing-fail.log"
