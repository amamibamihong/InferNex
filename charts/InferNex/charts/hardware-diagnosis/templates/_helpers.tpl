{{- define "eagle-eye.namespaceExists" -}}
{{- $namespace := "eagle-eye" -}}
{{- $ns := lookup "v1" "Namespace" $namespace "" -}}
{{- if $ns -}}
  true
{{- else -}}
  false
{{- end -}}
{{- end -}}