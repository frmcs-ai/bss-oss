{{/*
Umbrella-level helpers. Subcharts have their own _helpers.tpl; this
file exists so umbrella-only templates (NOTES.txt, future hooks)
have a place to share logic.
*/}}

{{- define "mmt-bss-oss.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
app.kubernetes.io/part-of: mmt-bss-oss
{{- end -}}
