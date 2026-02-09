{{/*
common validations
*/}}
{{- define "gateway-api-inference-extension.validations.inferencepool.common" -}}
{{- if or (empty $.Values.inferencePool.modelServers) (not $.Values.inferencePool.modelServers.matchLabels) }}
{{- fail ".Values.inferencePool.modelServers.matchLabels is required" }}
{{- end }}
{{- end -}}

{{/*
validate inferencePool.name is required
*/}}
{{- define "gateway-api-inference-extension.validations.inferencepool.name" -}}
{{- if not $.Values.inferencePool.name }}
{{- fail ".Values.inferencePool.name is required" }}
{{- end }}
{{- end -}}
