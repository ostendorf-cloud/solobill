# solobill

Solobill helps sole traders in Germany write invoices. This chart installs the API and web app and can also serve the landing page and documentation.

**Homepage:** <https://github.com/ostendorf-cloud/solobill>

The chart installs the API server and the web app, each as a Deployment with a Service. With `landing.enabled` and `docs.enabled` it also installs the landing page, which holds the imprint and the privacy page, and the documentation site. Both are off by default and need a host of their own. The chart runs the database migration as a Job before an install and before an upgrade. It can create Ingresses or Gateway API HTTPRoutes, NetworkPolicies, a ServiceMonitor and alert rules. It installs no database and no sign-in provider: you need PostgreSQL 18 and an OpenID Connect client.

[Install solobill with Helm](https://github.com/ostendorf-cloud/solobill/blob/main/docs/01.getting-started/2.install-with-helm.md) shows the database roles, the four Secrets and the steps. The file `charts/solobill/ci/minimal-values.yaml` holds the values an install needs.

## Source Code

* <https://github.com/ostendorf-cloud/solobill>

## Requirements

Kubernetes: `>=1.30.0-0`

## Values

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| additionalAnnotations | object | `{}` | Annotations added to the metadata of every resource and of the pods. An annotation of the pod or resource wins on the same key. |
| additionalLabels | object | `{}` | Labels added to the metadata of every resource and of the pods. A label of the pod or of the chart wins on the same key. |
| api.accountKeysSecretKey | string | `"keys"` | Key in that Secret. |
| api.accountKeysSecretName | string | `""` | Name of the existing Secret that holds the keys for the second factors of the accounts (`SOLOBILL_ACCOUNT_KEYS`): entries `version:32 bytes in base64`, separated by commas, the current one first. Required. Back it up: without its key nobody can use an authenticator app any more. |
| api.affinity | object | `{}` | Affinity of the pod and of the migration Job. |
| api.allowedEmails | list | `[]` | Email addresses that may sign in without an invitation and create businesses (`SOLOBILL_ALLOWED_EMAILS`). Required. |
| api.allowedHosts | list | `[]` | Host names the API answers to besides the one of `app.publicUrl` (`SOLOBILL_ALLOWED_HOSTS`). |
| api.databaseUrlSecretKey | string | `"url"` | Key in that Secret. |
| api.databaseUrlSecretName | string | `""` | Name of the existing Secret that holds the PostgreSQL connection string of the role `solobill_app`. Required. |
| api.databaseWait | string | `""` | How long the server and the migration wait for the database at the start (`SOLOBILL_DB_WAIT`). Empty uses the default of the server, 1 minute. Stay below 3 minutes, after which the startup probe restarts an API pod, and below `migrate.activeDeadlineSeconds`. |
| api.encryptionKeySecretKey | string | `"key"` | Key in that Secret. |
| api.encryptionKeySecretName | string | `""` | Name of the existing Secret that holds the encryption key: 32 bytes in base64. Without it, bank connections and outgoing mail are off. Back up the key separately. If it changes or is lost, each business must reconnect its bank and enter the SMTP password again. |
| api.extraEnv | list | `[]` | More environment variables of the server, in the form of a container `env` list. `OTEL_*` variables send the metrics over OTLP. |
| api.extraVolumeMounts | list | `[]` | More volume mounts of the container, in the form of a container `volumeMounts` list. |
| api.extraVolumes | list | `[]` | More volumes of the pod, in the form of a pod `volumes` list. |
| api.hardeningEnabled | bool | `true` | Hardening of the pods of the API, the migration and the test: non-root user 65532, read-only root file system, no capabilities, no privilege escalation and the seccomp profile `RuntimeDefault`. With `false` the chart uses `podSecurityContext` and `securityContext` as they are. |
| api.httpRouteAnnotations | object | `{}` | Annotations of the HTTPRoute. |
| api.httpRouteEnabled | bool | `false` | Create a Gateway API HTTPRoute for the API. The chart does not create the Gateway. It needs `app.host`. |
| api.httpRouteParentRefs | list | `[]` | Parent references of the HTTPRoute, for example `[{name: gateway, namespace: infra}]`. |
| api.imageDigest | string | `""` | Digest of the API image, for example `sha256:...`. It replaces the tag. |
| api.imagePullPolicy | string | `"IfNotPresent"` | Pull policy of the API image. |
| api.imageRepository | string | `"ghcr.io/ostendorf-cloud/solobill-api"` | Repository of the API image, which the migration and the test pod use too. |
| api.imageTag | string | `""` | Tag of the API image. Empty means the `appVersion` of the chart. |
| api.ingressAnnotations | object | `{}` | Annotations of the Ingress, for example the ones of the certificate issuer. |
| api.ingressClassName | string | `""` | Class of the Ingress. Empty uses the default class of the cluster. |
| api.ingressEnabled | bool | `false` | Create an Ingress for the API. It needs `app.host`. |
| api.ingressTlsSecret | string | `""` | Name of the Secret with the TLS certificate. Empty creates no TLS section. |
| api.logLevel | string | `"info"` | Log level of the server and the migration: `debug`, `info`, `warn` or `error` (`SOLOBILL_LOG_LEVEL`). |
| api.nodeSelector | object | `{}` | Node selector of the pod and of the migration Job. |
| api.objectStoreAccessKeySecretKey | string | `"accessKey"` | Key of the access key in that Secret. |
| api.objectStoreBucket | string | `""` | Name of the bucket, which needs versioning and object lock (`SOLOBILL_OBJECT_STORE_BUCKET`). Required with an endpoint. |
| api.objectStoreEndpoint | string | `""` | Address of the S3 store for receipts and logos (`SOLOBILL_OBJECT_STORE_ENDPOINT`), for example `https://s3.example.com`. Empty runs without a file store: uploads and logos are then off. |
| api.objectStoreLockMode | string | `"governance"` | Object lock of a stored file (`SOLOBILL_OBJECT_STORE_LOCK_MODE`): `governance` or `compliance`. In compliance mode nobody can delete a file before its date. A change affects new files only. |
| api.objectStoreRegion | string | `""` | Region of the bucket (`SOLOBILL_OBJECT_STORE_REGION`). Empty uses `us-east-1`. |
| api.objectStoreSecretKeySecretKey | string | `"secretKey"` | Key of the secret key in that Secret. |
| api.objectStoreSecretName | string | `""` | Name of the existing Secret that holds the access key and the secret key of the store. Required with an endpoint. |
| api.oidcAuthMethod | string | `"client_secret_basic"` | How the server sends the client secret to the provider (`SOLOBILL_OIDC_AUTH_METHOD`): `client_secret_basic` or `client_secret_post`. |
| api.oidcClientId | string | `""` | Client ID at the provider (`SOLOBILL_OIDC_CLIENT_ID`). Required. Its redirect address is `app.publicUrl` plus `/v1/oidc/oidc/callback`. |
| api.oidcClientSecretKey | string | `"clientSecret"` | Key in that Secret. |
| api.oidcClientSecretName | string | `""` | Name of the existing Secret that holds the client secret of the provider. Required. |
| api.oidcIcon | string | `""` | Set `keycloak` for a Keycloak realm (`SOLOBILL_OIDC_ICON`). Leave empty for Google, Microsoft and Apple. |
| api.oidcIssuer | string | `""` | Issuer of the OpenID Connect provider (`SOLOBILL_OIDC_ISSUER`). Required. |
| api.oidcName | string | `""` | Name of the provider on the sign-in button (`SOLOBILL_OIDC_NAME`), for example `Keycloak`. Empty uses the issuer host without its port. |
| api.path | string | `"/v1"` | Path prefix for the API Ingress and HTTPRoute on `app.host`. Keep `/v1` so requests from the web app reach the API. This value does not change the server routes. |
| api.podAnnotations | object | `{}` | Annotations of the pod. |
| api.podLabels | object | `{}` | Labels of the pod, added to the labels of the chart. The migration Job gets them too. |
| api.podSecurityContext | object | `{}` | Pod security context. Used only with `hardeningEnabled: false`. |
| api.priorityClassName | string | `""` | Name of the PriorityClass of the pod and of the migration Job. Empty sets none. |
| api.replicaCount | int | `1` | Number of API pods. The limit of sign-in attempts counts in each pod on its own, so two pods allow twice as many. |
| api.resources | object | `{}` | Resource requests and limits, for example `{requests: {cpu: 50m, memory: 256Mi}, limits: {memory: 512Mi}}`. |
| api.securityContext | object | `{}` | Container security context. Used only with `hardeningEnabled: false`. |
| api.serviceAccountAnnotations | object | `{}` | Annotations of the ServiceAccount. |
| api.serviceAccountCreate | bool | `true` | Create a ServiceAccount. The pod mounts no token. |
| api.serviceAccountName | string | `""` | Name of the ServiceAccount. Empty means the name of the Deployment. |
| api.serviceAnnotations | object | `{}` | Annotations of the Service. |
| api.servicePort | int | `8080` | Port of the Service of the API. |
| api.serviceType | string | `"ClusterIP"` | Type of the Service of the API. The metrics have a `ClusterIP` Service of their own. |
| api.sessionTtl | string | `""` | How long a sign-in lasts, for example `24h` (`SOLOBILL_SESSION_TTL`). Empty uses the default of the server, 7 days. |
| api.shutdownDrainSeconds | int | `5` | Seconds the server waits between failing `/readyz` and closing the listener (`SOLOBILL_SHUTDOWN_DRAIN_DELAY`), 0 to 60. The pod gets this plus 30 seconds to stop. |
| api.smtpFrom | string | `""` | Sender address, optionally with a display name. Required with smtpHost. |
| api.smtpHost | string | `""` | Operator relay for account mail. Empty disables account mail. |
| api.smtpPasswordSecretKey | string | `"password"` | Key of the relay password in the Secret. |
| api.smtpPasswordSecretName | string | `""` | Secret with the relay password. Required with smtpHost. |
| api.smtpPort | int | `587` | Port of the relay. |
| api.smtpTls | string | `"starttls"` | Use starttls or tls. |
| api.smtpUsername | string | `""` | Login of the relay. Required with smtpHost. |
| api.tolerations | list | `[]` | Tolerations of the pod and of the migration Job. |
| api.topologySpreadConstraints | list | `[]` | Topology spread constraints of the pod. |
| api.trustedProxyHeader | string | `""` | Header in which a trusted proxy puts the client address, for example `CF-Connecting-IP` (`SOLOBILL_TRUSTED_PROXY_HEADER`). Empty uses the address of the connection. |
| api.vapidPrivateKeySecretKey | string | `"privateKey"` | Key in that Secret. |
| api.vapidPrivateKeySecretName | string | `""` | Name of the existing Secret that holds the private key of the pair. Required with a public key. |
| api.vapidPublicKey | string | `""` | Public key of the VAPID pair for notifications (`SOLOBILL_VAPID_PUBLIC_KEY`), in base64url. Empty keeps notifications off. They also need `encryptionKeySecretName`. |
| api.vapidSubject | string | `""` | Sender of the notifications (`SOLOBILL_VAPID_SUBJECT`), a `mailto:` or `https://` address. Required with a public key. |
| app.affinity | object | `{}` | Affinity of the pod. |
| app.behindTlsProxy | bool | `true` | A proxy in front of the web app ends TLS (`STATIC_SERVER_BEHIND_TLS_PROXY`). |
| app.extraEnv | list | `[]` | More environment variables of the web app, in the form of a container `env` list. |
| app.extraVolumeMounts | list | `[]` | More volume mounts of the container, in the form of a container `volumeMounts` list. |
| app.extraVolumes | list | `[]` | More volumes of the pod, in the form of a pod `volumes` list. |
| app.hardeningEnabled | bool | `true` | Hardening of the pod of the web app, like `api.hardeningEnabled`. |
| app.host | string | `""` | Host of the Ingress and the HTTPRoute of the web app. |
| app.httpRouteAnnotations | object | `{}` | Annotations of the HTTPRoute. |
| app.httpRouteEnabled | bool | `false` | Create a Gateway API HTTPRoute for the web app. It needs `app.host`. |
| app.httpRouteParentRefs | list | `[]` | Parent references of the HTTPRoute. |
| app.imageDigest | string | `""` | Digest of the web app image. It replaces the tag. |
| app.imagePullPolicy | string | `"IfNotPresent"` | Pull policy of the web app image. |
| app.imageRepository | string | `"ghcr.io/ostendorf-cloud/solobill-app"` | Repository of the web app image. |
| app.imageTag | string | `""` | Tag of the web app image. Empty means the `appVersion` of the chart. |
| app.imprintUrl | string | `""` | Address of your imprint, which the web app links, for example `https://<landing host>/imprint`. Empty means no link. |
| app.ingressAnnotations | object | `{}` | Annotations of the Ingress. |
| app.ingressClassName | string | `""` | Class of the Ingress. Empty uses the default class of the cluster. |
| app.ingressEnabled | bool | `false` | Create an Ingress for the web app. It needs `app.host`. |
| app.ingressTlsSecret | string | `""` | Name of the Secret with the TLS certificate. Empty creates no TLS section. |
| app.nodeSelector | object | `{}` | Node selector of the pod. |
| app.podAnnotations | object | `{}` | Annotations of the pod. |
| app.podLabels | object | `{}` | Labels of the pod, added to the labels of the chart. |
| app.podSecurityContext | object | `{}` | Pod security context. Used only with `hardeningEnabled: false`. |
| app.priorityClassName | string | `""` | Name of the PriorityClass of the pod. Empty sets none. |
| app.privacyUrl | string | `""` | Address of your privacy policy, which the web app links, for example `https://<landing host>/privacy`. Empty means no link. |
| app.publicUrl | string | `""` | Address of the web app (`SOLOBILL_APP_URL`), with `https` and without a path. Empty means `https://` plus `app.host`. |
| app.replicaCount | int | `1` | Number of web app pods. |
| app.resources | object | `{}` | Resource requests and limits, for example `{requests: {cpu: 10m, memory: 32Mi}, limits: {memory: 32Mi}}`. |
| app.securityContext | object | `{}` | Container security context. Used only with `hardeningEnabled: false`. |
| app.serviceAccountAnnotations | object | `{}` | Annotations of the ServiceAccount. |
| app.serviceAccountCreate | bool | `true` | Create a ServiceAccount. The pod mounts no token. |
| app.serviceAccountName | string | `""` | Name of the ServiceAccount. Empty means the name of the Deployment. |
| app.serviceAnnotations | object | `{}` | Annotations of the Service. |
| app.servicePort | int | `8080` | Port of the Service of the web app. |
| app.serviceType | string | `"ClusterIP"` | Type of the Service of the web app. |
| app.tolerations | list | `[]` | Tolerations of the pod. |
| app.topologySpreadConstraints | list | `[]` | Topology spread constraints of the pod. |
| docs.affinity | object | `{}` | Affinity of the pod. |
| docs.behindTlsProxy | bool | `true` | A proxy in front of the documentation site ends TLS (`STATIC_SERVER_BEHIND_TLS_PROXY`). |
| docs.enabled | bool | `false` | Install the documentation site. |
| docs.extraEnv | list | `[]` | More environment variables of the documentation site, in the form of a container `env` list. |
| docs.extraVolumeMounts | list | `[]` | More volume mounts of the container, in the form of a container `volumeMounts` list. |
| docs.extraVolumes | list | `[]` | More volumes of the pod, in the form of a pod `volumes` list. |
| docs.hardeningEnabled | bool | `true` | Hardening of the pod of the documentation site, like `api.hardeningEnabled`. |
| docs.host | string | `""` | Host of the Ingress and the HTTPRoute of the documentation site, a host that no other component uses. |
| docs.httpRouteAnnotations | object | `{}` | Annotations of the HTTPRoute. |
| docs.httpRouteEnabled | bool | `false` | Create a Gateway API HTTPRoute for the documentation site. It needs `docs.host`. |
| docs.httpRouteParentRefs | list | `[]` | Parent references of the HTTPRoute. |
| docs.imageDigest | string | `""` | Digest of the documentation site image. It replaces the tag. |
| docs.imagePullPolicy | string | `"IfNotPresent"` | Pull policy of the documentation site image. |
| docs.imageRepository | string | `"ghcr.io/ostendorf-cloud/solobill-docs"` | Repository of the documentation site image. |
| docs.imageTag | string | `""` | Tag of the documentation site image. Empty means the `appVersion` of the chart. |
| docs.imprintUrl | string | `""` | Address of your imprint, which the documentation site links, for example `https://<landing host>/imprint`. Empty means no link. |
| docs.ingressAnnotations | object | `{}` | Annotations of the Ingress. |
| docs.ingressClassName | string | `""` | Class of the Ingress. Empty uses the default class of the cluster. |
| docs.ingressEnabled | bool | `false` | Create an Ingress for the documentation site. It needs `docs.host`. |
| docs.ingressTlsSecret | string | `""` | Name of the Secret with the TLS certificate. Empty creates no TLS section. |
| docs.nodeSelector | object | `{}` | Node selector of the pod. |
| docs.podAnnotations | object | `{}` | Annotations of the pod. |
| docs.podLabels | object | `{}` | Labels of the pod, added to the labels of the chart. |
| docs.podSecurityContext | object | `{}` | Pod security context. Used only with `hardeningEnabled: false`. |
| docs.priorityClassName | string | `""` | Name of the PriorityClass of the pod. Empty sets none. |
| docs.privacyUrl | string | `""` | Address of your privacy policy, which the documentation site links, for example `https://<landing host>/privacy`. Empty means no link. |
| docs.publicUrl | string | `""` | Address of the documentation site as browsers reach it (`STATIC_SERVER_PUBLIC_URL`), with `https` and without a path. Empty means `https://` plus `docs.host`. |
| docs.replicaCount | int | `1` | Number of documentation site pods. |
| docs.resources | object | `{}` | Resource requests and limits, for example `{requests: {cpu: 10m, memory: 288Mi}, limits: {memory: 288Mi}}`. |
| docs.securityContext | object | `{}` | Container security context. Used only with `hardeningEnabled: false`. |
| docs.serviceAccountAnnotations | object | `{}` | Annotations of the ServiceAccount. |
| docs.serviceAccountCreate | bool | `true` | Create a ServiceAccount. The pod mounts no token. |
| docs.serviceAccountName | string | `""` | Name of the ServiceAccount. Empty means the name of the Deployment. |
| docs.serviceAnnotations | object | `{}` | Annotations of the Service. |
| docs.servicePort | int | `8080` | Port of the Service of the documentation site. |
| docs.serviceType | string | `"ClusterIP"` | Type of the Service of the documentation site. |
| docs.tolerations | list | `[]` | Tolerations of the pod. |
| docs.topologySpreadConstraints | list | `[]` | Topology spread constraints of the pod. |
| fullnameOverride | string | `""` | Replaces the base of every resource name. |
| imagePullSecrets | list | `[]` | Names of existing image pull Secrets, for example `[{name: registry-pull}]`. |
| landing.affinity | object | `{}` | Affinity of the pod. |
| landing.behindTlsProxy | bool | `true` | A proxy in front of the landing page ends TLS (`STATIC_SERVER_BEHIND_TLS_PROXY`). |
| landing.docsUrl | string | `""` | Address of the documentation that the landing page links. Empty keeps the default of the image, `https://docs.solobill.de`. |
| landing.enabled | bool | `false` | Install the landing page. |
| landing.extraEnv | list | `[]` | More environment variables of the landing page, in the form of a container `env` list. |
| landing.extraVolumeMounts | list | `[]` | More volume mounts of the container, in the form of a container `volumeMounts` list. |
| landing.extraVolumes | list | `[]` | More volumes of the pod, in the form of a pod `volumes` list. |
| landing.hardeningEnabled | bool | `true` | Hardening of the pod of the landing page, like `api.hardeningEnabled`. |
| landing.host | string | `""` | Host of the Ingress and the HTTPRoute of the landing page, a host that no other component uses. |
| landing.httpRouteAnnotations | object | `{}` | Annotations of the HTTPRoute. |
| landing.httpRouteEnabled | bool | `false` | Create a Gateway API HTTPRoute for the landing page. It needs `landing.host`. |
| landing.httpRouteParentRefs | list | `[]` | Parent references of the HTTPRoute. |
| landing.imageDigest | string | `""` | Digest of the landing page image. It replaces the tag. |
| landing.imagePullPolicy | string | `"IfNotPresent"` | Pull policy of the landing page image. |
| landing.imageRepository | string | `"ghcr.io/ostendorf-cloud/solobill-landing"` | Repository of the landing page image. |
| landing.imageTag | string | `""` | Tag of the landing page image. Empty means the `appVersion` of the chart. |
| landing.imprintUrl | string | `""` | Address of your imprint, which the landing page links, for example `https://<landing host>/imprint`. Empty means no link. |
| landing.ingressAnnotations | object | `{}` | Annotations of the Ingress. |
| landing.ingressClassName | string | `""` | Class of the Ingress. Empty uses the default class of the cluster. |
| landing.ingressEnabled | bool | `false` | Create an Ingress for the landing page. It needs `landing.host`. |
| landing.ingressTlsSecret | string | `""` | Name of the Secret with the TLS certificate. Empty creates no TLS section. |
| landing.nodeSelector | object | `{}` | Node selector of the pod. |
| landing.operator.city | string | `""` | City. |
| landing.operator.contentResponsible | string | `""` | Person responsible for the content. |
| landing.operator.country | string | `""` | Country. The German text shows none. |
| landing.operator.dataProtection | string | `""` | Contact for data protection. |
| landing.operator.email | string | `""` | Email address. |
| landing.operator.name | string | `""` | Name of the operator. |
| landing.operator.phone | string | `""` | Phone number. |
| landing.operator.postalCode | string | `""` | Postal code, as text. |
| landing.operator.register | string | `""` | Register and number of the entry. |
| landing.operator.representative | string | `""` | Person who represents the operator. |
| landing.operator.street | string | `""` | Street and house number. |
| landing.operator.vatId | string | `""` | VAT identification number. |
| landing.podAnnotations | object | `{}` | Annotations of the pod. |
| landing.podLabels | object | `{}` | Labels of the pod, added to the labels of the chart. |
| landing.podSecurityContext | object | `{}` | Pod security context. Used only with `hardeningEnabled: false`. |
| landing.priorityClassName | string | `""` | Name of the PriorityClass of the pod. Empty sets none. |
| landing.privacyCloudflare | bool | `false` | The privacy page describes the delivery through the proxy of Cloudflare. |
| landing.privacyHetznerDatabaseBackupDays | int | `0` | Longest time in days that a deleted record stays in the database backups at a location of Hetzner Online GmbH in Germany. The privacy page then names these backups. `0` means no such text. |
| landing.privacyHetznerFileLockDays | int | `0` | Days for which the copy of each receipt and logo at a location of Hetzner Online GmbH in Germany is locked, counted from the copy. The privacy page then names these copies. `0` means no such text. |
| landing.privacyHetznerHosting | bool | `false` | The privacy page says that the site runs on a rented server in the European Union. |
| landing.privacyHetznerMail | bool | `false` | The privacy page names your mail server on a server rented from Hetzner Online GmbH. |
| landing.privacySelfHosting | bool | `false` | The privacy page says that the site runs on your own hardware in Germany. |
| landing.privacyUrl | string | `""` | Address of your privacy policy, which the landing page links, for example `https://<landing host>/privacy`. Empty means no link. |
| landing.publicUrl | string | `""` | Address of the landing page as browsers reach it (`STATIC_SERVER_PUBLIC_URL`), with `https` and without a path. Empty means `https://` plus `landing.host`. |
| landing.replicaCount | int | `1` | Number of landing page pods. |
| landing.repositoryUrl | string | `""` | Address of the source repository that the landing page links. Empty keeps the default of the image. |
| landing.resources | object | `{}` | Resource requests and limits, for example `{requests: {cpu: 10m, memory: 32Mi}, limits: {memory: 32Mi}}`. |
| landing.securityContext | object | `{}` | Container security context. Used only with `hardeningEnabled: false`. |
| landing.serviceAccountAnnotations | object | `{}` | Annotations of the ServiceAccount. |
| landing.serviceAccountCreate | bool | `true` | Create a ServiceAccount. The pod mounts no token. |
| landing.serviceAccountName | string | `""` | Name of the ServiceAccount. Empty means the name of the Deployment. |
| landing.serviceAnnotations | object | `{}` | Annotations of the Service. |
| landing.servicePort | int | `8080` | Port of the Service of the landing page. |
| landing.serviceType | string | `"ClusterIP"` | Type of the Service of the landing page. |
| landing.tolerations | list | `[]` | Tolerations of the pod. |
| landing.topologySpreadConstraints | list | `[]` | Topology spread constraints of the pod. |
| migrate.activeDeadlineSeconds | int | `240` |  |
| migrate.backoffLimit | int | `2` | How often the Job tries again. |
| migrate.databaseUrlSecretKey | string | `"url"` | Key in that Secret. |
| migrate.databaseUrlSecretName | string | `""` | Name of the existing Secret that holds the PostgreSQL connection string of the owner of the schema. Required. |
| migrate.importAccounts | bool | `false` | Take over the people and their provider sign-ins of an installation from before accounts-go. Set it to `true` for the one upgrade that switches, with no old server running: see the guide for that upgrade. The import can run again without harm while nobody has signed in since. |
| migrate.resources | object | `{}` | Resource requests and limits of the Job. |
| nameOverride | string | `""` | Replaces the chart name in resource names. |
| networkPolicyEnabled | bool | `false` | Create a NetworkPolicy for the API, the web app and, when they are on, the landing page and the documentation site. They limit ingress only. |
| networkPolicyIngressFrom | list | `[]` | Peers that may reach the HTTP ports, in the form of `NetworkPolicy` `from` entries. Empty allows every source. |
| networkPolicyMetricsFrom | list | `[]` | Peers that may reach the metrics port of the API, in the form of `NetworkPolicy` `from` entries. Empty creates no rule for the port, so no source may reach it. |
| prometheusRuleEnabled | bool | `false` | Create a PrometheusRule with the alerts. It needs the CRDs of the Prometheus Operator. |
| prometheusRuleLabels | object | `{}` | Labels of the PrometheusRule, for example the ones your Prometheus selects by. |
| prometheusRuleRunbookUrl | string | `"https://docs.solobill.de/operations/alerts/"` | Address of the runbooks. Each alert links to its name in lower case on this page. |
| serviceMonitorEnabled | bool | `false` | Create a ServiceMonitor for the metrics of the API. It needs the CRDs of the Prometheus Operator. |
| serviceMonitorInterval | string | `"30s"` | How often Prometheus reads the metrics. |
| serviceMonitorLabels | object | `{}` | Labels of the ServiceMonitor, for example the ones your Prometheus selects by. |
