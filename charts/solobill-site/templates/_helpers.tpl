{{/*
Expand the name of the chart.
*/}}
{{- define "solobill-site.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{/*
Create a default fully qualified app name.
We truncate at 63 chars because some Kubernetes name fields are limited to
this (by the DNS naming spec).
*/}}
{{- define "solobill-site.fullname" -}}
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

{{/*
Create chart name and version as used by the chart label.
*/}}
{{- define "solobill-site.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{/*
Frontend fullname: the release's fullname with "-frontend" appended. The
suffix leaves the plain fullname free for objects that belong to no single
part (the Ingress and the HTTPRoute) and keeps the names of a later waitlist
API ("-api") from colliding with it.
*/}}
{{- define "solobill-site.frontend.fullname" -}}
{{- printf "%s-frontend" (include "solobill-site.fullname" .) | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{/*
Frontend selector labels. Deliberately excludes app.kubernetes.io/version: a
selector must stay stable across an image upgrade, matchLabels is immutable
once a Deployment exists. The name carries the part, so a Service or a
NetworkPolicy of another part of this chart never selects these pods.
*/}}
{{- define "solobill-site.frontend.selectorLabels" -}}
app.kubernetes.io/name: {{ include "solobill-site.name" . }}-frontend
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}

{{/*
Frontend common labels.
*/}}
{{- define "solobill-site.frontend.labels" -}}
helm.sh/chart: {{ include "solobill-site.chart" . }}
{{ include "solobill-site.frontend.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/component: frontend
app.kubernetes.io/part-of: {{ include "solobill-site.name" . }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end -}}

{{/*
Labels of an object that belongs to no single part: the Ingress and the
HTTPRoute.
*/}}
{{- define "solobill-site.release.labels" -}}
helm.sh/chart: {{ include "solobill-site.chart" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/part-of: {{ include "solobill-site.name" . }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end -}}

{{/*
Frontend ServiceAccount name.
*/}}
{{- define "solobill-site.frontend.serviceAccountName" -}}
{{- if .Values.frontend.serviceAccount.create -}}
{{- default (include "solobill-site.frontend.fullname" .) .Values.frontend.serviceAccount.name -}}
{{- else -}}
{{- default "default" .Values.frontend.serviceAccount.name -}}
{{- end -}}
{{- end -}}

{{/*
Build a NetworkPolicy peer list from one of networkPolicy's own scope blocks
(namespaceSelector, podSelector, ipBlock), rendered as YAML and returned as a
string. Empty when the block scopes nothing, which every caller tests for: an
empty string is falsy, so "with" skips it.

  - namespaceSelector and podSelector go into ONE list item, so they are ANDed:
    the peer is "a pod carrying these labels, in a namespace carrying those".
  - ipBlock is its own list item, so it is ORed with the selector peer above.
    The NetworkPolicy API rejects a peer that carries ipBlock alongside a
    selector, so a scope block that sets both means "the selected pods, or this
    CIDR", never "both at once".

Each selector value is a plain label map (a matchLabels block). Callers pass the
block through "default dict", so a block set to null renders as no peer.
*/}}
{{- define "solobill-site.networkPolicy.peers" -}}
{{- $scope := . -}}
{{- $peers := list -}}
{{- $selectorPeer := dict -}}
{{- with $scope.namespaceSelector -}}
{{- $_ := set $selectorPeer "namespaceSelector" (dict "matchLabels" .) -}}
{{- end -}}
{{- with $scope.podSelector -}}
{{- $_ := set $selectorPeer "podSelector" (dict "matchLabels" .) -}}
{{- end -}}
{{- if $selectorPeer -}}
{{- $peers = append $peers $selectorPeer -}}
{{- end -}}
{{- with $scope.ipBlock -}}
{{- if .cidr -}}
{{- $ipBlock := dict "cidr" .cidr -}}
{{- with .except -}}
{{- $_ := set $ipBlock "except" . -}}
{{- end -}}
{{- $peers = append $peers (dict "ipBlock" $ipBlock) -}}
{{- end -}}
{{- end -}}
{{- if $peers -}}
{{- toYaml $peers -}}
{{- end -}}
{{- end -}}

{{/*
The render time guards that belong to the release as a whole. Included by the
Deployment, which always renders, so a guard fires whatever else is on.
*/}}
{{- define "solobill-site.guards" -}}
{{- if and .Values.ingress.enabled .Values.httpRoute.enabled -}}
{{ fail "ingress.enabled and httpRoute.enabled cannot both be true: pick one external route and turn the other off." }}
{{- end -}}
{{- if and (or .Values.ingress.enabled .Values.httpRoute.enabled) (not .Values.trustedProxies) -}}
{{ fail "ingress.enabled or httpRoute.enabled is true but trustedProxies is empty: every client would share one rate limit bucket keyed to the ingress controller's own address. Set trustedProxies to the ingress controller's pod or service CIDR." }}
{{- end -}}
{{- /*
A page link ends up in an href of every visitor's page, so it must be an absolute
http or https URL with a host, no credentials, no query and no fragment, the rule
cmd/site-frontend enforces at startup. The messages name the key only: a URL may
carry a password by mistake, and it must not reach a log.
*/ -}}
{{- range $key, $url := dict "loginUrl" .Values.site.loginUrl "registerUrl" .Values.site.registerUrl -}}
{{- if not (regexMatch `^https?://[^/?#@\s]+(/[^?#\s]*)?$` (toString $url)) -}}
{{ fail (printf "site.%s must be an absolute http or https URL without credentials, query or fragment" $key) }}
{{- end -}}
{{- end -}}
{{- /*
The operator facts of the legal pages. The five required ones must not be
empty, the rule cmd/site-frontend enforces at startup, which also refuses a
placeholder. The message names the key and never a value.
*/ -}}
{{- range $key, $variable := dict "name" "OPERATOR_NAME" "street" "OPERATOR_STREET" "postalCode" "OPERATOR_POSTAL_CODE" "city" "OPERATOR_CITY" "email" "OPERATOR_EMAIL" -}}
{{- if empty (trim (toString (get $.Values.operator $key))) -}}
{{ fail (printf "operator.%s is required: it renders as %s, which the legal pages need, and it has no default because no operator fact lives in the repository" $key $variable) }}
{{- end -}}
{{- end -}}
{{- if eq (printf "%v" .Values.frontend.service.port) (printf "%v" .Values.frontend.adminPort) -}}
{{ fail (printf "frontend.service.port and frontend.adminPort are both %v: the public ingress rule admits any source on that port by default, so the admin port would be reachable from anywhere regardless of networkPolicy.ingress.admin. Set them to different values." .Values.frontend.service.port) }}
{{- end -}}
{{- end -}}
