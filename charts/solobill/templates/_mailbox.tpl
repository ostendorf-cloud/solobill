{{/*
Tenant mailbox hooks (issue #46). deployment.yaml and networkpolicy.yaml
include these templates at a fixed place.

The mail servers are tenant data, stored in the database, not chart values.
This chart only carries the installation wide part: the key that encrypts the
tenants' mail passwords, and the operator's decision about private addresses.

The key is mounted as a file and read through MAILBOX_CREDENTIAL_KEY_FILE,
never rendered as an environment variable, so it does not show in the pod
spec's env, in "kubectl describe" or in a process listing. The Secret is not
created here. mailbox.enabled false renders none of this and the mailbox
routes answer 503.
*/}}

{{/*
solobill.mailbox.secretName is the Secret the key is read from:
mailbox.existingSecret.name, or existingSecret.name when empty.
*/}}
{{- define "solobill.mailbox.secretName" -}}
{{- .Values.mailbox.existingSecret.name | default .Values.existingSecret.name -}}
{{- end -}}

{{/*
solobill.mailbox.mountPath is the directory the key files appear in.
*/}}
{{- define "solobill.mailbox.mountPath" -}}
/var/run/secrets/solobill-mailbox
{{- end -}}

{{/*
solobill.mailbox.guard fails the render for a configuration that would start
a process which can never use its mailbox. The messages name keys only.
*/}}
{{- define "solobill.mailbox.guard" -}}
{{- $m := .Values.mailbox -}}
{{- if $m.enabled -}}
{{- if not $m.existingSecret.credentialKeyKey -}}
{{ fail "mailbox.existingSecret.credentialKeyKey is required while mailbox.enabled is true: it names the key of the Secret that holds the credential key." }}
{{- end -}}
{{- else -}}
{{- if $m.existingSecret.previousCredentialKeyKey -}}
{{ fail "mailbox.existingSecret.previousCredentialKeyKey is set while mailbox.enabled is false: a previous key without a current key is never read." }}
{{- end -}}
{{- end -}}
{{- end -}}

{{/*
solobill.mailbox.env renders the MAILBOX_* container env entries as a YAML
list at column 0. Nothing renders while mailbox.enabled is false, except that
MAILBOX_ALLOW_PRIVATE_TARGETS is never rendered then either: the setting only
means something with a mailbox.
*/}}
{{- define "solobill.mailbox.env" -}}
{{- include "solobill.mailbox.guard" . -}}
{{- $m := .Values.mailbox -}}
{{- if $m.enabled -}}
- name: MAILBOX_CREDENTIAL_KEY_FILE
  value: {{ printf "%s/credential-key" (include "solobill.mailbox.mountPath" .) | quote }}
{{- if $m.existingSecret.previousCredentialKeyKey }}
- name: MAILBOX_CREDENTIAL_KEY_PREVIOUS_FILE
  value: {{ printf "%s/credential-key-previous" (include "solobill.mailbox.mountPath" .) | quote }}
{{- end }}
- name: MAILBOX_ALLOW_PRIVATE_TARGETS
  value: {{ $m.allowPrivateTargets | quote }}
{{- end }}
{{- end -}}

{{/*
solobill.mailbox.volumeMounts renders the read only mount of the key files,
as a YAML list at column 0.
*/}}
{{- define "solobill.mailbox.volumeMounts" -}}
{{- if .Values.mailbox.enabled -}}
- name: mailbox-credentials
  mountPath: {{ include "solobill.mailbox.mountPath" . | quote }}
  readOnly: true
{{- end }}
{{- end -}}

{{/*
solobill.mailbox.volumes renders the Secret volume, as a YAML list at column
0. Only the named keys are projected, under fixed file names. The pod's
fsGroup makes the files readable for the non root user.
*/}}
{{- define "solobill.mailbox.volumes" -}}
{{- $m := .Values.mailbox -}}
{{- if $m.enabled -}}
- name: mailbox-credentials
  secret:
    secretName: {{ include "solobill.mailbox.secretName" . | quote }}
    defaultMode: 0440
    items:
      - key: {{ $m.existingSecret.credentialKeyKey | quote }}
        path: credential-key
      {{- if $m.existingSecret.previousCredentialKeyKey }}
      - key: {{ $m.existingSecret.previousCredentialKeyKey | quote }}
        path: credential-key-previous
      {{- end }}
{{- end }}
{{- end -}}

{{/*
solobill.mailbox.egress renders the NetworkPolicy egress rule for the tenants'
mail servers, as a YAML list at column 0. The servers are tenant data and
unknown to the chart, so the rule is about ports.

The destination is mailbox.egress's own selectors. Left empty it defaults to
every address except the private, loopback, link local, shared, "this
network", protocol assignment, benchmarking, multicast and reserved IPv4
ranges, the same ranges the application refuses (internal/netguard), so a
second layer holds if the application check ever fails. With
mailbox.allowPrivateTargets true the operator has allowed private servers and
an empty destination admits any address on those ports. The default covers
IPv4 only: an IPv6 destination needs its own ipBlock in mailbox.egress.
*/}}
{{- define "solobill.mailbox.egress" -}}
{{- $m := .Values.mailbox -}}
{{- if $m.enabled -}}
{{- $peers := include "solobill.networkPolicy.peers" ($m.egress | default dict) -}}
{{- if and (not $peers) (not $m.allowPrivateTargets) -}}
{{- $peers = toYaml (list (dict "ipBlock" (dict "cidr" "0.0.0.0/0" "except" (list "10.0.0.0/8" "172.16.0.0/12" "192.168.0.0/16" "100.64.0.0/10" "127.0.0.0/8" "169.254.0.0/16" "0.0.0.0/8" "192.0.0.0/24" "198.18.0.0/15" "224.0.0.0/4" "240.0.0.0/4")))) -}}
{{- end -}}
# The tenants' IMAP and SMTP servers (mailbox.enabled).
- ports:
    {{- range $m.egress.ports }}
    - protocol: TCP
      port: {{ . }}
    {{- end }}
  {{- with $peers }}
  to:
    {{- . | nindent 4 }}
  {{- end }}
{{- end -}}
{{- end -}}
