package chartgate

import (
	"archive/tar"
	"compress/gzip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Named refs resolve only through a matching Application source. A chart's
// shipped files cannot silently disappear when the caller has no archive.
func TestValueFilesRequireMatchingRefAndChartArchive(t *testing.T) {
	root := t.TempDir()

	if err := os.WriteFile(filepath.Join(root, "values.yaml"), []byte("a: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &Gate{Root: root, SelfRepo: self, work: t.TempDir()}
	app := Application{Sources: []Source{{RepoURL: "https://github.com/example/repo.git", Ref: "values"}}}

	var src Source

	src.Helm.ValueFiles = []string{"$values/values.yaml"}

	remote, err := g.valueFiles(app, src, false, "")
	if err != nil {
		t.Fatal(err)
	}

	if len(remote) != 1 || !strings.HasSuffix(remote[0], "values.yaml") || !strings.HasPrefix(remote[0], root) {
		t.Errorf("remote value files = %v, want the repository's file alone", remote)
	}

	src.Helm.ValueFiles = []string{"presets/health.yaml"}
	if _, err := g.valueFiles(app, src, false, ""); err == nil {
		t.Error("shipped files require a chart archive")
	}
	src.Helm.ValueFiles = []string{"$values/missing.yaml"}

	if _, err := g.valueFiles(app, src, false, ""); err == nil {
		t.Error("a missing repository value file must fail the gate, as it fails Argo CD")
	}
}

// With the pulled archive, a remote chart also takes the files it ships inside
// itself, layered in the order listed; a missing one fails unless the
// Application ignores missing value files.
func TestValueFilesOfARemoteChartIncludeTheShippedOnes(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "values.yaml"), []byte("a: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	tgz := filepath.Join(t.TempDir(), "demo-1.0.0.tgz")
	out, err := os.Create(tgz)
	if err != nil {
		t.Fatal(err)
	}

	zw := gzip.NewWriter(out)
	tw := tar.NewWriter(zw)

	body := []byte("preset: true\n")
	if err := tw.WriteHeader(&tar.Header{Name: "demo/presets/p.yaml", Mode: 0o600, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}

	if _, err := tw.Write(body); err != nil {
		t.Fatal(err)
	}

	_ = tw.Close()
	_ = zw.Close()
	_ = out.Close()

	g := &Gate{Root: root, SelfRepo: self, work: t.TempDir()}
	app := Application{Sources: []Source{{RepoURL: "https://github.com/example/repo.git", Ref: "values"}}}

	var src Source

	src.Helm.ValueFiles = []string{"presets/p.yaml", "$values/values.yaml"}

	files, err := g.valueFiles(app, src, false, tgz)
	if err != nil {
		t.Fatal(err)
	}

	if len(files) != 2 || !strings.HasSuffix(files[0], "p.yaml") || !strings.HasSuffix(files[1], "values.yaml") {
		t.Fatalf("value files = %v, want the shipped preset then the repository's file", files)
	}

	got, err := os.ReadFile(files[0])
	if err != nil || string(got) != string(body) {
		t.Errorf("extracted preset = %q, %v", got, err)
	}

	src.Helm.ValueFiles = []string{"presets/missing.yaml"}
	if _, err := g.valueFiles(app, src, false, tgz); err == nil {
		t.Error("a missing shipped value file must fail the gate, as it fails Argo CD")
	}

	src.Helm.IgnoreMissing = true
	if files, err := g.valueFiles(app, src, false, tgz); err != nil || len(files) != 0 {
		t.Errorf("ignoreMissingValueFiles: files = %v, err = %v", files, err)
	}
}

// A file parameter resolves through the named source like a value file, and a
// missing file fails even where missing value files are ignored.
func TestFileParametersResolveThroughTheNamedSource(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "pins"), 0o700); err != nil {
		t.Fatal(err)
	}

	pin := filepath.Join(root, "pins", "site.digest")
	if err := os.WriteFile(pin, []byte("sha256:abc"), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &Gate{Root: root, SelfRepo: self, work: t.TempDir()}
	app := Application{Sources: []Source{{RepoURL: "https://github.com/example/repo.git", Ref: "company"}}}

	var src Source

	src.Helm.IgnoreMissing = true
	src.Helm.FileParameters = []FileParameter{{Name: "site.artifact.digest", Path: "$company/pins/site.digest"}}

	args, err := g.fileParameters(app, src, false, "")
	if err != nil {
		t.Fatal(err)
	}

	if len(args) != 2 || args[0] != "--set-file" || !strings.HasPrefix(args[1], "site.artifact.digest=") || !strings.HasSuffix(args[1], "/pins/site.digest") {
		t.Errorf("arguments = %v, want one --set-file of the pin", args)
	}

	for name, p := range map[string]FileParameter{
		"a missing file":          {Name: "a", Path: "$company/pins/none.digest"},
		"an unknown source":       {Name: "a", Path: "$other/pins/site.digest"},
		"a directory":             {Name: "a", Path: "$company/pins"},
		"outside of the checkout": {Name: "a", Path: "$company/../site.digest"},
		"no name":                 {Path: "$company/pins/site.digest"},
	} {
		src.Helm.FileParameters = []FileParameter{p}
		if _, err := g.fileParameters(app, src, false, ""); err == nil {
			t.Errorf("%s must fail the gate", name)
		}
	}
}

// The render takes the file's content as the value, over the values layers.
func TestALocalRenderTakesAFileParameterOverTheValues(t *testing.T) {
	if _, err := exec.LookPath("helm"); err != nil {
		t.Skip("helm is not installed")
	}

	root := t.TempDir()
	for name, body := range map[string]string{
		"chart/Chart.yaml":        "apiVersion: v2\nname: demo\nversion: 1.0.0\n",
		"chart/values.yaml":       "digest: \"\"\n",
		"chart/templates/cm.yaml": "digest: {{ required \"digest is empty\" .Values.digest | quote }}\n",
		"pins/site.digest":        "sha256:abc",
	} {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	g := &Gate{Root: root, SelfRepo: self, Helm: "helm", work: t.TempDir()}
	src := Source{RepoURL: "https://github.com/example/repo.git", Path: "chart", Ref: "company"}
	src.Helm.Values = "digest: from-values"
	src.Helm.FileParameters = []FileParameter{{Name: "digest", Path: "$company/pins/site.digest"}}

	out, err := g.renderLocal(t.Context(), Application{Name: "demo", Sources: []Source{src}}, src)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(out), `digest: "sha256:abc"`) {
		t.Errorf("render = %s, want the file's content", out)
	}
}
