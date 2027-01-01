package tooling

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

func goCommand(ctx context.Context, dir, workspace, toolchain, goos, goarch string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(),
		"GOWORK="+workspace,
		"GOTOOLCHAIN="+toolchain,
		"GOOS="+goos,
		"GOARCH="+goarch,
		"CGO_ENABLED=0",
		"GOFLAGS= ",
		// A nonempty value overrides go env settings. The comma lists no options.
		"GOEXPERIMENT=,",
		"GOWASM=,",
	)
	return cmd
}

func passedFixtureTest(output []byte) bool {
	reader := bufio.NewReader(bytes.NewReader(output))
	for {
		line, err := reader.ReadBytes('\n')
		var event struct{ Action, Test string }
		if json.Unmarshal(line, &event) == nil &&
			event.Action == "pass" && strings.HasPrefix(event.Test, "Test") && !strings.Contains(event.Test, "/") {
			return true
		}
		if err != nil {
			return false
		}
	}
}

func buildPlugin(ctx context.Context, root string, env *Environment, out, id string, native bool) error {
	pkg := "./plugins/" + id
	if native {
		test := goCommand(ctx, root, env.Workspace, env.Toolchain, runtime.GOOS, runtime.GOARCH,
			"test", "-json", "-count=1", "-timeout=2m", pkg)
		output, err := test.CombinedOutput()
		if err != nil {
			return fmt.Errorf("native fixtures: %w\n%s", err, output)
		}
		if !passedFixtureTest(output) {
			return errors.New("no native fixture test passed")
		}
	}
	cmd := goCommand(ctx, root, env.Workspace, env.Toolchain, "wasip1", "wasm",
		"build", "-p=2", "-buildmode=c-shared", "-trimpath", "-buildvcs=false", "-ldflags=-s",
		"-o", filepath.Join(out, id+".wasm"), pkg)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("WASI reactor: %w\n%s", err, output)
	}
	return nil
}

func buildPlugins(ctx context.Context, root string, env *Environment, out string, plugins []plugin, jobs int, native bool, stdout io.Writer) error {
	var group sync.WaitGroup
	queue := make(chan int)
	results := make([]error, len(plugins))
	for range min(jobs, len(plugins)) {
		group.Go(func() {
			for i := range queue {
				p := plugins[i]
				results[i] = buildPlugin(ctx, root, env, out, p.ID, native)
			}
		})
	}
	for i := range plugins {
		queue <- i
	}
	close(queue)
	group.Wait()

	var failed []error
	for i, err := range results {
		if err != nil {
			failed = append(failed, fmt.Errorf("%s: %w", plugins[i].ID, err))
			continue
		}
		stage := "WASI reactor"
		if native {
			stage = "native fixtures and WASI reactor"
		}
		fmt.Fprintf(stdout, "%s: %s passed\n", plugins[i].ID, stage)
	}
	return errors.Join(failed...)
}

func commandOutput(ctx context.Context, executable string, args ...string) ([]byte, error) {
	output, err := exec.CommandContext(ctx, executable, args...).CombinedOutput()
	if err != nil {
		label := filepath.Base(executable)
		if len(args) > 0 {
			label += " " + args[0]
		}
		return nil, fmt.Errorf("%s: %w\n%s", label, err, output)
	}
	return output, nil
}

func signRepository(ctx context.Context, binary, key, name, out string, modules []string) error {
	args := []string{"build", "-key", key, "-name", name, "-out", out}
	_, err := commandOutput(ctx, binary, append(args, modules...)...)
	return err
}

func modulePaths(wasmDir string, plugins []plugin) []string {
	var paths []string
	for _, p := range plugins {
		paths = append(paths, filepath.Join(wasmDir, p.ID+".wasm"))
	}
	return paths
}

func validateManifest(root, wasmDir string, plugins []plugin, index Index) error {
	if len(index.Plugins) != len(plugins) {
		return fmt.Errorf("Shiki index contains %d plugins, expected %d", len(index.Plugins), len(plugins))
	}
	modules, err := os.OpenRoot(wasmDir)
	if err != nil {
		return err
	}
	defer modules.Close()
	byID := make(map[string]IndexPlugin, len(plugins))
	for _, manifest := range index.Plugins {
		byID[manifest.ID] = manifest
	}
	for _, p := range plugins {
		m, exists := byID[p.ID]
		if !exists {
			return fmt.Errorf("plugin directory %q has no matching runtime Manifest ID", p.ID)
		}
		hash, size, err := hashAsset(modules, p.ID+".wasm")
		if err != nil {
			return err
		}
		if hash != m.SHA256 || size != m.Size {
			return fmt.Errorf("%s: signed module differs from its build", p.ID)
		}
		if err := validateIcon(root, m); err != nil {
			return fmt.Errorf("%s: %w", p.ID, err)
		}
	}
	return nil
}

func validateIcon(root string, manifest IndexPlugin) error {
	dir, err := os.OpenRoot(filepath.Join(root, "plugins", manifest.ID))
	if err != nil {
		return err
	}
	defer dir.Close()
	hash, _, err := hashAsset(dir, "icon.png")
	if errors.Is(err, os.ErrNotExist) && manifest.Icon == nil {
		return nil
	}
	if err != nil {
		return fmt.Errorf("icon.png: %w", err)
	}
	if manifest.Icon == nil || !strings.HasSuffix(manifest.Icon.URL, ".png") || hash != manifest.Icon.SHA256 {
		return errors.New("icon.png differs from the PNG embedded in the Manifest")
	}
	return nil
}

type checkedArtifacts struct {
	binary             string
	modules            []string
	index              Index
	temporaryPublicKey string
}

func checkArtifacts(ctx context.Context, root string, env *Environment, work, wasm, signed string, plugins []plugin, jobs int, runFixtures bool, stdout io.Writer) (checkedArtifacts, error) {
	if err := buildPlugins(ctx, root, env, wasm, plugins, jobs, runFixtures, stdout); err != nil {
		return checkedArtifacts{}, err
	}
	bin, err := env.BuildRepo(ctx, work)
	if err != nil {
		return checkedArtifacts{}, err
	}
	key := filepath.Join(work, "temporary.key")
	pub, err := commandOutput(ctx, bin, "keygen", key)
	if err != nil {
		return checkedArtifacts{}, err
	}
	defer os.Remove(key)
	modules := modulePaths(wasm, plugins)
	if err := signRepository(ctx, bin, key, defaultRepositoryName, signed, modules); err != nil {
		return checkedArtifacts{}, err
	}
	index, err := VerifyRepository(signed, string(pub))
	if err != nil {
		return checkedArtifacts{}, fmt.Errorf("temporary signed repository: %w", err)
	}
	if err := validateManifest(root, wasm, plugins, index); err != nil {
		return checkedArtifacts{}, err
	}
	fmt.Fprintf(stdout, "Verified Shiki Manifests, Ed25519 signature and artifact integrity for %d plugin(s)\n", len(plugins))
	if runFixtures {
		ids := make([]string, 0, len(plugins))
		for _, p := range plugins {
			ids = append(ids, p.ID)
		}
		if err := env.Smoke(ctx, wasm, ids); err != nil {
			return checkedArtifacts{}, err
		}
		fmt.Fprintf(stdout, "WASM runtime fixture smoke tests passed for %d plugin(s)\n", len(plugins))
	}
	return checkedArtifacts{binary: bin, modules: modules, index: index, temporaryPublicKey: string(pub)}, nil
}
