{{/* SPDX-License-Identifier: Elastic-2.0 */}}

{{- define "solobill.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{- define "solobill.fullname" -}}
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

{{/* The name of a component resource, at most 63 characters. Argument: dict "root" . "component" "api" */}}
{{- define "solobill.componentName" -}}
{{- printf "%s-%s" (include "solobill.fullname" .root | trunc (sub 62 (len .component) | int) | trimSuffix "-") .component }}
{{- end }}

{{- define "solobill.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/* Argument: dict "root" . "component" "api" */}}
{{- define "solobill.selectorLabels" -}}
app.kubernetes.io/name: {{ include "solobill.name" .root }}
app.kubernetes.io/instance: {{ .root.Release.Name | quote }}
app.kubernetes.io/component: {{ .component }}
{{- end }}

{{- define "solobill.chartLabels" -}}
helm.sh/chart: {{ include "solobill.chart" .root }}
{{ include "solobill.selectorLabels" . }}
app.kubernetes.io/version: {{ .root.Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .root.Release.Service }}
{{- end }}

{{/* Merges maps, a later one wins. Argument: a list of maps. Sprig's `merge` would replace an empty value. */}}
{{- define "solobill.mergeMaps" -}}
{{- $merged := dict }}
{{- range . }}{{ range $key, $value := . }}{{ $_ := set $merged $key $value }}{{ end }}{{ end }}
{{- with $merged }}{{ toYaml . }}{{ end }}
{{- end }}

{{/* Argument: dict "root" . "component" "api", with "extra" for the labels of a pod or resource. The labels of the chart win. */}}
{{- define "solobill.labels" -}}
{{- include "solobill.mergeMaps" (list .root.Values.additionalLabels .extra (include "solobill.chartLabels" . | fromYaml)) }}
{{- end }}

{{/* Argument: dict "root" ., with "extra" for the annotations of the pod or resource. Empty without any. */}}
{{- define "solobill.annotations" -}}
{{- include "solobill.mergeMaps" (list .root.Values.additionalAnnotations .extra) }}
{{- end }}

{{/* The image of a component: the digest when set, else the tag. Argument: dict "root" . "values" .Values.api */}}
{{- define "solobill.image" -}}
{{- if .values.imageDigest -}}
{{ .values.imageRepository }}@{{ .values.imageDigest }}
{{- else -}}
{{ .values.imageRepository }}:{{ default .root.Chart.AppVersion .values.imageTag }}
{{- end -}}
{{- end }}

{{/* Argument: dict "root" . "component" "api" "values" .Values.api */}}
{{- define "solobill.serviceAccountName" -}}
{{- if .values.serviceAccountCreate -}}
{{- default (include "solobill.componentName" .) .values.serviceAccountName }}
{{- else -}}
{{- default "default" .values.serviceAccountName }}
{{- end -}}
{{- end }}

{{/* With `hardeningEnabled` the fixed context, else the value `podSecurityContext`. Argument: the values of a component. */}}
{{- define "solobill.podSecurityContext" -}}
{{- if .hardeningEnabled -}}
fsGroup: 65532
runAsGroup: 65532
runAsNonRoot: true
runAsUser: 65532
seccompProfile:
  type: RuntimeDefault
{{- else if .podSecurityContext -}}
{{ toYaml .podSecurityContext }}
{{- end -}}
{{- end }}

{{/* With `hardeningEnabled` the fixed context, else the value `securityContext`. Argument: the values of a component. */}}
{{- define "solobill.securityContext" -}}
{{- if .hardeningEnabled -}}
allowPrivilegeEscalation: false
capabilities:
  drop:
  - ALL
readOnlyRootFilesystem: true
{{- else if .securityContext -}}
{{ toYaml .securityContext }}
{{- end -}}
{{- end }}

{{/* The address of the API as browsers reach it, without a final slash. */}}
{{- define "solobill.publicUrl" -}}
{{- if .Values.api.publicUrl -}}
{{- trimSuffix "/" .Values.api.publicUrl -}}
{{- else -}}
https://{{ required "set api.publicUrl or api.host" .Values.api.host }}
{{- end -}}
{{- end }}

{{/* The address of the web app, without a final slash. */}}
{{- define "solobill.appUrl" -}}
{{- if .Values.app.publicUrl -}}
{{- trimSuffix "/" .Values.app.publicUrl -}}
{{- else -}}
https://{{ required "set app.publicUrl or app.host" .Values.app.host }}
{{- end -}}
{{- end }}

{{/* Seconds an API pod gets to stop: the drain delay, the 25 seconds of the server and a margin. */}}
{{- define "solobill.terminationGracePeriod" -}}
{{- add (int .Values.api.shutdownDrainSeconds) 30 -}}
{{- end }}
