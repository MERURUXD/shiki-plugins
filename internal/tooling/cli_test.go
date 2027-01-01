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

func TestPackageRequiresExplicitHistory(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, want string
		args       []string
	}{
		{"missing history choice", "provide exactly one of --baseline DIR or --first-release", nil},
		{"both history choices", "provide exactly one of --baseline DIR or --first-release", []string{"--baseline", "dist", "--first-release"}},
		{"first release needs key", "--key is required", []string{"--first-release"}},
		{"update needs key", "--key is required", []string{"--baseline", "dist"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := Run(context.Background(), append([]string{"package"}, test.args...), &bytes.Buffer{}, &bytes.Buffer{})
			if err == nil || err.Error() != test.want {
				t.Fatalf("package returned %v, want %q", err, test.want)
			}
		})
	}
}

func TestPreflightArguments(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, want string
		args       []string
	}{
		{"missing baseline", "--baseline is required", []string{"--out", "candidate", "--public-key", "trusted.pub"}},
		{"missing output", "--out is required", []string{"--baseline", "dist", "--public-key", "trusted.pub"}},
		{"missing trusted key", "--public-key is required", []string{"--baseline", "dist", "--out", "candidate"}},
		{"plugin ID", "does not accept positional arguments", []string{"example"}},
		{"private key", "flag provided but not defined", []string{"--key", "unused"}},
		{"local checkout", "flag provided but not defined", []string{"--shiki", "unused"}},
		{"first release", "flag provided but not defined", []string{"--first-release"}},
		{"name override", "flag provided but not defined", []string{"--name", "other"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := Run(t.Context(), append([]string{"preflight"}, test.args...), &bytes.Buffer{}, &bytes.Buffer{})
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("preflight returned %v, want %q", err, test.want)
			}
		})
	}
}

func TestPreflightRequiresReleasePluginsAndFreshOutput(t *testing.T) {
	t.Parallel()
	key, _ := repositoryTestKey(t)
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "trusted.pub")
	writeTestFile(t, keyPath, key)
	for _, test := range []struct{ status, want string }{
		{"paused", "no plugins eligible for release"},
		{"release", "already exists"},
	} {
		root := fixtureCatalog(t, `{"example":"`+test.status+`"}`, "example")
		args := []string{"preflight", "--root", root, "--baseline", dir, "--public-key", keyPath, "--out", dir}
		if err := Run(t.Context(), args, &bytes.Buffer{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Fatalf("preflight with %s plugin returned %v, want %q", test.status, err, test.want)
		}
	}
}

func TestFinishPreflight(t *testing.T) {
	t.Parallel()
	trusted, signingKey := repositoryTestKey(t)
	temporary, throwaway := repositoryTestKey(t)
	dir, current := repositoryFixture(t, "2.0.0", "current module")
	current.Name = defaultRepositoryName
	signRepositoryFixture(t, dir, current, throwaway)
	verified, err := VerifyRepository(dir, temporary)
	if err != nil {
		t.Fatal(err)
	}
	checked := checkedArtifacts{index: verified, temporaryPublicKey: temporary}

	for _, test := range []struct {
		name      string
		version   string
		edit      func(*Index)
		tamper    func(*testing.T, string)
		reproduce bool
		output    bool
		wantErr   string
	}{
		{name: "same index with a different signature", version: "2.0.0"},
		{name: "reproduce published version", version: "2.0.0", reproduce: true, output: true},
		{name: "refuse unpublished version", version: "1.0.0", reproduce: true, wantErr: "differs from the baseline"},
		{name: "new version", version: "1.0.0", output: true},
		{name: "repository renamed", version: "2.0.0", output: true, edit: func(i *Index) {
			i.Name = "Previous name"
		}},
		{name: "source metadata changed", version: "2.0.0", output: true, edit: func(i *Index) {
			i.Plugins[0].Sources[0].ContentRating = "adult"
		}},
		{name: "bad signature", version: "2.0.0", wantErr: "signature", tamper: func(t *testing.T, dir string) {
			writeRepositoryFile(t, dir, "index.json.sig", []byte("invalid"))
		}},
		{name: "wrong published key", version: "2.0.0", wantErr: "repo.pub", tamper: func(t *testing.T, dir string) {
			writeRepositoryFile(t, dir, "repo.pub", []byte(temporary))
		}},
		{name: "damaged indexed module", version: "1.0.0", wantErr: "signed SHA-256", tamper: func(t *testing.T, dir string) {
			writeRepositoryFile(t, dir, "example-1.0.0.wasm", []byte("changed"))
		}},
		{name: "unindexed module conflict", version: "1.0.0", wantErr: "publish a new plugin version", tamper: func(t *testing.T, dir string) {
			writeRepositoryFile(t, dir, "example-2.0.0.wasm", []byte("previously released"))
		}},
		{name: "unindexed icon conflict", version: "1.0.0", wantErr: "publish a new plugin version", tamper: func(t *testing.T, dir string) {
			writeRepositoryFile(t, dir, "example-2.0.0.png", []byte("previously released"))
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			baseline, previous := repositoryFixture(t, test.version, "current module")
			previous.Name = defaultRepositoryName
			if test.edit != nil {
				test.edit(&previous)
			}
			signRepositoryFixture(t, baseline, previous, signingKey)
			writeRepositoryFile(t, baseline, "repo.pub", []byte(trusted))
			writeRepositoryFile(t, baseline, "example-0.9.0.wasm", []byte("historical module"))
			if test.tamper != nil {
				test.tamper(t, baseline)
			}

			out := filepath.Join(t.TempDir(), "candidate")
			stage, err := newOutputStage(out)
			if err != nil {
				t.Fatal(err)
			}
			defer stage.close()
			if err := os.CopyFS(filepath.Join(stage.dir, releaseArchive), os.DirFS(dir)); err != nil {
				t.Fatal(err)
			}
			err = finishPreflight(t.Context(), checked, baseline, trusted, stage, test.reproduce, &bytes.Buffer{})
			if test.wantErr == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), test.wantErr) {
				t.Fatalf("preflight returned %v, want %q", err, test.wantErr)
			}
			if !test.output {
				if _, err := os.Lstat(out); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("unexpected output: %v", err)
				}
				return
			}
			if err := verifyPublishedKey(out, temporary); err != nil {
				t.Fatal(err)
			}
			got, err := VerifyRepository(out, temporary)
			if err != nil || !reflect.DeepEqual(got, current) {
				t.Fatalf("candidate index = %+v, %v", got, err)
			}
			// The verified module, icon, index, signature and key exhaust the directory.
			files, err := os.ReadDir(out)
			if err != nil || len(files) != 5 {
				t.Fatalf("candidate files = %v, %v", files, err)
			}
		})
	}
}
