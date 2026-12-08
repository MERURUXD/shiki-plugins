package tooling

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestLocalShikiWorkspace(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "plugins repository")
	shiki := filepath.Join(base, "Shiki @ local checkout")
	sdk := filepath.Join(shiki, "sdk")
	for _, dir := range []string{root, sdk} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	goVersion := strings.TrimPrefix(runtime.Version(), "go")
	lock := `{
		"module":"github.com/MERURUXD/shiki",
		"version":"v0.0.0-20261207112538-d9a0c7e12624",
		"revision":"d9a0c7e12624a2b093948c436868b581bd05190d",
		"sum":"runtime",
		"goModSum":"gomod"
	}`
	files := map[string]string{
		filepath.Join(root, "shiki.lock.json"): lock,
		filepath.Join(root, "go.mod"): fmt.Sprintf("module plugins.test/fixture\ngo %s\n"+
			"require github.com/MERURUXD/shiki/sdk v0.0.0-20261207112538-d9a0c7e12624\n", goVersion),
		filepath.Join(shiki, "go.mod"): "module github.com/MERURUXD/shiki\ngo " + goVersion + "\n",
		filepath.Join(sdk, "go.mod"):   "module github.com/MERURUXD/shiki/sdk\ngo " + goVersion + "\n",
	}
	for name, data := range files {
		if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GOWORK", filepath.Join(base, "missing.go.work"))
	e, err := NewEnvironment(t.Context(), root, shiki)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Close)
	data, err := e.runGo(t.Context(), root, []string{"GOWORK=" + e.Workspace}, "list", "-m", "-f", "{{.Dir}}", "github.com/MERURUXD/shiki/sdk")
	if err != nil {
		t.Fatal(err)
	}
	gotSDK := strings.TrimSpace(string(data))
	// On macOS the workspace parser can resolve /var to /private/var.
	want, err := filepath.EvalSymlinks(sdk)
	if err != nil {
		t.Fatal(err)
	}
	got, err := filepath.EvalSymlinks(gotSDK)
	if err != nil || got != want {
		t.Fatalf("workspace selected %q, want %q (%v)", got, want, err)
	}
	e.Close()
	if _, err := os.Stat(e.Workspace); !os.IsNotExist(err) {
		t.Fatalf("temporary workspace survived cleanup: %v", err)
	}
	for name, before := range files {
		after, err := os.ReadFile(name)
		if err != nil || string(after) != before {
			t.Fatalf("%s changed: %v", filepath.Base(name), err)
		}
	}
}

func TestSelectSmokeCases(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, filepath.FromSlash(smokeFixturePath))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	const selected = `{"id":"two","mihonIds":[7238667504044899585]}`
	if err := os.WriteFile(path, []byte(`[{"id":"one"},`+selected+`]`), 0o644); err != nil {
		t.Fatal(err)
	}
	cases, err := selectSmokeCases(root, []string{"two"})
	if err != nil || len(cases) != 1 || string(cases[0]) != selected {
		t.Fatalf("selected %s (%v), want %s", cases, err, selected)
	}
	if _, err := selectSmokeCases(root, []string{"one", "missing"}); err == nil {
		t.Fatal("selection without a fixture passed")
	}
}
