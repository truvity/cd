{{/*
One company project: per cluster of the project, the Applications
cd-company renders for it (the shared `cd-company.render`, so the children are
byte-identical to cd-company's for the same single-cluster inputs), then the
project's Kargo Warehouse, Stages and ProjectConfig (cd-pipeline's named
templates, with no Project, credentials, verification or access).
Call with the chart's root context.
*/}}
{{- define "cd-project.render" -}}
{{- $v := .Values -}}
{{- include "cd-project.checkDigest" $v -}}
{{- include "cd-project.narrow" . -}}
{{- $p := $v.project -}}
{{- $name := $p.name -}}
{{- $handedOver := dig "project" "handedOver" list $v.pipeline -}}
{{- range $c := $p.clusters -}}
  {{- if not (has $c $handedOver) -}}
  {{- if not (has $c $v.clusters) -}}
    {{- fail (printf "cd-project: project.clusters: %q is not a cluster the platform registered for this project (clusters: %s)" $c (join ", " $v.clusters)) -}}
  {{- end -}}
  {{- if not (hasKey $v.platform $c) -}}
    {{- fail (printf "cd-project: platform.%s is missing: the platform supplies the facts of every cluster it registered" $c) -}}
  {{- end -}}
  {{- end -}}
{{- end -}}
{{- with dig "project" "installName" "" $v.pipeline -}}
  {{- if not $p.customers -}}
    {{- fail "cd-project: pipeline.project.installName names the Applications of a customer's install: it needs project.customers" -}}
  {{- end -}}
  {{- $probe := include "cd-project.installName" (dict "values" $v "customer" "x" "component" (ternary "x" "" (not (empty $p.components)))) -}}
  {{- if not (regexMatch "^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$" $probe) -}}
    {{- fail (printf "cd-project: pipeline.project.installName %q gives %q, which is not a name (lower-case letters, digits and -; tokens {project}, {customer}, {component} with project.components, and {vendor} where pipeline.project sets it)" . $probe) -}}
  {{- end -}}
  {{- if and $p.components (not (contains "{component}" .)) -}}
    {{- fail (printf "cd-project: pipeline.project.installName %q has no {component}: with project.components the installs of a customer's components would share their Application names" .) -}}
  {{- end -}}
{{- end -}}
{{- /* A project of several components: each one names its chart
       (project.components.<component>.source); the project names none, and
       nothing that would lay over a component's chart. */ -}}
{{- if $p.components -}}
  {{- range $k := list "source" "sources" "companions" -}}
    {{- if index $p $k -}}
      {{- fail (printf "cd-project: project.%s: with project.components each component names its chart (project.components.<component>.source) and its sources (project.components.<component>.sources)" $k) -}}
    {{- end -}}
  {{- end -}}
  {{- if $p.pipeline.stageSources -}}
    {{- fail "cd-project: project.pipeline.stageSources: with project.components a preview from a further source is a lane customer (project.customers[].lane)" -}}
  {{- end -}}
  {{- if not $p.customers -}}
    {{- fail "cd-project: project.components needs project.customers: each customer names the components it takes" -}}
  {{- end -}}
{{- end -}}
{{- /* A project of companions alone: no chart (project.source), the
       companions installed beside a Stage's key, and nothing that names a
       chart. */ -}}
{{- if and (not $p.source) (not $p.components) -}}
  {{- if not $p.companions -}}
    {{- fail "cd-project: project.source is required: a project installs a chart, unless it releases companions alone (project.companions)" -}}
  {{- end -}}
  {{- range $entry := ($p.customers | default list) -}}
    {{- if and (kindIs "map" $entry) (or $entry.chart $entry.semver $entry.sources) -}}
      {{- fail (printf "cd-project: project.customers.%s names a chart (chart, semver or sources), and the project has no chart (project.source): its companions are its release" $entry.name) -}}
    {{- end -}}
  {{- end -}}
  {{- range $sn, $sv := ($p.sources | default dict) -}}
    {{- if $sv -}}
      {{- fail (printf "cd-project: project.sources.%s names a chart, and the project has no chart (project.source): a source names its companions only (project.companions.<name>.sources.%s)" $sn $sn) -}}
    {{- end -}}
  {{- end -}}
{{- end -}}
{{- $installs := (include "cd-project.installs" . | fromYaml).installs -}}
{{- $keys := list -}}
{{- range $i := $installs -}}{{- $keys = append $keys $i.key -}}{{- end -}}
{{- $chartCompanions := (include "cd-project.chartCompanions" (dict "values" $v "installs" $installs) | fromYaml).names -}}
{{- range $kind := list "pins" "values" -}}
  {{- range $c := keys (index $v $kind) | sortAlpha -}}
    {{- if not (has $c $keys) -}}
      {{- if or $p.customers $p.companions -}}
        {{- fail (printf "cd-project: %s.%s: %q is not the Stage of a customer of project.customers on a cluster of project.clusters, or such a key with -<companion> after it (%s)" $kind $c $c (join ", " $keys)) -}}
      {{- end -}}
      {{- fail (printf "cd-project: %s.%s: %q is not a cluster of project.clusters" $kind $c $c) -}}
    {{- end -}}
  {{- end -}}
{{- end -}}
{{- /* The platform's range (pipeline.project.semver): every Warehouse
       subscribes within it (cd-project.withPlatformRange), and a pin the
       company writes by hand outside it is refused, so a version the
       platform cannot install never reaches a cluster. */ -}}
{{- with dig "project" "semver" "" $v.pipeline -}}
  {{- $plat := . -}}
  {{- $_ := semverCompare $plat "0.0.0" -}}
  {{- range $i := $installs -}}
    {{- $pin := index $v.pins $i.key | default "" -}}
    {{- if and (not $i.companion) $pin -}}
      {{- $range := include "cd-project.withPlatformRange" (dict "own" $i.source.semver "platform" $plat) -}}
      {{- if not (semverCompare $range (trimPrefix ($i.source.versionPrefix | default "") $pin)) -}}
        {{- fail (printf "cd-project: pins.%s: %s is outside the range the Warehouse subscribes with, %q (the company's %q within the platform's %q, pipeline.project.semver)" $i.key $pin $range $i.source.semver $plat) -}}
      {{- end -}}
    {{- end -}}
  {{- end -}}
{{- end -}}
{{- if and (dig "infraChart" "" ($p.source | default dict)) (eq (dig "kind" "product" ($p.source | default dict)) "chart") -}}
  {{- fail "cd-project: project.source.infraChart: kind chart has one ring (app) and no infra chart" -}}
{{- end -}}
{{- $order := $p.pipeline.stageOrder -}}
{{- include "cd-project.checkChartClusters" $v -}}
{{- range $s := $order -}}
  {{- if not (has $s $p.clusters) -}}
    {{- fail (printf "cd-project: project.pipeline.stageOrder: %q is not a cluster of project.clusters (a Stage promotes the pin of its cluster)" $s) -}}
  {{- end -}}
{{- end -}}
{{- range $s := ($p.pipeline.autoPromote | default list) -}}
  {{- if not (has $s $order) -}}
    {{- fail (printf "cd-project: project.pipeline.autoPromote: %q is not a Stage of project.pipeline.stageOrder" $s) -}}
  {{- end -}}
{{- end -}}
{{- range $s := ($p.pipeline.noAutoPromote | default list) -}}
  {{- if not (has $s $order) -}}
    {{- fail (printf "cd-project: project.pipeline.noAutoPromote: %q is not a Stage of project.pipeline.stageOrder" $s) -}}
  {{- end -}}
{{- end -}}
{{- range $s := (dig "project" "noAutoPromote" list $v.pipeline) -}}
  {{- if not (has $s $order) -}}
    {{- fail (printf "cd-project: pipeline.project.noAutoPromote: %q is not a Stage of project.pipeline.stageOrder" $s) -}}
  {{- end -}}
{{- end -}}
{{- range $s := ($p.pipeline.noPrereleases | default list) -}}
  {{- if not (has $s $order) -}}
    {{- fail (printf "cd-project: project.pipeline.noPrereleases: %q is not a Stage of project.pipeline.stageOrder" $s) -}}
  {{- end -}}
{{- end -}}
{{- range $s := (dig "project" "noPrereleases" list $v.pipeline) -}}
  {{- if not (has $s $order) -}}
    {{- fail (printf "cd-project: pipeline.project.noPrereleases: %q is not a Stage of project.pipeline.stageOrder" $s) -}}
  {{- end -}}
{{- end -}}
{{- range $s := (dig "project" "metricsGateStages" list $v.pipeline) -}}
  {{- if not (has $s $order) -}}
    {{- fail (printf "cd-project: pipeline.project.metricsGateStages: %q is not a Stage of project.pipeline.stageOrder" $s) -}}
  {{- end -}}
{{- end -}}
{{- /* The Stages of single installs the platform's metrics gate runs on:
       with customers or components each is named as cd-pipeline names its
       install's Stage (graph.stageName), and the other Stages of its cluster
       are not gated. */ -}}
{{- $gateInstalls := dig "project" "metricsGateInstallStages" list $v.pipeline -}}
{{- if $gateInstalls -}}
  {{- if not (or $p.customers $p.components) -}}
    {{- fail "cd-project: pipeline.project.metricsGateInstallStages needs project.customers or project.components: a Stage of project.pipeline.stageOrder is gated through pipeline.project.metricsGateStages" -}}
  {{- end -}}
  {{- $gateKeys := list -}}
  {{- range $i := $installs -}}{{- if not $i.companion -}}{{- $gateKeys = append $gateKeys $i.key -}}{{- end -}}{{- end -}}
  {{- range $s := $gateInstalls -}}
    {{- if not (has $s $gateKeys) -}}
      {{- fail (printf "cd-project: pipeline.project.metricsGateInstallStages: %q is not the Stage of a customer's install: it is named as its install's Stage is (%s)" $s (join ", " $gateKeys)) -}}
    {{- end -}}
  {{- end -}}
{{- end -}}
{{- /* The Stages whose promotion runs the end-to-end Application: the
       Application is the one cd-delivery renders for the install's e2e ring,
       so the install's product must ask for it. With customers or components
       a Stage is one install's, named as cd-pipeline names it
       (graph.stageName), and carries that install's Application. */ -}}
{{- $e2eStages := dig "project" "e2eStages" list $v.pipeline -}}
{{- if or $p.customers $p.components -}}
  {{- $stageKeys := list -}}
  {{- range $i := $installs -}}{{- if not $i.companion -}}{{- $stageKeys = append $stageKeys $i.key -}}{{- end -}}{{- end -}}
  {{- range $s := $e2eStages -}}
    {{- if not (has $s $stageKeys) -}}
      {{- fail (printf "cd-project: pipeline.project.e2eStages: %q is not the Stage of a customer's install: with project.customers or project.components an end-to-end Stage is named as its install's Stage is (%s)" $s (join ", " $stageKeys)) -}}
    {{- end -}}
    {{- if not (dig "e2e" "enabled" false (index $v.products $s | default dict)) -}}
      {{- fail (printf "cd-project: pipeline.project.e2eStages: %q has no end-to-end Application: products.%s.e2e.enabled is not true" $s $s) -}}
    {{- end -}}
  {{- end -}}
{{- else -}}
{{- range $s := $e2eStages -}}
  {{- if not (has $s $order) -}}
    {{- fail (printf "cd-project: pipeline.project.e2eStages: %q is not a Stage of project.pipeline.stageOrder" $s) -}}
  {{- end -}}
  {{- if not (dig "e2e" "enabled" false (index $v.products $s | default dict)) -}}
    {{- fail (printf "cd-project: pipeline.project.e2eStages: %q has no end-to-end Application: products.%s.e2e.enabled is not true (or the cluster is handed over)" $s $s) -}}
  {{- end -}}
{{- end -}}
{{- end -}}
{{- range $s := keys ($p.pipeline.upstreams | default dict) | sortAlpha -}}
  {{- if not (has $s $order) -}}
    {{- fail (printf "cd-project: project.pipeline.upstreams: %q is not a Stage of project.pipeline.stageOrder" $s) -}}
  {{- end -}}
{{- end -}}
{{- /* upstreams: {X: []} takes X's Freight straight from its Warehouse, same
       as a Stage with no upstream at all: it auto-promotes unless held back.
       Say so, rather than leaving it to that rule by accident. */ -}}
{{- range $s := keys ($p.pipeline.upstreams | default dict) | sortAlpha -}}
  {{- if and (eq (len (index $p.pipeline.upstreams $s)) 0) (not (has $s ($p.pipeline.autoPromote | default list))) (not (has $s ($p.pipeline.noAutoPromote | default list))) -}}
    {{- fail (printf "cd-project: project.pipeline.upstreams.%s is empty: say whether it auto-promotes, in project.pipeline.autoPromote or project.pipeline.noAutoPromote" $s) -}}
  {{- end -}}
{{- end -}}
{{- $sources := $p.sources | default dict -}}
{{- $chartName := last (splitList "/" (dig "chart" "" ($p.source | default dict))) -}}
{{- range $sn := ternary (keys $sources | sortAlpha) list (not (empty $p.source)) -}}
  {{- $sc := (index $sources $sn).chart -}}
  {{- if not (hasPrefix "oci://" $sc) -}}
    {{- fail (printf "cd-project: project.sources.%s.chart must be an oci:// reference (<repository>/<chart>), got %q" $sn $sc) -}}
  {{- end -}}
  {{- if ne (last (splitList "/" $sc)) $chartName -}}
    {{- fail (printf "cd-project: project.sources.%s.chart must be the same chart as project.source.chart (%s) from another repository, got %q" $sn $chartName $sc) -}}
  {{- end -}}
{{- end -}}
{{- range $cn := keys ($p.companions | default dict) | sortAlpha -}}
  {{- range $sn := keys ((index $p.companions $cn).sources | default dict) | sortAlpha -}}
    {{- if not (hasKey $sources $sn) -}}
      {{- fail (printf "cd-project: project.companions.%s.sources: %q is not a key of project.sources" $cn $sn) -}}
    {{- end -}}
  {{- end -}}
{{- end -}}
{{- $stageSources := $p.pipeline.stageSources | default dict -}}
{{- range $s := keys $stageSources | sortAlpha -}}
  {{- if not (has $s $order) -}}
    {{- fail (printf "cd-project: project.pipeline.stageSources: %q is not a Stage of project.pipeline.stageOrder" $s) -}}
  {{- end -}}
  {{- if not (hasKey $sources (index $stageSources $s)) -}}
    {{- fail (printf "cd-project: project.pipeline.stageSources.%s: %q is not a key of project.sources" $s (index $stageSources $s)) -}}
  {{- end -}}
{{- end -}}
{{- $out := "" -}}
{{- range $c := $p.clusters -}}
  {{- /* Another release renders this cluster's Applications
         (pipeline.project.handedOver); its Stage stays, held. */ -}}
  {{- if not (has $c $handedOver) -}}
  {{- $products := dict -}}
  {{- $pins := dict -}}
  {{- $values := dict -}}
  {{- $services := list -}}
  {{- $at := dict -}}
  {{- range $i := $installs -}}
    {{- if eq $i.cluster $c -}}
      {{- $services = append $services $i.service -}}
      {{- $_ := set $at $i.service $i.key -}}
      {{- if and $i.companion (has $i.companion $chartCompanions) -}}
        {{- /* A chart companion has no facts of its own: it takes its
               install's. An install the platform registered no facts for
               has none to give, and a pin for its companion is refused. */ -}}
        {{- if hasKey $v.products $i.key -}}
          {{- fail (printf "cd-project: products.%s: a chart companion has no product facts of its own; it takes its install's (products.%s)" $i.key $i.parent) -}}
        {{- end -}}
        {{- if hasKey $v.products $i.parent -}}
          {{- $facts := include "cd-project.chartCompanionFacts" (dict "values" $v "install" $i) | fromYaml -}}
          {{- $_ := set $products $i.service $facts -}}
        {{- else if get $v.pins $i.key -}}
          {{- fail (printf "cd-project: pins.%s: the platform registered no facts for its install (products.%s), so the companion has none to take" $i.key $i.parent) -}}
        {{- end -}}
      {{- else if hasKey $v.products $i.key -}}
        {{- /* A lane is a preview, and previews share the base namespace:
               only a stable install takes a release name of its own. */ -}}
        {{- if and $i.lane (hasKey (index $v.products $i.key) "releaseName") -}}
          {{- fail (printf "cd-project: products.%s.releaseName: %s is a lane (project.customers[].lane), a preview that keeps its default release name, %s; only a stable install takes a release name of its own" $i.key $i.key $i.service) -}}
        {{- end -}}
        {{- $facts := dict -}}
        {{- if $i.companion -}}
          {{- $facts = include "cd-project.companionFacts" (dict "key" $i.key "product" (index $v.products $i.key) "companion" (index $p.companions $i.companion) "namespace" $i.namespace "stageSource" ($i.stageSource | default "")) | fromYaml -}}
        {{- else -}}
          {{- $facts = include "cd-project.facts" (dict "cluster" $i.key "product" (index $v.products $i.key) "source" $i.source) | fromYaml -}}
        {{- end -}}
        {{- /* A customer's install: its own {customer}, and the project's
               name, or the platform's pipeline.project.installName (with the
               companion's after it), in the middle of its Application
               names. */ -}}
        {{- /* With components, the install's {component} too: in its
               Application names and in the platform's name patterns. */ -}}
        {{- with $i.component -}}{{- $_ := set $facts "component" . -}}{{- end -}}
        {{- with $i.customer -}}
          {{- $_ := set $facts "customer" . -}}
          {{- $middle := include "cd-project.installName" (dict "values" $v "customer" . "component" ($i.component | default "")) -}}
          {{- $_ := set $facts "applicationName" (ternary (printf "%s-%s" $middle $i.companion) $middle (not (empty $i.companion))) -}}
        {{- end -}}
        {{- $_ := set $products $i.service $facts -}}
      {{- end -}}
      {{- /* A cluster with no pin is dormant: its pin file is absent until
             Kargo writes the first version, so a new project carries no
             `pins: {<cluster>: ""}` by hand. */ -}}
      {{- $_ := set $pins $i.service (get $v.pins $i.key | default "") -}}
      {{- if hasKey $v.values $i.key -}}{{- $_ := set $values $i.service (index $v.values $i.key) -}}{{- end -}}
    {{- end -}}
  {{- end -}}
  {{- $out = print $out (include "cd-company.render" (dict "chart" "cd-project" "at" $at "platform" (index $v.platform $c) "products" $products "services" $services "pins" $pins "values" $values)) "\n" -}}
  {{- end -}}
{{- end -}}
{{- $out = print $out (include "cd-project.pipeline" .) "\n" -}}
{{- include "cd-project.assertKinds" $out -}}
{{- if $chartCompanions -}}{{- include "cd-project.assertUniqueApplications" $out -}}{{- end -}}
{{- $out -}}
{{- end -}}

{{/*
A project split across two releases, one Kargo Project each, while it moves
cluster by cluster: the platform says which part this release is
(`pipeline.project`, sealed by platformDigest), and the company's one file
serves both.

- stages: the leading Stages of project.pipeline.stageOrder that this release
  renders, its Applications and Stages, and no other. The company's clusters,
  stageOrder, autoPromote, noAutoPromote, noPrereleases, upstreams and stageSources are
  narrowed to them, and a further source that none of them takes is left out.
  A kept Stage whose upstream would be a Stage left out is refused: it would
  take Freight straight from the Warehouse instead, without saying so.
- handedOver: clusters of project.clusters whose Applications another release
  renders. This release renders none for them and the platform registers no
  facts for them; their Stages stay, as before, and are held
  (noAutoPromote), so one Kargo Project writes each pin.

Not with project.customers or project.companions. Mutates .Values.project.
Call with the chart's root context.
*/}}
{{- define "cd-project.narrow" -}}
{{- $v := .Values -}}
{{- $p := $v.project -}}
{{- $stages := dig "project" "stages" list $v.pipeline -}}
{{- $handed := dig "project" "handedOver" list $v.pipeline -}}
{{- if or $stages $handed -}}
  {{- if or $p.customers $p.companions -}}
    {{- fail "cd-project: pipeline.project.stages and handedOver are not rendered with project.customers or project.companions" -}}
  {{- end -}}
{{- end -}}
{{- if and $stages $handed -}}
  {{- fail "cd-project: pipeline.project sets stages and handedOver: a release is either the leading part of a split project or the rest of it" -}}
{{- end -}}
{{- range $c := $handed -}}
  {{- if not (has $c $p.clusters) -}}
    {{- fail (printf "cd-project: pipeline.project.handedOver: %q is not a cluster of project.clusters" $c) -}}
  {{- end -}}
{{- end -}}
{{- $rest := list -}}
{{- range $c := $p.clusters -}}{{- if not (has $c $handed) -}}{{- $rest = append $rest $c -}}{{- end -}}{{- end -}}
{{- if and $handed (not $rest) -}}
  {{- fail "cd-project: pipeline.project.handedOver names every cluster of project.clusters: this release would render no Applications" -}}
{{- end -}}
{{- if $stages -}}
  {{- $order := $p.pipeline.stageOrder -}}
  {{- if gt (len $stages) (len $order) -}}
    {{- fail (printf "cd-project: pipeline.project.stages %s is longer than project.pipeline.stageOrder %s" (toJson $stages) (toJson $order)) -}}
  {{- end -}}
  {{- range $i, $s := $stages -}}
    {{- if ne $s (index $order $i) -}}
      {{- fail (printf "cd-project: pipeline.project.stages %s is not the leading part of project.pipeline.stageOrder %s" (toJson $stages) (toJson $order)) -}}
    {{- end -}}
  {{- end -}}
  {{- $graph := merge (deepCopy (dig "graph" "upstreams" dict ($v.pipeline | default dict))) (dig "graph" "upstreams" dict (index $v "cd-pipeline" | default dict)) -}}
  {{- $own := $p.pipeline.upstreams | default dict -}}
  {{- range $s := $stages -}}
    {{- $cands := ternary (index $own $s) (index $graph $s | default list) (hasKey $own $s) -}}
    {{- /* cd-pipeline takes the first candidate that is a Stage; the
           narrowing must not change which one that is. */ -}}
    {{- $found := false -}}
    {{- range $u := ($cands | default list) -}}
      {{- if and (not $found) (has $u $order) -}}
        {{- $found = true -}}
        {{- if not (has $u $stages) -}}
          {{- fail (printf "cd-project: pipeline.project.stages: Stage %q takes Freight from %q, which this release leaves out (give it no upstream in project.pipeline.upstreams to take it straight from its Warehouse)" $s $u) -}}
        {{- end -}}
      {{- end -}}
    {{- end -}}
  {{- end -}}
  {{- $n := deepCopy $p -}}
  {{- $clusters := list -}}
  {{- range $c := $p.clusters -}}{{- if has $c $stages -}}{{- $clusters = append $clusters $c -}}{{- end -}}{{- end -}}
  {{- $_ := set $n "clusters" $clusters -}}
  {{- $pl := $n.pipeline -}}
  {{- $_ := set $pl "stageOrder" $stages -}}
  {{- range $k := list "autoPromote" "noAutoPromote" "noPrereleases" -}}
    {{- if hasKey $pl $k -}}
      {{- $kept := list -}}
      {{- range $s := (index $pl $k | default list) -}}{{- if has $s $stages -}}{{- $kept = append $kept $s -}}{{- end -}}{{- end -}}
      {{- $_ := set $pl $k $kept -}}
    {{- end -}}
  {{- end -}}
  {{- range $k := list "upstreams" "stageSources" -}}
    {{- if hasKey $pl $k -}}
      {{- $kept := dict -}}
      {{- range $s, $x := (index $pl $k | default dict) -}}{{- if has $s $stages -}}{{- $_ := set $kept $s $x -}}{{- end -}}{{- end -}}
      {{- $_ := set $pl $k $kept -}}
    {{- end -}}
  {{- end -}}
  {{- if $n.sources -}}
    {{- $used := values ($pl.stageSources | default dict) -}}
    {{- range $c := ($n.customers | default list) -}}
      {{- if kindIs "map" $c -}}{{- with dig "lane" "source" "" $c -}}{{- $used = append $used . -}}{{- end -}}{{- end -}}
    {{- end -}}
    {{- $kept := dict -}}
    {{- range $sn, $sv := $n.sources -}}{{- if has $sn $used -}}{{- $_ := set $kept $sn $sv -}}{{- end -}}{{- end -}}
    {{- $_ := set $n "sources" $kept -}}
    {{- if not $n.sources -}}{{- $_ := unset $n "sources" -}}{{- end -}}
  {{- end -}}
  {{- $_ := set $v "project" $n -}}
{{- end -}}
{{- end -}}

{{/*
The platform's four keys are sealed by platformDigest: sha256 of toJson of
{clusters, pipeline, platform, products} as the platform passes them. The
platform's valuesObject wins over every company file on a key both set, so a
company file can only add to the four; an addition moves the digest, and the
render is refused. Call with .Values.
*/}}
{{- define "cd-project.checkDigest" -}}
{{- $sum := sha256sum (toJson (dict "clusters" .clusters "pipeline" .pipeline "platform" .platform "products" .products)) -}}
{{- if ne $sum .platformDigest -}}
{{- fail (printf "cd-project: clusters, platform, products and pipeline are the platform's and do not match platformDigest: a company file sets one of them, or the digest is stale (received sha256 %s)" $sum) -}}
{{- end -}}
{{- end -}}

{{/*
The project's Kargo objects: cd-pipeline's defaults with the platform's
`pipeline` laid over them (maps merge key by key, everything else replaces),
one project derived from `stageOrder`, `createProject: false`. The pin key
defaults to `pins.{stage}`, the key this chart reads a cluster's pin from.
`pipeline.project` is not a cd-pipeline setting: it is what the platform says
about this project's Kargo Project (cd-project.kargoProject), and is taken
out before the rest is laid over the defaults.
Call with the chart's root context.
*/}}
{{- define "cd-project.pipeline" -}}
{{- $v := .Values -}}
{{- $p := $v.project -}}
{{- $values := include "cd-project.merge" (dict "base" (index $v "cd-pipeline") "over" (omit $v.pipeline "project")) | fromYaml -}}
{{- if not (dig "promotion" "pinKey" "" $v.pipeline) -}}
  {{- /* With customers a pin is keyed by its Stage's name, as the install
         reads it: pins.<cluster>-<customer> by default. */ -}}
  {{- $_ := set $values.promotion "pinKey" (ternary (printf "pins.%s" (include "cd-project.stageName" $v)) "pins.{stage}" (not (empty $p.customers))) -}}
{{- end -}}
{{- /* The promoted-version check, when the platform's graph turns it on, is
       only named by the Stages: its objects are the platform's (it renders
       them where the check runs), never this render's. No script is read;
       Files is there so a render that reached one still ends at the kinds
       guard. */ -}}
{{- $_ := set $values.promotedVersion "objects" false -}}
{{- /* So is the metrics gate's, on the Stages the platform's sealed
       pipeline.project.metricsGateStages or metricsGateInstallStages
       lists: each names
       `<slug>-<stage>-metrics-gate`, and the gate's ServiceAccount,
       ConfigMap and AnalysisTemplate are the platform's. */ -}}
{{- $_ := set $values.metricsGate "objects" false -}}
{{- /* And the end-to-end operation check's (promotedVersion.objects covers
       it), on the Stages pipeline.project.e2eStages lists: each names
       `<slug>-<stage>-e2e-operation`, and its ServiceAccount, Role,
       RoleBinding, ConfigMap and AnalysisTemplate are the platform's. */ -}}
{{- $root := dict "Values" $values "Files" $.Files -}}
{{- include "cd-pipeline.checkPinFile" (dict "where" "pipeline.promotion.pinFile" "file" $values.promotion.pinFile) -}}
{{- $src := $p.source -}}
{{- $plat := dig "project" "semver" "" $v.pipeline -}}
{{- $project := dict "name" $p.name "createProject" false "stageOrder" $p.pipeline.stageOrder -}}
{{- /* A project of companions alone has no chart: cd-pipeline subscribes to
       the companions and writes their pins alone. */ -}}
{{- with $src -}}
{{- $chart := dict "repoURL" $src.chart "semver" (include "cd-project.withPlatformRange" (dict "own" $src.semver "platform" $plat)) -}}
{{- if hasKey $src "versionPrefix" -}}{{- $_ := set $chart "versionPrefix" $src.versionPrefix -}}{{- end -}}
{{- with $src.subscribeAs -}}{{- $_ := set $chart "subscribeAs" . -}}{{- end -}}
{{- $_ := set $project "chart" $chart -}}
{{- end -}}
{{- $project = merge (include "cd-project.kargoProject" . | fromYaml) $project -}}
{{- with $p.pipeline.autoPromote -}}{{- $_ := set $project "autoPromote" . -}}{{- end -}}
{{- /* Either side may hold a Stage back: the company in its own file, the
       platform in what it seals (to quiesce a pipeline it is moving). */ -}}
{{- with concat ($p.pipeline.noAutoPromote | default list) (dig "project" "noAutoPromote" list $v.pipeline) (dig "project" "handedOver" list $v.pipeline) | uniq -}}{{- $_ := set $project "noAutoPromote" . -}}{{- end -}}
{{- /* Either side may keep prereleases out of a Stage: the company in its own
       file, the platform in what it seals. */ -}}
{{- with concat ($p.pipeline.noPrereleases | default list) (dig "project" "noPrereleases" list $v.pipeline) | uniq -}}{{- $_ := set $project "noPrereleases" . -}}{{- end -}}
{{- with $p.pipeline.upstreams -}}{{- $_ := set $project "upstreams" . -}}{{- end -}}
{{- with dig "project" "metricsGateStages" list $v.pipeline -}}{{- $_ := set $project "metricsGateStages" . -}}{{- end -}}
{{- with dig "project" "metricsGateInstallStages" list $v.pipeline -}}{{- $_ := set $project "metricsGateInstallStages" . -}}{{- end -}}
{{- /* The graph says which Stages run the end-to-end Application; what it is
       called is cd-delivery's: the cluster's prefix, the install's name and
       the end-to-end ring's suffix, as the Application is rendered. The
       graph's own name (applicationName with `<slug>-e2e`) would follow the
       platform's pattern for the app ring, which knows no end-to-end suffix,
       so each Stage is given its Application whole. */ -}}
{{- with dig "project" "e2eStages" list $v.pipeline -}}
  {{- $e2eNamed := . -}}
  {{- $_ := set $project "e2eStages" . -}}
  {{- $names := dict -}}
  {{- if or $p.customers $p.components -}}
    {{- /* An install's Application: its cluster's platform, with the
           install's own {vendor}, {customer} and {component}, and the middle
           of the name the install gives every Application of it. */ -}}
    {{- range $i := (include "cd-project.installs" $ | fromYaml).installs -}}
      {{- if has $i.key $e2eNamed -}}
        {{- $plat := deepCopy (index $v.platform $i.cluster) -}}
        {{- with (index $v.products $i.key).vendor -}}{{- $_ := set $plat "vendor" . -}}{{- end -}}
        {{- $_ := set $plat "customer" $i.customer -}}
        {{- with $i.component -}}{{- $_ := set $plat "component" . -}}{{- end -}}
        {{- $_ := set $names $i.key (include "cd-project.e2eApplication" (dict "values" $v "plat" $plat "name" (include "cd-project.installName" (dict "values" $v "customer" $i.customer "component" ($i.component | default ""))))) -}}
      {{- end -}}
    {{- end -}}
  {{- else -}}
    {{- range $st := . -}}{{- $_ := set $names $st (include "cd-project.e2eApplication" (dict "values" $v "cluster" $st)) -}}{{- end -}}
  {{- end -}}
  {{- $_ := set $project "e2eApplications" $names -}}
{{- end -}}
{{- with $p.sources -}}
  {{- $sources := dict -}}
  {{- range $sn, $sv := . -}}
    {{- if not $src -}}
      {{- /* Companions alone: the source names theirs only. */ -}}
      {{- $_ := set $sources $sn dict -}}
      {{- continue -}}
    {{- end -}}
    {{- $sc := dict "repoURL" $sv.chart "semver" (include "cd-project.withPlatformRange" (dict "own" $sv.semver "platform" $plat)) -}}
    {{- if hasKey $sv "versionPrefix" -}}{{- $_ := set $sc "versionPrefix" $sv.versionPrefix -}}{{- end -}}
    {{- with $sv.subscribeAs -}}{{- $_ := set $sc "subscribeAs" . -}}{{- end -}}
    {{- $_ := set $sources $sn $sc -}}
  {{- end -}}
  {{- $_ := set $project "sources" $sources -}}
{{- end -}}
{{- with $p.pipeline.stageSources -}}{{- $_ := set $project "stageSources" . -}}{{- end -}}
{{- /* Each component's chart, and its charts from further sources, within
       the platform's range as the project's chart would be. */ -}}
{{- with $p.components -}}
  {{- $components := dict -}}
  {{- range $cn, $co := . -}}
    {{- $one := dict -}}
    {{- range $sn, $sv := (merge (dict "" $co.source) ($co.sources | default dict)) -}}
      {{- $sc := dict "repoURL" $sv.chart "semver" (include "cd-project.withPlatformRange" (dict "own" $sv.semver "platform" $plat)) -}}
      {{- if hasKey $sv "versionPrefix" -}}{{- $_ := set $sc "versionPrefix" $sv.versionPrefix -}}{{- end -}}
      {{- with $sv.subscribeAs -}}{{- $_ := set $sc "subscribeAs" . -}}{{- end -}}
      {{- if eq $sn "" -}}
        {{- $_ := set $one "chart" $sc -}}
      {{- else -}}
        {{- $_ := set $one "sources" (merge (dict $sn $sc) ($one.sources | default dict)) -}}
      {{- end -}}
    {{- end -}}
    {{- /* The platform's name of the component's Warehouse
           (pipeline.project.componentWarehouses), and the company's images
           released beside the chart, in the same Freight. */ -}}
    {{- with index (dig "project" "componentWarehouses" dict $v.pipeline) $cn -}}{{- $_ := set $one "warehouse" (dict "name" .) -}}{{- end -}}
    {{- with $co.extraImages -}}{{- $_ := set $one "extraImages" . -}}{{- end -}}
    {{- $_ := set $components $cn $one -}}
  {{- end -}}
  {{- $_ := set $project "components" $components -}}
{{- end -}}
{{- /* The Applications a Stage watches are named from the project's name, or,
       for a customer's install, from pipeline.project.installName with
       {customer} left for cd-pipeline to fill on each customer's chain (it
       fills {app} first, then {customer}). */ -}}
{{- $base := $p.name -}}
{{- if $p.customers -}}{{- $base = include "cd-project.installName" (dict "values" $v "customer" "") -}}{{- end -}}
{{- if ne $base $p.name -}}{{- $_ := set $project "applications" (list $base) -}}{{- end -}}
{{- /* The companions move with the chart in one Freight: each one an image
       subscription pinned by digest, its pin `<chart's pin key>-<name>`, and
       its Application (`<project>-<name>`, a chart companion's
       `<project>-companion-<slot>`) watched beside the project's. */ -}}
{{- with $p.companions -}}
  {{- $companions := dict -}}
  {{- $apps := list $base -}}
  {{- range $cn := keys . | sortAlpha -}}
    {{- $co := index $p.companions $cn -}}
    {{- /* A chart companion is pinned by version, as the chart is; a static
           bundle by digest. */ -}}
    {{- $isChart := eq ($co.kind | default "static-site") "chart" -}}
    {{- $entry := dict "repoURL" (trimPrefix "oci://" $co.artifact) "semver" $co.semver "subscribeAs" "image" "pin" "digest" -}}
    {{- $app := printf "%s-%s" $base $cn -}}
    {{- if $isChart -}}
      {{- /* `slot`: the platform renders the check's objects, so chart
             companions share the check of three slots, and each one's
             Application is named after its slot. */ -}}
      {{- $app = include "cd-project.slotApplication" (dict "base" $base "slot" $co.slot) -}}
      {{- $entry = dict "repoURL" $co.artifact "semver" $co.semver "slot" (int $co.slot) "application" $app -}}
      {{- with $co.subscribeAs -}}{{- $_ := set $entry "subscribeAs" . -}}{{- end -}}
    {{- end -}}
    {{- with $co.allowTags -}}{{- $_ := set $entry "allowTags" . -}}{{- end -}}
    {{- /* The companion from a further source: its own artifact (and range
           and tags), in that source's Warehouses. */ -}}
    {{- with $co.sources -}}
      {{- $from := dict -}}
      {{- range $sn, $cs := . -}}
        {{- $one := dict "repoURL" (ternary $cs.artifact (trimPrefix "oci://" $cs.artifact) $isChart) -}}
        {{- with $cs.semver -}}{{- $_ := set $one "semver" . -}}{{- end -}}
        {{- with $cs.allowTags -}}{{- $_ := set $one "allowTags" . -}}{{- end -}}
        {{- $_ := set $from $sn $one -}}
      {{- end -}}
      {{- $_ := set $entry "sources" $from -}}
    {{- end -}}
    {{- $_ := set $companions $cn $entry -}}
    {{- $apps = append $apps $app -}}
  {{- end -}}
  {{- $_ := set $project "companions" $companions -}}
  {{- /* With companions alone there is no install of a chart to watch. */ -}}
  {{- if not $src -}}{{- $apps = rest $apps -}}{{- end -}}
  {{- $_ := set $project "applications" $apps -}}
  {{- /* Nor on a cluster without the chart (pipeline.project.chartClusters):
         its Stages promote and watch the companions alone. */ -}}
  {{- with dig "project" "chartClusters" list $v.pipeline -}}
    {{- $chartClusters := . -}}
    {{- $chartless := list -}}
    {{- $byStage := dict -}}
    {{- range $st := $p.pipeline.stageOrder -}}
      {{- if not (has $st $chartClusters) -}}
        {{- $chartless = append $chartless $st -}}
        {{- $_ := set $byStage $st (rest $apps) -}}
      {{- end -}}
    {{- end -}}
    {{- with $chartless -}}
      {{- $_ := set $project "chartlessStages" . -}}
      {{- $_ := set $project "applicationsByStage" $byStage -}}
    {{- end -}}
  {{- end -}}
  {{- /* Nor does the Stage of one install the platform takes the chart from
         (pipeline.project.chartlessInstallStages), by its own name. */ -}}
  {{- with dig "project" "chartlessInstallStages" list $v.pipeline -}}
    {{- $_ := set $project "chartlessInstallStages" . -}}
    {{- $byStage := $project.applicationsByStage | default dict -}}
    {{- range $s := . -}}{{- $_ := set $byStage $s (rest $apps) -}}{{- end -}}
    {{- $_ := set $project "applicationsByStage" $byStage -}}
  {{- end -}}
{{- end -}}
{{- with (include "cd-project.installs" . | fromYaml).customers -}}
  {{- $customers := list -}}
  {{- range $c := . -}}
    {{- $entry := dict "name" $c.name -}}
    {{- with $src -}}
    {{- $cc := dict "repoURL" $c.source.chart "semver" (include "cd-project.withPlatformRange" (dict "own" $c.source.semver "platform" $plat)) -}}
    {{- if hasKey $c.source "versionPrefix" -}}{{- $_ := set $cc "versionPrefix" $c.source.versionPrefix -}}{{- end -}}
    {{- with $c.source.subscribeAs -}}{{- $_ := set $cc "subscribeAs" . -}}{{- end -}}
    {{- $_ := set $entry "chart" $cc -}}
    {{- end -}}
    {{- with $c.companions -}}{{- $_ := set $entry "companions" . -}}{{- end -}}
    {{- with $c.components -}}{{- $_ := set $entry "components" . -}}{{- end -}}
    {{- with $c.lane -}}{{- $_ := set $entry "lane" . -}}{{- end -}}
    {{- with $c.noAutoPromote -}}{{- $_ := set $entry "noAutoPromote" . -}}{{- end -}}
    {{- /* The customer's chart from each further source it names. */ -}}
    {{- with $c.sources -}}
      {{- $own := dict -}}
      {{- range $sn, $ss := . -}}
        {{- $sc := dict "repoURL" $ss.chart "semver" (include "cd-project.withPlatformRange" (dict "own" $ss.semver "platform" $plat)) -}}
        {{- if hasKey $ss "versionPrefix" -}}{{- $_ := set $sc "versionPrefix" $ss.versionPrefix -}}{{- end -}}
        {{- with $ss.subscribeAs -}}{{- $_ := set $sc "subscribeAs" . -}}{{- end -}}
        {{- $_ := set $own $sn $sc -}}
      {{- end -}}
      {{- $_ := set $entry "sources" $own -}}
    {{- end -}}
    {{- $customers = append $customers $entry -}}
  {{- end -}}
  {{- $_ := set $project "customers" $customers -}}
{{- end -}}
{{- $project = include "cd-pipeline.derive" (dict "root" $root "p" $project) | fromYaml -}}
{{- include "cd-pipeline.project" (dict "root" $root "p" $project) -}}
{{- end -}}

{{/*
The project's installs, as YAML for `fromYaml`: `installs`, one for each
cluster of project.clusters, or, with project.customers, one for each
customer on each cluster; and `customers`, each with its chart source.

- key: what pins, values and products are keyed by: the cluster, or the
  Stage of the customer's chain on that cluster (pipeline.graph.stageName,
  default `{stage}-{customer}`, with {stage} the cluster).
- service: cd-company's service, so the Helm release, its objects and the
  namespace unless the platform's products name one: the project, or
  `<project>-<customer>`.
- source: the chart source the install takes every ring from
  (cd-project.clusterSource, or the customer's chart laid over
  project.source).

The customers are the platform's (pipeline.project.customers, sealed by
platformDigest): the company names the ones it installs and may give each
one a chart of its own; a product with several customers has one Kargo
Project, so `pipeline.project.customer` is not set beside them. With
project.sources each customer has the chart of each source too (its own,
project.customers[].sources.<source>, else project.sources'), and an install
on a cluster whose Stage takes a source installs from it (`stageSource`).
Call with the chart's root context.
*/}}
{{- define "cd-project.installs" -}}
{{- $v := .Values -}}
{{- $p := $v.project -}}
{{- $registered := dig "project" "customers" list ($v.pipeline | default dict) -}}
{{- $installs := list -}}
{{- $customers := list -}}
{{- if and $registered (dig "project" "customer" "" ($v.pipeline | default dict)) -}}
  {{- fail "cd-project: pipeline.project sets customer and customers: a product with several customers has one Kargo Project, and each Stage has its own {customer}" -}}
{{- end -}}
{{- if and $registered (not $p.customers) -}}
  {{- fail (printf "cd-project: pipeline.project.customers registers %s: project.customers names the ones the company installs" (join ", " $registered)) -}}
{{- end -}}
{{- if and $p.customers (not $registered) -}}
  {{- fail "cd-project: project.customers needs pipeline.project.customers: the platform registers a product's customers" -}}
{{- end -}}
{{- $stageName := include "cd-project.stageName" $v -}}
{{- /* The components are the platform's too (pipeline.project.components,
       sealed): the company gives each one it names a chart, and each customer
       the ones it takes. */ -}}
{{- $regComponents := dig "project" "components" list ($v.pipeline | default dict) -}}
{{- if and $regComponents (not $p.components) -}}
  {{- fail (printf "cd-project: pipeline.project.components registers %s: project.components gives each one the company delivers its chart" (join ", " $regComponents)) -}}
{{- end -}}
{{- if and $p.components (not $regComponents) -}}
  {{- fail "cd-project: project.components needs pipeline.project.components: the platform registers a product's components" -}}
{{- end -}}
{{- range $cn := keys (dig "project" "componentWarehouses" dict ($v.pipeline | default dict)) | sortAlpha -}}
  {{- if not (has $cn $regComponents) -}}
    {{- fail (printf "cd-project: pipeline.project.componentWarehouses.%s: %q is not a component the platform registered (pipeline.project.components: %s)" $cn $cn (join ", " $regComponents)) -}}
  {{- end -}}
{{- end -}}
{{- range $cn := keys ($p.components | default dict) | sortAlpha -}}
  {{- if not (has $cn $regComponents) -}}
    {{- fail (printf "cd-project: project.components: %q is not a component the platform registered for this product (pipeline.project.components: %s)" $cn (join ", " $regComponents)) -}}
  {{- end -}}
  {{- $co := index $p.components $cn -}}
  {{- if and $co.source.infraChart (eq ($co.source.kind | default "product") "chart") -}}
    {{- fail (printf "cd-project: project.components.%s.source.infraChart: kind chart has one ring (app) and no infra chart" $cn) -}}
  {{- end -}}
  {{- $cc := $co.source.chart -}}
  {{- if not (hasPrefix "oci://" $cc) -}}
    {{- fail (printf "cd-project: project.components.%s.source.chart must be an oci:// reference (<repository>/<chart>), got %q" $cn $cc) -}}
  {{- end -}}
  {{- range $sn := keys ($co.sources | default dict) | sortAlpha -}}
    {{- $sc := (index $co.sources $sn).chart -}}
    {{- if not (hasPrefix "oci://" $sc) -}}
      {{- fail (printf "cd-project: project.components.%s.sources.%s.chart must be an oci:// reference (<repository>/<chart>), got %q" $cn $sn $sc) -}}
    {{- end -}}
    {{- if ne (last (splitList "/" $sc)) (last (splitList "/" $cc)) -}}
      {{- fail (printf "cd-project: project.components.%s.sources.%s.chart must be the same chart as project.components.%s.source.chart (%s) from another repository, got %q" $cn $sn $cn (last (splitList "/" $cc)) $sc) -}}
    {{- end -}}
  {{- end -}}
{{- end -}}
{{- $seen := dict -}}
{{- range $entry := ($p.customers | default list) -}}
  {{- $c := ternary (dict "name" $entry) $entry (kindIs "string" $entry) -}}
  {{- if not (has $c.name $registered) -}}
    {{- fail (printf "cd-project: project.customers: %q is not a customer the platform registered for this product (pipeline.project.customers: %s)" $c.name (join ", " $registered)) -}}
  {{- end -}}
  {{- if hasKey $seen $c.name -}}
    {{- fail (printf "cd-project: project.customers: %q is listed twice" $c.name) -}}
  {{- end -}}
  {{- $_ := set $seen $c.name true -}}
  {{- $src := deepCopy ($p.source | default dict) -}}
  {{- with $c.chart -}}
    {{- if not (hasPrefix "oci://" .) -}}
      {{- fail (printf "cd-project: project.customers.%s.chart must be an oci:// reference (<repository>/<chart>), got %q" $c.name .) -}}
    {{- end -}}
    {{- $_ := set $src "chart" . -}}
    {{- if hasKey $src "infraChart" -}}{{- $_ := set $src "infraChart" (printf "%s-infra" .) -}}{{- end -}}
  {{- end -}}
  {{- with $c.semver -}}{{- $_ := set $src "semver" . -}}{{- end -}}
  {{- range $cn := keys ($c.companions | default dict) | sortAlpha -}}
    {{- if not (hasKey ($p.companions | default dict) $cn) -}}
      {{- fail (printf "cd-project: project.customers.%s.companions: %q is not a companion of project.companions" $c.name $cn) -}}
    {{- end -}}
  {{- end -}}
  {{- /* The customer's chart from each further source: its own
         (project.customers[].sources.<source>), else project.sources'. A
         customer with a chart of its own names its own, since a source
         gives the same chart from another repository. */ -}}
  {{- $custSources := dict -}}
  {{- range $sn := keys ($c.sources | default dict) | sortAlpha -}}
    {{- if not (hasKey ($p.sources | default dict) $sn) -}}
      {{- fail (printf "cd-project: project.customers.%s.sources: %q is not a key of project.sources" $c.name $sn) -}}
    {{- end -}}
  {{- end -}}
  {{- range $sn := ternary (keys ($p.sources | default dict) | sortAlpha) list (not (empty $p.source)) -}}
    {{- $sv := index $p.sources $sn -}}
    {{- $chart := index ($c.sources | default dict) $sn | default $sv.chart -}}
    {{- if not (hasPrefix "oci://" $chart) -}}
      {{- fail (printf "cd-project: project.customers.%s.sources.%s must be an oci:// reference (<repository>/<chart>), got %q" $c.name $sn $chart) -}}
    {{- end -}}
    {{- if ne (last (splitList "/" $chart)) (last (splitList "/" $src.chart)) -}}
      {{- fail (printf "cd-project: project.customers.%s: source %s gives the chart %q, and the customer installs %s; name the customer's own in project.customers[].sources.%s (the same chart from another repository)" $c.name $sn $chart (last (splitList "/" $src.chart)) $sn) -}}
    {{- end -}}
    {{- $one := dict "chart" $chart "semver" $sv.semver -}}
    {{- if hasKey $sv "versionPrefix" -}}{{- $_ := set $one "versionPrefix" $sv.versionPrefix -}}{{- end -}}
    {{- with $sv.subscribeAs -}}{{- $_ := set $one "subscribeAs" . -}}{{- end -}}
    {{- $_ := set $custSources $sn $one -}}
  {{- end -}}
  {{- $cust := dict "name" $c.name "source" $src -}}
  {{- with $c.noAutoPromote -}}{{- $_ := set $cust "noAutoPromote" . -}}{{- end -}}
  {{- with $c.companions -}}{{- $_ := set $cust "companions" . -}}{{- end -}}
  {{- if $c.sources -}}
    {{- $named := dict -}}
    {{- range $sn := keys $c.sources -}}{{- $_ := set $named $sn (index $custSources $sn) -}}{{- end -}}
    {{- $_ := set $cust "sources" $named -}}
  {{- end -}}
  {{- if $p.components -}}
    {{- range $k := list "chart" "semver" "sources" "companions" -}}
      {{- if index $c $k -}}
        {{- fail (printf "cd-project: project.customers.%s.%s: with project.components a customer takes each component's chart (project.components.<component>)" $c.name $k) -}}
      {{- end -}}
    {{- end -}}
    {{- $cc := $c.components | default list -}}
    {{- if not $cc -}}
      {{- fail (printf "cd-project: project.customers.%s.components is required: with project.components each customer names the ones it takes" $c.name) -}}
    {{- end -}}
    {{- $_ := set $cust "components" $cc -}}
    {{- $laneStage := "" -}}
    {{- with $c.lane -}}
      {{- $laneStage = .stage | default (first $p.pipeline.stageOrder) -}}
      {{- if ne $laneStage (first $p.pipeline.stageOrder) -}}
        {{- fail (printf "cd-project: project.customers.%s.lane.stage: %q is not the first Stage of project.pipeline.stageOrder (%s); a lane is a preview on the first cluster alone and never promotes onward" $c.name $laneStage (first $p.pipeline.stageOrder)) -}}
      {{- end -}}
      {{- $lane := dict "source" .source "stage" $laneStage -}}
      {{- with .name -}}{{- $_ := set $lane "name" . -}}{{- end -}}
      {{- $_ := set $cust "lane" $lane -}}
    {{- end -}}
    {{- $customers = append $customers $cust -}}
    {{- range $cn := $cc | sortAlpha -}}
      {{- if not (hasKey $p.components $cn) -}}
        {{- fail (printf "cd-project: project.customers.%s.components: %q is not a component of project.components (%s)" $c.name $cn (keys $p.components | sortAlpha | join ", ")) -}}
      {{- end -}}
      {{- $co := index $p.components $cn -}}
      {{- $csrc := deepCopy $co.source -}}
      {{- $clusters := $p.clusters -}}
      {{- /* A lane installs on its one cluster, every ring from the
             component's chart of the lane's source. */ -}}
      {{- with $c.lane -}}
        {{- if not (hasKey ($co.sources | default dict) .source) -}}
          {{- fail (printf "cd-project: project.customers.%s.lane.source: %q is not a source of component %s (project.components.%s.sources)" $c.name .source $cn $cn) -}}
        {{- end -}}
        {{- $csrc = include "cd-project.overSource" (dict "source" $csrc "over" (index $co.sources .source)) | fromYaml -}}
        {{- $clusters = list $laneStage -}}
      {{- end -}}
      {{- range $cl := $clusters -}}
        {{- $key := include "cd-pipeline.fill" (dict "s" $stageName "tokens" (dict "stage" $cl "customer" $c.name "component" $cn)) -}}
        {{- if not (regexMatch "^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$" $key) -}}
          {{- fail (printf "cd-project: pipeline.graph.stageName %q gives %q for customer %s's component %s on %s, which is not a Stage name (lower-case letters, digits and -, at most 63; tokens {stage}, {customer} and {component})" $stageName $key $c.name $cn $cl) -}}
        {{- end -}}
        {{- range $i := $installs -}}
          {{- if eq $i.key $key -}}
            {{- fail (printf "cd-project: pipeline.graph.stageName %q gives %q twice: it names each customer's Stage of each component on each cluster apart" $stageName $key) -}}
          {{- end -}}
        {{- end -}}
        {{- $install := dict "key" $key "cluster" $cl "customer" $c.name "component" $cn "service" (printf "%s-%s-%s" $p.name $c.name $cn) "source" $csrc "stageSource" "" -}}
        {{- if $c.lane -}}{{- $_ := set $install "lane" true -}}{{- end -}}
        {{- $installs = append $installs $install -}}
      {{- end -}}
    {{- end -}}
  {{- else -}}
  {{- if $c.components -}}
    {{- fail (printf "cd-project: project.customers.%s.components needs project.components" $c.name) -}}
  {{- end -}}
  {{- /* A lane without components: a preview of the customer's own
         Warehouse, installed on the first cluster alone, one Stage that
         promotes on its own and nothing onward. With lane.source it takes
         the customer's Warehouse of that source instead (a key of
         project.sources: the chart and each companion from that source),
         whatever pipeline.stageSources names for the cluster. Every other
         customer is installed on every cluster of its chain. */ -}}
  {{- $laneStage := "" -}}
  {{- $laneSource := "" -}}
  {{- if hasKey $c "lane" -}}
    {{- if $c.lane.name -}}
      {{- fail (printf "cd-project: project.customers.%s.lane.name needs project.components: without them a lane takes its customer's own Warehouse" $c.name) -}}
    {{- end -}}
    {{- with $c.lane.source -}}
      {{- if not (hasKey ($p.sources | default dict) .) -}}
        {{- fail (printf "cd-project: project.customers.%s.lane.source: %q is not a key of project.sources" $c.name .) -}}
      {{- end -}}
      {{- $laneSource = . -}}
    {{- end -}}
    {{- $laneStage = $c.lane.stage | default (first $p.pipeline.stageOrder) -}}
    {{- if ne $laneStage (first $p.pipeline.stageOrder) -}}
      {{- fail (printf "cd-project: project.customers.%s.lane.stage: %q is not the first Stage of project.pipeline.stageOrder (%s); a lane is a preview on the first cluster alone and never promotes onward" $c.name $laneStage (first $p.pipeline.stageOrder)) -}}
    {{- end -}}
    {{- $lane := dict "stage" $laneStage -}}
    {{- with $laneSource -}}{{- $_ := set $lane "source" . -}}{{- end -}}
    {{- $_ := set $cust "lane" $lane -}}
  {{- end -}}
  {{- $customers = append $customers $cust -}}
  {{- range $cl := (ternary (list $laneStage) $p.clusters (ne $laneStage "")) -}}
    {{- $key := include "cd-pipeline.fill" (dict "s" $stageName "tokens" (dict "stage" $cl "customer" $c.name)) -}}
    {{- if not (regexMatch "^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$" $key) -}}
      {{- fail (printf "cd-project: pipeline.graph.stageName %q gives %q for customer %s on %s, which is not a Stage name (lower-case letters, digits and -, at most 63; tokens {stage} and {customer})" $stageName $key $c.name $cl) -}}
    {{- end -}}
    {{- range $i := $installs -}}
      {{- if eq $i.key $key -}}
        {{- fail (printf "cd-project: pipeline.graph.stageName %q gives %q twice: it names each customer's Stage on each cluster apart" $stageName $key) -}}
      {{- end -}}
    {{- end -}}
    {{- /* On a cluster whose Stage takes a further source, every ring
           comes from the customer's chart of that source. */ -}}
    {{- $isrc := $src -}}
    {{- $ss := index ($p.pipeline.stageSources | default dict) $cl | default "" -}}
    {{- if $laneSource -}}{{- $ss = $laneSource -}}{{- end -}}
    {{- if and $ss $p.source -}}
      {{- $isrc = include "cd-project.overSource" (dict "source" $src "over" (index $custSources $ss)) | fromYaml -}}
    {{- end -}}
    {{- $install := dict "key" $key "cluster" $cl "customer" $c.name "service" (printf "%s-%s" $p.name $c.name) "source" $isrc "stageSource" $ss -}}
    {{- if ne $laneStage "" -}}{{- $_ := set $install "lane" true -}}{{- end -}}
    {{- $installs = append $installs $install -}}
  {{- end -}}
  {{- end -}}
{{- else -}}
  {{- range $cl := $p.clusters -}}
    {{- $csrc := dict -}}
    {{- if $p.source -}}{{- $csrc = include "cd-project.clusterSource" (dict "project" $p "cluster" $cl) | fromYaml -}}{{- end -}}
    {{- $installs = append $installs (dict "key" $cl "cluster" $cl "service" $p.name "source" $csrc "stageSource" (index ($p.pipeline.stageSources | default dict) $cl | default "")) -}}
  {{- end -}}
{{- end -}}
{{- /* Each companion beside each install: `<key>-<companion>`, the service
       `<service>-<companion>`, in the install's namespace. */ -}}
{{- $parts := list -}}
{{- range $i := $installs -}}
  {{- range $cn := keys ($p.companions | default dict) | sortAlpha -}}
    {{- $part := dict "key" (printf "%s-%s" $i.key $cn) "parent" $i.key "cluster" $i.cluster "service" (printf "%s-%s" $i.service $cn) "companion" $cn "namespace" $i.service "stageSource" $i.stageSource -}}
    {{- with $i.customer -}}{{- $_ := set $part "customer" . -}}{{- end -}}
    {{- $parts = append $parts $part -}}
  {{- end -}}
{{- end -}}
{{- /* A project of companions alone installs its companions and no chart:
       the Stage's own key names nothing. Nor does it on a cluster the
       platform leaves out of pipeline.project.chartClusters: there each
       install is its companions alone. */ -}}
{{- $chartClusters := dig "project" "chartClusters" list ($v.pipeline | default dict) -}}
{{- $charted := $installs -}}
{{- if $chartClusters -}}
  {{- $charted = list -}}
  {{- range $i := $installs -}}
    {{- if has $i.cluster $chartClusters -}}{{- $charted = append $charted $i -}}{{- end -}}
  {{- end -}}
{{- end -}}
{{- /* Nor on a single install the platform lists in
       pipeline.project.chartlessInstallStages, by its Stage's name. */ -}}
{{- $chartlessInstalls := dig "project" "chartlessInstallStages" list ($v.pipeline | default dict) -}}
{{- if $chartlessInstalls -}}
  {{- $keys := list -}}
  {{- range $i := $installs -}}{{- $keys = append $keys $i.key -}}{{- end -}}
  {{- range $s := $chartlessInstalls -}}
    {{- if not (has $s $keys) -}}
      {{- fail (printf "cd-project: pipeline.project.chartlessInstallStages: %q is not the Stage of a customer's install: it is named as its install's Stage is (%s)" $s (join ", " $keys)) -}}
    {{- end -}}
  {{- end -}}
  {{- $kept := list -}}
  {{- range $i := $charted -}}
    {{- if not (has $i.key $chartlessInstalls) -}}{{- $kept = append $kept $i -}}{{- end -}}
  {{- end -}}
  {{- $charted = $kept -}}
{{- end -}}
{{- $all := ternary (concat $charted $parts) $parts (or (not (empty $p.source)) (not (empty $p.components))) -}}
{{- $seenKeys := dict -}}
{{- range $i := $all -}}
  {{- if hasKey $seenKeys $i.key -}}
    {{- fail (printf "cd-project: %q is the key of two installs (a cluster or Stage and a companion beside another): name the companion or the cluster apart" $i.key) -}}
  {{- end -}}
  {{- $_ := set $seenKeys $i.key true -}}
{{- end -}}
{{- toYaml (dict "installs" $all "customers" $customers) -}}
{{- end -}}

{{/*
A companion's product facts on one install: the platform's
(`products.<key>-<companion>`: chartVersion, platformValues, a namespace of
its own) with the company's artifact in them and the kind static-site. The
artifact is the company's (project.companions.<name>.artifact), like the
chart source, so a product that names one, or a kind, is refused. The
namespace is the install's unless the platform names another.
As YAML for `fromYaml`. Call with (dict "key" .. "product" .. "companion" .. "namespace" .. "stageSource" ..).
*/}}
{{- define "cd-project.companionFacts" -}}
{{- range $k := list "artifact" "kind" -}}
  {{- if hasKey $.product $k -}}
    {{- fail (printf "cd-project: products.%s.%s: a companion's artifact and kind are the company's (project.companions)" $.key $k) -}}
  {{- end -}}
{{- end -}}
{{- $facts := deepCopy .product -}}
{{- $_ := set $facts "kind" "static-site" -}}
{{- /* The artifact of the source the install's Stage takes, where the
       companion names one (project.companions.<name>.sources): the digest
       the Stage promotes is that repository's. */ -}}
{{- $artifact := .companion.artifact -}}
{{- with .stageSource -}}{{- with index ($.companion.sources | default dict) . -}}{{- $artifact = .artifact -}}{{- end -}}{{- end -}}
{{- $_ := set $facts "artifact" (dict "ref" (trimPrefix "oci://" $artifact)) -}}
{{- if not (hasKey $facts "namespace") -}}{{- $_ := set $facts "namespace" .namespace -}}{{- end -}}
{{- toYaml $facts -}}
{{- end -}}

{{/*
The companions of kind `chart`, checked, as YAML for `fromYaml`: `names`.

A company declares them in its own file, so what bounds them is checked here:
the platform's sealed limit (pipeline.project.maxChartCompanions, 0 unset),
their slots (1 to that limit, each one's own, so that none moves when another
comes or goes), their names, and their charts, which come from the directory the project's
chart comes from (and, from a further source, that source's directory). The
platform's AppProjects still decide which repositories may be installed at
all. Call with (dict "values" .Values "installs" <cd-project.installs>).
*/}}
{{- define "cd-project.chartCompanions" -}}
{{- $v := .values -}}
{{- $p := $v.project -}}
{{- $names := list -}}
{{- range $cn := keys ($p.companions | default dict) | sortAlpha -}}
  {{- $co := index $p.companions $cn -}}
  {{- if eq ($co.kind | default "static-site") "chart" -}}
    {{- $names = append $names $cn -}}
  {{- else if hasKey $co "subscribeAs" -}}
    {{- fail (printf "cd-project: project.companions.%s.subscribeAs is for kind chart: a static bundle is always discovered as an image" $cn) -}}
  {{- else if hasKey $co "slot" -}}
    {{- fail (printf "cd-project: project.companions.%s.slot is for kind chart: a static bundle's Application and check are named after it" $cn) -}}
  {{- end -}}
{{- end -}}
{{- if $names -}}
  {{- $max := dig "project" "maxChartCompanions" 0 ($v.pipeline | default dict) | int -}}
  {{- if gt (len $names) $max -}}
    {{- fail (printf "cd-project: project.companions declares %d of kind chart (%s), and the platform allows %d (pipeline.project.maxChartCompanions, default 0)" (len $names) (join ", " $names) $max) -}}
  {{- end -}}
  {{- if not $p.source -}}
    {{- fail "cd-project: a companion of kind chart needs project.source: it is installed beside the chart, from the same chart directory" -}}
  {{- end -}}
  {{- /* The slot names the companion's Application, which the platform
         admits by name up to its limit. */ -}}
  {{- $slotOf := dict -}}
  {{- range $cn := $names -}}
    {{- $slot := (index $p.companions $cn).slot | default 0 | int -}}
    {{- if lt $slot 1 -}}
      {{- fail (printf "cd-project: project.companions.%s.slot is required: a companion of kind chart takes a slot of its own, 1 to %d, and keeps it" $cn $max) -}}
    {{- end -}}
    {{- if gt $slot $max -}}
      {{- fail (printf "cd-project: project.companions.%s.slot: %d is over the %d the platform allows (pipeline.project.maxChartCompanions)" $cn $slot $max) -}}
    {{- end -}}
    {{- if hasKey $slotOf (toString $slot) -}}
      {{- fail (printf "cd-project: project.companions.%s.slot: %d is also project.companions.%s's" $cn $slot (index $slotOf (toString $slot))) -}}
    {{- end -}}
    {{- $_ := set $slotOf (toString $slot) $cn -}}
  {{- end -}}
  {{- range $cn := keys $p.companions | sortAlpha -}}
    {{- if regexMatch "^companion-[0-9]+$" $cn -}}
      {{- fail (printf "cd-project: project.companions.%s: the name of a chart companion's slot; take another" $cn) -}}
    {{- end -}}
  {{- end -}}
  {{- /* The names of the rings, which follow a service's name in its
         release names, as a companion's does. */ -}}
  {{- $rings := list "app" "infra" "e2e" -}}
  {{- range $c := $p.clusters -}}
    {{- range $suffix := values (dig "applicationSuffixes" dict (index $v.platform $c | default dict)) -}}
      {{- $rings = append $rings (trimPrefix "-" (toString $suffix)) -}}
    {{- end -}}
  {{- end -}}
  {{- $stages := concat $p.clusters $p.pipeline.stageOrder -}}
  {{- range $i := .installs -}}{{- if not $i.companion -}}{{- $stages = append $stages $i.key -}}{{- end -}}{{- end -}}
  {{- $customers := dig "project" "customers" list ($v.pipeline | default dict) -}}
  {{- with dig "project" "customer" "" ($v.pipeline | default dict) -}}{{- $customers = append $customers . -}}{{- end -}}
  {{- /* The charts the project installs: a companion is none of them, nor
         another ring of one. */ -}}
  {{- $charts := list $p.source.chart -}}
  {{- range $sn, $sv := ($p.sources | default dict) -}}{{- with $sv.chart -}}{{- $charts = append $charts . -}}{{- end -}}{{- end -}}
  {{- range $c := ($p.customers | default list) -}}
    {{- if kindIs "map" $c -}}
      {{- with $c.chart -}}{{- $charts = append $charts . -}}{{- end -}}
      {{- range $sn, $sc := ($c.sources | default dict) -}}{{- $charts = append $charts $sc -}}{{- end -}}
    {{- end -}}
  {{- end -}}
  {{- $own := dict -}}
  {{- range $chart := $charts -}}
    {{- $base := last (splitList "/" $chart) -}}
    {{- range $n := list $base (printf "%s-infra" $base) (printf "%s-e2e" $base) -}}{{- $_ := set $own $n true -}}{{- end -}}
  {{- end -}}
  {{- range $cn := $names -}}
    {{- $co := index $p.companions $cn -}}
    {{- if has $cn $rings -}}
      {{- fail (printf "cd-project: project.companions.%s: a chart companion may not take the name of a ring (%s): its release would be named as the chart's own" $cn (join ", " (uniq $rings))) -}}
    {{- end -}}
    {{- if has $cn $stages -}}
      {{- fail (printf "cd-project: project.companions.%s: a chart companion may not take the name of a cluster or a Stage" $cn) -}}
    {{- end -}}
    {{- if has $cn $customers -}}
      {{- fail (printf "cd-project: project.companions.%s: a chart companion may not take the name of a customer" $cn) -}}
    {{- end -}}
    {{- range $i := $.installs -}}
      {{- if and (eq ($i.companion | default "") $cn) (gt (len $i.service) 53) -}}
        {{- fail (printf "cd-project: project.companions.%s: its release %s is over Helm's 53 characters; take a shorter name" $cn $i.service) -}}
      {{- end -}}
    {{- end -}}
    {{- include "cd-project.checkCompanionChart" (dict "what" (printf "project.companions.%s.artifact" $cn) "chart" $co.artifact "beside" $p.source.chart) -}}
    {{- $name := last (splitList "/" $co.artifact) -}}
    {{- if hasKey $own $name -}}
      {{- fail (printf "cd-project: project.companions.%s.artifact: %s is a chart of the project itself (or its infra or e2e chart)" $cn $name) -}}
    {{- end -}}
    {{- range $sn := keys ($co.sources | default dict) | sortAlpha -}}
      {{- $sc := (index $co.sources $sn).artifact -}}
      {{- include "cd-project.checkCompanionChart" (dict "what" (printf "project.companions.%s.sources.%s.artifact" $cn $sn) "chart" $sc "beside" (index $p.sources $sn).chart) -}}
      {{- if ne (last (splitList "/" $sc)) $name -}}
        {{- fail (printf "cd-project: project.companions.%s.sources.%s.artifact must be the same chart as project.companions.%s.artifact (%s) from another repository, got %q" $cn $sn $cn $name $sc) -}}
      {{- end -}}
    {{- end -}}
  {{- end -}}
{{- end -}}
{{- toYaml (dict "names" $names) -}}
{{- end -}}

{{/*
A chart companion's chart is `oci://<directory>/<name>` with the directory of
the chart it is beside. Call with (dict "what" <path> "chart" .. "beside" ..).
*/}}
{{- define "cd-project.checkCompanionChart" -}}
{{- $dir := join "/" (initial (splitList "/" .beside)) -}}
{{- if not (and (hasPrefix (printf "%s/" $dir) .chart) (regexMatch "^[a-z0-9]([-._a-z0-9]*[a-z0-9])?$" (trimPrefix (printf "%s/" $dir) .chart))) -}}
  {{- fail (printf "cd-project: %s must be a chart of the project's own chart directory, %s/<chart>, got %q" .what $dir .chart) -}}
{{- end -}}
{{- end -}}

{{/*
The middle of a chart companion's Application name, `<base>-companion-<slot>`:
of its slot and never of its name, so that a platform can name the Application
(its Role, its check) without knowing what the company calls the companion.
Call with (dict "base" <the project's own middle> "slot" <1 to 3>).
*/}}
{{- define "cd-project.slotApplication" -}}
{{- printf "%s-companion-%d" .base (int .slot) -}}
{{- end -}}

{{/*
A chart companion's product facts on one install, as YAML for `fromYaml`: the
kind `chart` (one Application, only the company's values.app), the chart of
the source the install's Stage takes, and from the install's own facts the
namespace, the finalizer and, through `companionOf`, what its names and its
AppProject are made of. Call with (dict "values" .Values "install" <install>).
*/}}
{{- define "cd-project.chartCompanionFacts" -}}
{{- $v := .values -}}
{{- $i := .install -}}
{{- $co := index $v.project.companions $i.companion -}}
{{- $product := index $v.products $i.parent -}}
{{- $chart := $co.artifact -}}
{{- with $i.stageSource -}}{{- with index ($co.sources | default dict) . -}}{{- $chart = .artifact -}}{{- end -}}{{- end -}}
{{- $parts := splitList "/" $chart -}}
{{- $of := dict "project" $i.namespace "companion" $i.companion -}}
{{- with $product.vendor -}}{{- $_ := set $of "vendor" . -}}{{- end -}}
{{- $base := $i.namespace -}}
{{- with $i.customer -}}
  {{- $_ := set $of "customer" . -}}
  {{- $base = include "cd-project.installName" (dict "values" $v "customer" . "component" "") -}}
{{- end -}}
{{- $_ := set $of "applicationName" (include "cd-project.slotApplication" (dict "base" $base "slot" $co.slot)) -}}
{{- $facts := dict "kind" "chart" "repository" (join "/" (initial $parts)) "chart" (last $parts) "namespace" ($product.namespace | default $i.namespace) "companionOf" $of -}}
{{- if hasKey $product "finalizer" -}}{{- $_ := set $facts "finalizer" $product.finalizer -}}{{- end -}}
{{- toYaml $facts -}}
{{- end -}}

{{/*
No two Applications of the render share a name: names of installs, companions
and slots meet in them, and a second of one name would take over the first.
Call with the rendered documents.
*/}}
{{- define "cd-project.assertUniqueApplications" -}}
{{- $seen := dict -}}
{{- range $doc := regexSplit "(?m)^---[ \t]*$" . -1 -}}
  {{- $obj := fromYaml $doc -}}
  {{- if $obj -}}
    {{- if eq (toString $obj.kind) "Application" -}}
      {{- $key := printf "%s/%s" $obj.metadata.namespace $obj.metadata.name -}}
      {{- if hasKey $seen $key -}}
        {{- fail (printf "cd-project: two installs render the Application %s: name the companion apart" $key) -}}
      {{- end -}}
      {{- $_ := set $seen $key true -}}
    {{- end -}}
  {{- end -}}
{{- end -}}
{{- end -}}

{{/*
A company's semver range within the platform's (`pipeline.project.semver`):
both must hold, as one constraint. AND is a space; an OR (`||`) on either
side is distributed, so `a || b` within `c` is `a c || b c`. The company's
range alone where the platform gives none.
Call with (dict "own" <the company's range> "platform" <the platform's, or "">).
*/}}
{{- define "cd-project.withPlatformRange" -}}
{{- if not .platform -}}
{{- .own -}}
{{- else -}}
{{- $out := list -}}
{{- range $a := splitList "||" .own -}}
  {{- range $b := splitList "||" $.platform -}}
    {{- $out = append $out (printf "%s %s" (trim $a) (trim $b)) -}}
  {{- end -}}
{{- end -}}
{{- join " || " $out -}}
{{- end -}}
{{- end -}}

{{/*
What the platform says about the project's Kargo Project (`pipeline.project`),
as the keys of cd-pipeline's project map, in YAML for `fromYaml`; an empty map
when the platform says nothing, and the Project is then named after the
project, as it always was.

- name: the Kargo Project, and so the namespace of the Warehouse, Stages and
  ProjectConfig: `pipeline.project.name` with {project} and {product}
  (project.name), {vendor} and {customer} filled. With it the project's own
  name becomes cd-pipeline's `slug`, which the Applications a Stage watches,
  the pin key and the check names are made from, so none of those move. The
  Warehouse keeps the project's own name too.
- warehouse: the name of the project's Warehouse, `pipeline.project.warehouse`
  as given (the platform's naming convention: the product, or
  `<product>-<customer>` for a product built for each customer). A further
  source's Warehouse is `<warehouse>-<source>`, and a customer's
  `<warehouse>-<customer>`. Unset, the project's own name.
- vendor, customer: the tokens of the same names in cd-pipeline's templates.

The name is the platform's alone: `pipeline` is sealed by platformDigest and
the schema gives a company's `project` no key for it.
Call with the chart's root context.
*/}}
{{- define "cd-project.kargoProject" -}}
{{- $p := .Values.project -}}
{{- $k := .Values.pipeline.project | default dict -}}
{{- $out := dict -}}
{{- range $key := list "vendor" "customer" -}}
  {{- with index $k $key -}}{{- $_ := set $out $key . -}}{{- end -}}
{{- end -}}
{{- with $k.name -}}
  {{- $name := include "cd-pipeline.fill" (dict "s" . "tokens" (merge (dict "project" $p.name "product" $p.name) $out)) -}}
  {{- if not (regexMatch "^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$" $name) -}}
    {{- fail (printf "cd-project: pipeline.project.name %q gives %q, which is not a namespace name (lower-case letters, digits and -, at most 63; tokens {project}, {product}, and {vendor} and {customer} where pipeline.project sets them)" . $name) -}}
  {{- end -}}
  {{- $_ := set $out "name" $name -}}
  {{- $_ := set $out "slug" $p.name -}}
  {{- /* The Warehouse keeps the project's own name: the Project is renamed, the product is not. */ -}}
  {{- $_ := set $out "warehouse" (dict "name" $p.name) -}}
{{- end -}}
{{- with $k.warehouse -}}
  {{- if not (regexMatch "^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$" .) -}}
    {{- fail (printf "cd-project: pipeline.project.warehouse %q is not a Kubernetes object name (lower-case letters, digits and -, at most 63)" .) -}}
  {{- end -}}
  {{- $_ := set $out "warehouse" (dict "name" .) -}}
{{- end -}}
{{- toYaml $out -}}
{{- end -}}

{{/*
A cluster's product facts with the project's chart source in them. The
source is the company's (`project.source`); the platform keeps which
repositories may be installed in its AppProjects' sourceRepos, so a product
that names a `repository` or `chart` of its own is refused. cd-delivery
installs `<repository>/<chart>` and, beside it, `<chart>-infra` and
`<chart>-e2e` from the same repository at the same pin, so `source.chart` (an
`oci://` reference) is split into the two, and `source.infraChart`, where
given, must be the infra chart that address yields. The kind of product is
the company's too (`source.kind`: `product`, the three rings, or `chart`, the
app ring alone) and is put in as `kind`; a product that sets one is refused,
and so is `infraChart` for a `chart` (checked once, in cd-project.render). A
static site is delivered by digest from a chart release of its own and has no
chart for the Warehouse to discover: refused.
As YAML for `fromYaml`. Call with (dict "cluster" .. "product" .. "source" ..).
*/}}
{{- define "cd-project.facts" -}}
{{- $c := .cluster -}}
{{- $src := .source -}}
{{- range $key := list "repository" "chart" -}}
  {{- if hasKey $.product $key -}}
    {{- fail (printf "cd-project: products.%s.%s: the chart source is the company's (project.source); the platform restricts sources through its AppProjects' sourceRepos" $c $key) -}}
  {{- end -}}
{{- end -}}
{{- if hasKey $.product "kind" -}}
  {{- fail (printf "cd-project: products.%s.kind: the kind of product is the company's (project.source.kind), like its charts" $c) -}}
{{- end -}}
{{- $kind := $src.kind | default "product" -}}
{{- if not (has $kind (list "product" "chart")) -}}
  {{- fail (printf "cd-project: project.source.kind %s: a project is a product or a chart (a static site is delivered by digest and has no chart for the project's Warehouse to discover)" $kind) -}}
{{- end -}}
{{- if not (hasPrefix "oci://" $src.chart) -}}
  {{- fail (printf "cd-project: project.source.chart must be an oci:// reference (<repository>/<chart>), got %q" $src.chart) -}}
{{- end -}}
{{- /* Split at the last `/` by hand: `dir` would clean the `//` of `oci://`. */ -}}
{{- $parts := splitList "/" $src.chart -}}
{{- $chart := last $parts -}}
{{- $repository := join "/" (initial $parts) -}}
{{- if or (not $chart) (eq $repository "oci:/") -}}
  {{- fail (printf "cd-project: project.source.chart must be oci://<repository>/<chart>, got %q" $src.chart) -}}
{{- end -}}
{{- with $src.infraChart -}}
  {{- if ne . (printf "%s-infra" $src.chart) -}}
    {{- fail (printf "cd-project: project.source.infraChart must be %s-infra (the infra ring installs <chart>-infra from the chart's repository at the same pin), got %q" $src.chart .) -}}
  {{- end -}}
{{- end -}}
{{- $facts := deepCopy $.product -}}
{{- $_ := set $facts "repository" $repository -}}
{{- $_ := set $facts "chart" $chart -}}
{{- $_ := set $facts "kind" $kind -}}
{{- toYaml $facts -}}
{{- end -}}

{{/*
The chart source a cluster installs from: project.source, or, for a cluster
whose Stage pipeline.stageSources names, that source laid over it (`kind` stays
project.source's; `infraChart`, where given, moves to the source's
repository). As YAML for `fromYaml`. Call with (dict "project" .. "cluster" ..).
*/}}
{{- define "cd-project.clusterSource" -}}
{{- $p := .project -}}
{{- $src := deepCopy $p.source -}}
{{- with index ($p.pipeline.stageSources | default dict) .cluster -}}
  {{- $src = include "cd-project.overSource" (dict "source" $src "over" (index $p.sources .)) | fromYaml -}}
{{- end -}}
{{- toYaml $src -}}
{{- end -}}

{{/*
A chart source with a further source laid over it: the further source's
chart, semver, versionPrefix and subscribeAs; `kind` stays; `infraChart`,
where given, moves to the further source's repository. As YAML for
`fromYaml`. Call with (dict "source" .. "over" ..).
*/}}
{{- define "cd-project.overSource" -}}
{{- $src := deepCopy .source -}}
{{- $sv := .over -}}
{{- $_ := set $src "chart" $sv.chart -}}
{{- $_ := set $src "semver" $sv.semver -}}
{{- $_ := unset $src "versionPrefix" -}}
{{- $_ := unset $src "subscribeAs" -}}
{{- if hasKey $sv "versionPrefix" -}}{{- $_ := set $src "versionPrefix" $sv.versionPrefix -}}{{- end -}}
{{- with $sv.subscribeAs -}}{{- $_ := set $src "subscribeAs" . -}}{{- end -}}
{{- if hasKey $src "infraChart" -}}{{- $_ := set $src "infraChart" (printf "%s-infra" $sv.chart) -}}{{- end -}}
{{- toYaml $src -}}
{{- end -}}

{{/* A map laid over another: maps merge key by key, every other value replaces. As YAML for `fromYaml`. Call with (dict "base" .. "over" ..). */}}
{{- define "cd-project.merge" -}}
{{- $out := deepCopy (.base | default dict) -}}
{{- range $k, $x := (.over | default dict) -}}
  {{- if and (kindIs "map" $x) (kindIs "map" (get $out $k)) -}}
    {{- $_ := set $out $k (include "cd-project.merge" (dict "base" (get $out $k) "over" $x) | fromYaml) -}}
  {{- else -}}
    {{- $_ := set $out $k $x -}}
  {{- end -}}
{{- end -}}
{{- toYaml $out -}}
{{- end -}}

{{/*
The whole render holds Argo CD Applications and Kargo Warehouses, Stages and
ProjectConfigs, and nothing else: the Project, credentials, verification and
access are the platform's. A guard on the output, whatever input reached it.
Call with the rendered documents.
*/}}
{{- define "cd-project.assertKinds" -}}
{{- $allowed := list "argoproj.io/v1alpha1/Application" "kargo.akuity.io/v1alpha1/Warehouse" "kargo.akuity.io/v1alpha1/Stage" "kargo.akuity.io/v1alpha1/ProjectConfig" -}}
{{- range $doc := regexSplit "(?m)^---[ \t]*$" . -1 -}}
  {{- $obj := fromYaml $doc -}}
  {{- if $obj -}}
    {{- $kind := printf "%v/%v" $obj.apiVersion $obj.kind -}}
    {{- if not (has $kind $allowed) -}}
      {{- fail (printf "cd-project: the render holds an object of kind %s; only %s are rendered here (the platform renders the Project, credentials, verification and access)" $kind (join ", " $allowed)) -}}
    {{- end -}}
  {{- end -}}
{{- end -}}
{{- end -}}

{{/*
The middle of a customer install's Application names: the platform's sealed
pipeline.project.installName (default {project}, or
{project}-{customer}-{component} with project.components) with {project},
{vendor} (where pipeline.project sets it), {customer} and {component} filled.
With customer "" (component ""), {customer} ({component}) stays a token, for
cd-pipeline to fill on each customer's chain.
Call with (dict "values" .Values "customer" <name or ""> "component" <name or "">).
*/}}
{{- define "cd-project.installName" -}}
{{- $v := .values -}}
{{- $k := ($v.pipeline | default dict).project | default dict -}}
{{- $tokens := dict "project" $v.project.name -}}
{{- with $k.vendor -}}{{- $_ := set $tokens "vendor" . -}}{{- end -}}
{{- with .customer -}}{{- $_ := set $tokens "customer" . -}}{{- end -}}
{{- with .component -}}{{- $_ := set $tokens "component" . -}}{{- end -}}
{{- include "cd-pipeline.fill" (dict "s" ($k.installName | default (ternary "{project}-{customer}-{component}" "{project}" (not (empty $v.project.components)))) "tokens" $tokens) -}}
{{- end -}}

{{/*
The name of the end-to-end Application cd-delivery renders for a cluster's
install of the project: `<applicationPrefix><project><suffix>`, the suffix the
platform's applicationSuffixes.e2e or `-e2e`, built as cd-delivery builds the
name of every Application of the install (cd-delivery.application), from the
same platform block. Call with (dict "values" .Values "cluster" <cluster>), or,
for a customer's or a component's install, with (dict "values" .Values "plat"
<the cluster's platform block with the install's vendor, customer and
component> "name" <the install's name, cd-project.installName>).
*/}}
{{- define "cd-project.e2eApplication" -}}
{{- $plat := .plat -}}
{{- if not $plat -}}{{- $plat = index .values.platform .cluster -}}{{- end -}}
{{- $suffix := dig "applicationSuffixes" "e2e" "-e2e" $plat -}}
{{- printf "%s%s%s" (include "cd-delivery.fillInstallation" (dict "plat" $plat "what" "platform.applicationPrefix" "s" (toString $plat.applicationPrefix))) (.name | default .values.project.name) $suffix -}}
{{- end -}}

{{/*
The name of a customer's Stage: the platform's pipeline.graph.stageName,
default {stage}-{customer}, or {stage}-{customer}-{component} with
project.components. Call with .Values.
*/}}
{{- define "cd-project.stageName" -}}
{{- dig "graph" "stageName" (ternary "{stage}-{customer}-{component}" "{stage}-{customer}" (not (empty .project.components))) (.pipeline | default dict) -}}
{{- end -}}

{{/*
The platform's pipeline.project.chartClusters: clusters of project.clusters
where the project's chart is installed, the others taking its companions
alone. Only for a project with a chart (project.source) and companions, not
one of components. Call with .Values.
*/}}
{{- define "cd-project.checkChartClusters" -}}
{{- $p := .project -}}
{{- with dig "project" "chartClusters" list .pipeline -}}
  {{- if not $p.source -}}
    {{- fail "cd-project: pipeline.project.chartClusters needs project.source: a project of companions alone installs no chart on any cluster" -}}
  {{- end -}}
  {{- if not $p.companions -}}
    {{- fail "cd-project: pipeline.project.chartClusters needs project.companions: on the other clusters an install is its companions alone" -}}
  {{- end -}}
  {{- if $p.components -}}
    {{- fail "cd-project: pipeline.project.chartClusters with project.components: each component is a chart" -}}
  {{- end -}}
  {{- range $c := . -}}
    {{- if not (has $c $p.clusters) -}}
      {{- fail (printf "cd-project: pipeline.project.chartClusters: %q is not a cluster of project.clusters" $c) -}}
    {{- end -}}
  {{- end -}}
{{- end -}}
{{- /* Single installs without the chart: their names are checked where the
       installs are made (cd-project.installs). */ -}}
{{- if dig "project" "chartlessInstallStages" list .pipeline -}}
  {{- if not $p.source -}}
    {{- fail "cd-project: pipeline.project.chartlessInstallStages needs project.source: a project of companions alone installs no chart" -}}
  {{- end -}}
  {{- if not $p.companions -}}
    {{- fail "cd-project: pipeline.project.chartlessInstallStages needs project.companions: such an install is its companions alone" -}}
  {{- end -}}
  {{- if $p.components -}}
    {{- fail "cd-project: pipeline.project.chartlessInstallStages with project.components: each component is a chart" -}}
  {{- end -}}
  {{- if not $p.customers -}}
    {{- fail "cd-project: pipeline.project.chartlessInstallStages needs project.customers: a cluster is left without the chart through pipeline.project.chartClusters" -}}
  {{- end -}}
{{- end -}}
{{- end -}}
