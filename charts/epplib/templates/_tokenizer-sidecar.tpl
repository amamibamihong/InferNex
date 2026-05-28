{{/*
Tokenizer sidecar templates. Mirrors the prediction sidecar pattern.

Three reusable defines:
  - inference-extension.tokenizer.container       Container spec for the
                                                  tokenizer sidecar.
  - inference-extension.tokenizer.eppVolumeMount  Shared UDS socket mount for
                                                  the EPP main container.
  - inference-extension.tokenizer.podVolume       Pod-level emptyDir backing
                                                  the shared socket.

Each define self-gates on .Values.inferenceExtension.tokenizer.enabled so
callers can include unconditionally.
*/}}

{{- define "inference-extension.tokenizer.socketDir" -}}/var/run/tokenizer{{- end -}}

{{- define "inference-extension.tokenizer.socketVolumeName" -}}tokenizer-socket-volume{{- end -}}

{{- define "inference-extension.tokenizer.container" -}}
{{- $cfg := .Values.inferenceExtension.tokenizer | default dict -}}
{{- if $cfg.enabled }}
- name: tokenizer
  image: {{ required "inferenceExtension.tokenizer.image is required when tokenizer is enabled" $cfg.image }}
  imagePullPolicy: {{ $cfg.imagePullPolicy | default "IfNotPresent" }}
  {{- with $cfg.args }}
  args:
    {{- range . }}
    - {{ . | quote }}
    {{- end }}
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
    - name: {{ include "inference-extension.tokenizer.socketVolumeName" . }}
      mountPath: {{ include "inference-extension.tokenizer.socketDir" . | quote }}
  {{- range $mount := $cfg.volumeMounts }}
    - name: {{ required "inferenceExtension.tokenizer.volumeMounts[].name is required" $mount.name }}
      mountPath: {{ required "inferenceExtension.tokenizer.volumeMounts[].mountPath is required" $mount.mountPath | quote }}
      {{- with $mount.subPath }}
      subPath: {{ . | quote }}
      {{- end }}
      {{- with $mount.subPathExpr }}
      subPathExpr: {{ . | quote }}
      {{- end }}
      {{- with $mount.readOnly }}
      readOnly: {{ . }}
      {{- end }}
      {{- with $mount.mountPropagation }}
      mountPropagation: {{ . | quote }}
      {{- end }}
  {{- end }}
{{- end }}
{{- end -}}

{{- define "inference-extension.tokenizer.eppVolumeMount" -}}
{{- $cfg := .Values.inferenceExtension.tokenizer | default dict -}}
{{- if $cfg.enabled }}
- name: {{ include "inference-extension.tokenizer.socketVolumeName" . }}
  mountPath: {{ include "inference-extension.tokenizer.socketDir" . | quote }}
{{- end }}
{{- end -}}

{{- define "inference-extension.tokenizer.podVolume" -}}
{{- $cfg := .Values.inferenceExtension.tokenizer | default dict -}}
{{- if $cfg.enabled }}
- name: {{ include "inference-extension.tokenizer.socketVolumeName" . }}
  emptyDir: {}
{{- with $cfg.volumes }}
{{ tpl (toYaml .) $ }}
{{- end }}
{{- end }}
{{- end -}}
