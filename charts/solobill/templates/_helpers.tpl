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

{{/* The address of the landing page, without a final slash. An install never takes the public address of the image. */}}
{{- define "solobill.landingUrl" -}}
{{- if .Values.landing.publicUrl -}}
{{- trimSuffix "/" .Values.landing.publicUrl -}}
{{- else -}}
https://{{ required "set landing.publicUrl or landing.host" .Values.landing.host }}
{{- end -}}
{{- end }}

{{/* The address of the documentation site, without a final slash. */}}
{{- define "solobill.docsUrl" -}}
{{- if .Values.docs.publicUrl -}}
{{- trimSuffix "/" .Values.docs.publicUrl -}}
{{- else -}}
https://{{ required "set docs.publicUrl or docs.host" .Values.docs.host }}
{{- end -}}
{{- end }}

{{/* The variables of the landing page. static-server reads any text as on, so a switch that is off sets no variable. */}}
{{- define "solobill.landingEnv" -}}
{{- $values := .Values.landing -}}
- name: STATIC_SERVER_LISTEN_ADDR
  value: ":8080"
- name: STATIC_SERVER_PUBLIC_URL
  value: {{ include "solobill.landingUrl" . | quote }}
{{- range $key := list "docsUrl" "repositoryUrl" "imprintUrl" "privacyUrl" }}
{{- with index $values $key }}
- name: STATIC_SERVER_VAR_{{ $key | snakecase | upper }}
  value: {{ . | quote }}
{{- end }}
{{- end }}
{{- range $key := list "privacySelfHosting" "privacyHetznerHosting" "privacyCloudflare" "privacyHetznerMail" }}
{{- if index $values $key }}
- name: STATIC_SERVER_VAR_{{ $key | snakecase | upper }}
  value: "true"
{{- end }}
{{- end }}
{{- range $key := list "privacyHetznerDatabaseBackupDays" "privacyHetznerFileLockDays" }}
{{- with index $values $key }}
- name: STATIC_SERVER_VAR_{{ $key | snakecase | upper }}
  value: {{ . | int | quote }}
{{- end }}
{{- end }}
{{- range $field := list "name" "street" "postalCode" "city" "email" "country" "phone" "representative" "register" "vatId" "contentResponsible" "dataProtection" }}
{{- with index $values.operator $field }}
- name: STATIC_SERVER_VAR_OPERATOR_{{ $field | snakecase | upper }}
  value: {{ . | quote }}
{{- end }}
{{- end }}
- name: STATIC_SERVER_BEHIND_TLS_PROXY
  value: {{ $values.behindTlsProxy | quote }}
{{- end }}

{{/* The parents of an HTTPRoute. A route without one serves nothing. Argument: dict "component" "api" "values" .Values.api */}}
{{- define "solobill.parentRefs" -}}
{{- if not .values.httpRouteParentRefs -}}
{{- fail (printf "set %s.httpRouteParentRefs" .component) -}}
{{- end -}}
{{- toYaml .values.httpRouteParentRefs -}}
{{- end }}

{{/* The landing page and the documentation serve `/`, so each needs a host no other component in use has. Argument: dict "root" . "component" "landing" */}}
{{- define "solobill.checkHost" -}}
{{- $component := .component -}}
{{- $values := .root.Values -}}
{{- $host := (index $values $component).host -}}
{{- range $other := list "api" "app" "landing" "docs" -}}
{{- $of := index $values $other -}}
{{- if and $host (ne $other $component) (or (not (hasKey $of "enabled")) $of.enabled) (eq $of.host $host) -}}
{{- fail (printf "set %s.host to a host of its own: %s uses %s" $component $other $host) -}}
{{- end -}}
{{- end -}}
{{- end }}

{{/* Seconds an API pod gets to stop: the drain delay, the 25 seconds of the server and a margin. */}}
{{- define "solobill.terminationGracePeriod" -}}
{{- add (int .Values.api.shutdownDrainSeconds) 30 -}}
{{- end }}
