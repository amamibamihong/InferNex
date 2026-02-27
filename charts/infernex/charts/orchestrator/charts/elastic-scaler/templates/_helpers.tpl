{{- define "elastic-scaler.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "elastic-scaler.fullname" -}}
{{- if .Values.fullnameOverride -}}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- $name := default .Chart.Name .Values.nameOverride -}}
{{- if contains $name .Release.Name -}}
{{- .Release.Name | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" -}}
{{- end -}}
{{- end -}}
{{- end -}}

{{- define "elastic-scaler.labels" -}}
app.kubernetes.io/name: {{ include "elastic-scaler.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end -}}

{{- define "elastic-scaler.selectorLabels" -}}
app.kubernetes.io/name: {{ include "elastic-scaler.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}

{{- define "elastic-scaler.managerName" -}}
{{- printf "%s-controller-manager" (include "elastic-scaler.fullname" .) -}}
{{- end -}}

{{- define "elastic-scaler.managerRoleName" -}}
{{- printf "%s-manager-role" (include "elastic-scaler.fullname" .) -}}
{{- end -}}

{{- define "elastic-scaler.managerClusterRoleBindingName" -}}
{{- printf "%s-manager-rolebinding" (include "elastic-scaler.fullname" .) -}}
{{- end -}}

{{- define "elastic-scaler.leaderElectionRoleName" -}}
{{- printf "%s-leader-election-role" (include "elastic-scaler.fullname" .) -}}
{{- end -}}

{{- define "elastic-scaler.leaderElectionRoleBindingName" -}}
{{- printf "%s-leader-election-rolebinding" (include "elastic-scaler.fullname" .) -}}
{{- end -}}

{{- define "elastic-scaler.namespace" -}}
{{- default "scaling-system" .Values.namespace.name -}}
{{- end -}}

{{- define "elastic-scaler.namespaceRsg" -}}
{{- default "scaling-system-rsg" .Values.namespaceRsg -}}
{{- end -}}

{{/*
  Generate resource target key name based on targetType in values.
  Example output key:
    - averageUtilization (when targetType == "Utilization")
    - averageValue       (for other targetType values)
*/}}
{{- define "elastic-scaler.resourceTargetType" -}}
{{- if eq .Values.trigger.resource.targetType "Utilization" -}}
averageUtilization
{{- else -}}
averageValue
{{- end -}}
{{- end -}}
