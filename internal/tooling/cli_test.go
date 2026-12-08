package tooling

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func fixtureCatalog(t *testing.T, catalog string, ids ...string) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "repository with spaces")
	for _, id := range ids {
		dir := filepath.Join(root, "plugins", id)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, filepath.Join(dir, "main.go"), "package main\n")
		writeTestFile(t, filepath.Join(dir, "README.md"), "# Source\n")
	}
	writeTestFile(t, filepath.Join(root, "go.mod"), "module example.com/plugins\n")
	writeTestFile(t, filepath.Join(root, "catalog.json"), catalog)
	return root
}

func writeTestFile(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestListAndReleaseSelection(t *testing.T) {
	t.Parallel()
	root := fixtureCatalog(t, `{"first":"experimental","second":"release","third":"paused"}`, "first", "second", "third")
	var output bytes.Buffer
	args := []string{"list", "--root", filepath.Join(root, "plugins", "first"), "third", "first"}
	if err := Run(context.Background(), args, &output, &output); err != nil {
		t.Fatal(err)
	}
	if want := "third\tpaused\nfirst\texperimental\n"; output.String() != want {
		t.Fatalf("list: got %q, want %q", output.String(), want)
	}
	plugins, err := loadCatalog(root)
	if err != nil {
		t.Fatal(err)
	}
	release, err := selectPlugins(plugins, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(release, []plugin{{ID: "second", Status: "release"}}) {
		t.Fatalf("unexpected release set: %v", release)
	}
	if _, err := selectPlugins(plugins, []string{"first", "first"}, false); err == nil {
		t.Fatal("accepted a repeated plugin ID")
	}
}

func TestCatalogRejectsDrift(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, catalog, problem string
	}{
		{"unregistered directory", `{}`, "missing from catalog"},
		{"unregistered source", `{"abc":"release","missing":"experimental"}`, "missing plugin directories"},
		{"duplicate", `{"abc":"release","abc":"experimental"}`, "duplicate plugin"},
		{"unknown state", `{"abc":"pending"}`, "unknown lifecycle"},
		{"unsafe ID", `{"../abc":"release"}`, "invalid plugin ID"},
		{"trailing data", `{"abc":"release"} {}`, "trailing data"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := fixtureCatalog(t, test.catalog, "abc")
			if _, err := loadCatalog(root); err == nil || !strings.Contains(err.Error(), test.problem) {
				t.Fatalf("got %v, want error containing %q", err, test.problem)
			}
		})
	}
}

func TestGeneratedReadmeTable(t *testing.T) {
	t.Parallel()
	root := fixtureCatalog(t, `{"abc":"release"}`, "abc")
	plugins, err := loadCatalog(root)
	if err != nil {
		t.Fatal(err)
	}
	index := Index{Plugins: []IndexPlugin{{ID: "abc", Version: "1.2.3",
		Sources: []IndexSource{{Key: "first", Name: "A | [name]", Lang: "zh"}, {Key: "second", Name: "Other name", Lang: "en"}}}}}
	body := "Intro\r\n" + catalogBegin + "\r\n" + catalogEnd + "\r\nFooter\r\n"
	for _, readme := range readmes {
		writeTestFile(t, filepath.Join(root, readme.name), body)
	}
	if err := updateReadmes(root, plugins, index, false); err == nil {
		t.Fatal("accepted a stale README")
	}
	if err := updateReadmes(root, plugins, index, true); err != nil {
		t.Fatal(err)
	}
	if err := updateReadmes(root, plugins, index, false); err != nil {
		t.Fatal(err)
	}
	en, err := os.ReadFile(filepath.Join(root, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{`[A \| \[name\]](plugins/abc/)`, "| `second` | 1.2.3 | `en` | Release eligible |", "\nFooter\n"} {
		if !bytes.Contains(en, []byte(text)) {
			t.Fatalf("missing %q in table:\n%s", text, en)
		}
	}
	if _, err := replaceTable([]byte(catalogEnd+"\n"+catalogBegin+"\n"), "table"); err == nil {
		t.Fatal("accepted out-of-order markers")
	}
}

func TestOutputStagePublishesOnlyOnSuccess(t *testing.T) {
	t.Parallel()
	target := filepath.Join(t.TempDir(), "output with spaces")
	stage, err := newOutputStage(target)
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(stage.dir, "partial.wasm"), "partial")
	if _, err := newOutputStage(target); err == nil {
		t.Fatal("opened concurrent stage for same output")
	}
	stage.close()
	if _, err := os.Stat(target); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed stage left output: %v", err)
	}

	stage, err = newOutputStage(target)
	if err != nil {
		t.Fatal(err)
	}
	defer stage.close()
	writeTestFile(t, filepath.Join(stage.dir, "plugin.wasm"), "verified")
	if err := stage.publish(""); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(target, "plugin.wasm"))
	if err != nil || string(got) != "verified" {
		t.Fatalf("published file: %q, %v", got, err)
	}
	if err := stage.publish(""); err == nil {
		t.Fatal("allowed overwriting the published directory")
	}
}

func TestPassedFixtureTest(t *testing.T) {
	t.Parallel()
	if passedFixtureTest([]byte("{\"Action\":\"pass\"}\n{\"Action\":\"skip\",\"Test\":\"TestSkipped\"}\n")) {
		t.Fatal("accepted a package pass with no passing fixture")
	}
	if passedFixtureTest([]byte("{\"Action\":\"pass\",\"Test\":\"TestFixture/subtest\"}\n{\"Action\":\"skip\",\"Test\":\"TestFixture\"}\n")) {
		t.Fatal("accepted a passing subtest from a skipped fixture")
	}
	if !passedFixtureTest([]byte("{\"Action\":\"pass\",\"Test\":\"TestFixture\"}\n")) {
		t.Fatal("did not recognize passing fixture")
	}
}

func TestPreparedModulesVerifyBeforeSigning(t *testing.T) {
	t.Parallel()
	root := fixtureCatalog(t, `{"example":"release"}`, "example")
	plugins, err := loadCatalog(root)
	if err != nil {
		t.Fatal(err)
	}
	dir, index := repositoryFixture(t, "1.0.0", "verified reactor")
	key, private := repositoryTestKey(t)
	keyFile := filepath.Join(t.TempDir(), "trusted.pub")
	writeTestFile(t, keyFile, key)
	writeTestFile(t, filepath.Join(root, "plugins", "example", "icon.png"), "fixture icon")
	signRepositoryFixture(t, dir, index, private)

	release, modules, err := preparedModules(root, dir, keyFile, plugins, plugins)
	want := filepath.Join(dir, "example-1.0.0.wasm")
	if err != nil || !reflect.DeepEqual(release.Plugins, index.Plugins) || !reflect.DeepEqual(modules, []string{want}) {
		t.Fatalf("preparedModules = %+v, %v, %v", release, modules, err)
	}
	missing := append(plugins, plugin{ID: "unverified", Status: "experimental"})
	if _, _, err := preparedModules(root, dir, keyFile, missing, plugins); err == nil {
		t.Fatal("candidate without full catalog coverage accepted")
	}
	writeTestFile(t, want, "modified reactor")
	if _, _, err := preparedModules(root, dir, keyFile, plugins, plugins); err == nil {
		t.Fatal("tampered candidate accepted")
	}
}
