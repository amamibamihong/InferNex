{{/*
Prediction sidecar templates.

Three reusable defines:
  - inference-extension.prediction.container       Container spec for the
                                                   prediction sidecar.
  - inference-extension.prediction.eppVolumeMount  Shared UDS socket mount for
                                                   the EPP main container.
  - inference-extension.prediction.podVolume       Pod-level emptyDir backing
                                                   the shared socket.

Each define is a no-op when prediction is disabled, so callers in
_deployment.yaml can include unconditionally and let the templates self-gate.
*/}}

{{- define "inference-extension.prediction.socketPath" -}}
{{- $cfg := .Values.inferenceExtension.prediction | default dict -}}
{{- $cfg.socketPath | default "/var/run/hermes/prediction.sock" -}}
{{- end -}}

{{- define "inference-extension.prediction.socketVolumeName" -}}prediction-socket-volume{{- end -}}

{{- define "inference-extension.prediction.container" -}}
{{- $cfg := .Values.inferenceExtension.prediction | default dict -}}
{{- if $cfg.enabled }}
{{- $socketPath := include "inference-extension.prediction.socketPath" . -}}
{{- $socketDir := dir $socketPath -}}
{{- $volName := include "inference-extension.prediction.socketVolumeName" . }}
- name: prediction
  image: {{ required "inferenceExtension.prediction.image.repository is required when prediction is enabled" $cfg.image.repository }}:{{ $cfg.image.tag | default "latest" }}
  imagePullPolicy: {{ include "gateway-api-inference-extension.imagePullPolicy" (dict "root" . "localPolicy" $cfg.image.pullPolicy) }}
  args:
    - --socket-path
    - {{ $socketPath | quote }}
  {{- if $cfg.mock }}
    - --mock
    - --mock-ttft-ms
    - {{ $cfg.mockTTFTMillis | quote }}
    - --mock-tpot-ms
    - {{ $cfg.mockTPOTMillis | quote }}
  {{- end }}
  {{- with $cfg.artifactRoot }}
    - --artifact-root
    - {{ . | quote }}
  {{- end }}
  {{- with $cfg.targetModel }}
    - --target-model
    - {{ . | quote }}
  {{- end }}
  {{- with $cfg.modelVersion }}
    - --model-version
    - {{ . | quote }}
  {{- end }}
  {{- with $cfg.extraArgs }}
  {{- toYaml . | nindent 4 }}
  {{- end }}
  {{- with $cfg.env }}
  env:
  {{- toYaml . | nindent 4 }}
  {{- end }}
  {{- with $cfg.resources }}
  resources:
  {{- toYaml . | nindent 4 }}
  {{- end }}
  volumeMounts:
    - name: {{ $volName }}
      mountPath: {{ $socketDir | quote }}
  {{- with $cfg.volumeMounts }}
  {{- toYaml . | nindent 4 }}
  {{- end }}
{{- end }}
{{- end -}}

{{- define "inference-extension.prediction.eppVolumeMount" -}}
{{- $cfg := .Values.inferenceExtension.prediction | default dict -}}
{{- if $cfg.enabled }}
- name: {{ include "inference-extension.prediction.socketVolumeName" . }}
  mountPath: {{ dir (include "inference-extension.prediction.socketPath" .) | quote }}
{{- end }}
{{- end -}}

{{- define "inference-extension.prediction.podVolume" -}}
{{- $cfg := .Values.inferenceExtension.prediction | default dict -}}
{{- if $cfg.enabled }}
- name: {{ include "inference-extension.prediction.socketVolumeName" . }}
  emptyDir: {}
{{- with $cfg.volumes }}
{{ tpl (toYaml .) $ }}
{{- end }}
{{- end }}
{{- end -}}
