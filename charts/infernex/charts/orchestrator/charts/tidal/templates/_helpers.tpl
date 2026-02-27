{{- define "tidal.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "tidal.fullname" -}}
{{- if .Values.fullnameOverride -}}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- "tidal-scheduler" | trunc 63 | trimSuffix "-" -}}
{{- end -}}
{{- end -}}

{{- define "tidal.namespace" -}}
{{- default .Release.Namespace .Values.namespace.name -}}
{{- end -}}

{{- define "tidal.labels" -}}
app.kubernetes.io/name: {{ include "tidal.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
app.kubernetes.io/part-of: tidal
{{- end -}}

{{- define "tidal.selectorLabels" -}}
control-plane: controller-manager
{{- end -}}

{{- define "tidal.serviceAccountName" -}}
{{- if .Values.serviceAccount.create -}}
{{- default "controller-manager" .Values.serviceAccount.name -}}
{{- else -}}
{{- default "controller-manager" .Values.serviceAccount.name -}}
{{- end -}}
{{- end -}}
