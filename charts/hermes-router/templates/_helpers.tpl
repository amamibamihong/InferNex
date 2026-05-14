{{/*
Common labels for gateway-api-inference-extension
*/}}
{{- define "gateway-api-inference-extension.labels" -}}
app.kubernetes.io/name: {{ include "gateway-api-inference-extension.name" . }}
{{- if .Chart.AppVersion }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
{{- end }}
{{- end }}

{{/*
Inference extension name
*/}}
{{- define "gateway-api-inference-extension.name" -}}
{{- $base := .Release.Name | default "default-pool" | lower | trim | trunc 40 -}}
{{ $base }}-epp
{{- end -}}

{{/*
Cluster RBAC unique name
*/}}
{{- define "gateway-api-inference-extension.cluster-rbac-name" -}}
{{- $base := .Release.Name | default "default-pool" | lower | trim | trunc 40 }}
{{- $ns := .Release.Namespace | default "default" | lower | trim | trunc 40 }}
{{- printf "%s-%s-epp" $base $ns | quote | trunc 84 }}
{{- end -}}

{{/*
Selector labels for gateway-api-inference-extension
*/}}
{{- define "gateway-api-inference-extension.selectorLabels" -}}
inferencepool: {{ include "gateway-api-inference-extension.name" . }}
{{- end -}}

{{/*
Get the name of the inference pool
*/}}
{{- define "gateway-api-inference-extension.inferencepool.name" -}}
{{- $modelName := "" -}}
{{- if and .Values.global .Values.global.modelName -}}
{{- $modelName = .Values.global.modelName -}}
{{- end -}}
{{- if $modelName -}}
{{- $modelName | replace "/" "-" | replace "." "-" | lower -}}
{{- else -}}
{{- "" -}}
{{- end -}}
{{- end -}}