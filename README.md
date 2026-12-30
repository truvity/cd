# cd

**Continuous delivery as Helm charts: Argo CD and Kargo, installed from their upstream charts with a strict schema, goldens and a zero-diff adoption gate around them.**

An installation that runs the upstream `argo-cd` or `kargo` chart today can
move onto these with its values nested one level and no change to a single
object in the cluster. After that, the pieces that make a delivery pipeline
out of the two (promotion stages, health gates, cluster registration) are
here as further charts and a small gate binary, each one adopted the same
way.

| What | Where |
| --- | --- |
| `cd-argocd` — Argo CD, from the upstream `argo-cd` chart 10.10.3, image v3.5.13 | `oci://ghcr.io/truvity/charts/cd-argocd` |
| `cd-kargo` — Kargo, from the upstream `kargo` chart 1.11.6 | `oci://ghcr.io/truvity/charts/cd-kargo` |
| `cd-rollouts` — Argo Rollouts, from the upstream `argo-rollouts` chart 2.43.2 | `oci://ghcr.io/truvity/charts/cd-rollouts` |
| `cd-delivery` — the Argo CD Applications that deliver a product's charts to a cluster; no upstream | `oci://ghcr.io/truvity/charts/cd-delivery` |
| `cd-company` — company pins/values adapted to cd-delivery with platform-owned facts and an allowlist | `oci://ghcr.io/truvity/charts/cd-company` |
| `cd-pipeline` — the Kargo delivery pipeline of a project: Project, Warehouse, Stages, promotion, verification, access; no upstream | `oci://ghcr.io/truvity/charts/cd-pipeline` |
| `cd-project` — one company project: its per-cluster Applications (through cd-company) and its Warehouse, Stages and ProjectConfig (through cd-pipeline), with platform facts sealed against company files | `oci://ghcr.io/truvity/charts/cd-project` |
| `cd-cluster-registration` — Argo CD cluster Secrets from a list of clusters; no upstream | `oci://ghcr.io/truvity/charts/cd-cluster-registration` |
| `cd-webhook-relay` — a fan-in relay for GitHub webhooks in front of Argo CD, one secret per organisation (see [webhook-relay](docs/webhook-relay.md)); no upstream | `oci://ghcr.io/truvity/charts/cd-webhook-relay`, image `ghcr.io/truvity/cd/webhook-relay` |

The repository is also a Go module (`github.com/truvity/cd`). `chartgate`
(`go run github.com/truvity/cd/cmd/chartgate -self-repo <your/repo>`) renders every Argo CD Helm
Application of a repository against its pinned chart and real values. It also
accepts explicit root Applications and immutable source mappings and follows
remote wrappers through their children; see [chartgate usage](chartgate/README.md).
`promotiongate` holds the two Kargo verification checks of `cd-pipeline` as Go
(the promoted-version check and the bake-window metrics gate); its command is
published as the image `ghcr.io/truvity/cd/promotion-gate` (see
[the reference](docs/reference.md#verification)).

`deploy/pulumi/registryread` is a Pulumi package: the cross-account registry
read identity (IAM role, policy and Pod Identity association, or web identity
for a cluster outside EKS) of argocd-ecr-updater
and of Kargo's controller (see [the reference](docs/reference.md#deploypulumiregistryread)).

The `genesis` package bootstraps an Argo CD installation (the repository
credentials, from a store such as `genesis/ssmstore` seeded once from a
password manager; the cd-argocd install with its presets; the root
Application).

## Who it is for

A team that runs Kubernetes and wants Argo CD and Kargo installed from a
chart that is the upstream's, pinned exactly, with its values checked by a
schema and its renders held in version control. It assumes a cluster, Helm
(or Argo CD itself) to install a chart, and a Gateway or Ingress of the
installer's own for the web consoles.

It deliberately installs no identity provider, no ingress and no secret
store. Where the consoles are reached, who signs in and where the repository
credentials come from are the installer's values and Secrets. `cd-argocd`
can, when asked, also render the objects that sit beside an Argo CD install
(its Namespace, AppProjects, NetworkPolicies and ExternalSecrets) from the
installer's values; none of them exists until it is switched on.

## The model

- **A wrapper chart.** `cd-argocd`, `cd-kargo` and `cd-rollouts` each depend on exactly one
  upstream chart, vendored as an archive in the repository. The chart
  sets no default of its own, but for `cd-argocd`'s image tag (a patch
  release newer than the vendored chart's).
- **Two namespaces of values.** The upstream chart's values live under its
  own key, `argo-cd` or `kargo`; `global` is shared with it. What the
  upstream documents as `server.replicas` is `argo-cd.server.replicas`.
- **Opt-in extras.** `cd-argocd` has optional templates for the Namespace,
  AppProjects, NetworkPolicies and ExternalSecrets of an install. They take
  their names, labels, peers, CIDRs and store reference from values and have
  no defaults: off, the render is the upstream's. See
  [docs/reference.md](docs/reference.md#opt-in-extras-cd-argocd).
- **The parity gate.** For every case under `tests/cases/`, the wrapper's
  render and the upstream chart's render, given the same values (and that
  tag), are the same objects. [docs/adoption.md](docs/adoption.md) shows how to run the
  same proof with your own values before you move a live installation.

## Install and a worked example

```sh
helm install argocd oci://ghcr.io/truvity/charts/cd-argocd \
  --version 0.1.0 --namespace argocd --create-namespace -f values.yaml
```

```yaml
# values.yaml: neutral values (example.com, an issuer that does not exist).
argo-cd:
  server:
    replicas: 2
  configs:
    cm:
      url: https://argocd.example.com
      oidc.config: |
        name: Example
        issuer: https://issuer.example.com
        clientID: $argocd-client:client-id
        clientSecret: $argocd-client:client-secret
    rbac:
      policy.csv: |
        g, example:admin, role:admin
      policy.default: role:none
      scopes: '[groups]'
```

`cd-kargo` installs the same way, with `--namespace kargo` and its values under
`kargo:`. `cd-rollouts` is the Argo Rollouts controller and CRDs, for the one
reason Kargo needs them (see [docs/reference.md](docs/reference.md#cd-rollouts)):
install it only if you use Kargo verification; values under `argo-rollouts:`. Upstream refuses an enabled API without an admin account password
or an OIDC configuration; set one of them
(see [docs/reference.md](docs/reference.md)).

## Platform part and company part

**Platform part.** The platform admin installs `cd-argocd`, `cd-kargo` and
`cd-rollouts`, registers clusters with `cd-cluster-registration`, bootstraps
Argo CD with `genesis`, applies `deploy/pulumi/registryread`, and runs
`cd-webhook-relay` in front of Argo CD. For each company project it renders
one `cd-project` Application with the platform's facts as its `valuesObject`,
and keeps the Kargo `Project`, the write-back credentials, the verification and
the access, which `cd-project` never renders (see
[the reference](docs/reference.md#cd-project)).

**Company part.** A company's SRE writes, in the company's own gitops
repository, the project file that `cd-project` reads (the source chart, the
clusters and the stage order) and, per cluster, a values file. Kargo's
promotion writes the pins and people do not edit them; a company file cannot
change a value the platform sets, because the platform seals those with
`platformDigest` (see [the reference](docs/reference.md#cd-project)).

## Consumers

The maintainers' platform repository consumes the charts `cd-argocd`,
`cd-kargo`, `cd-rollouts`, `cd-cluster-registration`, `cd-webhook-relay`,
`cd-delivery`, `cd-company`, `cd-pipeline` and `cd-project`, and the Go
packages `genesis`, `delivery`, `appproject`, `parity`,
`deploy/pulumi/registryread` and `chartgate`. A repository that adopts these
charts adds a line here, naming the repository and the chart.

## Neighbours

- [ci-workflows](https://github.com/truvity/ci-workflows) — the shared CI and
  release workflows this repository calls.
- [policy](https://github.com/truvity/policy) — the contracts this repository
  is held to (`docs/contracts/component.md`).
- [observability](https://github.com/truvity/observability) — the charts that
  scrape and dashboard what these install; it carries Argo CD and Kargo
  dashboards.

## Documentation

- [docs/adoption.md](docs/adoption.md) — moving an installation onto these
  charts with a zero diff, and proving it first.
- [docs/safety.md](docs/safety.md) — each refusal and the failure that earned
  it.
- [docs/reference.md](docs/reference.md) — the values, the pins and what is
  compared.
- [CHANGELOG.md](CHANGELOG.md) — every release, and every default that moved.

## The rule that makes this repository public

Mechanism only. Nothing an estate owns has a default here: no hostname, no
identity provider, no organisation, no account, no cluster name, no node
selector. They are the installer's values. `hack/leak-canary.sh` fails the
build on the mechanical shapes of an estate's particulars, and review catches
the rest.

## Status

Every release and its notes are on the
[releases page](https://github.com/truvity/cd/releases); `CHANGELOG.md` lists
each change a consumer sees. `cd-argocd`, `cd-kargo` and `cd-rollouts` render
the upstream chart's objects unchanged; that is what the parity gate proves on
every pull request. The one default of their own is `cd-argocd`'s image tag.
The other charts have no upstream.

## Expected failures

- With `cd-pipeline`'s `promotion.seedPinFile` on, every promotion after a
  Stage's first shows its `seed-pin` step as failed ("already exists"). The
  Promotion succeeds; do not alert on that step. See
  [A missing pin file](docs/reference.md#a-missing-pin-file).

## Development

```sh
devbox shell
just check      # lint, goldens, the zero-diff gate, the leak canary
just charts     # chart renders and adapter composition proofs
just golden     # regenerate tests/golden/ after an intended change; read the diff
just vendor cd-argocd   # re-vendor the upstream archive after moving its pin
just vendor cd-company  # package the sibling cd-delivery chart dependency
just vendor cd-project  # package the sibling cd-company and cd-pipeline charts
python3 hack/company-schema.py  # refresh the adapters' composed schemas
```

## Releasing

A tag `vX.Y.Z` publishes every chart at that version to
`oci://ghcr.io/truvity/charts`, and the `promotion-gate` image as
`ghcr.io/truvity/cd/promotion-gate:X.Y.Z`. Automatic patch releases are armed
for this repository (the `v0.30.1` tag was cut that way); minors and majors
are always manual.

## Licence

MIT. See [LICENSE](LICENSE).
