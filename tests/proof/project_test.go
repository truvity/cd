package proof

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/truvity/cd/parity"
	"go.yaml.in/yaml/v3"
)

// projectKinds is everything cd-project may render: the platform renders the
// Kargo Project, the write-back credentials, verification and access.
var projectKinds = []string{
	"argoproj.io/v1alpha1 Application",
	"kargo.akuity.io/v1alpha1 Warehouse",
	"kargo.akuity.io/v1alpha1 Stage",
	"kargo.akuity.io/v1alpha1 ProjectConfig",
}

func projectCases(t *testing.T) []string {
	t.Helper()
	cases, err := filepath.Glob("../cases/cd-project/*/values.yaml")
	if err != nil || len(cases) == 0 {
		t.Fatalf("project cases: %v", err)
	}
	return cases
}

// documents splits a helm template stream into its documents, keyed like
// parity.Key, each kept as written less helm's own `# Source:` line, so two
// renders compare byte for byte.
func documents(t *testing.T, raw []byte) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, doc := range strings.Split("\n"+string(raw), "\n---\n") {
		var lines []string
		for _, line := range strings.Split(doc, "\n") {
			if !strings.HasPrefix(line, "# Source: ") {
				lines = append(lines, line)
			}
		}
		text := strings.TrimSpace(strings.Join(lines, "\n"))
		if text == "" {
			continue
		}
		var obj map[string]any
		if err := yaml.Unmarshal([]byte(text), &obj); err != nil {
			t.Fatalf("%v\n%s", err, text)
		}
		key := parity.Key(obj)
		if _, dup := out[key]; dup {
			t.Fatalf("%s rendered twice", key)
		}
		out[key] = text
	}
	return out
}

// projectCustomers is a project's customers (project.customers) as name and
// chart, the chart project.source.chart unless the customer names its own.
func projectCustomers(project map[string]any) [][2]string {
	var out [][2]string
	for _, entry := range parity.List(project["customers"]) {
		// A project of companions alone has no chart.
		chart, _ := parity.Map(project["source"])["chart"].(string)
		if name, ok := entry.(string); ok {
			out = append(out, [2]string{name, chart})
			continue
		}
		c := parity.Map(entry)
		if own, ok := c["chart"].(string); ok {
			chart = own
		}
		out = append(out, [2]string{c["name"].(string), chart})
	}
	return out
}

// installSource is the further source a customer's install takes on a
// cluster: a lane customer's own lane.source when it names one (a lane
// without components), else the cluster's Stage's (stageSource).
func installSource(project map[string]any, customer, cluster string) string {
	for _, c := range parity.List(project["customers"]) {
		if m, ok := c.(map[string]any); ok && m["name"] == customer {
			if src, _ := parity.Map(m["lane"])["source"].(string); src != "" {
				return src
			}
		}
	}
	return stageSource(project, cluster)
}

// stageSource is the further source a cluster's Stage takes
// (project.pipeline.stageSources), "" for project.source.
func stageSource(project map[string]any, cluster string) string {
	src, _ := parity.Map(parity.Map(project["pipeline"])["stageSources"])[cluster].(string)
	return src
}

// customerSourceChart is customer i's chart from a further source: its own
// (project.customers[i].sources.<source>), else project.sources.<source>.chart.
func customerSourceChart(project map[string]any, i int, source string) string {
	if own, ok := parity.Map(parity.Map(parity.List(project["customers"])[i])["sources"])[source].(string); ok {
		return own
	}
	return parity.Map(parity.Map(project["sources"])[source])["chart"].(string)
}

// companionArtifact is the artifact a companion's install serves on a
// cluster: the one of the source its Stage takes
// (project.companions.<name>.sources.<source>), else the companion's own.
func companionArtifact(companion map[string]any, source string) string {
	if source != "" {
		if art, ok := parity.Map(parity.Map(companion["sources"])[source])["artifact"].(string); ok {
			return art
		}
	}
	return companion["artifact"].(string)
}

// installName is the middle of a customer install's Application names: the
// platform's pipeline.project.installName (default {project}) with the
// project's name, its vendor and the customer filled ("" leaves {customer}).
func installName(values map[string]any, customer string) string {
	return componentInstallName(values, customer, "")
}

// hasComponents is whether the project is made of components
// (project.components).
func hasComponents(values map[string]any) bool {
	return len(parity.Map(parity.Map(values["project"])["components"])) > 0
}

// componentInstallName is installName with the component filled too (""
// leaves {component}); with project.components the default is
// {project}-{customer}-{component}.
func componentInstallName(values map[string]any, customer, component string) string {
	kargo := parity.Map(parity.Map(values["pipeline"])["project"])
	name, ok := kargo["installName"].(string)
	if !ok {
		name = "{project}"
		if hasComponents(values) {
			name = "{project}-{customer}-{component}"
		}
	}
	if component != "" {
		name = strings.ReplaceAll(name, "{component}", component)
	}
	fill := []string{"{project}", values["project"].(map[string]any)["name"].(string)}
	if vendor, ok := kargo["vendor"].(string); ok {
		fill = append(fill, "{vendor}", vendor)
	}
	if customer != "" {
		fill = append(fill, "{customer}", customer)
	}
	return strings.NewReplacer(fill...).Replace(name)
}

// stageNameTemplate is the platform's pipeline.graph.stageName, default
// {stage}-{customer}, or {stage}-{customer}-{component} with components.
func stageNameTemplate(values map[string]any) string {
	if name, ok := parity.Map(parity.Map(values["pipeline"])["graph"])["stageName"].(string); ok {
		return name
	}
	if hasComponents(values) {
		return "{stage}-{customer}-{component}"
	}
	return "{stage}-{customer}"
}

// componentsSlice is installsSlice for a project of components: each
// customer's component an install of its own, the service
// <project>-<customer>-<component>, keyed by its Stage's name, from the
// component's chart, or for a lane customer on its one cluster (the first of
// stageOrder) from the component's chart of the lane's source; its facts
// with the customer, the component and their Application names' middle.
func componentsSlice(values map[string]any, cluster string) map[string]any {
	project := values["project"].(map[string]any)
	name := project["name"].(string)
	components := parity.Map(project["components"])
	first := parity.List(parity.Map(project["pipeline"])["stageOrder"])[0]
	out := map[string]any{
		"platform": values["platform"].(map[string]any)[cluster],
		"services": []any{},
		"pins":     map[string]any{},
		"values":   map[string]any{},
		"products": map[string]any{},
	}
	for _, entry := range parity.List(project["customers"]) {
		c := parity.Map(entry)
		customer := c["name"].(string)
		lane := parity.Map(c["lane"])
		if len(lane) > 0 && cluster != first {
			continue // a lane installs on the first cluster alone
		}
		taken := parity.Strings(c["components"])
		slices.Sort(taken)
		for _, cn := range taken {
			co := parity.Map(components[cn])
			src := parity.Map(co["source"])
			chart := src["chart"].(string)
			if len(lane) > 0 {
				chart = parity.Map(parity.Map(co["sources"])[lane["source"].(string)])["chart"].(string)
			}
			service := name + "-" + customer + "-" + cn
			key := strings.NewReplacer("{stage}", cluster, "{customer}", customer, "{component}", cn).Replace(stageNameTemplate(values))
			out["services"] = append(out["services"].([]any), service)
			out["pins"].(map[string]any)[service] = ""
			if pin, ok := parity.Map(values["pins"])[key]; ok {
				out["pins"].(map[string]any)[service] = pin
			}
			if payload, ok := parity.Map(values["values"])[key]; ok {
				out["values"].(map[string]any)[service] = payload
			}
			if product, ok := parity.Map(values["products"])[key]; ok {
				cut := strings.LastIndex(chart, "/")
				facts := maps.Clone(product.(map[string]any))
				facts["repository"] = chart[:cut]
				facts["chart"] = chart[cut+1:]
				facts["kind"] = "product"
				if kind, ok := src["kind"]; ok {
					facts["kind"] = kind
				}
				facts["customer"] = customer
				facts["component"] = cn
				facts["applicationName"] = componentInstallName(values, customer, cn)
				out["products"].(map[string]any)[service] = facts
			}
		}
	}
	return out
}

// companySlice is what cd-company is given for one cluster of a project: the
// cluster's platform block, the project as its one service, and the
// cluster's pin, payload and product facts under the project's name, the
// facts with the project's chart source and kind in them, as cd-project
// injects them. With project.customers each customer is a service of its
// own, <project>-<customer>, whose pin, payload and facts are keyed by its
// Stage's name, with the customer and the project's name as the middle of
// its Application names in its facts.
func companySlice(values map[string]any, cluster string) map[string]any {
	out := installsSlice(values, cluster)
	addCompanions(values, cluster, out)
	return out
}

// addCompanions puts each companion of project.companions beside each
// install of the slice: the service <service>-<companion>, keyed
// <key>-<companion> in pins, values and products, a static site of the
// company's artifact in the install's namespace (unless the platform names
// one), with the customer and <project>-<companion> as its Application
// names' middle where the install is a customer's.
func addCompanions(values map[string]any, cluster string, out map[string]any) {
	project := values["project"].(map[string]any)
	name := project["name"].(string)
	companions := parity.Map(project["companions"])
	if len(companions) == 0 {
		return
	}
	type install struct{ key, service, customer string }
	var installs []install
	if customers := projectCustomers(project); len(customers) > 0 {
		for _, c := range customers {
			key := strings.NewReplacer("{stage}", cluster, "{customer}", c[0]).Replace(stageNameTemplate(values))
			installs = append(installs, install{key, name + "-" + c[0], c[0]})
		}
	} else {
		installs = append(installs, install{cluster, name, ""})
	}
	names := slices.Sorted(maps.Keys(companions))
	for _, in := range installs {
		for _, cn := range names {
			key, service := in.key+"-"+cn, in.service+"-"+cn
			out["services"] = append(out["services"].([]any), service)
			// A Stage with no pin is dormant: cd-project hands cd-company "".
			out["pins"].(map[string]any)[service] = ""
			if pin, ok := parity.Map(values["pins"])[key]; ok {
				out["pins"].(map[string]any)[service] = pin
			}
			if payload, ok := parity.Map(values["values"])[key]; ok {
				out["values"].(map[string]any)[service] = payload
			}
			if product, ok := parity.Map(values["products"])[key]; ok {
				facts := maps.Clone(product.(map[string]any))
				facts["kind"] = "static-site"
				facts["artifact"] = map[string]any{"ref": strings.TrimPrefix(companionArtifact(parity.Map(companions[cn]), installSource(project, in.customer, cluster)), "oci://")}
				if _, ok := facts["namespace"]; !ok {
					facts["namespace"] = in.service
				}
				if in.customer != "" {
					facts["customer"] = in.customer
					facts["applicationName"] = installName(values, in.customer) + "-" + cn
				}
				out["products"].(map[string]any)[service] = facts
			}
		}
	}
}

// installsSlice is companySlice without the companions.
func installsSlice(values map[string]any, cluster string) map[string]any {
	project := values["project"].(map[string]any)
	name := project["name"].(string)
	if hasComponents(values) {
		return componentsSlice(values, cluster)
	}
	if customers := projectCustomers(project); len(customers) > 0 {
		out := map[string]any{
			"platform": values["platform"].(map[string]any)[cluster],
			"services": []any{},
			"pins":     map[string]any{},
			"values":   map[string]any{},
			"products": map[string]any{},
		}
		for i, c := range customers {
			// A project of companions alone installs no chart.
			if project["source"] == nil {
				continue
			}
			// On a cluster whose Stage takes a further source, or for a lane
			// that names its own, the customer's chart from it.
			if src := installSource(project, c[0], cluster); src != "" {
				c[1] = customerSourceChart(project, i, src)
			}
			service := name + "-" + c[0]
			key := strings.NewReplacer("{stage}", cluster, "{customer}", c[0]).Replace(stageNameTemplate(values))
			out["services"] = append(out["services"].([]any), service)
			// A Stage with no pin is dormant: cd-project hands cd-company "".
			out["pins"].(map[string]any)[service] = ""
			if pin, ok := parity.Map(values["pins"])[key]; ok {
				out["pins"].(map[string]any)[service] = pin
			}
			if payload, ok := parity.Map(values["values"])[key]; ok {
				out["values"].(map[string]any)[service] = payload
			}
			if product, ok := parity.Map(values["products"])[key]; ok {
				cut := strings.LastIndex(c[1], "/")
				facts := maps.Clone(product.(map[string]any))
				facts["repository"] = c[1][:cut]
				facts["chart"] = c[1][cut+1:]
				facts["kind"] = "product"
				if kind, ok := project["source"].(map[string]any)["kind"]; ok {
					facts["kind"] = kind
				}
				facts["customer"] = c[0]
				facts["applicationName"] = installName(values, c[0])
				out["products"].(map[string]any)[service] = facts
			}
		}
		return out
	}
	if project["source"] == nil {
		return map[string]any{
			"platform": values["platform"].(map[string]any)[cluster],
			"services": []any{},
			"pins":     map[string]any{},
			"values":   map[string]any{},
			"products": map[string]any{},
		}
	}
	out := map[string]any{
		"platform": values["platform"].(map[string]any)[cluster],
		"services": []any{name},
		"pins":     map[string]any{},
		"values":   map[string]any{},
		"products": map[string]any{},
	}
	// A cluster with no pin is dormant: cd-project hands cd-company "".
	out["pins"] = map[string]any{name: ""}
	if pin, ok := parity.Map(values["pins"])[cluster]; ok {
		out["pins"] = map[string]any{name: pin}
	}
	if payload, ok := parity.Map(values["values"])[cluster]; ok {
		out["values"] = map[string]any{name: payload}
	}
	if product, ok := parity.Map(values["products"])[cluster]; ok {
		// The chart source is the company's: oci://<repository>/<chart>, from
		// the source the cluster's Stage takes (project.pipeline.stageSources),
		// else project.source.
		chart := project["source"].(map[string]any)["chart"].(string)
		if src, ok := parity.Map(parity.Map(project["pipeline"])["stageSources"])[cluster]; ok {
			chart = parity.Map(parity.Map(project["sources"])[src.(string)])["chart"].(string)
		}
		cut := strings.LastIndex(chart, "/")
		facts := maps.Clone(product.(map[string]any))
		facts["repository"] = chart[:cut]
		facts["chart"] = chart[cut+1:]
		// So is the kind of product (project.source.kind, default product).
		facts["kind"] = "product"
		if kind, ok := project["source"].(map[string]any)["kind"]; ok {
			facts["kind"] = kind
		}
		out["products"] = map[string]any{name: facts}
	}
	return out
}

// TestProjectChildrenAreCompanyRenders proves there is no second renderer:
// the Applications of every cd-project case are, document for document and
// byte for byte, what cd-company renders for each cluster of the project
// given that cluster's slice of the inputs.
func TestProjectChildrenAreCompanyRenders(t *testing.T) {
	helm := parity.RequireHelm(t)
	for _, path := range projectCases(t) {
		t.Run(filepath.Base(filepath.Dir(path)), func(t *testing.T) {
			// cd-company renders no chart companion (it has no facts of its
			// own): TestProjectChartCompanions holds those Applications, and
			// this test the project without them.
			values := withoutChartCompanions(companyValues(t, path))
			want := map[string]string{}
			project, handed := splitView(t, values)
			for _, cluster := range project["clusters"].([]any) {
				if slices.Contains(handed, cluster) {
					continue // the other release renders its Applications
				}
				rendered := parity.Template(t, helm, "company", "../../charts/cd-company", companySlice(values, cluster.(string)))
				for key, doc := range documents(t, rendered) {
					if _, dup := want[key]; dup {
						t.Fatalf("%s rendered for two clusters", key)
					}
					want[key] = doc
				}
			}
			got := map[string]string{}
			for key, doc := range documents(t, parity.Template(t, helm, "project", "../../charts/cd-project", values)) {
				if strings.HasPrefix(key, "Application ") {
					got[key] = doc
				}
			}
			if len(want) == 0 {
				t.Fatal("cd-company rendered nothing to compare with")
			}
			for key, doc := range want {
				if got[key] != doc {
					t.Errorf("%s differs from cd-company's render\n  %s", key, parity.FirstDifference(doc, got[key]))
				}
			}
			for key := range got {
				if _, ok := want[key]; !ok {
					t.Errorf("%s is not rendered by cd-company", key)
				}
			}
		})
	}
}

// splitView is the company's project as one release of a split project sees
// it, derived here apart from the chart: with pipeline.project.stages, the
// project narrowed to those leading Stages (its clusters, stageOrder,
// autoPromote, noAutoPromote, noPrereleases, upstreams and stageSources, and the further
// sources they still take); with pipeline.project.handedOver, the project as
// it is and the clusters whose Applications the other release renders.
func splitView(t *testing.T, values map[string]any) (map[string]any, []any) {
	t.Helper()
	raw, err := json.Marshal(values["project"])
	if err != nil {
		t.Fatal(err)
	}
	var project map[string]any
	if err := json.Unmarshal(raw, &project); err != nil {
		t.Fatal(err)
	}
	kargo := parity.Map(parity.Map(values["pipeline"])["project"])
	stages := parity.List(kargo["stages"])
	if len(stages) == 0 {
		return project, parity.List(kargo["handedOver"])
	}
	keep := func(list []any) []any {
		out := []any{}
		for _, v := range list {
			if slices.Contains(stages, v) {
				out = append(out, v)
			}
		}
		return out
	}
	project["clusters"] = keep(parity.List(project["clusters"]))
	pipeline := parity.Map(project["pipeline"])
	pipeline["stageOrder"] = stages
	for _, key := range []string{"autoPromote", "noAutoPromote", "noPrereleases"} {
		if v, ok := pipeline[key]; ok {
			pipeline[key] = keep(parity.List(v))
		}
	}
	taken := []any{}
	for _, key := range []string{"upstreams", "stageSources"} {
		if v, ok := pipeline[key]; ok {
			kept := map[string]any{}
			for stage, x := range parity.Map(v) {
				if slices.Contains(stages, any(stage)) {
					kept[stage] = x
					if key == "stageSources" {
						taken = append(taken, x)
					}
				}
			}
			pipeline[key] = kept
		}
	}
	if named, ok := project["sources"]; ok {
		kept := map[string]any{}
		for sn, sv := range parity.Map(named) {
			if slices.Contains(taken, any(sn)) {
				kept[sn] = sv
			}
		}
		if len(kept) > 0 {
			project["sources"] = kept
		} else {
			delete(project, "sources")
		}
	}
	return project, nil
}

// authorizedApplication is the name of the Application a render carries for
// a Stage: the one that names the Stage in kargo.akuity.io/authorized-stage
// (`<kargo project>:<stage>`), which cd-delivery puts on the end-to-end ring
// alone.
func authorizedApplication(t *testing.T, docs map[string]string, stage string) string {
	t.Helper()

	var found []string
	for _, text := range docs {
		var obj struct {
			Kind     string `json:"kind"`
			Metadata struct {
				Name        string            `json:"name"`
				Annotations map[string]string `json:"annotations"`
			} `json:"metadata"`
		}
		if err := yaml.Unmarshal([]byte(text), &obj); err != nil {
			t.Fatal(err)
		}
		if obj.Kind != "Application" {
			continue
		}
		if a := obj.Metadata.Annotations["kargo.akuity.io/authorized-stage"]; strings.HasSuffix(a, ":"+stage) {
			found = append(found, obj.Metadata.Name)
		}
	}
	if len(found) != 1 {
		t.Fatalf("Stage %s: want one Application that authorizes it, got %v", stage, found)
	}
	return found[0]
}

// withPlatformRange is a company's range within the platform's: both ANDed
// (a space), an OR on either side distributed; the company's alone where the
// platform gives none.
func withPlatformRange(own, platform string) string {
	if platform == "" {
		return own
	}

	var out []string

	for _, a := range strings.Split(own, "||") {
		for _, b := range strings.Split(platform, "||") {
			out = append(out, strings.TrimSpace(a)+" "+strings.TrimSpace(b))
		}
	}

	return strings.Join(out, " || ")
}

// TestProjectPipelineIsCdPipelines proves the Kargo objects are cd-pipeline's
// own: the chart renders, byte for byte, the objects cd-pipeline renders for
// the same project with createProject false and the platform's settings.
func TestProjectPipelineIsCdPipelines(t *testing.T) {
	helm := parity.RequireHelm(t)
	for _, path := range projectCases(t) {
		t.Run(filepath.Base(filepath.Dir(path)), func(t *testing.T) {
			values := companyValues(t, path)
			project, handed := splitView(t, values)
			source := parity.Map(project["source"])
			pipeline := project["pipeline"].(map[string]any)
			// The platform's range (pipeline.project.semver), ANDed with
			// every range the company gives its Warehouses.
			platformRange, _ := parity.Map(parity.Map(values["pipeline"])["project"])["semver"].(string)
			p := map[string]any{"name": project["name"], "createProject": false}
			// A project of companions alone has no chart.
			if len(source) > 0 {
				chart := map[string]any{"repoURL": source["chart"], "semver": source["semver"]}
				for _, key := range []string{"versionPrefix", "subscribeAs"} {
					if v, ok := source[key]; ok {
						chart[key] = v
					}
				}
				chart["semver"] = withPlatformRange(chart["semver"].(string), platformRange)
				p["chart"] = chart
			}
			for _, key := range []string{"stageOrder", "autoPromote", "upstreams", "stageSources"} {
				if v, ok := pipeline[key]; ok {
					p[key] = v
				}
			}
			// What the platform says about the Kargo Project (pipeline.project)
			// is the project map's own keys: the filled name with the project's
			// name as the slug, the vendor and the customer, and the Stages
			// either side holds back.
			kargo := parity.Map(parity.Map(values["pipeline"])["project"])
			held := parity.List(pipeline["noAutoPromote"])
			for _, stage := range slices.Concat(parity.List(kargo["noAutoPromote"]), handed) {
				if !slices.Contains(held, stage) {
					held = append(held, stage)
				}
			}
			if len(held) > 0 {
				p["noAutoPromote"] = held
			}
			releasesOnly := parity.List(pipeline["noPrereleases"])
			for _, stage := range parity.List(kargo["noPrereleases"]) {
				if !slices.Contains(releasesOnly, stage) {
					releasesOnly = append(releasesOnly, stage)
				}
			}
			if len(releasesOnly) > 0 {
				p["noPrereleases"] = releasesOnly
			}

			// The platform's metrics gate: the Stages it seals.
			if gated := parity.List(kargo["metricsGateStages"]); len(gated) > 0 {
				p["metricsGateStages"] = gated
			}
			// And the Stages of single installs it gates.
			if gated := parity.List(kargo["metricsGateInstallStages"]); len(gated) > 0 {
				p["metricsGateInstallStages"] = gated
			}
			// The platform's end-to-end Stages, each with the Application
			// cd-delivery renders for its cluster's end-to-end ring:
			// <applicationPrefix><project><applicationSuffixes.e2e or -e2e>.
			if staged := parity.List(kargo["e2eStages"]); len(staged) > 0 {
				p["e2eStages"] = staged
				names := map[string]any{}
				for _, stage := range staged {
					if _, isCluster := parity.Map(values["platform"])[stage.(string)]; !isCluster {
						// One install's Stage (customers, components): its
						// Application is the one cd-delivery rendered with
						// the annotation that authorizes this Stage.
						names[stage.(string)] = authorizedApplication(t, documents(t, parity.Template(t, helm, "project", "../../charts/cd-project", values)), stage.(string))
						continue
					}
					plat := parity.Map(parity.Map(values["platform"])[stage.(string)])
					suffix := "-e2e"
					if s, ok := parity.Map(plat["applicationSuffixes"])["e2e"]; ok {
						suffix = s.(string)
					}
					names[stage.(string)] = plat["applicationPrefix"].(string) + project["name"].(string) + suffix
				}
				p["e2eApplications"] = names
			}
			fill := []string{"{project}", project["name"].(string), "{product}", project["name"].(string)}
			for _, key := range []string{"vendor", "customer"} {
				if v, ok := kargo[key]; ok {
					p[key] = v
					fill = append(fill, "{"+key+"}", v.(string))
				}
			}
			if name, ok := kargo["name"]; ok {
				p["name"] = strings.NewReplacer(fill...).Replace(name.(string))
				p["slug"] = project["name"]
				// The Warehouse keeps the project's own name.
				p["warehouse"] = map[string]any{"name": project["name"]}
			}
			// The platform names the Warehouse (pipeline.project.warehouse).
			if warehouse, ok := kargo["warehouse"]; ok {
				p["warehouse"] = map[string]any{"name": warehouse}
			}
			// Each customer is a source of its own: its chart, at the
			// project's semver.
			if customers := projectCustomers(project); len(customers) > 0 {
				var list []any
				for i, c := range customers {
					entry := map[string]any{"name": c[0]}
					semver := source["semver"]
					if own, ok := parity.Map(parity.List(project["customers"])[i])["semver"]; ok {
						// A customer's own range, in its Warehouse alone.
						semver = own
					}
					if len(source) > 0 {
						entry["chart"] = map[string]any{"repoURL": c[1], "semver": withPlatformRange(semver.(string), platformRange)}
					}
					// The Stages of this customer's chain held back from
					// promoting on their own.
					if own, ok := parity.Map(parity.List(project["customers"])[i])["noAutoPromote"]; ok {
						entry["noAutoPromote"] = own
					}
					if own, ok := parity.Map(parity.List(project["customers"])[i])["companions"]; ok {
						entry["companions"] = own
					}
					// With components: the ones the customer takes, and its
					// lane, with its one Stage spelled out.
					if own, ok := parity.Map(parity.List(project["customers"])[i])["components"]; ok {
						entry["components"] = own
					}
					// A lane without components may be empty ({}): its one Stage is
					// the first of stageOrder.
					if lane, ok := parity.Map(parity.List(project["customers"])[i])["lane"]; ok {
						one := maps.Clone(parity.Map(lane))
						if one == nil {
							one = map[string]any{}
						}
						if _, ok := one["stage"]; !ok {
							one["stage"] = parity.List(pipeline["stageOrder"])[0]
						}
						entry["lane"] = one
					}
					// The customer's own chart from a further source, with
					// that source's range and keys.
					if own := parity.Map(parity.Map(parity.List(project["customers"])[i])["sources"]); len(own) > 0 {
						sources := map[string]any{}
						for sn, chart := range own {
							s := parity.Map(parity.Map(project["sources"])[sn])
							sc := map[string]any{"repoURL": chart, "semver": withPlatformRange(s["semver"].(string), platformRange)}
							for _, key := range []string{"versionPrefix", "subscribeAs"} {
								if v, ok := s[key]; ok {
									sc[key] = v
								}
							}
							sources[sn] = sc
						}
						entry["sources"] = sources
					}
					list = append(list, entry)
				}
				p["customers"] = list
			}
			// The companions: image subscriptions pinned by digest, and their
			// Applications watched beside the project's.
			if companions := parity.Map(project["companions"]); len(companions) > 0 {
				subs := map[string]any{}
				apps := []any{project["name"]}
				if len(projectCustomers(project)) > 0 {
					apps = []any{installName(values, "")}
				}
				for _, cn := range slices.Sorted(maps.Keys(companions)) {
					co := parity.Map(companions[cn])
					sub := map[string]any{"repoURL": strings.TrimPrefix(co["artifact"].(string), "oci://"), "semver": co["semver"], "subscribeAs": "image", "pin": "digest"}
					// A chart companion is subscribed to and pinned as a
					// chart is, by version.
					repo := func(ref string) string { return strings.TrimPrefix(ref, "oci://") }
					app := apps[0].(string) + "-" + cn
					if co["kind"] == "chart" {
						// `slot`: its check is one of the three slots', and
						// its Application is named after it.
						app = fmt.Sprintf("%s-companion-%v", apps[0], co["slot"])
						sub = map[string]any{"repoURL": co["artifact"], "semver": co["semver"], "slot": co["slot"], "application": app}
						if as, ok := co["subscribeAs"]; ok {
							sub["subscribeAs"] = as
						}
						repo = func(ref string) string { return ref }
					}
					if tags, ok := co["allowTags"]; ok {
						sub["allowTags"] = tags
					}
					// The companion from each further source it names.
					if named := parity.Map(co["sources"]); len(named) > 0 {
						from := map[string]any{}
						for sn, sv := range named {
							one := map[string]any{"repoURL": repo(parity.Map(sv)["artifact"].(string))}
							if semver, ok := parity.Map(sv)["semver"]; ok {
								one["semver"] = semver
							}
							if tags, ok := parity.Map(sv)["allowTags"]; ok {
								one["allowTags"] = tags
							}
							from[sn] = one
						}
						sub["sources"] = from
					}
					subs[cn] = sub
					apps = append(apps, app)
				}
				p["companions"] = subs
				// With companions alone no chart's install is watched.
				if len(source) == 0 {
					apps = apps[1:]
				}
				p["applications"] = apps
				// Nor on a cluster the platform leaves out of
				// pipeline.project.chartClusters: its Stages are rendered
				// without the chart and watch the companions alone.
				if on := parity.List(kargo["chartClusters"]); len(on) > 0 {
					var chartless []any
					byStage := map[string]any{}
					for _, stage := range parity.List(pipeline["stageOrder"]) {
						if !slices.Contains(on, stage) {
							chartless = append(chartless, stage)
							byStage[stage.(string)] = apps[1:]
						}
					}
					if len(chartless) > 0 {
						p["chartlessStages"] = chartless
						p["applicationsByStage"] = byStage
					}
				}
				// Nor on a single install the platform takes the chart from:
				// its Stage, by its own name, watches the companions alone.
				if installs := parity.List(kargo["chartlessInstallStages"]); len(installs) > 0 {
					p["chartlessInstallStages"] = installs
					byStage := parity.Map(p["applicationsByStage"])
					if byStage == nil {
						byStage = map[string]any{}
					}
					for _, stage := range installs {
						byStage[stage.(string)] = apps[1:]
					}
					p["applicationsByStage"] = byStage
				}
			} else if base := installName(values, ""); len(projectCustomers(project)) > 0 && base != project["name"] {
				// The Stages watch the installs by the platform's name.
				p["applications"] = []any{base}
			}
			// Each component's chart and its further sources, within the
			// platform's range.
			if components := parity.Map(project["components"]); len(components) > 0 {
				chartOf := func(s map[string]any) map[string]any {
					sc := map[string]any{"repoURL": s["chart"], "semver": withPlatformRange(s["semver"].(string), platformRange)}
					for _, key := range []string{"versionPrefix", "subscribeAs"} {
						if v, ok := s[key]; ok {
							sc[key] = v
						}
					}
					return sc
				}
				out := map[string]any{}
				for cn, cv := range components {
					co := parity.Map(cv)
					one := map[string]any{"chart": chartOf(parity.Map(co["source"]))}
					if named := parity.Map(co["sources"]); len(named) > 0 {
						sources := map[string]any{}
						for sn, sv := range named {
							sources[sn] = chartOf(parity.Map(sv))
						}
						one["sources"] = sources
					}
					// The platform's name of the component's Warehouse, and
					// the company's images beside its chart.
					if wh, ok := parity.Map(kargo["componentWarehouses"])[cn]; ok {
						one["warehouse"] = map[string]any{"name": wh}
					}
					if images, ok := co["extraImages"]; ok {
						one["extraImages"] = images
					}
					out[cn] = one
				}
				p["components"] = out
			}
			if named, ok := project["sources"]; ok {
				sources := map[string]any{}
				for sn, sv := range parity.Map(named) {
					s := parity.Map(sv)
					if len(source) == 0 {
						sources[sn] = map[string]any{}
						continue
					}
					sc := map[string]any{"repoURL": s["chart"], "semver": withPlatformRange(s["semver"].(string), platformRange)}
					for _, key := range []string{"versionPrefix", "subscribeAs"} {
						if v, ok := s[key]; ok {
							sc[key] = v
						}
					}
					sources[sn] = sc
				}
				p["sources"] = sources
			}
			settings := map[string]any{}
			for k, v := range parity.Map(values["pipeline"]) {
				if k != "project" { // read by cd-project, not a cd-pipeline setting
					settings[k] = v
				}
			}
			promotion := map[string]any{}
			for k, v := range parity.Map(settings["promotion"]) {
				promotion[k] = v
			}
			if _, ok := promotion["pinKey"]; !ok {
				promotion["pinKey"] = "pins.{stage}"
				// With customers a pin is keyed by its Stage's name.
				if len(projectCustomers(project)) > 0 {
					promotion["pinKey"] = "pins." + stageNameTemplate(values)
				}
			}
			settings["promotion"] = promotion
			// cd-project names the promoted-version check and never renders
			// its objects: the same as cd-pipeline with objects false.
			settings["promotedVersion"] = map[string]any{"objects": false}
			// So does the metrics gate, and the end-to-end operation check.
			settings["metricsGate"] = map[string]any{"objects": false}
			settings["projects"] = []any{p}
			want := documents(t, parity.Template(t, helm, "pipeline", "../../charts/cd-pipeline", settings))
			got := map[string]string{}
			for key, doc := range documents(t, parity.Template(t, helm, "project", "../../charts/cd-project", values)) {
				if !strings.HasPrefix(key, "Application ") {
					got[key] = doc
				}
			}
			if len(want) == 0 {
				t.Fatal("cd-pipeline rendered nothing to compare with")
			}
			for key, doc := range want {
				if got[key] != doc {
					t.Errorf("%s differs from cd-pipeline's render\n  %s", key, parity.FirstDifference(doc, got[key]))
				}
			}
			for key := range got {
				if _, ok := want[key]; !ok {
					t.Errorf("%s is not rendered by cd-pipeline", key)
				}
			}
		})
	}
}

// TestProjectRendersOnlyItsKinds holds the whole render of every case to
// Applications, Warehouses, Stages and ProjectConfigs.
func TestProjectRendersOnlyItsKinds(t *testing.T) {
	helm := parity.RequireHelm(t)
	for _, path := range projectCases(t) {
		t.Run(filepath.Base(filepath.Dir(path)), func(t *testing.T) {
			objects := parity.Render(t, helm, "project", "../../charts/cd-project", "cd-project", companyValues(t, path))
			if len(objects) == 0 {
				t.Fatal("rendered nothing")
			}
			for key, doc := range objects {
				kind := doc["apiVersion"].(string) + " " + doc["kind"].(string)
				if !slices.Contains(projectKinds, kind) {
					t.Errorf("%s: kind %s is not one cd-project may render", key, kind)
				}
			}
		})
	}
}

// The packaged dependencies of cd-project are its sibling charts as they are:
// cd-company with cd-delivery inside it, and cd-pipeline.
func TestProjectDependenciesMatchTheirSources(t *testing.T) {
	assertPackaged(t, "../../charts/cd-project/charts/cd-company-*.tgz", "just vendor cd-project", map[string]string{
		"cd-company/":                    "../../charts/cd-company",
		"cd-company/charts/cd-delivery/": "../../charts/cd-delivery",
	})
	assertPackaged(t, "../../charts/cd-project/charts/cd-pipeline-*.tgz", "just vendor cd-project", map[string]string{
		"cd-pipeline/": "../../charts/cd-pipeline",
	})
}

// TestProjectGuardRefusesOtherKinds proves the render-time guard behind the
// schema: with schema validation skipped, platform settings that would make
// cd-pipeline render credentials, sealed as the platform's, still fail the
// render instead of rendering those objects. (Verification cannot reach the
// guard: TestProjectVerificationIsNamedNotRendered.)
func TestProjectGuardRefusesOtherKinds(t *testing.T) {
	helm := parity.RequireHelm(t)
	digest := regexp.MustCompile(`received sha256 ([0-9a-f]{64})`)
	for name, set := range map[string]func(pipeline map[string]any){
		"credentials": func(pipeline map[string]any) {
			git := parity.Map(pipeline["git"])
			git["credentials"] = map[string]any{
				"secretStoreRef": map[string]any{"kind": "ClusterSecretStore", "name": "secrets"},
				"remoteKey":      "pipeline/github-app",
				"properties":     map[string]any{"appID": "app-id", "installationID": "installation-id", "privateKey": "private-key"},
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			values := companyValues(t, "../cases/cd-project/minimal/values.yaml")
			set(parity.Map(values["pipeline"]))
			render := func() (string, error) {
				raw, err := yaml.Marshal(values)
				if err != nil {
					t.Fatal(err)
				}
				file := filepath.Join(t.TempDir(), "values.yaml")
				if err := os.WriteFile(file, raw, 0o600); err != nil {
					t.Fatal(err)
				}
				out, err := exec.CommandContext(t.Context(), helm, "template", "x", "../../charts/cd-project", "--skip-schema-validation", "-f", file).CombinedOutput()
				return string(out), err
			}
			out, _ := render()
			m := digest.FindStringSubmatch(out)
			if m == nil {
				t.Fatalf("no digest to seal with:\n%s", out)
			}
			values["platformDigest"] = m[1]
			out, err := render()
			if err == nil || !strings.Contains(out, "cd-project: the render holds an object of kind") {
				t.Fatalf("the guard let the render through: %v\n%s", err, out)
			}
		})
	}
}

// TestProjectVerificationIsNamedNotRendered proves that the promoted-version
// check reaches a company's render only by name: with the platform's graph
// turning it on, and even with platform settings that ask cd-pipeline to
// render its objects (schema validation skipped), every Stage names
// `<project>-<stage>-promoted-version` and the render holds none of its
// ServiceAccount, Role, RoleBinding, ConfigMap or AnalysisTemplate.
func TestProjectVerificationIsNamedNotRendered(t *testing.T) {
	helm := parity.RequireHelm(t)
	values := companyValues(t, "../cases/cd-project/full/values.yaml")
	pipeline := parity.Map(values["pipeline"])
	graph := parity.Map(pipeline["graph"])
	if graph == nil {
		graph = map[string]any{}
		pipeline["graph"] = graph
	}
	graph["promotedVersion"] = true
	pipeline["promotedVersion"] = map[string]any{"objects": true, "image": "registry.example.com/tools/curl:8", "jqImage": "registry.example.com/tools/jq:1"}

	digest := regexp.MustCompile(`received sha256 ([0-9a-f]{64})`)
	render := func() (string, error) {
		raw, err := yaml.Marshal(values)
		if err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(t.TempDir(), "values.yaml")
		if err := os.WriteFile(file, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		out, err := exec.CommandContext(t.Context(), helm, "template", "x", "../../charts/cd-project", "--skip-schema-validation", "-f", file).CombinedOutput()
		return string(out), err
	}
	out, _ := render()
	m := digest.FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("no digest to seal with:\n%s", out)
	}
	values["platformDigest"] = m[1]
	out, err := render()
	if err != nil {
		t.Fatalf("render: %v\n%s", err, out)
	}

	project := parity.Map(values["project"])
	name, _ := project["name"].(string)
	stages := 0
	for _, doc := range strings.Split(out, "\n---") {
		var obj map[string]any
		if err := yaml.Unmarshal([]byte(doc), &obj); err != nil || obj == nil {
			continue
		}
		switch kind, _ := obj["kind"].(string); kind {
		case "ServiceAccount", "Role", "RoleBinding", "ConfigMap", "AnalysisTemplate":
			t.Errorf("the render holds a %s of the check: %v", kind, parity.Map(obj["metadata"])["name"])
		case "Stage":
			stages++
			stage, _ := parity.Map(obj["metadata"])["name"].(string)
			verification := parity.Map(parity.Map(obj["spec"])["verification"])
			want := name + "-" + stage + "-promoted-version"
			templates := parity.List(verification["analysisTemplates"])
			if len(templates) != 1 || parity.Map(templates[0])["name"] != want {
				t.Errorf("Stage %s names %v, want only %s", stage, templates, want)
			}
		}
	}
	if stages == 0 {
		t.Fatal("no Stage rendered: the proof checked nothing")
	}
}

// TestProjectDigestIsPlainJSON proves the platformDigest recipe of
// docs/reference.md#cd-project from outside Helm: sha256, in hex, of Go's
// encoding/json of the four platform keys (map keys sorted, compact) equals
// the digest every case is sealed with, so a platform written in Go computes
// what the chart checks.
func TestProjectDigestIsPlainJSON(t *testing.T) {
	for _, path := range projectCases(t) {
		t.Run(filepath.Base(filepath.Dir(path)), func(t *testing.T) {
			values := companyValues(t, path)
			sealed := map[string]any{}
			for _, key := range []string{"clusters", "pipeline", "platform", "products"} {
				sealed[key] = values[key]
			}
			raw, err := json.Marshal(sealed)
			if err != nil {
				t.Fatal(err)
			}
			sum := sha256.Sum256(raw)
			if got := hex.EncodeToString(sum[:]); got != values["platformDigest"] {
				t.Fatalf("sha256 of %s\n= %s, sealed %v", raw, got, values["platformDigest"])
			}
		})
	}
}
