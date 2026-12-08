# Changelog

Prose bullets, written for the consumer: what changes in the render, what
must be done first, and whether a default moved. Newest first, one
`## vX.Y.Z` heading per tag. A chart's version is the tag; the upstream
release it wraps is named in each entry.

## Unreleased

- **Added:** a tag filter for image subscriptions. `cd-pipeline`: `allowTags` on a chart map (`chart`, `sources.<source>`, `companions.<name>` and its `sources.<source>`, customers' and components' charts, `extraImages[]`) is the image subscription's `allowTagsRegexes`: only a tag matching one of the regular expressions is discovered. It needs `subscribeAs: image` (refused on a chart subscription, whose Kargo discovery has no tag filter), and a regex that does not compile is refused at render. `cd-project`: `project.companions.<name>.allowTags` and `project.companions.<name>.sources.<source>.allowTags` (a source takes its companion's unless it gives its own). One repository can then feed two sources, every preview build in one and builds of the main branch alone in the other, so a stream needs no repository of its own. Unset everywhere, every render is unchanged.

## v0.54.3

- **Added:** a lane without components may name its source. `cd-pipeline` and `cd-project`: `customers[].lane.source` was refused without `components`; it is now allowed there, and names a key of `sources` (`project.sources`). The lane's one Stage then takes its customer's Warehouse of that source, `<warehouse>-<customer>-<source>`, whatever `stageSources` names for that cluster, and its install takes the chart and each companion from that source (`project.sources.<source>`, `project.companions.<name>.sources.<source>`). So a project of companions alone can keep every other customer on its released artifact on the first cluster (no `stageSources`) while its lanes take preview builds, each lane from a source of its own (one for every build, one for builds of the main branch alone). `lane.name` stays refused without components, and a `lane.source` that is not a key of `sources` is refused. A split release (`pipeline.project.stages`) keeps a source a lane names. Unset, every render is byte-identical: no existing golden moves. The packaged `cd-pipeline` of `cd-project` is refreshed.

## v0.54.2

- **Added:** two opt-in product keys of `cd-delivery` (and so `cd-company` and `cd-project`). `products.<name>.postgres.explicitOnly`: the application ring of a product on the explicit interface is handed `postgres:` alone, without the per-install `database:` block (`<name>-infra-pg-rw`, its `tls`, the `owner` or `migration` and `app` credential Secrets); it needs the explicit interface and the template refuses it without one. The infrastructure and end-to-end rings are unchanged (the end-to-end ring has no explicit interface). `products.<name>.eventsAccount`: the infrastructure ring's `events.account`, taken exactly as given in place of `platform.events.account` filled with the product's name, for installs that share one broker account; a non-empty string, refused otherwise. Unset, every render is byte-identical: no existing golden moves. New cases `cd-delivery/postgres-explicit-only` and `cd-delivery/events-account` (goldens), fixtures `postgres-explicit-only-without-interface` and `events-account-empty` for `cd-delivery`. The packaged `cd-delivery` of `cd-company` and `cd-company` of `cd-project` are refreshed.

## v0.54.1

- **Added:** lane customers without components, and a per-customer `noAutoPromote`. `cd-pipeline` and `cd-project`: `customers[].lane` is allowed without `components`. Such a lane is a preview of its customer's own Warehouse (`<warehouse>-<customer>`, on the customer's `chart` or the project's): one Stage, on the first of `stageOrder` alone, which promotes on its own and promotes nothing onward, and (`cd-project`) one install on that cluster alone. It is `lane: {}`, or `lane: {stage: <first stage>}`; a lane's `name` and `source` mean something only to components and are refused without them, and `{customerBase}` and `{lanePath}` stay refused. Every customer without a `lane` keeps its whole chain along `stageOrder`, so one Kargo Project can hold a customer that runs on every cluster beside preview lanes on the first (TrustForm's Wallet: `primary` on devel, stage and prod, and `master`, `alpha`, `bravo` and `charlie` on devel). `customers[].noAutoPromote` (a list of Stages of that customer's chain) holds the listed Stages back from promoting on their own, beside the project's `noAutoPromote`, which holds every customer's Stage on a cluster; a Stage that is not on the customer's chain is refused. Unset, every render is byte-identical: no existing golden moves, and no existing project or customer sets either key. New cases `cd-pipeline/customer-lanes` and `cd-project/customer-lanes` (goldens), fixtures `lane-without-components-*` and `customer-no-auto-promote-unknown-stage` for both charts. The packaged `cd-pipeline` of `cd-project` is refreshed.

## v0.54.0

- **Added:** `products.<name>.infraAccess`, the infrastructure ring's own `access` block, platform-owned and forwarded verbatim to the -infra ring as `access:` (`cd-delivery`, and so `cd-company` and `cd-project`). First use: the cross-account roles a product's -infra role may assume (`assumeRoleArns`), which the platform composes per lane for TrustForm's Wallet. It is a different block from the application ring's `access` (sign-in). Unset, every render is unchanged. New case `cd-delivery/infra-access` (golden).
- **Added:** `products.<name>.postgres.extraDatabases.<db>`, a product's further databases on a PostgreSQL cluster the platform shares between products (first eudi's `kratos`). `cd-delivery` (and so `cd-company` and `cd-project`): each entry is the same explicit interface as the product's own (`host`, `database`, `ownerSecret` and `appSecret` required, `serverCASecret` optional) and is handed as given to the infrastructure and application rings under `postgres.extraDatabases.<db>`, sorted by name. `<db>` is lower-case letters, digits and `_`, starting with a letter, at most 31. It needs the product's own explicit interface (`postgres.host` and the rest); the template refuses it without one, a missing required key, an unknown key and a bad name, also for a caller that passes its own dict. Unset, every render is byte-identical: no existing golden moves. New case `cd-delivery/postgres-extra-databases` (golden), fixtures `postgres-extra-databases-partial`, `-unknown-key`, `-bad-name` and `-without-interface` for `cd-delivery`. The packaged `cd-delivery` of `cd-company` and `cd-company` of `cd-project` are refreshed.

## v0.53.0

- **Behaviour change:** a product with `postgres.host` (the explicit interface) no longer receives `postgres.runtimeRole`, `postgres.runtimePasswordSecret` or `postgres.runtimePassword.generate` in its infrastructure ring. The previous output is restored by not setting the explicit interface: a product that needs the per-install password role stays on its own cluster. No product on the explicit interface is live yet, so nothing deployed moves.
- **Fixed:** `cd-delivery` no longer hands the infrastructure ring the per-install runtime role (`postgres.runtimeRole`, `runtimePasswordSecret`, `runtimePassword.generate`) to a product on the explicit interface (`products.<name>.postgres.host`). On a shared platform cluster the platform's database release owns the roles and they sign in by client certificate, so the password role was wrong there, and a chart that guards against it (url-shortener-infra 1.57.0: "postgres.runtimePassword.generate is set while postgres.host is set") refused the render. Products without the explicit interface render exactly as before. The `cd-delivery/postgres-interface` and `cd-company/postgres-interface` goldens lose those keys for their interface products; no other golden moves. The packaged `cd-delivery` of `cd-company`, and `cd-company` of `cd-project`, are refreshed.

## v0.52.0

- **Added:** `products.<name>.releaseName`, a product's own Helm release name. `cd-delivery` (and so `cd-company` and `cd-project`): a product of kind `product` at interface 2 or higher may carry `releaseName` (`keycloak`); its rings are then released as `<releaseName>`, `<releaseName>-infra` and `<releaseName>-e2e` in place of `<name>`, `<name>-infra` and `<name>-e2e`, and the end-to-end ring's `appRelease` follows. Its Application names, `installName`, namespace, database and identity stay the product's. The schema refuses a name that is not lower-case letters, digits and `-`, and one over 47 characters, so `<releaseName>-infra` fits Helm's 53; the template refuses the same for a caller that passes its own dict, and refuses the key below interface 2 (whose charts derive the install's names from the release). Kinds `chart` and `static-site` refuse it. **Stable installs only:** `cd-project` refuses `products.<key>.releaseName` on a lane customer's install (`project.customers[].lane`): previews share the base namespace, where a fixed name would collide with the stable install's, so a lane keeps `<project>-<customer>-<lane>-<component>`. **Before giving an install the fact:** the release is a new Helm release; Argo CD prunes the objects of the old one and creates the new one's, so move a live install only in a window. New cases `cd-delivery/release-name` and `cd-project/stable-release-name` (goldens), fixtures `release-name-too-long` and `release-name-below-interface-2` for `cd-delivery` and `components-lane-release-name` for `cd-project`.
- **Added:** a component's own Warehouse name and extra images. `cd-pipeline`: `projects[].components.<component>.warehouse.name` names the component's Warehouse in place of `<warehouse>-<component>` (its sources' keep `<warehouse>-<component>-<source>`), and `projects[].components.<component>.extraImages` (`{repoURL, semver, strictSemvers, discoveryLimit}`) adds an image subscription for each to that Warehouse after the chart's, so each Freight carries the chart and every image and the component's Stages promote them together. Only the chart's pin is written. A Warehouse name another Warehouse of the project has is refused, and so is an extra image whose repository is the chart's or another image's. `cd-project`: the platform names a component's Warehouse in `pipeline.project.componentWarehouses.<component>` (sealed, a registered component only), and the company lists the images in `project.components.<component>.extraImages`. A Warehouse cannot be renamed in place: the new name is a new Warehouse whose Freight starts again. New case `cd-pipeline/component-warehouse` (golden; the `cd-project/stable-release-name` case carries both), fixtures `component-warehouse-name-taken` and `component-extra-image-is-the-chart` for `cd-pipeline`.
- Unset, every render is byte-identical: no existing golden moves. The packaged `cd-delivery` of `cd-company`, and `cd-company` and `cd-pipeline` of `cd-project`, are refreshed.

## v0.51.0

- **Added:** `products.<name>.postgres.host`, `.database`, `.ownerSecret`, `.appSecret` and `.serverCASecret`, the explicit interface of a product on a shared platform PostgreSQL cluster: the platform names the read-write host, the database, the owner's and the runtime role's credential Secrets and the server CA Secret, and both the infrastructure and the application ring are handed them under `postgres:`. `host`, `database`, `ownerSecret` and `appSecret` are required together; `serverCASecret` is optional. With none of them set the render is unchanged. `cd-delivery` (and so `cd-company` and `cd-project`).

## v0.50.0

- **Added:** `products.<name>.pathPrefix`, where on a host shared with other installs a product is served. `cd-delivery` (and so `cd-company` and `cd-project`): a product of kind `product` may carry `pathPrefix` (`/ledger/`), only beside `hostname`; the application ring gets it as `route.pathPrefix`, beside `route.hostname` and `route.parentRef`, for the chart's HTTPRoute `PathPrefix` match, so installs that share one hostname and one `parentRef` each serve a path of their own. It must start and end with `/` and be one or more segments of letters, digits and `-._~`, none starting with a dot; anything else, and a prefix without `hostname`, is refused by the schema (a caller of `cd-delivery.applications` that passes its own dict is refused by the template too). Kinds `chart` and `static-site` refuse it, and `surfaces` do not take it. No payload may move it: for a product with a prefix, `route.pathPrefix` in `platformValues.app`, an open layer's `values.app` or `values.app` is refused, and in `cd-company` `route.pathPrefix` joins the platform-owned route keys for every service. **Before giving a product the fact:** its pinned chart must read `route.pathPrefix`; one that does not ignores it and serves the whole host. The packaged `cd-delivery` of `cd-company` and `cd-company` of `cd-project` are refreshed. New case `cd-delivery/shared-host` (golden), fixtures `path-prefix-*` for `cd-delivery` and `product-company-sets-route-path-prefix` for `cd-company`. Unset, every existing render is byte-identical (no existing golden moves).

## v0.49.0

- **Behaviour change:** every Application keeps three past syncs, not Argo CD's default of 10. `cd-delivery`, and so `cd-company` and `cd-project`, render `spec.revisionHistoryLimit: 3` on every ring's Application, from the new `platform.revisionHistoryLimit` (default 3, at least 1). Each `status.history` entry holds the sources' `valuesObject` inline, and with 10 entries one Application grew to 1.63 MB, past what etcd accepts in one write, so its syncs could no longer be recorded. Argo CD trims the history to the new limit on the next sync; nothing to do first. The packaged `cd-delivery` of `cd-company` and `cd-company` of `cd-project` are refreshed, and `cd-project` seals the new default with the rest of `cd-delivery`'s platform block. Every Application golden of the three charts gains the field; new tests `TestEveryApplicationKeepsThreeRevisions` and `TestPlatformSetsRevisionHistoryLimit`.
- **Added:** `components`, a product of several parts (each a chart of its own) delivered by one Kargo Project for several customers, and lane customers, a preview of those parts on the first Stage alone. `cd-pipeline`: `projects[].components.<component>` (`chart`, and `sources.<source>` with the keys of `chart`) gives each component one Warehouse, `<warehouse>-<component>`, shared by every customer that takes it, and one of each of its sources, `<warehouse>-<component>-<source>`; the project and its customers render no Warehouse of their own. Each customer lists the components it takes (`customers[].components`, required with components; not every customer takes every one) and gets a chain of Stages for each along `stageOrder`, named by `graph.stageName`, whose default becomes `{stage}-{customer}-{component}` with components (a name without `{customer}` and `{component}` is refused). `{component}` fills Application names, pins, the pin file, the promotion's wording and approver subjects (`approver-{stage}-{customer}-{component}`) beside `{customer}`, and is refused in a project without components. A customer with `lane: {source, name, stage}` is a lane: one Stage, on the first Stage of `stageOrder` alone (the default; any other is refused), taking its components' Warehouses of `source`, promoting on its own, and from which no Stage promotes. It must be named `<customer>-<lane>` (`lane.name`, default `source`; any other name is refused). Its Stage, install and pin key keep that name (`devel-globex-master-keycloak`), but the pin file can put the lane in a folder below its customer: the promotion tokens `{customerBase}` (`globex`; the customer itself when not a lane) and `{lanePath}` (`master/`; `""` when not a lane) give `projects/sso/{customerBase}/{lanePath}{component}/{stage}/pin.yaml` → `projects/sso/globex/master/keycloak/devel/pin.yaml`. With components the chart's default pin file `versions/{stage}.yaml` becomes `versions/{customerBase}/{lanePath}{component}/{stage}.yaml`. `{customerBase}` and `{lanePath}` are refused in a project without components. Still one release: one ProjectConfig, one guard. `cd-project`: the platform registers the components, `pipeline.project.components` (sealed); the company's `project.components.<component>` gives `source` (the keys of `project.source`) and `sources`, and `project.customers[].components` and `.lane` as above. Each customer's component is an install of its own on each cluster (a lane's on the first cluster alone), keyed by its Stage's name in `pins`, `values` and `products`, the service `<project>-<customer>-<component>`, its facts carrying `customer` and `component`; `pipeline.project.installName` defaults to `{project}-{customer}-{component}` and must name `{component}`. Refused beside components: `project.source`, `project.sources`, `project.companions`, `project.pipeline.stageSources`, a customer's `chart`, `semver`, `sources` or `companions`; also an unregistered component, a customer that names none or one the project does not have, a lane source a component does not have, and a component source that is another chart. `cd-delivery` (and so `cd-company`): `products.<name>.component` and `platform.component`, the `{component}` token of `applicationPrefix`, `appProject` and `applicationLabels`, as `customer` is. The packaged `cd-delivery` of `cd-company`, and `cd-company` and `cd-pipeline` of `cd-project`, are refreshed. New cases `cd-pipeline/components` and `cd-project/components` (goldens), 11 fixtures `components-*`/`component-token-without-components`/`lane-path-without-components` for `cd-pipeline` and 12 `components-*` for `cd-project`, and proofs `TestComponentsShareOneWarehouseEach`, `TestLanePinsLiveBelowTheirCustomer` and `TestWithoutComponentsNothingMoves`. Unset, every existing render is byte-identical (no existing golden moves).

## v0.48.0

- **Added:** `noPrereleases`, Stages that take releases only. A Stage and its upstream take Freight from the same Warehouse, so a Warehouse that discovers release candidates for an earlier Stage offered them to every later Stage too. `cd-pipeline`: `projects[].noPrereleases` lists Stages of `stageOrder` (a Stage spelled out takes `noPrereleases: true`); the promotion of each starts with a `fail` step, alias `no-prerelease`, whose condition is `semverParse(<version>).Prerelease() != ''`, and one more for each companion, `no-prerelease-<companion>`. The step reads the discovered tag, also where the pin is a digest, and fails the promotion before anything else runs. `cd-project`: the company's `project.pipeline.noPrereleases` and the platform's sealed `pipeline.project.noPrereleases` are added together. Refused: a name that is not a Stage, and the key on a Stage whose `promotionTemplate` is spelled out. **Before a project sets it:** an admission policy that lists the promotion steps a Stage may name must admit `fail`. It needs Kargo's `fail` step and `semverParse` function; the Kargo this repository wraps (1.11.6) has both. No existing render changes.

## v0.47.0

- **Changed:** `cd-company`: a company may set `values.<service>.infra.registry.ack.extraStatements` for a service of kind `static-site`. It is the list of statements the `static-site-infra` chart puts on the site's role after the pull of the artifact, for what a second container of the site's pod calls (the writer of its live files). Until now the whole `registry` block of the infrastructure ring was platform-owned, so only the platform could name those resources. Every other key of the block stays reserved, key by key: `auth`, and `ack.enabled`, `clusterName`, `repositoryArns`, `rolePrefix`, `accountId`, `region`, `tags`, `permissionsBoundary` and `allowedExtraActions`; on the application ring `registry` stays reserved whole. A key the platform's `platformValues` set is refused as before. `registry.ack.allowedExtraActions` (static-site-infra 4.17.0), the actions those statements may name, is platform-owned: set it in `platformValues`, because the role's permissions boundary is only the outer limit and may be far wider than what a site needs. Without the list the chart accepts any `Allow` with explicit actions and resource ARNs. No existing render changes; new case `cd-company/static-site-extra-statements` and negative fixtures `static-site-company-sets-ack-*.yaml`.

## v0.46.0

- **Added:** `cd-pipeline` `promotion.seedPinFile` (default `false`; a project may set its own, and `cd-project` takes it in the platform's sealed `pipeline.promotion`): a Stage's first promotion writes its missing pin file. Before `yaml-update`, a `file-write` step (alias `seed-pin`, `overwrite: false`, `continueOnError: true`) writes the pin file with every key the Stage writes, each `""` (dormant), because `yaml-update` neither creates a file nor adds a key. A file that exists is never changed: on every later promotion the step fails with "already exists" and the Promotion still succeeds. That failed step is expected; do not alert on it. Needs a Kargo with `file-write` and `continueOnError` (1.11 has both). A pin key with an escaped dot is refused. New cases `cd-pipeline/seed-pin-file` and `cd-project/seed-pin-file` (goldens). Unset, every existing render is byte-identical (no existing golden moves).

## v0.45.0

- **Added:** a project of companions alone, for a release that is a static bundle whose api is not delivered here yet. `cd-pipeline`: a project with `companions` may have no `chart` (nor its customers nor its sources): its Warehouses subscribe to the companions alone, each Stage writes the companions' pins alone (`<pin key>-<companion>`, as beside a chart) and checks them alone (`<slug>-<stage>-promoted-<companion>`), the commit and pull request take the first companion's version, and the promotion's vars hold `gitRepo` alone; an end-to-end check and a metrics gate, which compare a chart version, are refused. `sources.<source>` and `customers[].sources.<source>` may be `{}`, a source that names only companions (`companions.<name>.sources.<source>`). `cd-project`: `project.source` is optional when `project.companions` is set; each install is then its companions alone (`<key>-<companion>`, the static-site pair), the customers name no chart and the sources are `{}`. Adding a source later adds the chart's subscription, pin, check and install beside the companions' and moves none of theirs. New cases `cd-pipeline/companions-alone` and `cd-project/companions-alone` (goldens) and fixtures `companions-alone-e2e` (cd-pipeline), `companions-alone-without-companions`, `companions-alone-customer-chart`, `companions-alone-source-chart` (cd-project). Unset, every existing render is byte-identical (no existing golden moves).

## v0.44.0

- **Added:** preview builds for a product with several customers and companions. `cd-pipeline` `projects[].customers` now takes `sources` and `stageSources`: each customer gets a Warehouse of each source, `<warehouse>-<customer>-<source>`, on its chart from that source (the new `customers[].sources.<source>`, the keys of `chart`, else `sources.<source>`), and a customer's Stage of a Stage that `stageSources` names takes it; a Stage with no upstream that is not the first of `stageOrder` promotes by pull request, as without customers. `projects[].companions.<name>.sources.<source>` (the keys of `chart`, laid over the companion's) is the companion in that source's Warehouses, a customer's or the project's, so a Warehouse of preview charts holds the preview bundle and its Stages promote both from there; a source the companion does not name keeps subscribing to the companion as it is. `cd-project` passes them on: `project.customers[].sources.<source>` (an `oci://` chart, required for a customer with a chart of its own) and `project.companions.<name>.sources.<source>` (`artifact`, `semver`); a customer's install on a cluster whose Stage takes a source installs every ring from its chart of that source, and its companions serve that source's artifact. New cases `cd-pipeline/customer-sources` and `cd-project/customer-sources` (goldens) and fixtures `customer-source-unknown`, `companion-source-unknown`, `customer-source-clash` (cd-pipeline) and `customer-source-other-chart`, `customer-source-unknown`, `companion-source-unknown`, `companion-source-artifact-with-tag` (cd-project). The fixtures `customers-with-sources` of both charts are removed: the combination they refused now renders. The packaged `cd-pipeline` of `cd-project` is refreshed. Unset, every existing render is byte-identical (no existing golden moves).
- **Added:** `cd-project` `pipeline.project.installName`, the platform's sealed middle of a customer install's Application names (default `{project}`; tokens `{project}`, `{customer}`, and `{vendor}` where `pipeline.project` sets it). A companion's is `<installName>-<companion>`, and each Stage watches its customer's Applications by the same names. With `{project}-{customer}` and the prefix `<cluster>-`, the customer follows the project (`dev-shop-globex`, `dev-shop-globex-web`) instead of sitting in the prefix. Refused without `project.customers`, and when the name it gives is not a name. New case `cd-project/install-name` (golden) and fixtures `install-name-without-customers`, `install-name-not-a-name`. Unset, every existing render is byte-identical (no existing golden moves).

## v0.43.1

- **Fixed (`chartgate`):** a gate that pulls from two private ECR registries at once (a company's devel and stable registries) lost one registry's credential at random, and that registry's pulls failed with `basic credential not found`. Each `helm registry login` reads the gate's one isolated registry config, adds its host and writes it back, so two logins that overlapped kept only the later host. The logins are now serialised; the password is still fetched in parallel. New test `TestECRLoginsOfTwoHostsKeepBothCredentials`. No chart and no render changes.

## v0.43.0

- **Added:** a project split across two releases of `cd-project`, one per Kargo Project, while it moves cluster by cluster, both from the company's one `project.yaml`. The platform's sealed `pipeline.project.stages` makes a release the leading part: it renders those leading Stages of `stageOrder` alone, Applications and Stages, with the company's lists narrowed to them and unused further sources left out. `pipeline.project.handedOver` makes a release the rest: it renders no Applications for those clusters and needs no platform facts for them, and keeps their Stages, held. Refused: `stages` that are not the head of `stageOrder`, a kept Stage whose upstream the split leaves out, both keys at once, an unknown or all-cluster `handedOver`, and either key with customers or companions. New cases `cd-project/split-leading` and `split-rest` (goldens; `split-rest` is `sources` without dev's Applications and with dev held) and fixtures `split-stages-not-leading`, `split-upstream-left-out`, `split-stages-and-handed-over`, `split-handed-over-unknown`, `split-handed-over-all`. Unset, every existing render is byte-identical (no existing golden moves).

## v0.42.0

- **Added:** `cd-project` `pipeline.project.warehouse`, the name of the project's Warehouse, sealed by `platformDigest` with the rest of `pipeline`. The platform can give the Warehouse its convention's name (the product, or `<product>-<customer>` for a product built for each customer) whatever the company's `project.name` is. A further source's Warehouse is `<warehouse>-<source>` and a customer's `<warehouse>-<customer>`, and every Stage requests its Freight from them. A name that is not an object name is refused. A Warehouse cannot be renamed in place: setting a new name on a running project creates a new Warehouse, and its Freight starts again. New case `cd-project/warehouse` (golden) and fixture `warehouse-not-a-name`. Unset, the Warehouse keeps `project.name` and every existing render is byte-identical (no existing golden moves).

## v0.41.0

- **Behaviour change (`cd-project`):** a missing pin is dormant. A cluster of `project.clusters` (a customer's Stage, a companion's key) with no key in `pins`, which is what an absent `<cluster>/pin.yaml` gives, renders no Applications, as `""` does; before, the render failed with `missing pins.<service>`. A new project needs no hand-written `pins: {<cluster>: ""}`. Kargo's `yaml-update` still needs the file to exist when it writes the first pin. `cd-company` keeps refusing a missing pin. New case `cd-project/missing-pin` (golden, identical to `full`); the negative fixture `cd-project/missing-pin` is removed. Every existing render is byte-identical (no existing golden moves).

## v0.40.0

- **Added (Go library):** a product's namespace can differ from its name. `appproject.Deployer` takes the option `appproject.InNamespace(ns)`: the AppProject keeps its name `<product>-<cluster>` and its policies and its destination becomes `ns` (empty, or no option, is the product's name, as before). `delivery.ProductInput` carries `Namespace` (cd-delivery's `products.<name>.namespace`, taken by kind `product` since v0.38.0), and `delivery.Product` collects the AppProjects whose destination is that namespace (empty is `Name`). The signatures are source-compatible: existing callers compile and get the same rows. The charts do not change. Unset, every existing render and row is byte-identical (no existing golden moves).

## v0.39.0

- **Added:** the metrics gate by reference. `cd-pipeline` `metricsGate.objects` (default `true`): with `false` a gated Stage names `<slug>-<stage>-metrics-gate` and renders none of the gate's objects (ServiceAccount, ConfigMap, AnalysisTemplate), for whoever owns the cluster the gate runs on to render under that name, as `promotedVersion.objects` does for the promoted-version check. `cd-project` takes the platform's sealed `pipeline.project.metricsGateStages` (Stages of `stageOrder`, refused otherwise) and always renders with `metricsGate.objects: false`, so a company's render still holds Applications, Warehouses, Stages and ProjectConfigs only. New cases `cd-pipeline/metrics-gate-by-reference` and `cd-project/metrics-gate` (goldens) and fixture `metrics-gate-stage-unknown`. Unset, every existing render is byte-identical (no existing golden moves).
- **Added:** `cd-project` `pipeline.project.semver`, the platform's range of the project's chart, sealed by `platformDigest`. Every Warehouse of the project (`project.source`, each source, each customer) subscribes within the company's range AND the platform's, as one constraint (an OR on either side is distributed), so a floor the platform cannot install below, or a ceiling it has not prepared for, holds whatever the company's `project.yaml` says, while the company keeps its own narrower range. A pin outside that constraint is refused, and a platform range that is not a semver constraint fails the render. New case `cd-project/platform-semver` (golden) and fixtures `pin-outside-platform-range`, `platform-semver-invalid`. Unset, every existing render is byte-identical (no existing golden moves).

## v0.38.0

- **Behaviour change (`cd-pipeline`, the script check only):** the ConfigMap `<slug>-<stage>-verify-promoted-version` that a Stage's promoted-version check mounts (`promotedVersion.gateImage` unset) carries the new text of `files/verify-promoted-version.sh`, with the artifact mode (`ARTIFACT_REF`) beside the chart mode; the goldens `e2e-hook`, `everything`, `graph`, `no-project` and `sources` move in that ConfigMap alone. With `ARTIFACT_REF` unset, which is every check of a chart, the script judges and reports exactly as before. Opt-out: set `promotedVersion.script` to the previous script (v0.37.0's `files/verify-promoted-version.sh`), which the ConfigMap then carries verbatim.
- **Added:** the promoted-version check covers every part of a release. With `graph.promotedVersion` (or a Stage's `verification.promotedVersion`) each `cd-pipeline` companion gets a check of its own beside the chart's, the AnalysisTemplate `<slug>-<stage>-promoted-<companion>`, and the Stage passes `<companion>-digest` (or `-version`) beside `chart-version`. A part that none of the Stage's Applications renders now fails on its own instead of being skipped while another part matched. The check (`files/verify-promoted-version.sh` and the promotion-gate image's `promoted-version`) takes `ARTIFACT_REF`: an artifact deployed by its digest is rendered by an Application whose source's Helm values name it, and is at the promoted version when they name `EXPECTED` (the digest) too, compared, Synced and Healthy. With `promotedVersion.objects: false` the Stage names the companions' checks and the platform renders them (`cd-project`'s packaged `cd-pipeline` is refreshed). New case `cd-pipeline/companion-checks` (golden); the jq parity test covers the artifact program, and two promotion-gate tests cover the artifact path. Without companions nothing else of a render moves: the goldens whose pipelines run the script move only in the ConfigMap `<slug>-<stage>-verify-promoted-version`, whose script text gains the artifact mode (a chart's check, with `ARTIFACT_REF` unset, runs as before).
- **Added:** `cd-project` `project.companions`, a static bundle released beside the chart and promoted with it in one Freight (`artifact`, `semver`; kind `static-site`), through `cd-pipeline` `companions`. Beside each install the companion is an install of the platform's `static-site` chart keyed `<key>-<name>` in `pins`, `values` and `products` (the platform gives `chartVersion` and `platformValues`; the artifact and kind are the company's), the service `<service>-<name>` in the install's namespace, named for a customer `<prefix><project>-<name>`. The Stages watch `<project>` and `<project>-<name>`. `project.customers[].companions.<name>.semver` holds one customer to its own line of the bundle. `cd-delivery` kind `static-site` now takes `applicationName`, `vendor` and `customer` as kind `product` does, so one call renders the sites of several customers. The products schema of `cd-project` lets a companion's facts (with `chartVersion`) skip `interface` and `hostname`. New case `cd-project/companions` (golden) and fixtures `companion-artifact-by-platform`, `customer-companion-unknown`, `companion-pin-unknown`, `companion-key-clash`, `companion-artifact-with-tag`; the proofs derive the companions' slices and cd-pipeline project independently. Unset, every existing render is byte-identical (no existing golden moves).
- **Added:** `cd-pipeline` `projects[].companions`, further artifacts that move with the chart in one Freight, by name, each with the keys of `chart` and a `pinKey` template (default the chart's filled key with `-<companion>`), for a release that is an api chart and a static bundle with versions of their own. Every Warehouse of the project (its own, each source's and each customer's) subscribes to the chart and to every companion, so a new version of either makes one Freight that holds both; each Stage writes the chart's pin and one pin per companion in one `yaml-update` (one commit), each companion read from the Freight by its repository. `customers[].companions.<name>.semver` holds one customer to its own line of a companion, in its Warehouse alone, so a fix of that line reaches that customer only. Refused: a companion on the chart's or another companion's repository, companions with `warehouse.subscriptions`, a spelled-out `promotionTemplate`, a customer's companion the project does not have, and a companion key naming a token the project does not set. The promoted-version check compares the chart alone. New cases `cd-pipeline/companions` and `companions-one-install` (goldens) and fixtures `companion-same-repository`, `companions-with-subscriptions`, `customer-companion-unknown`, `companions-promotion-template`, `companion-pin-key-customer-unset`. The packaged `cd-pipeline` of `cd-project` is refreshed (`cd-project` does not take the key yet). Unset, every existing render is byte-identical (no existing golden moves).
- **Added:** `cd-project` `project.customers` and `pipeline.project.customers`, one Kargo Project for a product installed for several customers. The platform registers the customers (`pipeline.project.customers`, sealed by `platformDigest`, not with `pipeline.project.customer`); the company names the ones it installs, each a name or `{name, chart, semver}` with a chart of its own (`infraChart` follows it as `<chart>-infra`). Each customer gets a Warehouse `<project>-<customer>` and a chain of Stages named by `pipeline.graph.stageName` (now taken, default `{stage}-{customer}`), and each install is keyed by its Stage's name in `pins`, `values` and `products`, is the service `<project>-<customer>` (release and namespace) and takes the customer as `{customer}` and the project's name as the middle of its Application names. The pin key defaults to `pins.<graph.stageName>` with customers. Refused: a customer the platform did not register, one named twice, either list without the other, `customer` beside `customers`, `project.sources` or `stageSources` beside them, a pin or values key that is a bare cluster, a customer chart that is not `oci://`, and a `stageName` that names two Stages alike. New case `cd-project/customers` (golden) and fixtures `customers-not-registered`, `customers-twice`, `customers-not-registered-by-platform`, `platform-customers-not-installed`, `customer-and-customers`, `customers-with-sources`, `customers-pin-by-cluster`, `customer-chart-not-oci`, `customers-stage-name-clash`. Unset, every existing render is byte-identical (no existing golden moves).
- **Added:** `cd-pipeline` `projects[].customers`, one Kargo Project for a product with several customers (derived Stages only, `stageOrder`). Each customer, a name or `{name, chart}`, gets a Warehouse `<warehouse>-<customer>` on the project's `chart` (or its own) and a chain of Stages of its own, one for each Stage of `stageOrder`, named by the new `graph.stageName` (default `{stage}-{customer}`): its first Stage takes Freight from its Warehouse and promotes on its own, each later one from the customer's own upstream, and none requests another customer's Warehouse. The project renders no Warehouse of its own. In Application names and pins `{stage}` stays the Stage of `stageOrder` and `{customer}` is the customer, so pins can live at `projects/{slug}/{customer}/{stage}/pin.yaml`; `access.approvers` renders one subject for each customer's Stage (a subject name without `{customer}` takes it as a suffix), and `access.admins` covers every Stage. A metrics gate's endpoint is looked up by the Stage of `stageOrder`. Not with `sources` or `stageSources`; with spelled-out `stages` it is refused. The Go library's `delivery.ProductInput` and `ProductPipeline` carry `Customers`. New case `cd-pipeline/customer-chains` (golden, three customers, nine Stages) and fixtures `customers-with-sources`, `customers-twice`, `customers-without-stage-order`. The packaged `cd-pipeline` of `cd-project` is refreshed (`cd-project` does not take the key yet). Unset, every existing render is byte-identical (no existing golden moves).
- **Added:** `cd-delivery` lets a product (kind `product`) be one install of a shared product for one customer. `products.<name>.namespace` is now taken by a product too (it was `chart` and `static-site` only): the Applications deploy there, and the mTLS peers of `workloadIdentity` name it; the product's key still names its Helm release, its Helm objects and its pins. `products.<name>.applicationName` is the middle of its Application names (default the key), so installs of one product share it. `products.<name>.vendor` and `.customer` lay over `platform.vendor` and `platform.customer` for that product's `{vendor}` and `{customer}` tokens, so one call renders the installs of several customers. With `chart` naming the shared charts, `products: {shop-globex: {chart: shop, namespace: shop-globex, applicationName: shop, customer: globex}}` and `applicationPrefix: "east-{customer}-"` give the Application `east-globex-shop` in `shop-globex`. `cd-company` and `cd-project` take the keys with the rest of `products`; their packaged dependencies and composed schemas are refreshed. New case `cd-delivery/customer-installs` (golden) and fixture `chart-kind-application-name`. Unset, every existing render is byte-identical (no existing golden moves).

## v0.37.0

- **Added:** `cd-pipeline` `projects[].noAutoPromote`, the derived Stages that do not promote on their own; it wins over `autoPromote` and over the rule that a Stage with no upstream does, and a name that is not a Stage of `stageOrder` is refused. Until now a derived Stage with no upstream always promoted on its own, so a pipeline could not be held still while a project moves to another Kargo Project. The Stage is written into the `ProjectConfig` with `autoPromotionEnabled: false` rather than left out, so a ProjectConfig an earlier render left behind cannot keep it promoting; a Stage spelled out takes `stages[].noAutoPromote: true` for the same. An explicit `stages[].autoPromote: false` renders as before (no entry). New case `cd-pipeline/no-auto-promote` (golden) and fixture `no-auto-promote-unknown-stage`. Unset, every existing render is byte-identical (no existing golden moves).
- **Added:** `cd-pipeline` `projects[].vendor` and `.customer`, and the project tokens `{product}` (the slug, the word `cd-delivery` uses), `{vendor}` and `{customer}` beside `{project}`, `{slug}` and `{stage}` in `promotion.pinFile`, `pinKey`, `commitMessage` and `prTitle`; `graph.applicationName` takes all of them beside `{stage}` and `{app}` (it took those two only). A template that names `{vendor}` or `{customer}` for a project that does not set it is refused. New case `cd-pipeline/installation-tokens` (golden) and fixtures `application-name-customer-unset`, `pin-file-vendor-unset`, `vendor-not-a-name`. A `{product}`, `{project}` or `{slug}` that an existing `graph.applicationName` spelled, or a `{product}` in an existing pin template, was written out as it stood and is now filled; nothing else of an existing render moves (no existing golden moves).
- **Added:** `cd-delivery` `platform.vendor` and `platform.customer`, the `{vendor}` and `{customer}` tokens of `platform.appProject`, `applicationPrefix` and `applicationLabels`; one of the three naming a token the platform does not set is refused. `cd-company` and `cd-project` take them with the rest of `platform`. New case `cd-delivery/installation-tokens` (golden) and fixtures `app-project-customer-unset`, `application-prefix-vendor-unset`. Unset, every existing render is byte-identical.
- **Added:** `cd-project` lets the platform name the project's Kargo Project: `pipeline.project.name` (tokens `{project}`, `{product}`, `{vendor}`, `{customer}`; `pipeline.project.vendor`, `.customer`), for instance `cd-{vendor}-{customer}-{project}`. The Warehouse, Stages and ProjectConfig then live in that namespace and `project.name` becomes the slug, so Application names, the pin key, the workload namespace and check names stay; the Warehouse keeps the project's own name, and cd-pipeline's `{project}` token is the Project's name too (use `{slug}` or `{product}` in wording that should not move). With `platform.<cluster>.argocdNamespace` and `pipeline.argocd.namespace` set to the same name the Applications live in the project's own namespace, and `platform.<cluster>.appProject` (`{product}-{cluster}`) gives one AppProject per Stage; the namespace, the Kargo Project and the AppProjects themselves remain the platform's to render. `pipeline.project.noAutoPromote` (the platform's, sealed) and `project.pipeline.noAutoPromote` (the company's) hold Stages back, added together. `pipeline.project` is sealed by `platformDigest` like the rest of `pipeline` (the digest's formula does not change) and the company's `project` has no key for it. New cases `cd-project/own-namespace`, `own-namespace-new-names`, `no-auto-promote` (goldens) and fixtures `company-sets-kargo-project`, `company-holds-via-platform-key`, `company-sets-argocd-namespace`, `project-sets-kargo-project`, `kargo-project-vendor-unset`, `kargo-project-name-too-long`, `pin-key-customer-unset`, `platform-vendor-unset`, `no-auto-promote-unknown-stage`, `platform-no-auto-promote-unknown-stage`. The packaged dependencies of `cd-company` and `cd-project` are refreshed. Unset, every existing render is byte-identical (no existing golden moves).

## v0.36.0

- **Added:** `cd-pipeline` `projects[].warehouse.freightCreationCriteria` (`expression`, required and non-empty), rendered as the Warehouse's `spec.freightCreationCriteria`: Kargo creates Freight from a discovery only when the expression is true, for instance `imageFrom('repo-a')?.Tag == imageFrom('repo-b')?.Tag` over two `warehouse.subscriptions`, so that the two images move together. It is set on the project's own Warehouse alone; the Warehouses of `sources` do not take it. The upstream is Kargo 1.11 (`Warehouse.spec.freightCreationCriteria`). New case `cd-pipeline/freight-creation-criteria` (golden) and fixtures `freight-criteria-empty-expression`, `freight-criteria-unknown-key`. The packaged `cd-pipeline` dependency of `cd-project` is refreshed with it (`cd-project` itself does not take the key). Unset, every existing render is byte-identical (no existing golden moves).

## v0.35.0

- **Added:** `cd-pipeline` `projects[].sources`, further sources of a project's chart by name, each with the keys of `chart`. Each one renders a Warehouse of its own, `<warehouse>-<source>`, with the project's `warehouse.interval` and `freightCreationPolicy`. A Stage takes one with `stages[].source`, or, for derived Stages, `projects[].stageSources.<stage>`: it requests that Warehouse's Freight, and its promotion (`vars.chartRepo`), its promoted-version check (`CHART_REPO`) and the digest rule read the source in place of `chart`. A Stage and its upstream must take the same source (refused at render). When a derived project names any source, a Stage with no upstream that is not the first of `stageOrder` promotes by pull request rather than by a push. New case `cd-pipeline/sources` (golden) and fixtures `stage-source-unknown`, `stages-source-unknown`, `upstream-other-source`. Unset, every existing render is byte-identical (no existing golden moves).
- **Added:** `cd-project` `project.sources` (`chart`, `semver`, `versionPrefix`, `subscribeAs`) and `project.pipeline.stageSources`, passed to `cd-pipeline` as above. A cluster whose Stage takes a source installs every ring from that source's repository (its product facts' `repository`; `infraChart` follows it, `kind` stays `source`'s). A source must be an `oci://` reference to the same `<chart>` as `source.chart`, `default` is not a source name, and `stageSources` must name Stages of `stageOrder` and keys of `sources`. This is for a company that installs preview builds on a development cluster and releases elsewhere; the platform's AppProjects must allow the further repository. New case `cd-project/sources` (golden) and fixtures `stage-sources-unknown-source`, `stage-sources-unknown-stage`, `source-other-chart`, `sources-not-oci`, `source-named-default`. Existing renders do not move.

## v0.34.0

- **Added:** `cd-pipeline` `promotedVersion.objects` (default `true`). With `false`, a Stage that runs the promoted-version check still names it (`verification.analysisTemplates: [<slug>-<stage>-promoted-version]`, argument `chart-version`), but its ServiceAccount `kargo-verify-<stage>`, Role and RoleBinding `kargo-verify-<project>-<stage>`, script ConfigMap and AnalysisTemplate are not rendered and no image is needed: whoever owns the cluster the check runs on renders them under those names. The end-to-end operation check renders its ServiceAccount itself then. New case `cd-pipeline/promoted-version-by-reference` (golden). Unset, every existing render is byte-identical.
- **Added:** `cd-project` lets the platform turn the promoted-version check on for a company's Stages: the allowlisted `pipeline.graph` accepts `promotedVersion`, and every derived Stage names `<project>-<stage>-promoted-version`. The check's objects are the platform's: `cd-project` always renders it with `promotedVersion.objects: false`, so a company's render still holds Applications, Warehouse, Stages and ProjectConfig only. New case `cd-project/verification` (golden); `TestProjectVerificationIsNamedNotRendered` proves that even platform settings that ask for the objects, past the schema, render none. Existing renders do not move.

## v0.33.0

- **Added:** chart `cd-project`, one company project per release, for a platform that renders one Argo CD Application per project. Company files supply `project` (name, `source.chart`/`kind`/`infraChart`/`semver`/`versionPrefix`/`subscribeAs`, `clusters`, `pipeline.stageOrder`/`autoPromote`/`upstreams`), `values.<cluster>.{infra,app,e2e}` and `pins.<cluster>` (`""` dormant); the platform's `valuesObject` supplies `clusters`, `platform.<cluster>`, `products.<cluster>`, the allowlisted `pipeline` settings and `platformDigest`, a sha256 over those four keys that a company file adding to them breaks. The chart source is the company's: `source.chart` (`oci://<repository>/<chart>`) is put into every cluster's product facts, so each ring installs `<chart>`, `<chart>-infra`, `<chart>-e2e` from it, and a `products.<cluster>` that sets `repository` or `chart` is refused (the platform restricts sources through its AppProjects); So is the kind of product: `source.kind` (`product`, the default, or `chart`, the app ring alone) is put into every cluster's facts as `kind`, and a `products.<cluster>` that sets `kind` is refused; the platform's facts follow it (`interface` and `hostname` for a `product`, only `namespace` for a `chart`). `infraChart`, optional, must be `<chart>-infra` and is refused with `source.kind: chart`, as are a chart's `values.<cluster>.infra` and `.e2e`; `static-site` is not a `source.kind`. Per cluster it renders exactly the Applications `cd-company` renders for the project on that cluster with those facts (proved byte-identical), and the project's Warehouse (one subscription, to `source.chart`; the infra chart follows the same pin), Stages and ProjectConfig through `cd-pipeline` with `createProject: false`; no Project, credentials, verification or access objects, refused by the schema and checked on the render. Cases `minimal`, `full`, `layers`, `chart-kind` (goldens) and 38 refusal fixtures; `docs/reference.md#cd-project` gives the digest's computation outside Helm.
- **Changed (no render change):** `cd-company`'s adapter moved into the named template `cd-company.render` (`templates/_render.tpl`), which `cd-project` calls per cluster; `cd-company.assertOwnership` takes an optional `chart` for its message. `cd-pipeline`'s schema accepts Helm's `global`, so the chart can be packaged as a dependency. No existing golden moves.

## v0.32.0

- **Added:** `cd-pipeline` `projects[].createProject` (default `true`). With `false` the chart renders no `Project` for that project, only the rest of it in the project's namespace: Warehouse, Stages, ProjectConfig, access, verification and the write-back `ExternalSecret`. This is for an installation where one party owns the cluster-scoped Project, and so its namespace, and another owns the pipeline inside it. With `argocd.namespace` set, the verification's Role and RoleBinding read Applications from that namespace, as before. `projects[].annotations` (the Project's own) are refused with `createProject: false`. New case `cd-pipeline/no-project` (golden) and fixture `no-project-with-annotations`. Unset, every existing render is byte-identical (no existing golden moves).

## v0.31.0

- **Added:** `cd-company` leaves the hostname and paths of a route to the company. `route` was reserved whole in a company's `values.<service>.{infra,app,e2e}` of a `product` and a `chart`; it is now reserved by its attachment: `route.parentRef`, `route.parentRefs`, `route.sectionName`, `route.enabled`, `route.surfaces` and `route.faro` are refused as platform-owned, and anything else under `route` (`hostname`, and the hostnames, paths or rules a product chart reads) is the company's and merges over what the platform composed. A scalar in place of `route` is still refused. A `static-site` keeps `route` reserved whole. What the platform sets through `platformValues` or an open layer stays reserved path by path, as before. The fixture `product-company-sets-route` now refuses `route.parentRef`; new fixtures refuse each reserved route key and a scalar `route`, and the case `cd-company/route` (golden) shows a company hostname and paths with the platform's parent kept. Existing renders do not move.

## v0.30.1

- Dependency updates.

## v0.30.0

- **Added:** `cd-company` knows the kind of each product: for a `kind: chart` service it refuses a `values.<service>.infra` or `.e2e` payload by name, pin or no pin. Until now a dormant service's payload was checked against the three rings of a product only, and the refusal appeared with the first promotion. The reserved roots of a chart's `values.app` are the product's, as before. Nothing that rendered stops rendering (new case `kind-chart`; no existing golden moves).
- **Added:** `cd-delivery` `products.<name>.kind: static-site`: a site served from an OCI artifact, as two Applications of one release of the `static-site-infra` and `static-site` charts (`chartVersion`, from `repository`), named `<prefix><name>-infra` and `<prefix><name>`, both the Helm release `<name>`. `pin` is the artifact's `sha256:` digest (a tag is refused) and `artifact.ref` its repository. The chart writes `fullnameOverride`, `installName`, `serviceAccount.name` and `site.artifact.{ref,digest}`; no `platformValues` or `values` may set or replace them. Everything else is the platform's `platformValues` and the product's `values`. `platform.staticSite.infraLabels` and `.siteAnnotations` are copied verbatim onto the two Applications, for an installation that orders them. `layers`, the end-to-end ring and the product keys of the other kinds are refused by name. `cd-company` delivers the kind with its own ownership list: a company's `values.<service>.{infra,app}` may not set `fullnameOverride`, `serviceAccount`, `registry`, `identity`, `access`, `tier`, `route`, `tls`, `installName` (`infra`) or `site.artifact` (`app`), and `values.<service>.e2e` is refused by name, with or without a pin (new case `cd-company/kind-static-site`). A `static-site` artifact repository may carry a registry port (`host:5000/site`; new case `kind-static-site-registry-port`). Unset, every existing render is byte-identical (new goldens `kind-static-site`, `kind-static-site-minimal`; no existing golden moves). The composed `cd-company` schema and its packaged `cd-delivery` dependency are refreshed with it.
- **Added:** `delivery.ProductInput` and `delivery.ProductPipeline` carry optional `Git` (`RepoURL`, `Credentials`, `NoCredentials`), `Promotion` (`Branch`, `PinFile`, `PinKey`, `CommitMessage`, `PRTitle`, `PRLabels`, `Provider`, `Retry`, `Gate`) and `Kind`, the per-project overrides of `cd-pipeline` and the product kinds of `cd-delivery` (constants `KindProduct`, `KindChart`, `KindStaticSite`), so a platform's generator can pass them on. The values are copied, not interpreted or checked; the zero values leave every row exactly as before. No chart changes.

## v0.29.0

- **Added:** `cd-pipeline` per-project `projects[].git` (`repoURL`, `credentials`, or `credentials: false` for none) and `projects[].promotion` (the keys of `promotion`): a project lays its own repository, branch, pin file, pin key, commit and pull-request wording, provider, retry and gate budgets, and write-back credentials over the release's, which stay the defaults (`retry` and `gate` merge key by key, every other key replaces). The `ExternalSecret`, `vars.gitRepo` and the promotion steps of a project follow its effective values. A project that sets neither renders byte-identically (new golden `per-project-git`; no existing golden moves).
- **Added:** `cd-pipeline` refuses a `promotion.pinFile` that is absolute or contains `..`, at the release and in a project. A render that used one wrote outside the cloned repository; no value in use by the goldens is affected.
- **Added:** `cd-pipeline` `projects[].chart.pin: digest` (with `subscribeAs: image`): the promotion writes the Freight image's digest where it would write the tag, and `promotion.commitMessage` and `promotion.prTitle` gain a `{tag}` token. `projects[].chart.strictSemvers` sets the image subscription's `strictSemvers` (unset keeps `false`). A digest project refuses `versionPrefix`, `name` and a Stage's `verification.promotedVersion`, and its derived Stages leave the promoted-version check out. Unset, every existing render is byte-identical (new golden `digest-pin`; no existing golden moves).
- **Added:** `cd-delivery` `products.<name>.platformValues.{infra,app,e2e}` and `products.<name>.layers[]` (`name`, `since`, `required`, `values.{infra,app,e2e}`): payloads the platform owns, applied after what the chart composed and before the product's own `values`. A layer applies when the product's `pin` is at or above `since` (`>=since-0`: a leading `v` is ignored, a prerelease of `since` counts, a pin that is not a version turns every layer off); `required: true` makes a pin below `since` a render failure. Unset, every existing render is byte-identical (new goldens `layers`, `platform-values`; no existing golden moves).
- **Added:** `cd-company` accepts `platformValues` and `layers` in `products` (the composed schema is regenerated) and reserves, per service, every path they set against the company's `values`: a company value on such a path, or a scalar or list where the platform has a map, is refused as platform-owned. The layers are resolved at render against the company's pin, so a closed layer reserves nothing. The packaged `cd-delivery` dependency is refreshed with the chart (new golden `layers`).
- **Added:** `cd-delivery` `products.<name>.kind` (`product`, the default, or `chart`) and, for a `chart`, `products.<name>.namespace`: a single chart delivered as one Application named after the product (`pin`, `repository`, `chart`, `namespace` and `values.app` only; the rings, `interface`, `hostname` and every other product fact are refused by name). An `oci://` repository renders `repoURL: <repository>/<chart>` with `path: .`; any other renders `repoURL: <repository>` with `chart: <chart>`. `interface` and `hostname` stay required for a `product`. Unset, every existing render is byte-identical (new goldens `kind-chart-oci`, `kind-chart-index`; no existing golden moves). The composed `cd-company` schema and its packaged `cd-delivery` dependency are refreshed with it.
- **Added:** `registryread.Args.Registries` (`[]Registry{AccountID, Region, Repositories}`; no repositories means every repository of the account) and `registryread.PolicyDocumentFor(partition, registries, discover)`: an identity may read several registries. One registry with every repository gives the same policy document as before, byte for byte (`PolicyDocument` now delegates to it; `RegistryAccountID` and `RegistryRegion` remain and are exactly one implicit registry; setting both forms is an error); several give one statement with a sorted, de-duplicated `Resource` list, and the token statement stays on `*`. New refusals: an empty or duplicate registry, a wildcard, separator or whitespace in an account or region, an empty, rooted, spaced or `..` repository pattern, and a policy over IAM's 6144-character managed-policy limit. A registry in another region than the one argocd-ecr-updater refreshes its token for needs that tool changed as well. No chart changes.

## v0.28.1

- `github.com/klauspost/compress` v1.20.3, which fixes GO-2026-6865 (a panic decoding two-block frames).

## v0.28.0

- **Added:** `cd-webhook-relay` and the `webhook-relay` image (`ghcr.io/truvity/cd/webhook-relay`, from `cmd/webhook-relay`): a fan-in relay in front of Argo CD's `/api/webhook`, for an installation whose Applications pull from repositories of several GitHub organisations. Argo CD verifies every GitHub delivery against one secret (`webhook.github.secret`); the relay accepts a delivery signed by any configured sender's own secret (one per organisation, rotated independently, re-read from the mounted file when it changes), refuses one whose payload names an owner that sender does not hold (`403`), answers `ping` itself, and forwards the rest with the same body re-signed (`X-Hub-Signature-256`) with the one secret Argo CD knows. The chart renders a two-replica Deployment with its own ServiceAccount, a PDB, a zone spread, a Service on `:80`, and optionally a ServiceMonitor and a NetworkPolicy (both off); it creates no Secret. Nothing existing changes. See [the guide](docs/webhook-relay.md).

## v0.27.0

- **Added:** `delivery.ValidateCompanyRepo(branch, writeApp, RepoFacts)`, the rules a company delivery repository must meet for Kargo's write-back: the default branch is the one delivery reads, no human approval is required, the `check` context (`delivery.CompanyCheck`) is required by a default-branch ruleset that names the write-back App as a bypass, and classic protection does not require it (it cannot carry an App bypass). It returns every violation. `RepoFacts` and `BranchRuleset` are plain inputs, so a caller maps its own repository registry onto them.

## v0.26.3

- **Added:** `cd-pipeline` `projects[].chart.subscribeAs: image`, for an OCI chart whose tags carry a `v` (`v1.2.9`): Helm's tag listing, which Kargo's chart discovery uses, accepts only strict semver and drops every such tag, so the Warehouse never discovers a version. With `image` the Warehouse subscribes to the repository as an image (`imageSelectionStrategy: SemVer`, `strictSemvers: false`, `constraint` from `chart.semver`, `discoveryLimit`), a leading `oci://` is dropped, and the promotion steps and the Stage's `chart-version` argument use `imageFrom(...).Tag`, so the pin keeps the tag's `v`; `chart.name` and `chart.versionPrefix` are refused with it. The default is `chart` and every existing render is byte-identical.
- **Added:** `cd-company`, a service-allowlisted adapter from company-owned string pins and infra/app/e2e values to the existing `cd-delivery.applications` renderer. Empty pins are dormant; missing pins, unknown services/rings/keys and platform-owned payload overrides fail. The existing cd-delivery application chart is a locked, packaged dependency whose own products are required to stay empty, so it renders no duplicate Applications. Templates have one source tree; strict platform/product schemas are composed from cd-delivery with a drift check, and chart proofs detect stale dependency archives. The chart ships under the existing cd tag with the Go module.
- **Added:** `chartgate.Gate.RunApplications`, `SourceMapping` and CLI `-application`/`-sources` for actual root Applications and multiple caller-owned Git checkouts at verified immutable revisions. Arbitrary named refs select the supplied candidate checkout, with chart-shipped/listed files and the selected inline representation layered in Argo CD order. `valuesObject` (even `{}`) replaces inline `values`, matching Argo CD rather than merging the two representations. Reports expose selected source revisions. Existing bootstrap mode remains available.
- **Behaviour change (`chartgate`):** remote Application-producing charts are now followed through their descendants, just like local charts. A wrapper success can no longer hide a child's pull, authentication, schema or template failure. Traversal detects cycles, bounds depth/render contexts and preserves distinct values/release/namespace contexts. Missing source refs and required chart-shipped files fail rather than being omitted. Local ordinary value-file paths resolve relative to their chart within the checkout. Required private ECR authentication remains fail-closed in CI.

## v0.26.2

- Dependency updates.

## v0.26.1

- Dependency updates.

## v0.26.0

- **Breaking (`deploy/pulumi/registryread`): `WithLegacyTopLevel` is removed.** It set truvity/k8s podidentity's `LegacyTopLevel`, an alias from the top-level URN a child had before it was wrapped in the component. A stack applied with the component holds the component URNs, so the alias resolves to nothing. Apply every stack that passes it with your current version, then drop the option: a preview shows no create or delete. The charts do not change.

## v0.25.0

- **Behaviour change:** `cd-argocd` wraps the upstream `argo-cd` chart 10.10.3 (Argo CD v3.5.5), up from 9.7.0 (v3.4.4); the vendored archive, `appVersion`, goldens and docs move with it. Read before upgrading: the 10.0.0 upstream default `global.networkPolicy.create` flipped from `false` to `true`, so a render with no values now includes a NetworkPolicy per component (server open, repo-server and redis limited to the Argo CD components, metrics ports open); set `argo-cd.global.networkPolicy.create` (or the shared `global.networkPolicy.create`) to `false` to keep the old render. Argo CD 3.5 itself brings Helm 4 (plain-HTTP OCI repositories now need `insecureOCIForceHttp`, `spec.source.helm.version` is ignored), a React 19 UI (UI extensions must be rebuilt) and impersonation applied to server operations; the upstream guide `3.4-3.5` lists them. The presets and their values are unchanged.

## v0.24.0

- **Added:** Go package `deploy/pulumi/registryread` (Pulumi, through truvity/k8s's `podidentity` component): the cross-account registry read identity of a delivery tool on EKS, an IAM role and managed policy (`PolicyDocument`: the ECR token, pull, and list/describe for a tool that discovers versions) bound to the tool's ServiceAccount by a Pod Identity association, for `ArgoCDRepoCreds` (argocd-ecr-updater) and `KargoController`. `WithNames`, `WithImports`, `WithLegacyTopLevel`, `WithIgnoreAssociationTags` and `WithResourceOptions` let an installation that already runs one keep its URNs. The module now requires the Pulumi SDK and truvity/k8s; no chart changes.

## v0.23.0

- **Added:** `cd-delivery` `platform.alerts.ignoreDifferences` (entries the application ring of every product whose alerts reach its chart, `alerts.enabled` at interface 12 or higher, gets before its own: a rule kind with server-side defaults, such as a VictoriaMetrics `VMRule`'s `record: ""`) and `platform.dashboards` with `products.<name>.dashboards` (the cluster's dashboard folder and data sources, handed to the application ring as `observability.dashboards`). Both unset: every existing render is byte-identical (new golden `alerts-dashboards`).

## v0.22.0

- **Added:** `cd-argocd` presets `behind-gateway` (the server's HTTPRoute on, plain HTTP behind a gateway that ends TLS, a ClusterIP Service) and `sync-timeout` (a sync operation running longer than an hour is ended). Opt-in values files: a render that names neither is byte-identical (new golden `behind-gateway`).

## v0.21.0

- **Added:** `cd-pipeline` derived Stages: a project may give `stageOrder` (its Stage names in promotion order) instead of `stages`, and the chart derives each Stage's upstream, auto-promotion, Applications, end-to-end Application and checks from the new `graph` values (`upstreams`, `applicationName`, `promotedVersion`) and the project's `upstreams`, `autoPromote`, `applications`, `applicationsByStage`, `e2eStages`, `e2eApplication` and `metricsGateStages`; `access.approvers` derives one approver subject per Stage after the first (`graph.approvers`) and `access.admins` one admin subject (`graph.admins`). A project that spells its `stages` out renders byte-identically (new golden `graph`).
- **Added:** `cd-pipeline` built-in metrics gate: `stages[].verification.metricsGate` (or `metricsGateStages`) renders the bake-window gate as a Job check from the new `metricsGate` values (issuer, per-Stage endpoint, projected token, private root, bake numbers) and `projects[].metricsGate` (workload namespace and release, `e2eJobRequired`), running the shell script now shipped as `files/verify-metrics-gate.sh` (tested in `tests/scripts`) or, with `metricsGate.gateImage`, the promotion-gate image. Off unless asked for: every existing render is byte-identical (new goldens `graph`, `metrics-gate-image`).

## v0.20.1

- Dependency updates.

## v0.20.0

- **Added:** `cd-delivery` `products.<name>.chart` and `delivery.ProductInput.Chart`: a product may install another product's charts, so one product runs as several tenants, each its own product (namespace, Helm release, Applications, pin, Kargo Stages and AppProjects named after it). The Application's source becomes `<repository>/<chart>[-infra|-e2e]`, and `delivery.Product`'s default repository `<registry>/<chart>/charts`. Unset, it is the product's own name and every existing render is byte-identical (new golden `tenant-chart`).

## v0.19.0

- **Added:** package `promotiongate` and its command `cmd/promotion-gate`, published as the image `ghcr.io/truvity/cd/promotion-gate` (distroless, linux/amd64 and arm64) at every tag: the two Kargo verification checks of a pipeline as Go, so their Job image needs no shell, curl or jq. `promotion-gate promoted-version` is `cd-pipeline`'s promoted-version check; `promotion-gate metrics-gate` is the bake-window metrics gate (wait until the promoted version is the only one serving, then pass on a sample count of prober journeys, failing early on a failure ratio, a restart, a firing alert or the version's own failed e2e Job). Both read the environment the shell scripts read and decide exactly as they did, exit codes included; every scenario of the scripts' own test suites is ported, and the jq and awk semantics are proven against real jq and busybox awk.
- **Added:** `cd-pipeline` `promotedVersion.gateImage` (empty by default): set to the `promotion-gate` image, the promoted-version check runs it (`/ko-app/promotion-gate promoted-version`) with no script ConfigMap and no jq volume, and needs neither `promotedVersion.image` nor `.jqImage`. Unset, every existing render is byte-identical. The metrics gate needs no chart change: it is a `verification.checks[]` entry running the same image (new golden `promotion-gate`).
- **Added:** Go package `delivery`, the delivery charts' rules a platform's generator needs before rendering: `PinKey` (`<camelCase product>Chart`), `KebabCase`, `KargoProject`/`KargoProjects` (a product's pin has the Project named after it, any other pin `platform-<kebab key>`), `KargoControllerNamespaces` (cd-kargo's own), `ValidAvailability` and `Platform.Complete` (interface 14's availability and database facts), `Suffixes`/`DefaultSuffixes`/`Renames` (cd-delivery `applicationSuffixes`), `Owners`, `Product` and `PlatformCharts` (the pipeline rows cd-pipeline renders, with the owned-but-undeclared and declared-but-unowned pins returned to the caller), and `ProberServiceAccount`/`ProberGranted`/`DefaultProberComponents` (cd-delivery's `e2e.proberGranted`). No chart changes.
- **Added:** Go package `appproject`: `AppProject`/`Role` rows (cd-argocd and cd-pipeline `appProjects`), `Name` (`<product>-<cluster>`), `Policies`, `Deployer` (one deployer role, `DeployerActions` get/create/sync/delete), `Sort`, `ForNamespace`. No chart changes.

## v0.18.0

- **Added:** `cd-cluster-registration`, a new chart with no upstream: one Argo CD cluster Secret per entry of `clusters` (`name`, `server`, `config` verbatim as indented JSON with sorted keys, `data` by default or `stringData`, labels and annotations). Renders Secrets and nothing else; nothing with no clusters.
- **Added:** `cd-argocd` presets `health-opt-in`, `ha`, `on-demand`, `core-only`, `sso-only`, `webhook-refresh`, `metrics` and `envoy-gateway` (docs/reference.md). Opt-in values files: a render that names none is byte-identical.
- **Added:** `cd-kargo` presets `ha`, `restricted`, `on-demand`, `metrics`, `sso-only` and `external-webhooks`. Opt-in: a render that names none is byte-identical.
- **Added:** `genesis.Config.Presets` (the cd-argocd presets the genesis install layers, in order; nil keeps the health preset alone) and `ChartArgs`'s variadic presets; `genesis.ResolveRepoCreds` with the `Store`/`Seed` interfaces, `genesis.OnePassword` (a Seed over the `op` CLI) and `genesis/ssmstore` (a Store over SSM SecureString parameters). Existing callers compile and behave as before.

## v0.17.0

- **Added:** `cd-delivery` `platform.applicationSuffixes` (`infra`, `app`, `e2e`): the suffix of each ring's Application NAME, for a platform that names them `<product>-inf` and `<product>-app`. The chart, its repository and the Helm release keep `<product>-infra` and `<product>`, so the objects a product's charts render keep their names. Unset: the names stay `-infra`, none and `-e2e`, and every existing render is byte-identical.

## v0.16.0

- **Added:** `chartgate` applies the values files a remote chart ships inside itself (`helm.valueFiles: [presets/<name>.yaml]`, Argo CD reads them from the chart it pulled). Before, the gate rendered a remote chart without them, so an Application that leaned on a preset for a required value failed the gate while Argo CD would have synced it. The gate extracts them from the archive it pulled, in the order listed and before the repository's `$values/` files and the inline values; a missing one fails unless `ignoreMissingValueFiles` is set. A preset that carries every value the chart needs renders as before.

## v0.15.0

- **Added:** `parity.Wrapper`, the zero-diff proof of a wrapper chart as one shared helper (layered values deep-merged, flattened to the upstream chart's own shape, both rendered, `# Source:` comments and the wrapper's own templates held out, compared byte for byte), with `DeepMerge` and `NormalizeRender`. `hack/parity.sh` is now a thin entry point to the Go test `tests/proof` built on it; the gate's verdict is unchanged. Other repositories that wrap an upstream chart use `parity.Wrapper` instead of keeping a copy of the shell script. No chart changes; no render changes.

## v0.14.0

- **Added:** `cd-pipeline` renders Argo CD `AppProject`s from the opt-in `appProjects` map (name to `{labels, annotations, spec}`, `spec` verbatim) in `argocd.namespace`, so a pipeline and the projects of the Applications its Stages watch are one chart. The chart-wide `labels` and `annotations` are not put on them. Empty by default: every existing render is byte-identical.

## v0.13.0

- **Behaviour change (interface 15 only; nothing changes for a product on 14 or lower, and no product declares 15 yet):** `products.<name>.postgres.ownerAccess` is **removed** (truvity/policy v1.47.0 amends step 15). The application ring never gets `database.owner` at 15 or higher; its long-running workloads get `database.app.*` only. A product that runs schema migrations declares the new `products.<name>.postgres.migrations: true` and is handed `database.migration.passwordSecret`, which its chart may mount only in a migration Job or hook Job. `migrations` below 15 is refused. Use `migrations`, not `ownerAccess`, from v0.13.0; v0.11.0's `ownerAccess` was never used by a pin.

## v0.12.0

- **Added:** package `genesis`, the imperative bootstrap of an Argo CD installation (repository-credentials Secret, `helm upgrade --install` of `cd-argocd` with its health preset and the installation's values file, the cluster Secret and the root Application), idempotent step by step. Moved from the estate's gitops repository: the installation's particulars (namespace, repository, cluster name, credentials source, break-glass access) are `Config` fields and arguments of `Run`. No chart changes; no render changes.

- **Added:** package `parity`, the shared machinery of an extraction's parity proof (decode a render into keyed objects, compare object sets, render a vendored or live chart, frozen fixtures, the table of moves and the prune-window guard of a swap). Moved from the estate's gitops repository; it takes a `testing.TB` and imports no test-only code. No chart changes; no render changes.

- **Added:** the repository is also a Go module, `github.com/truvity/cd`, tagged with the charts. First package: `chartgate` and its command `cmd/chartgate`, which renders every Argo CD Helm Application of a repository (walking `clusters/<cluster>.yaml` through the repository's own charts) against the chart version Argo CD will pull and the values it will hand it, so a chart that refuses its values fails in CI and not at sync. Moved from the estate's gitops repository unchanged except that the repository's own URL is the required `-self-repo` flag. No chart changes; no render changes.

## v0.11.0

- **Added:** `cd-delivery` knows delivery interfaces 14 and 15 (truvity/policy v1.46.0). The highest known interface is now 15; **nothing changes for a product that stays on 13 or lower** (every existing render is byte-identical).
  - **14, `availability`:** a new optional `platform.availability: single | high`. From interface 14 it is handed to the application ring as `availability`, which the product chart sizes its replicas and disruption budget from. Unset, nothing is passed. Below 14 it is left out.
  - **15, the runtime role is the default:** at 15 the infra ring always gets `postgres.runtimeRole`, `runtimePasswordSecret` and `runtimePassword.generate`, and `products.<name>.postgres.runtimeRole: false` is **refused**. The application ring gets `database.app.*` only; `database.owner.passwordSecret` is passed only when the product sets the new `products.<name>.postgres.ownerAccess: true` (the exception). `ownerAccess` below 15 is refused. A product below 15 keeps getting the owner credential and the `runtimeRole` opt-out as before.

## v0.10.0

- **Behaviour change:** `cd-delivery` no longer stamps `argocd.argoproj.io/sync-wave` on the Applications it renders; they carry no sync-wave at all (an Application with no other annotation has no `annotations` key). `platform.waves` is **deprecated**: optional now, accepted and ignored for one release (v0.10.0), to be removed in the next; drop it from your values. Non-Application objects keep their waves (the e2e Job's hook wave, and every `cd-pipeline` object's `waves`).

## v0.9.2

- **Behaviour change:** the e2e `argocd-update` step rendered `retry.timeout: 25m`. Kargo stores durations in Go's canonical form (`25m0s`), so ArgoCD saw the Stage as permanently OutOfSync (the same class as the Warehouse `interval` written as `30m0s`). It now renders `25m0s`, the only change in the render, and there is no opt-out: the old string is what caused the drift. `promotion.retry.timeout`, `promotion.gate.timeout` and `projects[].warehouse.interval` are user values passed through verbatim, so the schema now requires Go's canonical form (`5m0s`, `1h0m0s`, `30s`; not `5m` or `1h`) and refuses anything else. A consumer that set a non-canonical value must change it, which is also what ends its OutOfSync.
- **Docs:** `docs/reference.md` states the `e2eApplication` requirements: the authorized-stage annotation (`e2e.kargoStage`), the v0.9.1 check semantics (OCI digests, hook `hookPhase`), and that trigger and hook go in one change per cluster. No render change.

## v0.9.1

- **Behaviour change (opt-in only):** the `e2e-operation` check of `stages[].e2eApplication` compared
  the Application's synced revision to the chart version, which never matches
  an OCI chart (Argo CD records a digest), so it waited until its deadline. It
  now requires the Application's `targetRevision` to be the promoted version,
  the last operation to have Succeeded at the revision the Application
  currently resolves to, and the suite's Job for that version to have
  succeeded: a Sync-hook Job of the operation, or, before `e2e.hook` is on, a
  Healthy tracked Job of that version. The render changes only in the
  check's script, and only for a Stage that sets `e2eApplication`; leaving it
  unset restores the previous output.

## v0.9.0

- **Added:** `cd-delivery` knows delivery interface 13, the identity
  ServiceAccount living in the `-infra` chart (after its PodIdentityAssociation,
  on the primary tier, with a permanent never-delete guard; the product chart
  does not render it there). At 13 the application ring also receives `tier`,
  the same value (`test` or `primary`) the `-infra` ring gets; the application
  chart's default is `test`. `cloud.serviceAccountAnnotations` is not passed
  (EKS Pod Identity needs none). The highest known interface is now 13; nothing
  changes for a product that stays on 12 or lower.

- **Added:** the end-to-end ring can run as a sync hook that a Kargo Stage
  triggers. Everything is off by default and no existing render changes.
  `cd-delivery`: `products.<name>.e2e.kargoStage` renders the
  `kargo.akuity.io/authorized-stage` annotation on the `-e2e` Application only;
  `e2e.sync: manual` renders it without `syncPolicy.automated`; `e2e.hook: true`
  renders the suite's Job as a Sync hook (BeforeHookCreation, sync-wave 1) with
  `e2e.ttlSecondsAfterFinished` (default 86400) in place of Force and Replace.
  `cd-pipeline`: `stages[].e2eApplication` ends the Stage's promotion with an
  `argocd-update` step on that Application (25m timeout), lets the Stage's
  verification ServiceAccount read it, and adds a check that its operation
  Succeeded at the promoted version with the hook Job Succeeded. Turn the
  annotation on first, then the step, then `sync` and `hook`.
- **Behaviour change:** every Application `cd-delivery` generates carries
  `syncPolicy.retry` with `limit: -1`, `refresh: true` and a backoff of 15s
  doubling to 5m. With Argo CD 3.2 or later, `refresh` makes each retry resolve
  the latest revision, so a merged fix is picked up instead of the failed
  revision being parked; no limit, because retries are how a ring converges
  once steady-state wave gating is gone. `platform.syncRetry` overrides any of
  it, and `platform.syncRetry: {limit: 0}` is the closest to the old
  no-retry output (Argo CD treats 0 as no retry).
  The end-to-end Application is the exception: it renders no `retry` at all,
  whatever `platform.syncRetry` says, because a failed suite is a result to
  report and must not rerun until it passes.

## v0.8.0

- **Added:** `products.<name>.postgres.runtimeRole`, default `true`. Set to
  `false`, `cd-delivery` leaves `postgres.runtimeRole`,
  `postgres.runtimePasswordSecret` and `postgres.runtimePassword.generate` out
  of the product's infra values, for an infra chart whose strict `postgres`
  schema does not have them (it refused the render with "additional properties
  not allowed"). Not breaking: unset, the three keys are sent as before and
  every existing render is byte-identical. It is a product value, not a
  delivery-interface step, since products at one interface differ in having a
  runtime role.

## v0.7.0

- **Added:** `cd-delivery` knows delivery interface 12. From it, a product's
  `alerts` values (`enabled`, `remote`, `ruleLabels`, `alertLabels` and one
  block of thresholds per rule) are handed to the application chart verbatim,
  so a product chart can render its own alerting rules, locally or as a
  remote rule set evaluated elsewhere. Below 12 the key is left out, not
  refused. The highest known interface is now 12; nothing changes for a
  product that stays on 11 or lower.

## v0.6.0

- **Added:** `cd-delivery` knows delivery interface 11. From it, a product's
  `faro.route.requestBufferLimit` (a quantity such as `256Ki`) is handed to the
  application chart as `route.faro.requestBufferLimit`, which renders the
  gateway's request-body limit on the telemetry rule. Below 11 the key is left
  out, not refused. The highest known interface is now 11; nothing changes for
  a product that stays on 10 or lower.

## v0.5.0

- **Added:** the `cd-pipeline` chart, which renders the Kargo delivery
  pipeline of one or more projects: per project a Project, a Warehouse, the
  ExternalSecret of the git credentials a promotion writes back with, a
  ProjectConfig, a ServiceAccount, Role and RoleBinding per access subject, the
  read-only RoleBinding, and per Stage a Stage with its promotion template
  (`argocd-wait` gate, clone, pin update, commit, then a push or a pull request
  that must merge) and its verification (a built-in promoted-version check and
  Job checks of your own, each an AnalysisTemplate with its ServiceAccount and
  ConfigMap). Every name is a value: a Project, Warehouse or Stage is exactly
  what you write, and the chart adds no label, annotation (beyond the sync-wave) or field of its own; `labels` and `annotations` set them on every object.
  The graph is explicit (`from` per Stage). Nothing installs it unless you do
  and no existing chart's render moves. Needs `git.repoURL` and, per project,
  `name`, `stages`, `chart`. See `docs/reference.md#cd-pipeline`.
## v0.4.0

- **Added:** `cd-argocd` ships an opt-in health preset, `presets/health.yaml`:
  a values file (the way `nats-broker`'s presets are) with the Argo CD
  resource health customizations a GitOps install typically waits on, written
  to `argocd-cm` under `argo-cd.configs.cm`. Nothing changes until you layer it:
  `helm template ... -f presets/health.yaml -f my-values.yaml`, or on an Argo
  CD OCI source `helm.valueFiles: [presets/health.yaml, ...]` listed before
  your own files. The checks, each a Lua script that reads the status the
  kind's own controller writes: `Application` (the sync gate: Healthy only
  when Synced, with no sync operation running, and Healthy itself),
  `CustomResourceDefinition` (Degraded when its names are refused),
  CloudNativePG `Cluster` and `Database`, `ValkeyCluster`, Keycloak,
  NACK `Stream` and `Consumer`, any `*.services.k8s.aws` kind (ACK),
  `external-secrets.io/*`, `operator.cluster.x-k8s.io/*`, Gateway API
  `Gateway` and `GatewayClass`, Cluster API `Cluster` and `MachineDeployment`,
  and `TalosControlPlane`. The `Application` check has no exemption rule:
  an estate that wants one keeps its own copy of that one key, and its value
  wins over the preset's.
- **Layering:** values files merge by key and a string is replaced whole, so
  a `resource.customizations.health.<group>_<kind>` key of your own replaces
  that check; the wildcard checks share the one combined
  `resource.customizations` key, and setting it yourself replaces all of them.
- **Tests:** every check is run under Lua 5.1 (the dialect Argo CD embeds)
  against fixtures under `tests/health/` (`just health`, part of `just
  test`): at least one Healthy and one not-Healthy case per check, a check
  without fixtures and fixtures without a check both fail. New cases
  `health` and `health-layered` pin the render and prove it is the upstream
  chart's for the same layered values (`hack/parity.sh` and `hack/golden.sh`
  now take a case's `presets` file). Two refusals: `presets:` as a value, and
  the preset's keys at the root. No existing render changes.

## v0.3.0

- **Added:** the `cd-delivery` chart, which renders the Argo CD Applications
  that deliver a product's charts to a cluster: per product up to three, the
  infrastructure ring (`<product>-infra`), the application ring (`<product>`)
  and the end-to-end ring (`<product>-e2e`), each from the platform's facts
  and the product's pin. It carries the explicit product-chart interface only
  (truvity/policy `docs/contracts/platform.md` section 10); a product declares
  which interface its pinned charts read as an integer, and the keys each step
  adds render from that number, never from a version comparison. Takes
  `platform` (the facts of the cluster, no estate default) and `products` (pins,
  interface, per-cluster payloads); `values.schema.json` is strict throughout.
  Nothing installs it unless you do and no existing chart's render moves. See
  `docs/reference.md#cd-delivery`.

## v0.2.0

- **Added (opt-in):** `cd-argocd` can render the Namespace, AppProjects,
  NetworkPolicies and ExternalSecrets that sit beside an Argo CD install.
  New top-level values `namespace`, `appProjects`, `networkPolicies`,
  `externalSecrets` and `secretStoreRef`; names, labels, annotations, peers,
  CIDRs and the secret store reference are all yours, with no defaults. With
  none of them set the render is byte-for-byte the previous release's (every
  existing golden is unchanged), so this is not a Behaviour change. See
  `docs/reference.md`.
- The parity gate now holds the chart's own templates out of the comparison
  and compares every object the upstream chart contributes, so switching an
  extra on is proven not to move one of them.
- **Added:** the `cd-rollouts` chart, Argo Rollouts from the upstream
  `argo-rollouts` chart 2.43.2 (Argo Rollouts v1.10.0), vendored and
  exact-pinned. Values go under `argo-rollouts`; no template or default of
  its own, and the parity gate covers it like the others. It is a separate
  chart, not a `cd-kargo` dependency, so its CRDs keep their own lifecycle,
  namespace and release name (`docs/reference.md#cd-rollouts`). Nothing
  installs it unless you do; no existing chart's render moves.

## v0.1.1

- **Fixed:** the release workflow could not run. `devbox.json` did not name
  goreleaser, so `devbox run -- goreleaser release` failed with "command not
  found" and the `v0.1.0` tag published nothing. goreleaser 2.17.1 is now in
  the toolchain; the charts' content and renders are unchanged.

## v0.1.0

First release: the `cd-argocd` and `cd-kargo` charts.

- `cd-argocd` wraps the upstream `argo-cd` chart 9.7.0 (Argo CD v3.4.4) and
  `cd-kargo` wraps the upstream `kargo` chart 1.11.6 (Kargo v1.11.6). Neither
  sets a value or templates an object of its own: with the upstream chart's
  values nested one level under `argo-cd` or `kargo`, the render is the
  upstream chart's, object for object. `hack/parity.sh` proves it for every
  case under `tests/cases/`, and `docs/adoption.md` shows how to prove it
  with your own values before moving an installation onto it.
- `values.schema.json` on both charts refuses an unknown top-level key, and
  in particular upstream values pasted at the root of the file, which would
  otherwise be ignored and install the defaults.
