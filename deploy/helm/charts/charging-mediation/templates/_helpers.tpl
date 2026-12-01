{{- define "charging-mediation.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "charging-mediation.fullname" -}}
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

{{- define "charging-mediation.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{/*
Common labels shared by both paths.
*/}}
{{- define "charging-mediation.labels" -}}
helm.sh/chart: {{ include "charging-mediation.chart" . }}
app.kubernetes.io/name: {{ include "charging-mediation.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
app.kubernetes.io/part-of: mmt-bss-oss
app.kubernetes.io/component: bss
mmt.studio/ring: "3"
mmt.studio/standard: nchf
{{- end -}}

{{/*
Per-path selector: pass a dict {root, path} where path is "online" or "offline".
*/}}
{{- define "charging-mediation.selectorLabels" -}}
app.kubernetes.io/name: {{ include "charging-mediation.name" .root }}
app.kubernetes.io/instance: {{ .root.Release.Name }}
mmt.studio/path: {{ .path }}
{{- end -}}

{{- define "charging-mediation.pathFullname" -}}
{{- printf "%s-%s" (include "charging-mediation.fullname" .root) .path | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "charging-mediation.serviceAccountName" -}}
{{- if .Values.serviceAccount.create -}}
{{- default (include "charging-mediation.fullname" .) .Values.serviceAccount.name -}}
{{- else -}}
{{- default "default" .Values.serviceAccount.name -}}
{{- end -}}
{{- end -}}

{{- define "charging-mediation.image" -}}
{{- $reg := .Values.image.registry -}}
{{- $repo := .Values.image.repository -}}
{{- $tag := .Values.image.tag | default .Chart.AppVersion -}}
{{- printf "%s/%s:%s" $reg $repo $tag -}}
{{- end -}}
