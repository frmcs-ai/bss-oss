{{- define "swlcm.name" -}}swlcm{{- end -}}
{{- define "swlcm.fullname" -}}{{- printf "%s-swlcm" .Release.Name | trunc 63 | trimSuffix "-" -}}{{- end -}}
{{- define "swlcm.labels" -}}
app.kubernetes.io/name: {{ include "swlcm.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
{{- end -}}
