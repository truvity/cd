{{/*
What the chart composes for each ring, as YAML the caller parses. Every key is
passed by name (truvity/policy's platform contract, section 10): nothing here
is derived from a naming convention of an estate. The names the chart builds
(`<product>-infra-pg-rw`, the runtime role, the secrets) are the delivery
chart's own convention and are the same on every platform that uses it.

A key that a product's charts accept only from some interface is written
under `ge $i N`, where N is the registry's step (truvity/policy
docs/contracts/delivery-interface.md), and nowhere else: the render never
compares a version.

All three take the product context (dict "plat" "name" "p" "i").
*/}}

{{/*
The explicit interface of a product on a PostgreSQL cluster the platform
shares between products: the platform names the read-write host, the database,
the owner's and the runtime role's credential Secrets and the server CA
Secret, and the infrastructure and application rings are handed them under
postgres: when the platform sets them. Nothing is derived here, and nothing
renders when none is set. Takes (dict "name" "pgp"); emits the keys at the
indentation of a postgres: block.
*/}}
{{- define "cd-delivery.pgInterface" -}}
{{- $pgp := .pgp -}}
{{- if and $pgp.extraDatabases (not (or $pgp.host $pgp.database $pgp.ownerSecret $pgp.appSecret $pgp.serverCASecret)) -}}
{{- fail (printf "cd-delivery: products.%s: postgres.extraDatabases needs the product's own explicit interface (postgres.host, database, ownerSecret and appSecret)" $.name) -}}
{{- end -}}
{{- if or $pgp.host $pgp.database $pgp.ownerSecret $pgp.appSecret $pgp.serverCASecret -}}
{{- range list "host" "database" "ownerSecret" "appSecret" -}}
{{- if not (index $pgp .) -}}
{{- fail (printf "cd-delivery: products.%s: postgres.%s is required with the explicit interface (host, database, ownerSecret and appSecret; serverCASecret is optional)" $.name .) -}}
{{- end -}}
{{- end }}
host: {{ $pgp.host | quote }}
database: {{ $pgp.database | quote }}
ownerSecret: {{ $pgp.ownerSecret | quote }}
appSecret: {{ $pgp.appSecret | quote }}
{{- with $pgp.serverCASecret }}
serverCASecret: {{ . | quote }}
{{- end }}
{{- /* A product's further databases on the same kind of shared cluster
       (extraDatabases.<name>, eudi's kratos, say): each the same five keys,
       the first four required, handed on as given. */ -}}
{{- with $pgp.extraDatabases }}
extraDatabases:
{{- range $db := keys . | sortAlpha }}
{{- $e := index $.pgp.extraDatabases $db | default dict }}
{{- if not (regexMatch "^[a-z][a-z0-9_]{0,30}$" $db) }}
{{- fail (printf "cd-delivery: products.%s: postgres.extraDatabases.%s: the name is lower-case letters, digits and _, starting with a letter, at most 31" $.name $db) }}
{{- end }}
{{- include "cd-delivery.assertKeys" (dict "what" (printf "products.%s.postgres.extraDatabases.%s" $.name $db) "got" $e "allowed" (list "host" "database" "ownerSecret" "appSecret" "serverCASecret")) }}
{{- range $k := list "host" "database" "ownerSecret" "appSecret" }}
{{- if not (index $e $k) }}
{{- fail (printf "cd-delivery: products.%s: postgres.extraDatabases.%s.%s is required (host, database, ownerSecret and appSecret; serverCASecret is optional)" $.name $db $k) }}
{{- end }}
{{- end }}
  {{ $db }}:
    host: {{ $e.host | quote }}
    database: {{ $e.database | quote }}
    ownerSecret: {{ $e.ownerSecret | quote }}
    appSecret: {{ $e.appSecret | quote }}
    {{- with $e.serverCASecret }}
    serverCASecret: {{ . | quote }}
    {{- end }}
{{- end }}
{{- end }}
{{- end -}}
{{- end -}}

{{/* The infrastructure ring: the objects the install owns. */}}
{{- define "cd-delivery.infraValues" -}}
{{- $plat := .plat -}}
{{- $name := .name -}}
{{- $p := .p -}}
{{- $i := .i -}}
{{- $cluster := $plat.clusterName -}}
{{- $pg := required "cd-delivery: platform.postgres is required" $plat.postgres -}}
{{- $pgp := $p.postgres | default dict -}}
{{- $ev := required "cd-delivery: platform.events is required" $plat.events -}}
{{- if ge $i 2 }}
installName: {{ $name | quote }}
{{- end }}
tier: {{ $plat.tier | default "primary" | quote }}
{{- with $p.bucketSlug }}
{{- $slug := . }}
{{- $cloud := required (printf "cd-delivery: platform.cloud is required by products.%s, which has a bucketSlug" $name) $plat.cloud }}
{{- $iam := include "cd-delivery.fill" (dict "s" (required "cd-delivery: platform.cloud.iamNameTemplate is required" $cloud.iamNameTemplate) "product" $name "cluster" $cluster "slug" $slug) }}
{{- if gt (len $iam) 64 }}
{{- fail (printf "cd-delivery: products.%s: the cloud role name %q is %d characters, over the 64 a role name may have" $name $iam (len $iam)) }}
{{- end }}
cloud:
  bucket: {{ include "cd-delivery.fill" (dict "s" (required "cd-delivery: platform.cloud.bucketNameTemplate is required" $cloud.bucketNameTemplate) "product" $name "cluster" $cluster "slug" $slug) | quote }}
  iamName: {{ $iam | quote }}
  clusterName: {{ $cluster | quote }}
  accountID: {{ required "cd-delivery: platform.cloud.accountID is required" $cloud.accountID | quote }}
  region: {{ required "cd-delivery: platform.cloud.region is required" $cloud.region | quote }}
  serviceAccount: {{ $name | quote }}
  {{- with $cloud.permissionsBoundary }}
  permissionsBoundary: {{ . | quote }}
  {{- end }}
{{- end }}
{{- /* The infrastructure ring's own access block (products.<name>.infraAccess),
platform-owned: what the -infra chart's role may do beyond the platform's
defaults, e.g. assumeRoleArns for a cross-account role the product calls. Not
the application ring's `access` (sign-in). Forwarded verbatim; unset, absent. */}}
{{- with $p.infraAccess }}
access:
  {{- toYaml . | nindent 2 }}
{{- end }}
postgres:
  {{- if $pgp.platformOwned }}
  {{- if lt $i 9 }}
  {{- fail (printf "cd-delivery: products.%s: postgres.platformOwned needs interface 9, the product declares %d" $name $i) }}
  {{- end }}
  platformOwned: true
  {{- end }}
  instances: {{ $pg.instances }}
  storage: {{ $pg.storage | quote }}
  {{- if and (ge $i 15) (hasKey $pgp "runtimeRole") (not $pgp.runtimeRole) }}
  {{- fail (printf "cd-delivery: products.%s: postgres.runtimeRole: false is refused at interface 15 or higher, where the runtime role is the default and not optional (the product declares %d)" $name $i) }}
  {{- end }}
  {{- if and (lt $i 15) $pgp.migrations }}
  {{- fail (printf "cd-delivery: products.%s: postgres.migrations needs interface 15, the product declares %d" $name $i) }}
  {{- end }}
  {{- /* The runtime role is the per-install password role. On a shared
  platform cluster (the explicit interface, postgres.host) the platform's
  database release owns the roles and they sign in by client certificate
  (arch D-1795): no runtime role, Secret or generated password is handed. */}}
  {{- if and (not $pgp.host) (or (ge $i 15) ((hasKey $pgp "runtimeRole") | ternary $pgp.runtimeRole true)) }}
  runtimeRole: {{ printf "%s_app" (replace "-" "_" $name) | quote }}
  runtimePasswordSecret: {{ printf "%s-pg-runtime" $name | quote }}
  runtimePassword:
    generate: true
  {{- end }}
  {{- with $pg.labels }}
  labels:
    {{- range $k, $v := . }}
    {{ $k | quote }}: {{ include "cd-delivery.fill" (dict "s" $v "product" $name "cluster" $cluster) | quote }}
    {{- end }}
  {{- end }}
  {{- with $pg.scheduling }}
  scheduling:
    {{- toYaml . | nindent 4 }}
  {{- end }}
  {{- with $pgp.backup }}
  backup:
    objectStoreName: {{ .objectStoreName | quote }}
    serverName: {{ .serverName | quote }}
  {{- end }}
  {{- if $pgp.serverTLS }}
  serverTLS:
    secretName: {{ printf "%s-infra-pg-server-tls" $name | quote }}
    caSecretName: {{ printf "%s-infra-pg-server-ca" $name | quote }}
  {{- end }}
  {{- with include "cd-delivery.pgInterface" (dict "name" $name "pgp" $pgp) }}
  {{- . | nindent 2 }}
  {{- end }}
events:
  storage: {{ $ev.storage | quote }}
  {{- /* products.<name>.eventsAccount names the broker account outright, in
  place of the platform's template (platform.events.account) filled with the
  install's name: for installs that share one account. Taken as given, no
  tokens. Unset, the template is filled as before. */}}
  {{- if hasKey $p "eventsAccount" }}
  {{- if not (and (kindIs "string" $p.eventsAccount) $p.eventsAccount) }}
  {{- fail (printf "cd-delivery: products.%s.eventsAccount is a non-empty string, the broker account the infrastructure ring is handed as events.account" $name) }}
  {{- end }}
  account: {{ $p.eventsAccount | quote }}
  {{- else }}
  account: {{ include "cd-delivery.fill" (dict "s" $ev.account "product" $name "cluster" $cluster) | quote }}
  {{- end }}
  replicas: {{ $ev.replicas }}
  maxAge: {{ $ev.maxAge | quote }}
{{- end -}}

{{/* The application ring. */}}
{{- define "cd-delivery.appValues" -}}
{{- $plat := .plat -}}
{{- $name := .name -}}
{{- $p := .p -}}
{{- $i := .i -}}
{{- $cluster := $plat.clusterName -}}
{{- $pgp := $p.postgres | default dict -}}
{{- $ev := required "cd-delivery: platform.events is required" $plat.events -}}
{{- $tel := $plat.telemetry | default dict -}}
{{- $faro := $p.faro | default dict -}}
{{- $faroOn := and $faro.enabled (ge $i 10) -}}
{{- if ge $i 2 }}
installName: {{ $name | quote }}
{{- end }}
{{- if ge $i 13 }}
tier: {{ $plat.tier | default "primary" | quote }}
{{- end }}
{{- if ge $i 14 }}
{{- with $plat.availability }}
availability: {{ . | quote }}
{{- end }}
{{- end }}
{{- /* products.<name>.postgres.explicitOnly: the application ring is handed
the explicit interface (postgres:) alone, without the per-install database:
block below (<name>-infra-pg-rw and its Secrets), which names objects a
product on a shared platform cluster does not have. It needs the explicit
interface: without it the ring would get no database at all. */}}
{{- if $pgp.explicitOnly }}
{{- if not (or $pgp.host $pgp.database $pgp.ownerSecret $pgp.appSecret $pgp.serverCASecret) }}
{{- fail (printf "cd-delivery: products.%s: postgres.explicitOnly needs the explicit interface (postgres.host, database, ownerSecret and appSecret): without it the application ring gets no database" $name) }}
{{- end }}
{{- else }}
database:
  host: {{ printf "%s-infra-pg-rw" $name | quote }}
  {{- if and $pgp.serverTLS (ge $i 8) }}
  {{- $root := required "cd-delivery: platform.database.rootCA is required where a database serves a certificate" (($plat.database | default dict).rootCA) }}
  tls:
    mode: verify-full
    rootCA:
      configMapName: {{ $root.configMapName | quote }}
      key: {{ $root.key | quote }}
  {{- end }}
  {{- if lt $i 15 }}
  owner:
    passwordSecret: {{ printf "%s-infra-pg-app" $name | quote }}
  {{- else if $pgp.migrations }}
  migration:
    passwordSecret: {{ printf "%s-infra-pg-app" $name | quote }}
  {{- end }}
  app:
    role: {{ printf "%s_app" (replace "-" "_" $name) | quote }}
    passwordSecret: {{ printf "%s-pg-runtime" $name | quote }}
{{- end }}
{{- with include "cd-delivery.pgInterface" (dict "name" $name "pgp" $pgp) }}
postgres:
  {{- . | nindent 2 }}
{{- end }}
events:
  url: {{ $ev.url | quote }}
  {{- with $ev.authAudience }}
  auth:
    audience: {{ . | quote }}
  {{- end }}
  {{- if and $p.natsIdentity $p.workloadIdentity (ge $i 7) }}
  {{- $nt := required "cd-delivery: platform.events.tls is required where a product has natsIdentity" $ev.tls }}
  tls:
    enabled: true
    serverName: {{ $nt.serverName | quote }}
    caConfigMap: {{ $nt.caConfigMap | quote }}
  {{- end }}
{{- with $tel.endpoint }}
otel:
  endpoint: {{ . | quote }}
  {{- with $tel.sampleRatio }}
  sampleRatio: {{ . | quote }}
  {{- end }}
{{- end }}
{{- if $p.workloadIdentity }}
{{- $id := required "cd-delivery: platform.identity is required by a product with workloadIdentity" $plat.identity }}
{{- $mtls := $p.mtls | default dict }}
tls:
  mode: {{ $id.mode | default "permissive" | quote }}
  trustDomain: {{ required "cd-delivery: platform.identity.trustDomain is required" $id.trustDomain | quote }}
  grantRequest: {{ hasKey $id "grantRequest" | ternary $id.grantRequest false }}
  {{- with $mtls.strict }}
  {{- if lt $i 5 }}
  {{- fail (printf "cd-delivery: products.%s: mtls.strict renders per-component tls, which needs interface 5, the product declares %d" $name $i) }}
  {{- end }}
  components:
    {{- range . }}
    {{ . | quote }}:
      mode: strict
    {{- end }}
  {{- end }}
  {{- with $mtls.peers }}
  peers:
    {{- toYaml . | nindent 4 }}
  {{- end }}
{{- end }}
{{- with $p.bucketSlug }}
{{- $cloud := required (printf "cd-delivery: platform.cloud is required by products.%s, which has a bucketSlug" $name) $plat.cloud }}
archive:
  bucket:
    name: {{ include "cd-delivery.fill" (dict "s" $cloud.bucketNameTemplate "product" $name "cluster" $cluster "slug" .) | quote }}
    region: {{ $cloud.region | quote }}
{{- end }}
serviceAccount:
  app:
    name: {{ $name | quote }}
{{- if $faroOn }}
web:
  faro:
    enabled: true
    apiKey: {{ required (printf "cd-delivery: products.%s.faro.apiKey is required" $name) $faro.apiKey | quote }}
    environment: {{ $cluster | quote }}
    sampleRate: {{ hasKey $faro "sampleRate" | ternary $faro.sampleRate 1 }}
{{- end }}
route:
  enabled: true
  hostname: {{ required (printf "cd-delivery: products.%s.hostname is required" $name) $p.hostname | quote }}
  {{- if $faroOn }}
  {{- $fr := required (printf "cd-delivery: products.%s.faro.route is required" $name) $faro.route }}
  faro:
    enabled: true
    ruleName: {{ $fr.ruleName | quote }}
    path: {{ $fr.path | quote }}
    rewritePath: {{ $fr.rewritePath | quote }}
    backend:
      name: {{ $fr.backend.name | quote }}
      namespace: {{ $fr.backend.namespace | quote }}
      port: {{ $fr.backend.port }}
    {{- if and (ge $i 11) $fr.requestBufferLimit }}
    requestBufferLimit: {{ $fr.requestBufferLimit | quote }}
    {{- end }}
  {{- end }}
  {{- with $p.parentRef }}
  parentRef:
    {{- toYaml . | nindent 4 }}
  {{- end }}
  {{- if hasKey $p "pathPrefix" }}
  {{- $pp := toString $p.pathPrefix }}
  {{- if not (regexMatch "^(/[A-Za-z0-9_~-][A-Za-z0-9._~-]*)+/$" $pp) }}
  {{- fail (printf "cd-delivery: products.%s.pathPrefix %q is not a path prefix: it starts and ends with \"/\" and has one or more segments of letters, digits and -._~, none starting with a dot" $name $pp) }}
  {{- end }}
  {{- if gt (len $pp) 1024 }}
  {{- fail (printf "cd-delivery: products.%s.pathPrefix is %d characters, over 1024" $name (len $pp)) }}
  {{- end }}
  pathPrefix: {{ $pp | quote }}
  {{- end }}
  {{- with $p.surfaces }}
  surfaces:
    {{- range . }}
    - name: {{ .name | quote }}
      hostname: {{ .hostname | quote }}
      {{- with $p.parentRef }}
      parentRef:
        {{- toYaml . | nindent 8 }}
      {{- end }}
    {{- end }}
  {{- end }}
{{- with $p.identityProviders }}
identityProviders:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- if ge $i 12 }}
{{- with $p.alerts }}
alerts:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- end }}
{{- with $p.access }}
access:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- with $p.product }}
product:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- if $p.dashboards }}
{{- with $plat.dashboards }}
observability:
  dashboards:
    {{- toYaml . | nindent 4 }}
{{- end }}
{{- end }}
{{- end -}}

{{/* The end-to-end ring: the product's own suite and prober, in its namespace. */}}
{{- define "cd-delivery.e2eValues" -}}
{{- $plat := .plat -}}
{{- $name := .name -}}
{{- $p := .p -}}
{{- $i := .i -}}
{{- $cluster := $plat.clusterName -}}
{{- $e2e := $p.e2e -}}
{{- $pe := $plat.e2e | default dict -}}
{{- $tel := $plat.telemetry | default dict -}}
{{- $ident := and $p.workloadIdentity $e2e.proberGranted (ge $i 4) -}}
{{- if not $p.bucketSlug }}
{{- fail (printf "cd-delivery: products.%s: the end-to-end chart needs a bucketSlug, there is no safe default to give its archive" $name) }}
{{- end }}
{{- $cloud := required (printf "cd-delivery: platform.cloud is required by products.%s, which has a bucketSlug" $name) $plat.cloud }}
appRelease: {{ $p.releaseName | default $name | quote }}
mode: {{ required "cd-delivery: platform.e2e.mode is required by a product with end-to-end" $pe.mode | quote }}
database:
  host: {{ printf "%s-infra-pg-rw" $name | quote }}
  name: {{ replace "-" "_" $name | quote }}
  owner:
    role: {{ printf "%s_owner" (replace "-" "_" $name) | quote }}
  app:
    role: {{ printf "%s_app" (replace "-" "_" $name) | quote }}
    passwordSecret: {{ printf "%s-pg-runtime" $name | quote }}
events:
  {{- toYaml (required (printf "cd-delivery: products.%s.e2e.events is required" $name) $e2e.events) | nindent 2 }}
archive:
  bucket: {{ include "cd-delivery.fill" (dict "s" $cloud.bucketNameTemplate "product" $name "cluster" $cluster "slug" $p.bucketSlug) | quote }}
  region: {{ $cloud.region | quote }}
{{- with $pe.traces }}
traces:
  url: {{ .url | quote }}
  tokenExchange:
    tokenURL: {{ .tokenURL | quote }}
    client: {{ .client | quote }}
    audience: {{ .audience | quote }}
  caConfigMap: {{ .caConfigMap | quote }}
{{- end }}
{{- with $tel.endpoint }}
otel:
  endpoint: {{ . | quote }}
  {{- with $tel.sampleRatio }}
  sampleRatio: {{ . | quote }}
  {{- end }}
{{- end }}
serviceAccount:
  create: true
  name: {{ printf "%s-e2e" $name | quote }}
job:
  annotations:
    {{- if $e2e.hook }}
    argocd.argoproj.io/hook: Sync
    argocd.argoproj.io/hook-delete-policy: BeforeHookCreation
    argocd.argoproj.io/sync-wave: "1"
    {{- else }}
    argocd.argoproj.io/sync-options: "Force=true,Replace=true"
    {{- end }}
  {{- if $e2e.hook }}
  {{- /* A hook Job is not tracked, so nothing prunes old versions and
         self-heal no longer recreates one that deleted itself. */}}
  ttlSecondsAfterFinished: {{ $e2e.ttlSecondsAfterFinished | default 86400 }}
  {{- end }}
{{- if $ident }}
{{- $id := required "cd-delivery: platform.identity is required by a product with workloadIdentity" $plat.identity }}
tls:
  mode: {{ $id.mode | default "permissive" | quote }}
  trustDomain: {{ required "cd-delivery: platform.identity.trustDomain is required" $id.trustDomain | quote }}
  grantRequest: {{ hasKey $id "grantRequest" | ternary $id.grantRequest false }}
  peers:
    {{- if ge $i 6 }}
    {{- range (required (printf "cd-delivery: products.%s.e2e.peerComponents is required" $name) $e2e.peerComponents) }}
    - namespace: {{ $p.namespace | default $name | quote }}
      serviceAccount: {{ printf "%s-%s" $name . | quote }}
    {{- end }}
    {{- else }}
    - namespace: {{ $p.namespace | default $name | quote }}
      serviceAccount: {{ $name | quote }}
    {{- end }}
{{- end }}
prober:
  enabled: true
  interval: {{ $pe.proberInterval | default "30s" | quote }}
  {{- if $ident }}
  serviceAccount:
    name: {{ printf "%s-e2e-prober" $name | quote }}
  {{- end }}
{{- end -}}
