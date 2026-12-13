package tooling

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

func writeRepositoryFile(t *testing.T, dir, name string, content []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), content, 0o644); err != nil {
		t.Fatal(err)
	}
}

func repositoryTestKey(t *testing.T) (string, ed25519.PrivateKey) {
	t.Helper()
	pub, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	return "ed25519:" + base64.StdEncoding.EncodeToString(pub), private
}

func signRepositoryFixture(t *testing.T, dir string, index Index, key ed25519.PrivateKey) {
	t.Helper()
	content, err := json.Marshal(index)
	if err != nil {
		t.Fatal(err)
	}
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(key, content))
	writeRepositoryFile(t, dir, "index.json", content)
	writeRepositoryFile(t, dir, "index.json.sig", []byte(sig))
}

func repositoryFixture(t *testing.T, version, wasm string) (string, Index) {
	t.Helper()
	dir := t.TempDir()
	module := []byte(wasm)
	icon := []byte("fixture icon")
	stem := "example-" + version
	entry := IndexPlugin{
		ID: "example", Version: version, ABI: 1, SHA256: fmt.Sprintf("%x", sha256.Sum256(module)),
		Size: int64(len(module)), URL: stem + ".wasm",
		Sources: []IndexSource{{Key: "example", Lang: "zh", Name: "Example"}},
		Icon:    &IndexFile{URL: stem + ".png", SHA256: fmt.Sprintf("%x", sha256.Sum256(icon))},
	}
	writeRepositoryFile(t, dir, entry.URL, module)
	writeRepositoryFile(t, dir, entry.Icon.URL, icon)
	return dir, Index{Format: 1, Name: "Fixture", Plugins: []IndexPlugin{entry}}
}

func TestVerifyRepository(t *testing.T) {
	key, private := repositoryTestKey(t)
	wrongKey, _ := repositoryTestKey(t)
	for _, test := range []struct {
		name   string
		mutate func(t *testing.T, dir string, index *Index)
		key    string
		want   string
	}{
		{name: "valid repository", key: key},
		{name: "wrong trusted key", key: wrongKey, want: "signature"},
		{name: "invalid public key", key: "not-a-key", want: "public key"},
		{name: "changed module", key: key, want: "signed SHA-256", mutate: func(t *testing.T, dir string, index *Index) {
			writeRepositoryFile(t, dir, index.Plugins[0].URL, []byte("tampered wasm"))
		}},
		{name: "changed icon", key: key, want: "signed SHA-256", mutate: func(t *testing.T, dir string, index *Index) {
			writeRepositoryFile(t, dir, index.Plugins[0].Icon.URL, []byte("tampered icon"))
		}},
		{name: "wrong size", key: key, want: "size", mutate: func(_ *testing.T, _ string, index *Index) {
			index.Plugins[0].Size++
		}},
		{name: "traversal", key: key, want: "unexpected module path", mutate: func(_ *testing.T, _ string, index *Index) {
			index.Plugins[0].URL = "../example-1.0.0.wasm"
		}},
		{name: "duplicate plugin ID", key: key, want: "duplicate plugin ID", mutate: func(_ *testing.T, _ string, index *Index) {
			index.Plugins = append(index.Plugins, index.Plugins[0])
		}},
		{name: "duplicate source key", key: key, want: "duplicate source", mutate: func(_ *testing.T, _ string, index *Index) {
			plugin := &index.Plugins[0]
			plugin.Sources = append(plugin.Sources, plugin.Sources[0])
		}},
		{name: "empty index", key: key, want: "nonempty", mutate: func(_ *testing.T, _ string, index *Index) {
			index.Plugins = nil
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir, index := repositoryFixture(t, "1.0.0", "fixture wasm")
			if test.mutate != nil {
				test.mutate(t, dir, &index)
			}
			signRepositoryFixture(t, dir, index, private)
			got, err := VerifyRepository(dir, test.key)
			if test.want == "" {
				if err != nil || len(got.Plugins) != 1 || got.Plugins[0].ID != index.Plugins[0].ID {
					t.Fatalf("VerifyRepository = %+v, %v", got, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("VerifyRepository error = %v, want %q", err, test.want)
			}
		})
	}

	t.Run("symlink with matching bytes", func(t *testing.T) {
		dir, index := repositoryFixture(t, "1.0.0", "fixture wasm")
		signRepositoryFixture(t, dir, index, private)
		path := filepath.Join(dir, index.Plugins[0].URL)
		if err := os.Rename(path, path+".target"); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Base(path)+".target", path); err != nil {
			if os.IsPermission(err) || errors.Is(err, errors.ErrUnsupported) || (runtime.GOOS == "windows" && errors.Is(err, syscall.Errno(1314))) {
				t.Skipf("symlink privilege unavailable: %v", err)
			}
			t.Fatal(err)
		}
		if _, err := VerifyRepository(dir, key); err == nil || !strings.Contains(err.Error(), "regular file") {
			t.Fatalf("VerifyRepository error = %v, want rejection of symlink", err)
		}
	})
}

func TestPublishedPublicKey(t *testing.T) {
	key, _ := repositoryTestKey(t)
	other, _ := repositoryTestKey(t)
	dir := t.TempDir()
	if err := verifyPublishedKey(dir, key); err == nil {
		t.Fatal("accepted a distribution without repo.pub")
	}
	// The key file given may lack the prefix; the published one never does.
	if err := publishPublicKey(dir, strings.TrimPrefix(key, "ed25519:")+"\n"); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "repo.pub")); err != nil || string(got) != key+"\n" {
		t.Fatalf("repo.pub = %q, %v", got, err)
	}
	if err := verifyPublishedKey(dir, key); err != nil {
		t.Fatal(err)
	}
	if err := verifyPublishedKey(dir, other); err == nil {
		t.Fatal("accepted another key")
	}
}

func TestReleaseHistory(t *testing.T) {
	key, private := repositoryTestKey(t)
	baseline, previous := repositoryFixture(t, "2.0.0", "current published wasm")
	signRepositoryFixture(t, baseline, previous, private)
	writeRepositoryFile(t, baseline, "example-1.0.0.wasm", []byte("older published wasm"))
	writeRepositoryFile(t, baseline, "example-1.0.0.png", []byte("older published icon"))
	writeRepositoryFile(t, baseline, "repo.key", []byte("unexpected file"))

	t.Run("checks current and unindexed artifacts", func(t *testing.T) {
		for _, version := range []string{"1.0.0", "2.0.0"} {
			stage, changed := repositoryFixture(t, version, "modified wasm")
			if err := CheckHistory(baseline, changed, key); err == nil || !strings.Contains(err.Error(), "publish a new plugin version") {
				t.Errorf("CheckHistory version %s returned %v, want conflict", version, err)
			}
			if err := CarryHistory(baseline, stage); err == nil || !strings.Contains(err.Error(), "publish a new plugin version") {
				t.Errorf("CarryHistory version %s returned %v, want conflict", version, err)
			}
			content, err := os.ReadFile(filepath.Join(stage, changed.Plugins[0].URL))
			if err != nil || string(content) != "modified wasm" {
				t.Fatalf("stage module changed: %q, %v", content, err)
			}
		}
	})

	t.Run("retains history across releases", func(t *testing.T) {
		stage, staged := repositoryFixture(t, "3.0.0", "next published wasm")
		signRepositoryFixture(t, stage, staged, private)
		if err := CheckHistory(baseline, staged, key); err != nil {
			t.Fatal(err)
		}
		if err := CarryHistory(baseline, stage); err != nil {
			t.Fatal(err)
		}
		if err := CarryHistory(baseline, stage); err != nil {
			t.Fatalf("carrying history a second time: %v", err)
		}
		if _, err := VerifyRepository(stage, key); err != nil {
			t.Fatal(err)
		}
		for _, asset := range []string{"example-1.0.0.wasm", "example-1.0.0.png", "example-2.0.0.wasm", "example-2.0.0.png"} {
			if _, err := os.Stat(filepath.Join(stage, asset)); err != nil {
				t.Error(err)
			}
		}
		if _, err := os.Stat(filepath.Join(stage, "repo.key")); !os.IsNotExist(err) {
			t.Errorf("unexpected non-asset file in stage: %v", err)
		}
	})

	t.Run("requires a signed baseline", func(t *testing.T) {
		wrongKey, _ := repositoryTestKey(t)
		if err := CheckHistory(baseline, previous, wrongKey); err == nil || !strings.Contains(err.Error(), "signature") {
			t.Fatalf("CheckHistory = %v, want a signature error", err)
		}
		if err := CheckHistory(t.TempDir(), previous, key); err == nil {
			t.Fatal("CheckHistory accepted an empty baseline")
		}
	})
}
