{{/*
Expand the name of the chart.
*/}}
{{- define "temporal-wiki.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{- define "temporal-wiki.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- $name := default .Chart.Name .Values.nameOverride }}
{{- if contains $name .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}
{{- end }}

{{- define "temporal-wiki.labels" -}}
helm.sh/chart: {{ .Chart.Name }}-{{ .Chart.Version }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{/*
Temporal frontend address within the cluster.
*/}}
{{- define "temporal-wiki.temporalAddress" -}}
{{- printf "%s-temporal-frontend:7233" (include "temporal-wiki.fullname" .) }}
{{- end }}

{{/*
Postgres DSN secret reference key name.
*/}}
{{- define "temporal-wiki.dbSecretName" -}}
{{- printf "%s-db-secret" (include "temporal-wiki.fullname" .) }}
{{- end }}
