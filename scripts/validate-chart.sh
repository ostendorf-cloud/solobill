#!/usr/bin/env bash
# Copyright 2026 Simon Ostendorf
# SPDX-License-Identifier: Elastic-2.0

# Validates charts/solobill and charts/solobill-site (the second one in the section at the end
# of this file): a must-succeed set for its default values and every documented
# non-default combination, and a must-fail set proving every fail and required guard in its
# templates actually rejects the values it is meant to reject. CI and a local run share the
# exact same logic. The must-succeed combinations below mirror
# charts/solobill/tests/*_test.yaml: default, OIDC enabled, ingress enabled, httpRoute
# enabled, NetworkPolicy fully scoped, NetworkPolicy with its egress half off.
#
# Takes exactly one mode argument:
#   lint        - helm lint over the must-succeed set, then helm template over the must-fail
#                 set, one job per check (Taskfile's lint:helm / CI's helm-lint job)
#   kubeconform - helm template piped into kubeconform, its own job (CI's kubeconform job)
# kept as two modes of one script, not two near-duplicate scripts, so the combinations
# above live in exactly one place.
#
# Mode "lint" also runs a must-fail set (the guard_* arrays below): every render-time
# "fail" guard in charts/solobill/templates, each isolated by satisfying every other
# guard and violating exactly one, run through "helm template" and asserted to fail
# naming that guard. "helm lint" cannot do this job itself: it calls the same funcMap
# fail the templates do, but only logs it at INFO and still exits 0, so a must-fail set
# built on "helm lint" alone would prove nothing about whether a guard still fires.
# charts/solobill/tests/*_test.yaml's own helm-unittest "failedTemplate" assertions
# check the identical guards independently; the two have to agree before either can be
# trusted alone to catch a guard quietly dropped out of both. Two guards have no
# must-fail case here, each for its own reason:
#   - templates/migration-configmap.yaml's "charts/solobill/migrations is empty" fires on
#     the chart's own migrations directory being empty, not on a --set value, so no
#     combination of --set flags isolates it.
#   - templates/deployment.yaml's "replicaCount above 1" is refused by values.schema.json
#     first, and only fires with --skip-schema-validation, which this loop does not pass.
#     Its helm-unittest suite covers it.
# A case that feeds a URL carries the fake token s3cr3tTOKEN as its password, and the loop
# fails when that token shows up in the error text: no message may print the URL.
#
# kubeconform resolves its Kubernetes schemas over the network with its normal default
# behaviour (no local schema clone, no relaxed TLS verification): a CI runner with normal
# internet access reaches raw.githubusercontent.com directly with no further setup needed.
# A second -schema-location, after the default one, adds the community CRDs-catalog
# (https://github.com/datreeio/CRDs-catalog): the default schema set carries no Gateway
# API schemas, and the httpRoute-enabled combination below renders an HTTPRoute.
# kubeconform tries each -schema-location in order and falls through to the next on a
# miss, so every other, non-CRD kind still resolves against the default location first.
set -euo pipefail

mode="${1:?usage: validate-chart.sh <lint|kubeconform>}"

case "$mode" in
  lint | kubeconform) ;;
  *)
    echo "validate-chart: unknown mode '${mode}', expected 'lint' or 'kubeconform'" >&2
    exit 1
    ;;
esac

chart="charts/solobill"

# charts/solobill depends on the library chart ostendorf-netpol, which helm lint and helm
# template need under charts/solobill/charts. This pulls it from the OCI registry named in
# Chart.yaml, so it needs network access to ghcr.io. A copy already in place is kept.
if ! compgen -G "${chart}/charts/ostendorf-netpol-*.tgz" >/dev/null; then
  helm dependency build "${chart}"
fi

# The values every combination needs, must-fail cases included: existingSecret.name,
# config.databaseUrl and config.databaseUser have no usable default and each carries its own
# fail guard, and migrationJob.databaseUser is required whenever the migration Job is enabled
# and must differ from config.databaseUser (see charts/solobill/README.md's "One role, or
# two"). Every template below renders the Deployment, which holds all four guards, so a
# combination missing any of them would fail for that reason rather than its own.
baseline="existingSecret.name=solobill-secrets"
baseline="${baseline},config.databaseUrl=postgres://postgres.example.svc:5432/solobill?sslmode=require"
baseline="${baseline},config.databaseUser=solobill_app,migrationJob.databaseUser=solobill_migrator"

# OIDC is off exactly while config.oidc.issuerUrl is empty, and the other three fields plus
# the client secret key are required together with it. The issuer names no explicit port, so
# templates/networkpolicy.yaml reads it as 443, matching networkPolicy.egress.oidc.port's own
# default.
oidc_valid="existingSecret.oidcClientSecretKey=OIDC_CLIENT_SECRET"
oidc_valid="${oidc_valid},config.oidc.issuerUrl=https://idp.example.com,config.oidc.clientId=solobill"
oidc_valid="${oidc_valid},config.oidc.redirectUrl=https://solobill.example.com/api/v1/auth/oidc/callback"
oidc_valid="${oidc_valid},config.oidc.defaultTenantSlug=acme"

# The two external routing combinations, each valid on its own: ingress enabled with its own
# required config.trustedProxies guard satisfied, httpRoute enabled with both of its own
# required parentRefs fields set and config.trustedProxies set as well. Both also name the
# ingress controller's pods in networkPolicy.ingress.public, which the NetworkPolicy requires
# while a route is on.
public_source="networkPolicy.ingress.public.namespaceSelector.kubernetes\\.io/metadata\\.name=ingress-nginx"
public_source="${public_source},networkPolicy.ingress.public.podSelector.app\\.kubernetes\\.io/name=ingress-nginx"
ingress_valid="${public_source},config.trustedProxies[0]=10.0.0.0/8,ingress.enabled=true,ingress.className=nginx"
ingress_valid="${ingress_valid},ingress.hosts[0].host=solobill.example.org"
httproute_valid="${public_source},config.trustedProxies[0]=10.0.0.0/8,httpRoute.enabled=true,httpRoute.hostnames[0]=solobill.example.org"
httproute_valid="${httproute_valid},httpRoute.parentRefs.name=shared-gateway,httpRoute.parentRefs.namespace=gateway-system"

# Passkeys on, with the relying party and its origin (issue #86).
passkey_valid="config.passkey.rpId=solobill.example.org,config.passkey.origins[0]=https://solobill.example.org"

# The NetworkPolicy renders on the default values already (networkPolicy.enabled defaults to
# true), so this combination is the one where every optional scope block is actually set: an
# admin peer, so the admin-port ingress rule renders at all, a public peer, an in-cluster
# PostgreSQL destination and an off-cluster one through an ipBlock in the same rule.
networkpolicy_scoped="networkPolicy.ingress.admin.namespaceSelector.kubernetes\\.io/metadata\\.name=monitoring"
networkpolicy_scoped="${networkpolicy_scoped},networkPolicy.ingress.admin.podSelector.app\\.kubernetes\\.io/name=prometheus"
networkpolicy_scoped="${networkpolicy_scoped},networkPolicy.ingress.public.namespaceSelector.kubernetes\\.io/metadata\\.name=ingress-nginx"
networkpolicy_scoped="${networkpolicy_scoped},networkPolicy.egress.postgres.namespaceSelector.kubernetes\\.io/metadata\\.name=postgres"
networkpolicy_scoped="${networkpolicy_scoped},networkPolicy.egress.postgres.ipBlock.cidr=203.0.113.7/32"

names=(
  "default values"
  "oidc enabled"
  "ingress enabled"
  "httpRoute enabled"
  "networkPolicy fully scoped"
  "networkPolicy with the egress half off"
  "passkeys enabled behind an ingress"
  "ServiceMonitor and scraper rule on"
)

# Each entry is one combination's --set arguments, matching the corresponding
# charts/solobill/tests/*_test.yaml suite's "set:" block, always layered on top of baseline
# above.
sets=(
  "${baseline}"
  "${baseline},${oidc_valid}"
  "${baseline},${ingress_valid}"
  "${baseline},${httproute_valid}"
  "${baseline},${oidc_valid},${networkpolicy_scoped}"
  "${baseline},networkPolicy.egress.enabled=false"
  "${baseline},${ingress_valid},${passkey_valid}"
  "${baseline},metrics.serviceMonitor.enabled=true,metrics.serviceMonitor.interval=30s,metrics.serviceMonitor.labels.release=prometheus"
)

# kubeconform's default schema location carries no Gateway API schemas. This second
# location is only consulted for a kind the first one misses, HTTPRoute included; see
# this file's own header comment.
gateway_api_schema_location='https://raw.githubusercontent.com/datreeio/CRDs-catalog/main/{{.Group}}/{{.ResourceKind}}_{{.ResourceAPIVersion}}.json'

for i in "${!names[@]}"; do
  name="${names[$i]}"
  set_args="${sets[$i]}"

  echo "==> validating combination (${mode}): ${name}"

  case "$mode" in
    lint)
      if ! helm lint "${chart}" --set "${set_args}"; then
        echo "validate-chart: helm lint failed for combination: ${name}" >&2
        exit 1
      fi
      ;;
    kubeconform)
      if ! helm template "${chart}" --set "${set_args}" |
        kubeconform -strict -summary \
          -schema-location default \
          -schema-location "${gateway_api_schema_location}"; then
        echo "validate-chart: kubeconform failed for combination: ${name}" >&2
        exit 1
      fi
      ;;
  esac
done

echo "all combinations valid (${mode})"

if [ "$mode" = "lint" ]; then
  # A leading zero in the object store port must render as the integer 8333. "08333" is not a
  # valid YAML number, and the unit test for it passes with and without the fix, so this check
  # reads the rendered egress rule itself.
  echo "==> validating render: object store port with a leading zero"
  if ! rendered=$(helm template "${chart}" \
    --set "${baseline},objectStore.endpoint=http://s3.example.svc:08333,objectStore.bucket=solobill" 2>&1); then
    echo "validate-chart: the object store port with a leading zero did not render" >&2
    echo "${rendered}" >&2
    exit 1
  fi
  if ! grep -qE '^ +port: 8333$' <<<"${rendered}"; then
    echo "validate-chart: the object store egress rule does not render port: 8333 for :08333" >&2
    exit 1
  fi

  # Each entry below is one guard's own --set arguments: every other guard's
  # requirement is satisfied, and exactly one is violated. That isolation is what
  # makes the assertion below mean something - if the guard under test were
  # deleted, this same combination would render clean (or fail for an unrelated
  # reason with a different message), and either way the grep below would no
  # longer find the expected text, turning this target red.
  guard_names=(
    "ingress.enabled and httpRoute.enabled both true"
    "config.databaseUrl empty"
    "config.databaseUser empty"
    "existingSecret.name empty"
    "migrationJob.databaseUser empty"
    "migrationJob.databaseUser equals config.databaseUser"
    "ingress.enabled true, config.trustedProxies empty"
    "httpRoute.enabled true, httpRoute.parentRefs.name empty"
    "httpRoute.enabled true, httpRoute.parentRefs.namespace empty"
    "config.databaseUrl port mismatching networkPolicy.egress.postgres.port"
    "config.oidc.issuerUrl port mismatching networkPolicy.egress.oidc.port"
    "config.databaseUrl names a non-numeric port in its \"port\" query parameter"
    "config.databaseUrl names a non-numeric port in its host part"
    "config.oidc.issuerUrl names a non-numeric port in its \"port\" query parameter"
    "config.oidc.issuerUrl names a non-numeric port in its host part"
    "networkPolicy.egress.postgres.port empty while egress enabled"
    "networkPolicy.egress.oidc.port empty while egress enabled"
    "service.port equals adminPort"
    "httpRoute.enabled true, config.trustedProxies empty"
    "config.passkey.rpId set, config.passkey.origins empty"
    "config.sessionAllowPlainHttp true behind an ingress"
    "config.databaseUrl port outside 1 to 65535"
    "config.oidc.issuerUrl port outside 1 to 65535"
    "objectStore.endpoint set, objectStore.bucket empty"
    "objectStore.endpoint carries user info"
    "objectStore.endpoint names a non-numeric port in its host part"
    "objectStore.endpoint holds a bad percent escape"
    "config.databaseUrl holds a bad percent escape"
    "config.databaseUrl holds whitespace"
    "config.oidc.issuerUrl holds a bad percent escape"
    "config.databaseUrl holds a DEL character"
    "config.databaseUrl holds a caret in its password"
    "config.databaseUrl holds an unclosed bracket"
    "objectStore.endpoint names a scheme this chart knows no port for"
    "objectStore.endpoint names no scheme"
    "config.oidc.issuerUrl holds a second colon in its host"
    "config.databaseUrl is scheme-relative"
    "frontend.service.port equals frontend.adminPort"
    "objectStore.endpoint port outside 1 to 65535"
    "objectStore.endpoint port too large for an integer"
    "ingress.enabled true, networkPolicy.ingress.public empty"
    "httpRoute.enabled true, networkPolicy.ingress.public empty"
    "config.trustedProxies names a range with the prefix length 0"
    "config.trustedProxies names an IPv6 range with the prefix length 0 after a comma"
    "networkPolicy.ingress.public.ipBlock.cidr has the prefix length 0"
    "networkPolicy.ingress.admin.ipBlock.cidr has the prefix length 0"
    "config.trustedProxies names the prefix length 0 followed by a vertical tab"
    "config.trustedProxies names the prefix length 0 followed by U+0085"
    "config.trustedProxies names the prefix length 0 followed by U+00A0"
    "metrics.serviceMonitor.enabled true, networkPolicy.scraper.from empty"
  )

  # The DEL character (U+007F), set through printf: bash's $'\x7f' next to a quoted string
  # adds a stray U+0001 in front of it, which would make that case reject for the wrong
  # character.
  del=$(printf '\177')

  # Characters the application trims around a trusted proxy entry: a vertical tab, U+0085
  # and U+00A0. A prefix length 0 followed by one of them must still be refused. Set
  # through printf for the same reason as the DEL character above. The site section
  # below reuses these.
  vt=$(printf '\013')
  nel=$(printf '\302\205')
  nbsp=$(printf '\302\240')

  guard_sets=(
    "existingSecret.name=solobill-secrets,config.databaseUrl=postgres://postgres.example.svc:5432/solobill?sslmode=require,config.databaseUser=solobill_app,migrationJob.databaseUser=solobill_migrator,config.trustedProxies[0]=10.0.0.0/8,ingress.enabled=true,ingress.className=nginx,${public_source},httpRoute.enabled=true,httpRoute.parentRefs.name=shared-gateway,httpRoute.parentRefs.namespace=gateway-system"
    "existingSecret.name=solobill-secrets,config.databaseUrl=,config.databaseUser=solobill_app,migrationJob.databaseUser=solobill_migrator"
    "existingSecret.name=solobill-secrets,config.databaseUrl=postgres://postgres.example.svc:5432/solobill?sslmode=require,config.databaseUser=,migrationJob.databaseUser=solobill_migrator"
    "existingSecret.name=,config.databaseUrl=postgres://postgres.example.svc:5432/solobill?sslmode=require,config.databaseUser=solobill_app,migrationJob.databaseUser=solobill_migrator"
    "existingSecret.name=solobill-secrets,config.databaseUrl=postgres://postgres.example.svc:5432/solobill?sslmode=require,config.databaseUser=solobill_app,migrationJob.databaseUser="
    "existingSecret.name=solobill-secrets,config.databaseUrl=postgres://postgres.example.svc:5432/solobill?sslmode=require,config.databaseUser=solobill_app,migrationJob.databaseUser=solobill_app"
    "existingSecret.name=solobill-secrets,config.databaseUrl=postgres://postgres.example.svc:5432/solobill?sslmode=require,config.databaseUser=solobill_app,migrationJob.databaseUser=solobill_migrator,${public_source},ingress.enabled=true,ingress.className=nginx"
    "existingSecret.name=solobill-secrets,config.databaseUrl=postgres://postgres.example.svc:5432/solobill?sslmode=require,config.databaseUser=solobill_app,migrationJob.databaseUser=solobill_migrator,config.trustedProxies[0]=10.0.0.0/8,${public_source},httpRoute.enabled=true,httpRoute.parentRefs.name=,httpRoute.parentRefs.namespace=gateway-system"
    "existingSecret.name=solobill-secrets,config.databaseUrl=postgres://postgres.example.svc:5432/solobill?sslmode=require,config.databaseUser=solobill_app,migrationJob.databaseUser=solobill_migrator,config.trustedProxies[0]=10.0.0.0/8,${public_source},httpRoute.enabled=true,httpRoute.parentRefs.name=shared-gateway,httpRoute.parentRefs.namespace="
    "existingSecret.name=solobill-secrets,config.databaseUrl=postgres://postgres.example.svc:6432/solobill?sslmode=require,config.databaseUser=solobill_app,migrationJob.databaseUser=solobill_migrator"
    "existingSecret.name=solobill-secrets,config.databaseUrl=postgres://postgres.example.svc:5432/solobill?sslmode=require,config.databaseUser=solobill_app,migrationJob.databaseUser=solobill_migrator,config.oidc.issuerUrl=http://keycloak.identity.svc.cluster.local:8080/realms/solobill"
    "existingSecret.name=solobill-secrets,config.databaseUrl=postgres://postgres.example.svc/solobill?sslmode=require&port=abc,config.databaseUser=solobill_app,migrationJob.databaseUser=solobill_migrator"
    "existingSecret.name=solobill-secrets,config.databaseUrl=postgres://postgres.example.svc:abc/solobill?sslmode=require,config.databaseUser=solobill_app,migrationJob.databaseUser=solobill_migrator"
    "existingSecret.name=solobill-secrets,config.databaseUrl=postgres://postgres.example.svc:5432/solobill?sslmode=require,config.databaseUser=solobill_app,migrationJob.databaseUser=solobill_migrator,config.oidc.issuerUrl=https://idp.example.com/realms/solobill?port=abc"
    "existingSecret.name=solobill-secrets,config.databaseUrl=postgres://postgres.example.svc:5432/solobill?sslmode=require,config.databaseUser=solobill_app,migrationJob.databaseUser=solobill_migrator,config.oidc.issuerUrl=https://idp.example.com:abc/realms/solobill"
    "existingSecret.name=solobill-secrets,config.databaseUrl=postgres://postgres.example.svc:5432/solobill?sslmode=require,config.databaseUser=solobill_app,migrationJob.databaseUser=solobill_migrator,networkPolicy.egress.postgres.port=null"
    "existingSecret.name=solobill-secrets,config.databaseUrl=postgres://postgres.example.svc:5432/solobill?sslmode=require,config.databaseUser=solobill_app,migrationJob.databaseUser=solobill_migrator,networkPolicy.egress.oidc.port=null"
    "existingSecret.name=solobill-secrets,config.databaseUrl=postgres://postgres.example.svc:5432/solobill?sslmode=require,config.databaseUser=solobill_app,migrationJob.databaseUser=solobill_migrator,service.port=8081"
    "existingSecret.name=solobill-secrets,config.databaseUrl=postgres://postgres.example.svc:5432/solobill?sslmode=require,config.databaseUser=solobill_app,migrationJob.databaseUser=solobill_migrator,${public_source},httpRoute.enabled=true,httpRoute.parentRefs.name=shared-gateway,httpRoute.parentRefs.namespace=gateway-system"
    "existingSecret.name=solobill-secrets,config.databaseUrl=postgres://postgres.example.svc:5432/solobill?sslmode=require,config.databaseUser=solobill_app,migrationJob.databaseUser=solobill_migrator,config.passkey.rpId=solobill.example.org"
    "existingSecret.name=solobill-secrets,config.databaseUrl=postgres://postgres.example.svc:5432/solobill?sslmode=require,config.databaseUser=solobill_app,migrationJob.databaseUser=solobill_migrator,config.trustedProxies[0]=10.0.0.0/8,${public_source},ingress.enabled=true,ingress.className=nginx,config.sessionAllowPlainHttp=true"
    "existingSecret.name=solobill-secrets,config.databaseUrl=postgres://postgres.example.svc:65536/solobill?sslmode=require,config.databaseUser=solobill_app,migrationJob.databaseUser=solobill_migrator"
    "existingSecret.name=solobill-secrets,config.databaseUrl=postgres://postgres.example.svc:5432/solobill?sslmode=require,config.databaseUser=solobill_app,migrationJob.databaseUser=solobill_migrator,config.oidc.issuerUrl=https://idp.example.com:0/realms/solobill"
    "${baseline},objectStore.endpoint=http://s3.example.svc:8333,objectStore.bucket="
    "${baseline},objectStore.endpoint=http://key:s3cr3tTOKEN@s3.example.svc:8333,objectStore.bucket=solobill"
    "${baseline},objectStore.endpoint=http://s3.example.svc:abc,objectStore.bucket=solobill"
    "${baseline},objectStore.endpoint=http://s3.example.svc:8333/%zz,objectStore.bucket=solobill"
    "existingSecret.name=solobill-secrets,config.databaseUrl=postgres://u:s3cr3tTOKEN@postgres.example.svc:5432/solobill?x=%zz,config.databaseUser=solobill_app,migrationJob.databaseUser=solobill_migrator"
    "existingSecret.name=solobill-secrets,config.databaseUrl=postgres://u:s3cr3tTOKEN@post gres.example.svc:5432/solobill,config.databaseUser=solobill_app,migrationJob.databaseUser=solobill_migrator"
    "${baseline},config.oidc.issuerUrl=https://u:s3cr3tTOKEN@idp.example.com/realms/%zz"
    "existingSecret.name=solobill-secrets,config.databaseUrl=postgres://u:s3cr3tTOKEN@postgres.example.svc:5432/solobill${del},config.databaseUser=solobill_app,migrationJob.databaseUser=solobill_migrator"
    "existingSecret.name=solobill-secrets,config.databaseUrl=postgres://u:s3cr^3tTOKEN@postgres.example.svc:5432/solobill,config.databaseUser=solobill_app,migrationJob.databaseUser=solobill_migrator"
    "existingSecret.name=solobill-secrets,config.databaseUrl=postgres://u:s3cr3tTOKEN@[::1:5432/solobill,config.databaseUser=solobill_app,migrationJob.databaseUser=solobill_migrator"
    "${baseline},objectStore.endpoint=ftp://s3.example.svc,objectStore.bucket=solobill"
    "${baseline},objectStore.endpoint=s3.example.svc,objectStore.bucket=solobill"
    "${baseline},config.oidc.issuerUrl=https://u:s3cr3tTOKEN@::1/realms/solobill"
    "existingSecret.name=solobill-secrets,config.databaseUrl=//u:s3cr3tTOKEN@postgres.example.svc:abc/solobill,config.databaseUser=solobill_app,migrationJob.databaseUser=solobill_migrator"
    "${baseline},frontend.adminPort=8080"
    "${baseline},objectStore.endpoint=http://s3.example.svc:65536,objectStore.bucket=solobill"
    "${baseline},objectStore.endpoint=http://s3.example.svc:99999999999999999999,objectStore.bucket=solobill"
    "${baseline},config.trustedProxies[0]=10.0.0.0/8,ingress.enabled=true,ingress.className=nginx"
    "${baseline},config.trustedProxies[0]=10.0.0.0/8,httpRoute.enabled=true,httpRoute.parentRefs.name=shared-gateway,httpRoute.parentRefs.namespace=gateway-system"
    "${baseline},config.trustedProxies[0]=0.0.0.0/0"
    "${baseline},config.trustedProxies[0]=10.0.0.0/8\\,::/0"
    "${baseline},networkPolicy.ingress.public.ipBlock.cidr=0.0.0.0/0"
    "${baseline},networkPolicy.ingress.admin.ipBlock.cidr=0.0.0.0/0"
    "${baseline},config.trustedProxies[0]=0.0.0.0/0${vt}"
    "${baseline},config.trustedProxies[0]=0.0.0.0/0${nel}"
    "${baseline},config.trustedProxies[0]=0.0.0.0/0${nbsp}"
    "${baseline},metrics.serviceMonitor.enabled=true,networkPolicy.scraper.from=null"
  )

  # The distinctive lead sentence of each guard's own fail message (see
  # charts/solobill/templates/deployment.yaml, templates/httproute.yaml and
  # templates/networkpolicy.yaml), not the full text: enough to tell the guards
  # apart and to prove this specific guard fired, short enough to survive a
  # reworded explanation. The two port-comparison guards below are matched on
  # the text before the port numbers they interpolate, not the numbers
  # themselves. The port-range guards (a URL port outside 1 to 65535) name
  # their key only and interpolate nothing.
  guard_messages=(
    "ingress.enabled and httpRoute.enabled cannot both be true"
    "config.databaseUrl is required"
    "config.databaseUser is required"
    "existingSecret.name is required"
    "migrationJob.databaseUser is required when migrationJob.enabled is true"
    "migrationJob.databaseUser must not equal config.databaseUser"
    "ingress.enabled is true but config.trustedProxies is empty"
    "httpRoute.parentRefs.name is required when httpRoute.enabled is true"
    "httpRoute.parentRefs.namespace is required when httpRoute.enabled is true"
    "config.databaseUrl names port"
    "config.oidc.issuerUrl names port"
    "in its \"port\" query parameter"
    "in its host part"
    "in its \"port\" query parameter"
    "in its host part"
    "networkPolicy.egress.postgres.port is required while networkPolicy.egress.enabled is true"
    "networkPolicy.egress.oidc.port is required while networkPolicy.egress.enabled is true"
    "service.port and adminPort are both"
    "httpRoute.enabled is true but config.trustedProxies is empty"
    "config.passkey.rpId is set but config.passkey.origins is empty"
    "config.sessionAllowPlainHttp is true with an ingress or a gateway in front"
    "config.databaseUrl names a port outside 1 to 65535"
    "config.oidc.issuerUrl names a port outside 1 to 65535"
    "objectStore.bucket is required when objectStore.endpoint is set"
    "objectStore.endpoint must be an http or https URL with a host, scheme and host only"
    "objectStore.endpoint has a non-numeric port in its host part"
    "objectStore.endpoint is not a valid URL"
    "config.databaseUrl is not a valid URL"
    "config.databaseUrl is not a valid URL"
    "config.oidc.issuerUrl is not a valid URL"
    "config.databaseUrl is not a valid URL"
    "config.databaseUrl is not a valid URL"
    "config.databaseUrl is not a valid URL"
    "objectStore.endpoint names no scheme this chart knows a port for"
    "objectStore.endpoint names no scheme this chart knows a port for"
    "config.oidc.issuerUrl has a non-numeric port in its host part"
    "config.databaseUrl is not a valid URL"
    "frontend.service.port and frontend.adminPort are both"
    "objectStore.endpoint names a port outside 1 to 65535"
    "objectStore.endpoint names a port outside 1 to 65535"
    "networkPolicy.ingress.public is empty while ingress.enabled or httpRoute.enabled is true"
    "networkPolicy.ingress.public is empty while ingress.enabled or httpRoute.enabled is true"
    "at '/config/trustedProxies/0': 'not' failed"
    "at '/config/trustedProxies/0': 'not' failed"
    "at '/networkPolicy/ingress/public/ipBlock/cidr': 'not' failed"
    "at '/networkPolicy/ingress/admin/ipBlock/cidr': 'not' failed"
    "at '/config/trustedProxies/0': 'not' failed"
    "at '/config/trustedProxies/0': 'not' failed"
    "at '/config/trustedProxies/0': 'not' failed"
    "networkPolicy.scraper.from must name the scraper"
  )

  for i in "${!guard_names[@]}"; do
    name="${guard_names[$i]}"
    set_args="${guard_sets[$i]}"
    message="${guard_messages[$i]}"

    echo "==> validating guard (must fail): ${name}"

    if output=$(helm template "${chart}" --set "${set_args}" 2>&1); then
      echo "validate-chart: guard did not fire, expected this combination to fail the render: ${name}" >&2
      echo "rendered output:" >&2
      echo "${output}" >&2
      exit 1
    fi

    if ! grep -qF "${message}" <<<"${output}"; then
      echo "validate-chart: combination failed, but not naming the guard under test: ${name}" >&2
      echo "expected the render's error to contain: ${message}" >&2
      echo "actual output:" >&2
      echo "${output}" >&2
      exit 1
    fi

    # No case may print the URL it was given. The fake token s3cr3tTOKEN stands for a
    # password. This branch does not echo the output, which would carry the token. The two
    # branches above echo it, they only run while a guard is broken.
    if grep -qF "s3cr3tTOKEN" <<<"${output}"; then
      echo "validate-chart: the error text prints the URL (the fake token is in it): ${name}" >&2
      exit 1
    fi
  done

  echo "all guards fail as expected, each naming itself (lint)"
fi

# ---------------------------------------------------------------------------------------------
# charts/solobill-site: the marketing site's own chart. The same two modes, the same shape: a
# must-succeed set mirroring charts/solobill-site/tests/*_test.yaml, and, in lint mode, a
# must-fail set with one case per render-time guard and per schema rule on the page links.
# The five operator facts are required and have no default, so every combination that is meant
# to render starts from an invented operator.
# ---------------------------------------------------------------------------------------------
site_chart="charts/solobill-site"

# An invented operator on the reserved example domain, the five required facts. A must-succeed
# combination and a must-fail combination that tests another guard both carry it, so exactly one
# requirement is violated at a time.
site_operator="operator.name=Example Operator GmbH,operator.street=Sample Street 1,operator.postalCode=00000"
site_operator="${site_operator},operator.city=Sampletown,operator.email=legal@example.com"

# The two external routes, each valid on its own: trustedProxies set, because both routes
# require it, networkPolicy.ingress.public naming the ingress controller's pods, because the
# NetworkPolicy requires it while a route is on, and for the HTTPRoute both parentRefs fields.
site_public_source="networkPolicy.ingress.public.namespaceSelector.kubernetes\\.io/metadata\\.name=ingress-nginx"
site_public_source="${site_public_source},networkPolicy.ingress.public.podSelector.app\\.kubernetes\\.io/name=ingress-nginx"
site_ingress_valid="${site_public_source},trustedProxies[0]=10.0.0.0/8,ingress.enabled=true,ingress.className=nginx"
site_ingress_valid="${site_ingress_valid},ingress.hosts[0].host=solobill.example.org"
site_httproute_valid="${site_public_source},trustedProxies[0]=10.0.0.0/8,httpRoute.enabled=true,httpRoute.hostnames[0]=solobill.example.org"
site_httproute_valid="${site_httproute_valid},httpRoute.parentRefs.name=shared-gateway,httpRoute.parentRefs.namespace=gateway-system"

site_names=(
  "site: default values"
  "site: ingress enabled"
  "site: httpRoute enabled"
  "site: registration open with its own links"
  "site: networkPolicy scoped"
  "site: networkPolicy with the egress half off"
)

site_sets=(
  "site.registrationEnabled=false"
  "${site_ingress_valid}"
  "${site_httproute_valid}"
  "site.registrationEnabled=true,site.loginUrl=https://app.example.org/signin,site.registerUrl=https://app.example.org/signup"
  "networkPolicy.ingress.admin.namespaceSelector.kubernetes\\.io/metadata\\.name=monitoring,networkPolicy.ingress.public.ipBlock.cidr=10.0.0.0/8"
  "networkPolicy.egress.enabled=false"
)

for i in "${!site_names[@]}"; do
  name="${site_names[$i]}"
  set_args="${site_operator},${site_sets[$i]}"

  echo "==> validating combination (${mode}): ${name}"

  case "$mode" in
    lint)
      if ! helm lint "${site_chart}" --set "${set_args}"; then
        echo "validate-chart: helm lint failed for combination: ${name}" >&2
        exit 1
      fi
      ;;
    kubeconform)
      if ! helm template "${site_chart}" --set "${set_args}" |
        kubeconform -strict -summary \
          -schema-location default \
          -schema-location "${gateway_api_schema_location}"; then
        echo "validate-chart: kubeconform failed for combination: ${name}" >&2
        exit 1
      fi
      ;;
  esac
done

echo "all site combinations valid (${mode})"

if [ "$mode" = "lint" ]; then
  # Same isolation rule as the guards above: every other requirement is satisfied and exactly
  # one is violated. A template guard checks the page links, not the schema: a link with
  # credentials, a query, a relative path or a javascript scheme ends up in an href of every
  # visitor's page, and cmd/site-frontend refuses to start on it. The last four cases are
  # values.schema.json rules on the pod security settings, matched by the key path the
  # schema error names.
  site_guard_names=(
    "ingress.enabled and httpRoute.enabled both true"
    "ingress.enabled true, trustedProxies empty"
    "httpRoute.enabled true, trustedProxies empty"
    "ingress.enabled true, networkPolicy.ingress.public empty"
    "httpRoute.enabled true, networkPolicy.ingress.public empty"
    "trustedProxies names a range with the prefix length 0"
    "trustedProxies names an IPv6 range with the prefix length 0 after a comma"
    "networkPolicy.ingress.public.ipBlock.cidr has the prefix length 0"
    "networkPolicy.ingress.admin.ipBlock.cidr has the prefix length 0"
    "trustedProxies names the prefix length 0 followed by a vertical tab"
    "trustedProxies names the prefix length 0 followed by U+0085"
    "trustedProxies names the prefix length 0 followed by U+00A0"
    "httpRoute.enabled true, httpRoute.parentRefs.name empty"
    "httpRoute.enabled true, httpRoute.parentRefs.namespace empty"
    "frontend.service.port equals frontend.adminPort"
    "site.loginUrl carries credentials"
    "site.registerUrl carries a query"
    "site.loginUrl has a javascript scheme"
    "site.registerUrl is relative"
    "operator is not set at all"
    "operator.email is empty"
    "operator.city is blank"
    "securityContext.capabilities.drop is empty"
    "securityContext.capabilities.drop lacks ALL"
    "podSecurityContext.seccompProfile.type is Unconfined"
    "podSecurityContext.seccompProfile is removed"
  )

  site_guard_sets=(
    "${site_ingress_valid},httpRoute.enabled=true,httpRoute.parentRefs.name=shared-gateway,httpRoute.parentRefs.namespace=gateway-system"
    "${site_public_source},ingress.enabled=true,ingress.className=nginx"
    "${site_public_source},httpRoute.enabled=true,httpRoute.parentRefs.name=shared-gateway,httpRoute.parentRefs.namespace=gateway-system"
    "trustedProxies[0]=10.0.0.0/8,ingress.enabled=true,ingress.className=nginx"
    "trustedProxies[0]=10.0.0.0/8,httpRoute.enabled=true,httpRoute.parentRefs.name=shared-gateway,httpRoute.parentRefs.namespace=gateway-system"
    "trustedProxies[0]=0.0.0.0/0"
    "trustedProxies[0]=10.0.0.0/8\\,::/0"
    "networkPolicy.ingress.public.ipBlock.cidr=0.0.0.0/0"
    "networkPolicy.ingress.admin.ipBlock.cidr=0.0.0.0/0"
    "trustedProxies[0]=0.0.0.0/0${vt}"
    "trustedProxies[0]=0.0.0.0/0${nel}"
    "trustedProxies[0]=0.0.0.0/0${nbsp}"
    "${site_public_source},trustedProxies[0]=10.0.0.0/8,httpRoute.enabled=true,httpRoute.parentRefs.name=,httpRoute.parentRefs.namespace=gateway-system"
    "${site_public_source},trustedProxies[0]=10.0.0.0/8,httpRoute.enabled=true,httpRoute.parentRefs.name=shared-gateway,httpRoute.parentRefs.namespace="
    "frontend.adminPort=8080"
    "site.loginUrl=https://u:s3cr3tTOKEN@app.solobill.de/login"
    "site.registerUrl=https://app.solobill.de/register?ref=site"
    "site.loginUrl=javascript:alert(1)"
    "site.registerUrl=/register"
    "frontend.replicaCount=1"
    "${site_operator},operator.email="
    "${site_operator},operator.city=   "
    "securityContext.capabilities.drop={}"
    "securityContext.capabilities.drop[0]=NET_RAW"
    "podSecurityContext.seccompProfile.type=Unconfined"
    "podSecurityContext.seccompProfile=null"
  )

  site_guard_messages=(
    "ingress.enabled and httpRoute.enabled cannot both be true"
    "ingress.enabled or httpRoute.enabled is true but trustedProxies is empty"
    "ingress.enabled or httpRoute.enabled is true but trustedProxies is empty"
    "networkPolicy.ingress.public is empty while ingress.enabled or httpRoute.enabled is true"
    "networkPolicy.ingress.public is empty while ingress.enabled or httpRoute.enabled is true"
    "at '/trustedProxies/0': 'not' failed"
    "at '/trustedProxies/0': 'not' failed"
    "at '/networkPolicy/ingress/public/ipBlock/cidr': 'not' failed"
    "at '/networkPolicy/ingress/admin/ipBlock/cidr': 'not' failed"
    "at '/trustedProxies/0': 'not' failed"
    "at '/trustedProxies/0': 'not' failed"
    "at '/trustedProxies/0': 'not' failed"
    "httpRoute.parentRefs.name is required when httpRoute.enabled is true"
    "httpRoute.parentRefs.namespace is required when httpRoute.enabled is true"
    "frontend.service.port and frontend.adminPort are both"
    "site.loginUrl must be an absolute http or https URL"
    "site.registerUrl must be an absolute http or https URL"
    "site.loginUrl must be an absolute http or https URL"
    "site.registerUrl must be an absolute http or https URL"
    "operator.city is required"
    "operator.email is required"
    "operator.city is required"
    "at '/securityContext/capabilities/drop': no items match contains schema"
    "at '/securityContext/capabilities/drop': no items match contains schema"
    "at '/podSecurityContext/seccompProfile/type': value must be 'RuntimeDefault'"
    "at '/podSecurityContext': missing property 'seccompProfile'"
  )

  for i in "${!site_guard_names[@]}"; do
    name="${site_guard_names[$i]}"
    set_args="${site_guard_sets[$i]}"
    # Every case but the operator ones carries a valid operator. The operator cases name their
    # own, so the one violated requirement is the one under test.
    case "$name" in
      operator*) ;;
      *) set_args="${site_operator},${set_args}" ;;
    esac
    message="${site_guard_messages[$i]}"

    echo "==> validating site guard (must fail): ${name}"

    if output=$(helm template "${site_chart}" --set "${set_args}" 2>&1); then
      echo "validate-chart: site guard did not fire, expected this combination to fail the render: ${name}" >&2
      echo "rendered output:" >&2
      echo "${output}" >&2
      exit 1
    fi

    if ! grep -qF "${message}" <<<"${output}"; then
      echo "validate-chart: combination failed, but not naming the guard under test: ${name}" >&2
      echo "expected the render's error to contain: ${message}" >&2
      echo "actual output:" >&2
      echo "${output}" >&2
      exit 1
    fi

    # The link with credentials carries the fake token s3cr3tTOKEN: no message may print it.
    if grep -qF "s3cr3tTOKEN" <<<"${output}"; then
      echo "validate-chart: the error text prints the URL (the fake token is in it): ${name}" >&2
      exit 1
    fi
  done

  echo "all site guards fail as expected, each naming itself (lint)"
fi
