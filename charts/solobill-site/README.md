# solobill-site

Installs the solobill marketing site on a Kubernetes cluster.

The site is the prerendered Vue build of `landing/`, served by `cmd/site-frontend` (govue's
`frontend` package in prerendered mode). The chart is separate from `charts/solobill` on purpose
(`docs/adr/0002-site-own-deployment.md`): both are released under one tag, but installed, scaled
and rolled back on their own.

## Parts

| Part | Image | Objects | Values |
| --- | --- | --- | --- |
| Frontend | `ghcr.io/ostendorf-cloud/solobill-site-frontend` | `<release>-solobill-site-frontend` | `frontend.*` |

- One `Deployment`, one `Service`, one `ServiceAccount` and one `NetworkPolicy`.
- The site holds no secret, keeps no state, writes nothing and opens no connection.
- It scales freely through `frontend.replicaCount`.
- It runs as uid `65532` with a read only root filesystem, no capabilities and a `RuntimeDefault`
  seccomp profile. The schema rejects `runAsNonRoot: false`, a seccomp profile other than
  `RuntimeDefault`, a missing seccomp profile, a writable root filesystem, privilege escalation and
  a capabilities `drop` list without `ALL`. It does not pin the uid.
- A later waitlist API (`-api`) gets its own objects in this chart. The `-frontend` suffix keeps
  their names apart.

## Prerequisites

- A Kubernetes cluster. The chart declares no minimum version.
- Only if `httpRoute.enabled` is set: the Gateway API CRDs and a running `Gateway` whose listener
  allows this release's namespace. This chart ships neither.
- Only if `ingress.enabled` is set: an ingress controller.
- A CNI that enforces `NetworkPolicy`. Without one the object is stored and nothing is enforced.

## Installing

```sh
helm install solobill-site oci://ghcr.io/ostendorf-cloud/charts/solobill-site \
  --version <version> \
  --namespace solobill \
  --set-string operator.name="<name>" \
  --set-string operator.street="<street>" \
  --set-string operator.postalCode="<postal code>" \
  --set-string operator.city="<city>" \
  --set-string operator.email="<email>" \
  --set site.registrationEnabled=true
```

- The five `operator` values are required, see Operator facts below.
- The namespace comes from the release, never from a template.
- A default install renders no external route. Pick `ingress` or `httpRoute`, not both.
- Both routes need `trustedProxies`. Behind a proxy every client would otherwise share one rate
  limit bucket keyed to the proxy's own address. The render fails when it is empty.
- `trustedProxies` lists the pods of the ingress controller or of the Gateway data plane. It does
  not list the whole pod range: every address in a trusted range can forge `X-Forwarded-For`.
  The schema refuses any range with the prefix length 0, IPv4 and IPv6, in any list position.
- Both routes also need `networkPolicy.ingress.public`, set to the same controller or Gateway
  pods. The render fails when it is empty while the policy is enabled.

Ingress example:

```yaml
trustedProxies:
  - 10.42.1.0/24
networkPolicy:
  ingress:
    public:
      namespaceSelector:
        kubernetes.io/metadata.name: ingress-nginx
      podSelector:
        app.kubernetes.io/name: ingress-nginx
ingress:
  enabled: true
  className: nginx
  hosts:
    - host: solobill.de
  tls:
    - secretName: solobill-de-tls
      hosts:
        - solobill.de
```

HTTPRoute example:

```yaml
trustedProxies:
  - 10.42.1.0/24
networkPolicy:
  ingress:
    public:
      namespaceSelector:
        kubernetes.io/metadata.name: gateway-system
httpRoute:
  enabled: true
  hostnames:
    - solobill.de
  parentRefs:
    name: public
    namespace: gateway-system
```

- An `Ingress` carries its own `tls` block, so the chart owns that certificate configuration.
- An `HTTPRoute` has no `tls` field. TLS ends on the `Gateway` listener, which the cluster owns.
- Every path of every host goes to the site on `frontend.service.port`.
- The admin port is never routed.

## Page configuration

The page reads what differs per environment at runtime from `/config.json`. The binary serves it
from three environment variables, which these values render. The prerendered build is never rebuilt
per environment.

- `site.loginUrl` becomes `SITE_LOGIN_URL`.
- `site.registerUrl` becomes `SITE_REGISTER_URL`.
- `site.registrationEnabled` becomes `SITE_REGISTRATION_ENABLED`.
- A link must be an absolute http or https URL without credentials, query or fragment. The binary
  refuses to start otherwise, so the chart fails the render first.
- The failure message names the key and never prints the value. A URL may carry a password by
  mistake, and Helm's own schema errors would print it.

## Operator facts

The legal pages (imprint, privacy notice, terms and data processing agreement) name the operator.
No operator fact lives in the repository or in this chart's defaults, so one image serves any
operator. The binary reads them from environment variables, which these values render.

- `operator.name` becomes `OPERATOR_NAME`, required.
- `operator.street` becomes `OPERATOR_STREET`, required.
- `operator.postalCode` becomes `OPERATOR_POSTAL_CODE`, required.
- `operator.city` becomes `OPERATOR_CITY`, required.
- `operator.email` becomes `OPERATOR_EMAIL`, required. One `@` with text on both sides and a dot
  in the domain.
- `operator.country`, `phone`, `representative`, `register`, `vatId`, `contentResponsible` and
  `dataProtection` become `OPERATOR_COUNTRY`, `OPERATOR_PHONE`, `OPERATOR_REPRESENTATIVE`,
  `OPERATOR_REGISTER`, `OPERATOR_VAT_ID`, `OPERATOR_CONTENT_RESPONSIBLE` and
  `OPERATOR_DATA_PROTECTION`. All optional. An empty one renders no variable, and the pages leave
  its line out.
- The five required values have no default. The render fails, naming the key, while one is empty
  or only white space.
- The binary refuses to start on a placeholder such as `[City]` or `todo`, a value of more than 300
  characters, or an email of the wrong shape. Its error names the variable and never the value.
  The chart cannot see a placeholder, so this is the container's failure and not the install's.
- The schema types every value as a string. Pass a postal code or a phone number that looks like a
  number with `--set-string`, or quote it in a values file.

```sh
helm install solobill-site oci://ghcr.io/ostendorf-cloud/charts/solobill-site \
  --set-string operator.name="<name>" \
  --set-string operator.street="<street>" \
  --set-string operator.postalCode="<postal code>" \
  --set-string operator.city="<city>" \
  --set-string operator.email="<email>"
```

## Values

| Value | Default | Meaning |
| --- | --- | --- |
| `imagePullSecrets` | `[]` | Pull secrets of the pod. |
| `nameOverride`, `fullnameOverride` | `""` | Overrides of the generated names. |
| `podSecurityContext` | uid and gid `65532`, `runAsNonRoot`, `RuntimeDefault` seccomp | Pod security context. `runAsNonRoot` must stay `true` and `seccompProfile.type` must stay `RuntimeDefault`. |
| `securityContext` | read only root, no escalation, drop `ALL` | Container security context. The schema pins those three: `drop` must contain `ALL`. |
| `trustedProxies` | `[]` | CIDRs of the controller or Gateway pods whose `X-Forwarded-For` is trusted, never the whole pod range. A prefix length 0 is refused. Rendered as `TRUSTED_PROXIES`. Required with a route. |
| `site.loginUrl` | `https://app.solobill.de/login` | Target of the "Anmelden" buttons. |
| `site.registerUrl` | `https://app.solobill.de/register` | Target of the "Registrieren" button. |
| `site.registrationEnabled` | `false` | Shows the register button. Off, because the app has no registration yet. |
| `operator.name`, `operator.street`, `operator.postalCode`, `operator.city`, `operator.email` | `""` | The operator the legal pages name. Required: the render fails while one is empty. Rendered as `OPERATOR_NAME`, `OPERATOR_STREET`, `OPERATOR_POSTAL_CODE`, `OPERATOR_CITY` and `OPERATOR_EMAIL`. |
| `operator.country`, `operator.phone`, `operator.representative`, `operator.register`, `operator.vatId`, `operator.contentResponsible`, `operator.dataProtection` | `""` | Optional operator facts. Empty leaves the line out. Rendered as `OPERATOR_COUNTRY` and its siblings. |
| `frontend.replicaCount` | `1` | Replicas. |
| `frontend.image.repository` | `ghcr.io/ostendorf-cloud/solobill-site-frontend` | Image repository. |
| `frontend.image.tag` | `""` | Image tag. Empty means the chart's `appVersion`. |
| `frontend.image.pullPolicy` | `IfNotPresent` | Pull policy. |
| `frontend.serviceAccount.create` | `true` | Creates the `ServiceAccount`. It has no RBAC and no mounted token. |
| `frontend.serviceAccount.annotations` | `{}` | Annotations of the `ServiceAccount`. |
| `frontend.serviceAccount.name` | `""` | Name of the `ServiceAccount`. Empty means the generated name. |
| `frontend.podAnnotations`, `frontend.podLabels` | `{}` | Extra metadata of the pod. |
| `frontend.service.type` | `ClusterIP` | Service type. |
| `frontend.service.port` | `8080` | Public port and `LISTEN_ADDR`. |
| `frontend.adminPort` | `8081` | Port of `/healthz`, `/readyz` and `/metrics`. Must differ from `frontend.service.port`. |
| `frontend.logLevel` | `info` | One of `debug`, `info`, `warn`, `error`. |
| `frontend.rateLimitBurst` | `300` | Burst of the per client rate limit. |
| `frontend.rateLimitPer` | `1m` | Refill period of the rate limit. |
| `frontend.resources` | request 10m CPU, 32Mi memory, limit 128Mi memory | No CPU limit: throttling a static server only adds latency. |
| `frontend.livenessProbe`, `frontend.readinessProbe` | 2s delay, 10s period, 3 failures | Both probes use the admin port. |
| `frontend.nodeSelector`, `frontend.tolerations`, `frontend.affinity` | empty | Scheduling hints. |
| `networkPolicy.enabled` | `true` | Renders the `NetworkPolicy`. |
| `networkPolicy.ingress.public` | empty | Who may reach the public port. Empty admits any source, and fails the render with a route on. An `ipBlock` with prefix length 0 is refused. |
| `networkPolicy.ingress.admin` | empty | Who may reach the admin port. Empty admits nobody. |
| `networkPolicy.egress.enabled` | `true` | On, the policy denies all egress, DNS included. |
| `ingress.enabled` | `false` | Renders an `Ingress`. |
| `ingress.className`, `ingress.annotations`, `ingress.hosts`, `ingress.tls` | empty | The `Ingress` settings. |
| `httpRoute.enabled` | `false` | Renders an `HTTPRoute`. |
| `httpRoute.hostnames`, `httpRoute.annotations` | empty | The `HTTPRoute` settings. |
| `httpRoute.parentRefs.name`, `.namespace`, `.sectionName` | empty | The `Gateway` to attach to. Name and namespace are required with the route on. |

`values.yaml` documents every key in place. `values.schema.json` rejects an unknown `frontend` or
`site` key.

## Network policy

- The policy selects only this chart's pods and denies everything it does not allow.
- Public port: any source while no route is on. With `ingress.enabled` or `httpRoute.enabled` the
  render fails until `networkPolicy.ingress.public` names the ingress controller or `Gateway`
  pods. `networkPolicy.enabled: false` is the explicit opt out and skips the check.
- No egress rule changes: egress stays off by default and denies everything when enabled.
- Admin port: no rule by default. Scope it to your scraper with `networkPolicy.ingress.admin`.
- Kubelet probes come from the node and need no rule.
- `namespaceSelector` and `podSelector` of one scope go into one peer and are ANDed. `ipBlock` is
  its own peer and is ORed with them. Each selector is a plain label map, not a full
  `LabelSelector`.

## Upgrade notes

- This is the first release of the chart. Nothing to migrate.
- The `Deployment` selector uses `app.kubernetes.io/name: <name>-frontend`. It stays stable across
  upgrades because it never carries the version.
- The `operator` block is new and its five required values have no default. An install or an
  upgrade without them fails the render. Set them before upgrading.
- The default `site.registrationEnabled` is `false`, unlike the binary's own default of `true`.
  Turn it on in the release that opens the registration.

## Uninstalling

```sh
helm uninstall solobill-site --namespace solobill
```

- Everything this chart created is removed. It owns no `PersistentVolumeClaim`, no `Secret` and no
  CRD, so nothing stays behind.
- The `Gateway`, the ingress controller and the Gateway API CRDs are not this chart's and stay.

## Not in this chart yet

- The waitlist API and its database wiring. They wait for the waitlist API to merge.
- Umami analytics. `cmd/site-frontend` has no Umami wiring yet, so there is nothing to configure.
- Legal page texts are part of the image, not of this chart. The operator facts they show are
  this chart's `operator` values.

## Verification

```sh
task lint:helm
task validate:kubeconform
task test:helm
```

- `lint:helm` runs `helm lint` over every documented combination and renders each guard's
  must-fail set, asserting the error names the guard.
- `validate:kubeconform` validates the rendered objects against the Kubernetes schemas and a
  Gateway API schema catalog.
- `test:helm` runs the helm-unittest suites in `tests/`.
