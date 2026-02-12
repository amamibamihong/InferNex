{{/*
Validate required configuration values
*/}}
{{- define "vllm.validate" -}}
{{- $errors := list }}

{{/* Validate global configuration */}}
{{- if or (not .Values.global) (not .Values.global.modelName) }}
{{- $errors = append $errors "global.modelName is required" }}
{{- end }}

{{/* Validate inference engine image configuration */}}
{{- if not .Values.images.inferenceEngine }}
{{- $errors = append $errors "images.inferenceEngine is required" }}
{{- else }}
{{- if not .Values.images.inferenceEngine.repository }}
{{- $errors = append $errors "images.inferenceEngine.repository is required" }}
{{- end }}
{{- if not .Values.images.inferenceEngine.tag }}
{{- $errors = append $errors "images.inferenceEngine.tag is required" }}
{{- end }}
{{- end }}

{{/* Validate proxy server image configuration */}}
{{- if not .Values.images.proxyServer }}
{{- $errors = append $errors "images.proxyServer is required" }}
{{- else }}
{{- if not .Values.images.proxyServer.repository }}
{{- $errors = append $errors "images.proxyServer.repository is required" }}
{{- end }}
{{- if not .Values.images.proxyServer.tag }}
{{- $errors = append $errors "images.proxyServer.tag is required" }}
{{- end }}
{{- end }}

{{/* Validate redis image configuration (optional, but if present, fields are required) */}}
{{- if .Values.images.redis }}
{{- if not .Values.images.redis.repository }}
{{- $errors = append $errors "images.redis.repository is required when images.redis is defined" }}
{{- end }}
{{- if not .Values.images.redis.tag }}
{{- $errors = append $errors "images.redis.tag is required when images.redis is defined" }}
{{- end }}
{{- end }}

{{/* Validate services configuration */}}
{{- $hasEnabledService := false }}
{{- range .Values.services }}
{{- if .enabled }}
{{- $hasEnabledService = true }}
{{- end }}
{{/* Validate service mode must be 'pd' or 'aggregated' */}}
{{- if .mode }}
{{- if and (ne .mode "pd") (ne .mode "aggregated") }}
{{- $errors = append $errors (printf "services[%s].mode must be 'pd' or 'aggregated', got '%s'" (.name | default "unknown") .mode) }}
{{- end }}
{{- else }}
{{- $errors = append $errors (printf "services[%s].mode is required" (.name | default "unknown")) }}
{{- end }}
{{/* kvTransferConfig is required for all services */}}
{{- if not .kvTransferConfig }}
{{- $errors = append $errors (printf "services[%s].kvTransferConfig is required" (.name | default "unknown")) }}
{{- else }}
{{/* Validate kvTransferConfig required fields */}}
{{- if not .kvTransferConfig.kv_connector }}
{{- $errors = append $errors (printf "services[%s].kvTransferConfig.kv_connector is required" (.name | default "unknown")) }}
{{- end }}
{{- if not .kvTransferConfig.kv_connector_module_path }}
{{- $errors = append $errors (printf "services[%s].kvTransferConfig.kv_connector_module_path is required" (.name | default "unknown")) }}
{{- end }}
{{- end }}
{{- end }}

{{/* At least one service must be enabled */}}
{{- if not $hasEnabledService }}
{{- $errors = append $errors "at least one service with enabled=true is required" }}
{{- end }}

{{/* If there are any validation errors, fail with all error messages */}}
{{- if $errors }}
{{- $errorMsg := join "\n" $errors }}
{{- printf "\nVALIDATION ERROR:\n%s\n" $errorMsg | fail }}
{{- end }}
{{- end }}

