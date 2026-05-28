{{/*
 * Copyright (c) 2024 Huawei Technologies Co., Ltd.
 * openFuyao is licensed under Mulan PSL v2.
 * You can use this software according to the terms and conditions of the Mulan PSL v2.
 * You may obtain a copy of Mulan PSL v2 at:
 *          http://license.coscl.org.cn/MulanPSL2
 * THIS SOFTWARE IS PROVIDED ON AN "AS IS" BASIS, WITHOUT WARRANTIES OF ANY KIND,
 * EITHER EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO NON-INFRINGEMENT,
 * MERCHANTABILITY OR FIT FOR A PARTICULAR PURPOSE.
 * See the Mulan PSL v2 for more details.
 */}}

{{- define "gateway-api-inference-extension.routing.state" -}}
{{- $routing := default (dict) .Values.inferenceExtension.routing -}}
{{- dict
  "enabled" (not (empty $routing.profile))
      "deploymentMode" (default "aggregate" $routing.deploymentMode)
      "profile" (default "" $routing.profile)
  | toYaml -}}
{{- end -}}

{{- define "gateway-api-inference-extension.routing.validate" -}}
{{- $routing := default (dict) .Values.inferenceExtension.routing -}}
{{- $state := include "gateway-api-inference-extension.routing.state" . | fromYaml -}}
{{- $tokenizer := default (dict) $routing.tokenizer -}}
{{- $requestTracking := default (dict) $routing.requestTracking -}}
{{- $requestPersistence := default (dict) $requestTracking.persistence -}}
{{- $prefixCache := default (dict) $routing.prefixCache -}}
{{- $npuExporter := default (dict) $routing.npuExporter -}}
{{- if $state.enabled -}}
  {{- if .Values.inferenceExtension.latencyPredictor.enabled -}}
    {{- fail "inferenceExtension.latencyPredictor and inferenceExtension.routing cannot be enabled together" -}}
  {{- end -}}
  {{- if not (has $state.deploymentMode (list "aggregate" "pd")) -}}
    {{- fail (printf "unsupported inferenceExtension.routing.deploymentMode %q" $state.deploymentMode) -}}
  {{- end -}}
  {{- if not (has $state.profile (list "random" "kv-cache-aware" "bucket" "prediction")) -}}
    {{- fail (printf "unsupported inferenceExtension.routing.profile %q" $state.profile) -}}
  {{- end -}}
  {{- if and (eq $state.deploymentMode "aggregate") (eq $state.profile "bucket") -}}
    {{- fail (printf "routing profile %q requires deploymentMode=pd" $state.profile) -}}
  {{- end -}}
  {{- if and (eq $state.profile "kv-cache-aware") (eq $state.deploymentMode "pd") (empty $prefixCache.cacheIndexerAddress) -}}
    {{- fail "inferenceExtension.routing.prefixCache.cacheIndexerAddress must be set when routing.profile=kv-cache-aware and deploymentMode=pd" -}}
  {{- end -}}
  {{- if and (eq $state.profile "prediction") (not .Values.inferenceExtension.prediction.enabled) -}}
    {{- fail "inferenceExtension.prediction.enabled must be true when routing.profile=prediction" -}}
  {{- end -}}
  {{- if and (eq $state.profile "prediction") (or (empty $tokenizer.model) (empty $tokenizer.socketPath) (empty $tokenizer.backend)) -}}
    {{- fail "inferenceExtension.routing.tokenizer.model, tokenizer.socketPath, and tokenizer.backend must be set when routing.profile=prediction" -}}
  {{- end -}}
  {{- if and (eq $state.profile "prediction") (empty $requestTracking.storeName) -}}
    {{- fail "inferenceExtension.routing.requestTracking.storeName must be set when routing.profile=prediction" -}}
  {{- end -}}
  {{- if and (eq $state.profile "prediction") (empty $prefixCache.cacheIndexerAddress) -}}
    {{- fail "inferenceExtension.routing.prefixCache.cacheIndexerAddress must be set when routing.profile=prediction" -}}
  {{- end -}}
  {{- if and (eq $state.profile "prediction") (or (empty $npuExporter.exporterNamespace) (empty $npuExporter.exporterPodLabelSelector) (le (int (default 0 $npuExporter.exporterPort)) 0) (empty $npuExporter.path) (empty $npuExporter.cacheTTL) (empty $npuExporter.scrapeTimeout) (empty $npuExporter.staleAfter)) -}}
    {{- fail "inferenceExtension.routing.npuExporter.exporterNamespace, exporterPodLabelSelector, exporterPort, path, cacheTTL, scrapeTimeout, and staleAfter must be set when routing.profile=prediction" -}}
  {{- end -}}
  {{- if and (eq $state.profile "prediction") (default false (index $requestPersistence "enabled")) (empty (index $requestPersistence "outputPath")) -}}
    {{- fail "inferenceExtension.routing.requestTracking.persistence.outputPath must be set when persistence.enabled=true" -}}
  {{- end -}}
{{- end -}}
{{- end -}}

{{- define "gateway-api-inference-extension.routing.pdLabelParameters" -}}
{{- $pd := default (dict) .Values.inferenceExtension.routing.pd -}}
pdLabelName: {{ default "openfuyao.com/pdRole" $pd.pdLabelName | quote }}
pdGroupLabelName: {{ default "openfuyao.com/pdGroupID" $pd.pdGroupLabelName | quote }}
prefillValue: {{ default "prefill" $pd.prefillValue | quote }}
decodeValue: {{ default "decode" $pd.decodeValue | quote }}
leaderValue: {{ default "leader" $pd.leaderValue | quote }}
{{- end -}}

{{- define "gateway-api-inference-extension.routing.commonPlugins" -}}
- type: metrics-data-source
  parameters:
    scheme: {{ .Values.inferenceExtension.metricsDataSource.scheme | default "http" | quote }}
    path: {{ .Values.inferenceExtension.metricsDataSource.path | default "/metrics" | quote }}
    insecureSkipVerify: {{ .Values.inferenceExtension.metricsDataSource.insecureSkipVerify | default true }}
- type: core-metrics-extractor
  {{- $modelServerType := .Values.inferencePool.modelServerType | default "vllm" }}
  {{- if and .Values.inferenceExtension.endpointsServer (not .Values.inferenceExtension.endpointsServer.createInferencePool) }}
    {{- $modelServerType = .Values.inferenceExtension.endpointsServer.modelServerType | default "vllm" }}
  {{- end }}
  {{- if ne $modelServerType "vllm" }}
  parameters:
    defaultEngine: {{ $modelServerType | quote }}
  {{- end }}
{{- end -}}

{{- define "gateway-api-inference-extension.routing.strategyPlugins" -}}
{{- $state := include "gateway-api-inference-extension.routing.state" . | fromYaml -}}
{{- $routing := default (dict) .Values.inferenceExtension.routing -}}
{{- $pd := default (dict) $routing.pd -}}
{{- $kvCacheAware := default (dict) $routing.kvCacheAware -}}
{{- $bucket := default (dict) $routing.bucket -}}
{{- $tokenizer := default (dict) $routing.tokenizer -}}
{{- $requestTracking := default (dict) $routing.requestTracking -}}
{{- $requestPersistence := default (dict) $requestTracking.persistence -}}
{{- $prefixCache := default (dict) $routing.prefixCache -}}
{{- $npuExporter := default (dict) $routing.npuExporter -}}
{{- $prediction := default (dict) .Values.inferenceExtension.prediction -}}
{{- if and $state.enabled (eq $state.profile "random") (eq $state.deploymentMode "aggregate") }}
- type: random-picker
{{- else if and $state.enabled (eq $state.profile "random") (eq $state.deploymentMode "pd") }}
- type: pd-group-producer
  parameters:
{{ include "gateway-api-inference-extension.routing.pdLabelParameters" . | indent 4 }}
- type: pd-group-filter
- type: random-picker
- type: pd-header-handler
{{- else if and $state.enabled (eq $state.profile "kv-cache-aware") (eq $state.deploymentMode "aggregate") }}
- type: kvcache-aware-scorer
  parameters:
    kvCacheNotHitRateWeight: {{ default 1.0 $kvCacheAware.kvCacheNotHitRateWeight }}
    xpuCacheUsageWeight: {{ default 1.0 $kvCacheAware.xpuCacheUsageWeight }}
    waitingRequestWeight: {{ default 1.0 $kvCacheAware.waitingRequestWeight }}
- type: min-score-picker
{{- else if and $state.enabled (eq $state.profile "kv-cache-aware") (eq $state.deploymentMode "pd") }}
- type: pd-group-producer
  parameters:
{{ include "gateway-api-inference-extension.routing.pdLabelParameters" . | indent 4 }}
- type: prefix-cache-producer
  parameters:
    cacheIndexerAddress: {{ $prefixCache.cacheIndexerAddress | quote }}
- type: pd-group-filter
- type: prefix-cache-filter
  parameters:
    threshold: {{ default 0.1 $prefixCache.threshold }}
    pFilter: {{ default 0.0 $prefixCache.pFilter }}
- type: pd-kvcache-aware-scorer
  parameters:
    prefillKVWeight: {{ default 1.0 $kvCacheAware.prefillKVWeight }}
    prefillPrefixWeight: {{ default 1.0 $kvCacheAware.prefillPrefixWeight }}
    prefillQueueWeight: {{ default 1.0 $kvCacheAware.prefillQueueWeight }}
    prefillInflightWeight: {{ default 1.0 $kvCacheAware.prefillInflightWeight }}
    decodeRunningWeight: {{ default 0.0 $kvCacheAware.decodeRunningWeight }}
    decodeKVWeight: {{ default 0.0 $kvCacheAware.decodeKVWeight }}
    decodeQueueWeight: {{ default 1.0 $kvCacheAware.decodeQueueWeight }}
    decodeInflightWeight: {{ default 1.0 $kvCacheAware.decodeInflightWeight }}
    prefillScoreWeight: {{ default 1.0 $kvCacheAware.prefillScoreWeight }}
    decodeScoreWeight: {{ default 1.0 $kvCacheAware.decodeScoreWeight }}
- type: min-score-picker
- type: pd-header-handler
{{- else if and $state.enabled (eq $state.profile "bucket") (eq $state.deploymentMode "pd") }}
- type: pd-group-producer
  parameters:
{{ include "gateway-api-inference-extension.routing.pdLabelParameters" . | indent 4 }}
- type: pd-group-filter
- type: pd-bucket-scorer
  parameters:
    alpha: {{ default 1.0 $bucket.alpha }}
    beta: {{ default 2.0 $bucket.beta }}
    decayFactor: {{ default 0.99 $bucket.decayFactor }}
    bucketSeparateLength: {{ default 200 $bucket.bucketSeparateLength }}
- type: pd-header-handler
{{- else if and $state.enabled (eq $state.profile "prediction") (eq $state.deploymentMode "aggregate") }}
- type: tokenizer
  parameters:
    model: {{ $tokenizer.model | quote }}
    socketPath: {{ $tokenizer.socketPath | quote }}
    backend: {{ $tokenizer.backend | quote }}
- type: request-lifecycle-tracker
  parameters:
    storeName: {{ $requestTracking.storeName | quote }}
    persistence:
      enabled: {{ default false $requestPersistence.enabled }}
      {{- if $requestPersistence.enabled }}
      flushThreshold: {{ default 500 $requestPersistence.flushThreshold }}
      {{- with $requestPersistence.flushInterval }}
      flushInterval: {{ . | quote }}
      {{- end }}
      outputPath: {{ $requestPersistence.outputPath | quote }}
      {{- end }}
- type: inflight-data-producer
  parameters:
    storeName: {{ $requestTracking.storeName | quote }}
- type: prefix-cache-producer
  parameters:
    cacheIndexerAddress: {{ $prefixCache.cacheIndexerAddress | quote }}
- type: prediction-feature-extractor
- type: prefix-cache-filter
  parameters:
    threshold: {{ default 0.5 $prefixCache.threshold }}
- type: prediction-scorer
  parameters:
    predictorAddress: {{ printf "unix://%s" $prediction.socketPath | quote }}
    timeout: {{ $prediction.timeout }}
    maxBatchSize: {{ $prediction.maxBatchSize }}
- type: softmax-potc-picker
- type: endpoint-notification-source
- type: npu-exporter-data-source
  parameters:
    exporterNamespace: {{ $npuExporter.exporterNamespace | quote }}
    exporterPodLabelSelector: {{ $npuExporter.exporterPodLabelSelector | quote }}
    exporterPort: {{ $npuExporter.exporterPort }}
    path: {{ $npuExporter.path | quote }}
    cacheTTL: {{ $npuExporter.cacheTTL | quote }}
    scrapeTimeout: {{ $npuExporter.scrapeTimeout | quote }}
- type: npu-exporter-extractor
  parameters:
    staleAfter: {{ $npuExporter.staleAfter | quote }}
{{- else if and $state.enabled (eq $state.profile "prediction") (eq $state.deploymentMode "pd") }}
- type: tokenizer
  parameters:
    model: {{ $tokenizer.model | quote }}
    socketPath: {{ $tokenizer.socketPath | quote }}
    backend: {{ $tokenizer.backend | quote }}
- type: request-lifecycle-tracker
  parameters:
    storeName: {{ $requestTracking.storeName | quote }}
    persistence:
      enabled: {{ default false $requestPersistence.enabled }}
      {{- if $requestPersistence.enabled }}
      flushThreshold: {{ default 500 $requestPersistence.flushThreshold }}
      {{- with $requestPersistence.flushInterval }}
      flushInterval: {{ . | quote }}
      {{- end }}
      outputPath: {{ $requestPersistence.outputPath | quote }}
      {{- end }}
- type: inflight-data-producer
  parameters:
    storeName: {{ $requestTracking.storeName | quote }}
- type: pd-group-producer
  parameters:
{{ include "gateway-api-inference-extension.routing.pdLabelParameters" . | indent 4 }}
- type: prefix-cache-producer
  parameters:
    cacheIndexerAddress: {{ $prefixCache.cacheIndexerAddress | quote }}
    targetPodSelector:
      exists:
      - openfuyao.com/pdGroupID
      in:
        openfuyao.com/pdRole:
        - prefill
- type: prediction-feature-extractor
  parameters:
    pdLabelName: {{ default "openfuyao.com/pdRole" $pd.pdLabelName | quote }}
    prefillValue: {{ default "prefill" $pd.prefillValue | quote }}
    decodeValue: {{ default "decode" $pd.decodeValue | quote }}
- type: pd-group-filter
- type: prefix-cache-filter
  parameters:
    threshold: {{ default 0.5 $prefixCache.threshold }}
- type: prediction-scorer
  parameters:
    predictorAddress: {{ printf "unix://%s" $prediction.socketPath | quote }}
    timeout: {{ $prediction.timeout }}
    maxBatchSize: {{ $prediction.maxBatchSize }}
- type: softmax-potc-picker
- type: pd-header-handler
- type: endpoint-notification-source
- type: npu-exporter-data-source
  parameters:
    exporterNamespace: {{ $npuExporter.exporterNamespace | quote }}
    exporterPodLabelSelector: {{ $npuExporter.exporterPodLabelSelector | quote }}
    exporterPort: {{ $npuExporter.exporterPort }}
    path: {{ $npuExporter.path | quote }}
    cacheTTL: {{ $npuExporter.cacheTTL | quote }}
    scrapeTimeout: {{ $npuExporter.scrapeTimeout | quote }}
- type: npu-exporter-extractor
  parameters:
    staleAfter: {{ $npuExporter.staleAfter | quote }}
{{- end -}}
{{- end -}}

{{- define "gateway-api-inference-extension.routing.dataLayer" -}}
{{- $state := include "gateway-api-inference-extension.routing.state" . | fromYaml -}}
{{- if and $state.enabled (eq $state.profile "prediction") }}
sources:
- pluginRef: metrics-data-source
  extractors:
  - pluginRef: core-metrics-extractor
- pluginRef: endpoint-notification-source
  extractors:
  - pluginRef: request-lifecycle-tracker
- pluginRef: npu-exporter-data-source
  extractors:
  - pluginRef: npu-exporter-extractor
{{- end -}}
{{- end -}}

{{- define "gateway-api-inference-extension.routing.schedulingProfiles" -}}
{{- $state := include "gateway-api-inference-extension.routing.state" . | fromYaml -}}
- name: default
  plugins:
  {{- if and $state.enabled (eq $state.profile "random") (eq $state.deploymentMode "aggregate") }}
  - pluginRef: random-picker
  {{- else if and $state.enabled (eq $state.profile "random") (eq $state.deploymentMode "pd") }}
  - pluginRef: pd-group-producer
  - pluginRef: pd-group-filter
  - pluginRef: random-picker
  - pluginRef: pd-header-handler
  {{- else if and $state.enabled (eq $state.profile "kv-cache-aware") (eq $state.deploymentMode "aggregate") }}
  - pluginRef: kvcache-aware-scorer
  - pluginRef: min-score-picker
  {{- else if and $state.enabled (eq $state.profile "kv-cache-aware") (eq $state.deploymentMode "pd") }}
  - pluginRef: pd-group-producer
  - pluginRef: prefix-cache-producer
  - pluginRef: pd-group-filter
  - pluginRef: prefix-cache-filter
  - pluginRef: pd-kvcache-aware-scorer
  - pluginRef: min-score-picker
  - pluginRef: pd-header-handler
  {{- else if and $state.enabled (eq $state.profile "bucket") (eq $state.deploymentMode "pd") }}
  - pluginRef: pd-group-producer
  - pluginRef: pd-group-filter
  - pluginRef: pd-bucket-scorer
  - pluginRef: pd-header-handler
  {{- else if and $state.enabled (eq $state.profile "prediction") (eq $state.deploymentMode "aggregate") }}
  - pluginRef: tokenizer
  - pluginRef: request-lifecycle-tracker
  - pluginRef: inflight-data-producer
  - pluginRef: prefix-cache-producer
  - pluginRef: prediction-feature-extractor
  - pluginRef: prefix-cache-filter
  - pluginRef: prediction-scorer
  - pluginRef: softmax-potc-picker
  {{- else if and $state.enabled (eq $state.profile "prediction") (eq $state.deploymentMode "pd") }}
  - pluginRef: tokenizer
  - pluginRef: request-lifecycle-tracker
  - pluginRef: inflight-data-producer
  - pluginRef: pd-group-producer
  - pluginRef: prefix-cache-producer
  - pluginRef: prediction-feature-extractor
  - pluginRef: pd-group-filter
  - pluginRef: prefix-cache-filter
  - pluginRef: prediction-scorer
  - pluginRef: softmax-potc-picker
  - pluginRef: pd-header-handler
  {{- end }}
{{- end -}}