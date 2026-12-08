package tooling

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type shikiLock struct {
	Module   string
	Version  string
	Revision string
	Sum      string
	GoModSum string
}

type moduleConfig struct {
	Go      string
	Module  struct{ Path string }
	Require []struct{ Path, Version string }
	Replace []struct{ Old struct{ Path string } }
}

type Environment struct {
	Root      string
	Shiki     string
	Workspace string
	Toolchain string
	work      string
}

func NewEnvironment(ctx context.Context, root, shikiOverride string) (*Environment, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	var lock shikiLock
	raw, err := os.ReadFile(filepath.Join(root, "shiki.lock.json"))
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &lock); err != nil {
		return nil, fmt.Errorf("read Shiki lock: %w", err)
	}
	e := &Environment{Root: root, Workspace: "off"}
	project, err := e.moduleConfig(ctx, root)
	if err != nil {
		return nil, err
	}
	if err := lock.check(project); err != nil {
		return nil, err
	}
	e.Toolchain = "go" + project.Go
	e.work, err = os.MkdirTemp("", "shiki-pluginctl-")
	if err != nil {
		return nil, err
	}
	if shikiOverride == "" {
		err = e.resolvePinnedShiki(ctx, lock, project.Go)
	} else {
		err = e.useLocalShiki(ctx, lock.Module, shikiOverride)
	}
	if err != nil {
		e.Close()
		return nil, err
	}
	return e, nil
}

func (e *Environment) Close() {
	os.RemoveAll(e.work)
}

func (lock shikiLock) check(project moduleConfig) error {
	const module = "github.com/MERURUXD/shiki"
	_, revisionErr := hex.DecodeString(lock.Revision)
	if lock.Module != module || len(lock.Revision) != 40 || revisionErr != nil ||
		!strings.HasSuffix(lock.Version, "-"+lock.Revision[:12]) || lock.Sum == "" || lock.GoModSum == "" || project.Go == "" {
		return fmt.Errorf("invalid Shiki pin in shiki.lock.json or go.mod")
	}
	for _, replace := range project.Replace {
		if replace.Old.Path == module+"/sdk" {
			return fmt.Errorf("go.mod replaces the pinned Shiki SDK")
		}
	}
	for _, requirement := range project.Require {
		// The root module and SDK can have different tag histories.
		if requirement.Path == module+"/sdk" && strings.HasSuffix(requirement.Version, "-"+lock.Revision[:12]) {
			return nil
		}
	}
	return fmt.Errorf("go.mod must pin the Shiki SDK to revision %s to match the runtime", lock.Revision)
}

func (e *Environment) resolvePinnedShiki(ctx context.Context, lock shikiLock, goVersion string) error {
	// Download outside either module so Go does not update their go.sum files.
	module := lock.Module + "@" + lock.Version
	output, err := e.runGo(ctx, e.work, nil, "mod", "download", "-json", module)
	if err != nil {
		return fmt.Errorf("resolve pinned Shiki Runtime %s (private GitHub access and GOPRIVATE=%s required): %w", module, lock.Module, err)
	}
	var download struct {
		Path, Version, Dir, Sum, GoModSum string
		Origin                            struct{ Hash string }
	}
	if err := json.Unmarshal(output, &download); err != nil {
		return fmt.Errorf("decode Shiki Runtime download: %w", err)
	}
	if download.Path != lock.Module || download.Version != lock.Version || download.Dir == "" ||
		download.Sum != lock.Sum || download.GoModSum != lock.GoModSum ||
		(download.Origin.Hash != "" && download.Origin.Hash != lock.Revision) {
		return fmt.Errorf("downloaded Shiki Runtime does not match shiki.lock.json")
	}
	project, err := e.moduleConfig(ctx, download.Dir)
	if err != nil {
		return err
	}
	if project.Module.Path != lock.Module || project.Go != goVersion {
		return fmt.Errorf("pinned Shiki Runtime uses Go %s, plugin repository uses Go %s", project.Go, goVersion)
	}
	// Go forbids test overlays beneath GOMODCACHE. Run both the repository
	// tool and the overlay against an isolated copy of the verified module.
	e.Shiki = filepath.Join(e.work, "runtime")
	if err := os.CopyFS(e.Shiki, os.DirFS(download.Dir)); err != nil {
		return fmt.Errorf("stage pinned Shiki Runtime: %w", err)
	}
	return nil
}

func (e *Environment) useLocalShiki(ctx context.Context, module, path string) error {
	shiki, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	project, err := e.moduleConfig(ctx, shiki)
	if err != nil {
		return err
	}
	sdk := filepath.Join(shiki, "sdk")
	sdkModule, err := e.moduleConfig(ctx, sdk)
	if err != nil {
		return err
	}
	if project.Module.Path != module || sdkModule.Module.Path != module+"/sdk" {
		return fmt.Errorf("%s is not a Shiki checkout with an SDK module", shiki)
	}
	if _, err := e.runGo(ctx, e.work, nil, "work", "init", e.Root, sdk); err != nil {
		return err
	}
	e.Shiki = shiki
	e.Workspace = filepath.Join(e.work, "go.work")
	return nil
}

// BuildRepo builds Shiki's repository tool using the resolved runtime.
func (e *Environment) BuildRepo(ctx context.Context, dest string) (string, error) {
	dest, err := filepath.Abs(dest)
	if err != nil {
		return "", err
	}
	binary := filepath.Join(dest, "shiki-repo")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	if _, err := e.runGo(ctx, e.Shiki, nil, "build", "-mod=readonly", "-buildvcs=false", "-trimpath", "-o", binary, "./cmd/shiki-repo"); err != nil {
		return "", err
	}
	return binary, nil
}

func (e *Environment) moduleConfig(ctx context.Context, path string) (moduleConfig, error) {
	var config moduleConfig
	data, err := e.runGo(ctx, path, nil, "mod", "edit", "-json")
	if err != nil {
		return config, fmt.Errorf("inspect %s: %w", filepath.Join(path, "go.mod"), err)
	}
	err = json.Unmarshal(data, &config)
	return config, err
}

// Shiki commands run outside the workspace so they use the runtime's own go.sum.
func (e *Environment) runGo(ctx context.Context, dir string, env []string, args ...string) ([]byte, error) {
	cmd := goCommand(ctx, dir, "off", e.Toolchain, runtime.GOOS, runtime.GOARCH, args...)
	cmd.Env = append(cmd.Env, env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("go %s: %w\n%s%s", strings.Join(args, " "), err, stderr.Bytes(), stdout.Bytes())
	}
	return stdout.Bytes(), nil
}
