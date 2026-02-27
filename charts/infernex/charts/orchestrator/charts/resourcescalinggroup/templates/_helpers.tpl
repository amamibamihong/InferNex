{{- define "rsg.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "rsg.deployname" -}}
{{- $defaultName := printf "%s-controller" .Chart.Name -}}
{{- default $defaultName .Values.nameOverride | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "rsg.fullname" -}}
{{- if .Values.fullnameOverride -}}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- $name := default .Chart.Name .Values.nameOverride -}}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" -}}
{{- end -}}
{{- end -}}

{{- define "rsg.namespace" -}}
{{- default .Release.Namespace .Values.namespace.name -}}
{{- end -}}

{{- define "rsg.labels" -}}
app.kubernetes.io/name: {{ include "rsg.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
app.kubernetes.io/part-of: resourcescalinggroup
{{- end -}}

{{- define "rsg.selectorLabels" -}}
control-plane: controller-manager
{{- end -}}

{{- define "rsg.webhookSelectorLabels" -}}
app.kubernetes.io/name: {{ include "rsg.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/component: webhook-server
{{- end -}}

{{- define "rsg.serviceAccountName" -}}
{{- if .Values.serviceAccount.create -}}
{{- default "controller-manager" .Values.serviceAccount.name -}}
{{- else -}}
{{- default "controller-manager" .Values.serviceAccount.name -}}
{{- end -}}
{{- end -}}
