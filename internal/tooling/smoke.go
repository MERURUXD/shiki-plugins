package tooling

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const smokeFixturePath = "tests/fixtures/smoke.json"
const smokeTestPath = "tests/runtime/_wasm_smoke_test.go"
const smokeTestName = "TestStagedPluginFixture"

type smokeOverlay struct {
	Replace map[string]string
}

// Smoke runs the selected reactors through Shiki's actual internal runtime
// using an offline transport. The overlay never writes into Shiki's module.
func (e *Environment) Smoke(ctx context.Context, wasmDir string, selected []string) error {
	wasmDir, err := filepath.Abs(wasmDir)
	if err != nil {
		return err
	}
	cases, err := selectSmokeCases(e.Root, selected)
	if err != nil {
		return err
	}
	work, err := os.MkdirTemp(e.work, "smoke-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	caseFile := filepath.Join(work, "cases.json")
	if err := writeSmokeJSON(caseFile, cases); err != nil {
		return err
	}
	const testFilename = "zz_pluginctl_wasm_smoke_test.go"
	testFile := filepath.Join(e.Shiki, "internal", "plugin", testFilename)
	if _, err := os.Lstat(testFile); !os.IsNotExist(err) {
		if err == nil {
			return fmt.Errorf("Shiki checkout already contains %s", testFile)
		}
		return err
	}
	fixture := filepath.Join(e.Root, filepath.FromSlash(smokeTestPath))
	if _, err := os.Stat(fixture); err != nil {
		return err
	}
	overlay := filepath.Join(work, "overlay.json")
	if err := writeSmokeJSON(overlay, smokeOverlay{Replace: map[string]string{testFile: fixture}}); err != nil {
		return err
	}
	env := []string{
		"SHIKI_SMOKE_PLUGIN_ROOT=" + e.Root,
		"SHIKI_SMOKE_WASM=" + wasmDir,
		"SHIKI_SMOKE_CASES=" + caseFile,
	}
	timeout := time.Minute + time.Duration(len(cases))*75*time.Second
	out, err := e.runGo(ctx, e.Shiki, env, "test", "-mod=readonly", "-overlay", overlay, "-timeout", timeout.String(), "-v", "-count=1", "-run", "^"+smokeTestName+"$", "./internal/plugin")
	if err != nil {
		return fmt.Errorf("Shiki Runtime fixtures: %w", err)
	}
	if !bytes.Contains(out, []byte("\n--- PASS: "+smokeTestName+" (")) {
		return fmt.Errorf("Shiki Runtime fixture test did not run:\n%s", out)
	}
	return nil
}

func selectSmokeCases(root string, selected []string) ([]json.RawMessage, error) {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(smokeFixturePath)))
	if err != nil {
		return nil, err
	}
	var cases []json.RawMessage
	if err := json.Unmarshal(data, &cases); err != nil {
		return nil, fmt.Errorf("%s: %w", smokeFixturePath, err)
	}
	if len(selected) == 0 {
		return nil, fmt.Errorf("no plugins selected for Runtime fixtures")
	}
	found := make(map[string]bool, len(selected))
	for _, id := range selected {
		found[id] = false
	}
	var result []json.RawMessage
	for _, raw := range cases {
		var c struct{ ID string }
		if err := json.Unmarshal(raw, &c); err != nil {
			return nil, fmt.Errorf("%s: %w", smokeFixturePath, err)
		}
		if _, ok := found[c.ID]; ok {
			found[c.ID] = true
			result = append(result, raw)
		}
	}
	for _, id := range selected {
		if !found[id] {
			return nil, fmt.Errorf("%s has no Runtime fixture for %s", smokeFixturePath, id)
		}
	}
	return result, nil
}

func writeSmokeJSON(path string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}
