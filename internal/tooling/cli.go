package tooling

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
)

const usage = `Usage: pluginctl COMMAND [flags] [plugin ...]

  list       List discovered plugins and lifecycle states
  check      Run native and WASM fixtures and verify a temporary signed index
  build      Export verified WASM reactors to a new directory
  docs       Refresh both README plugin tables from the runtime Manifests
  icons      Check the generated artwork (--write to regenerate)
  prepare    Export a verified candidate for a separate signing step
  package    Sign release-eligible plugins against a trusted release baseline
  verify     Verify a signed repository's index, modules, and icons

Use pluginctl COMMAND -h for command flags. Flags precede plugin IDs.
`

func Run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return errors.New("command required")
	}
	command := args[0]
	switch command {
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return nil
	case "list", "check", "build", "docs", "icons", "prepare", "package", "verify":
	default:
		return fmt.Errorf("unknown command %q (see pluginctl -h)", command)
	}

	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(stderr)
	var repoPath, shiki, output, key, keyEnv, trustedKey, trustedKeyEnv, baseline, name, candidate, candidateKey string
	var jobs int
	var write bool
	if command != "verify" {
		flags.StringVar(&repoPath, "root", "", "plugin repository (default: discover from working directory)")
	}
	switch command {
	case "check", "build", "docs":
		flags.StringVar(&shiki, "shiki", "", "local Shiki checkout instead of the pinned SDK and runtime")
	}
	switch command {
	case "check", "build", "docs", "prepare", "package":
		flags.IntVar(&jobs, "jobs", min(runtime.GOMAXPROCS(0), 4), "maximum parallel plugin builds")
	}
	switch command {
	case "build":
		flags.StringVar(&output, "out", "", "new WASM output directory (default: build/wasm in repository)")
	case "icons":
		flags.BoolVar(&write, "write", false, "regenerate the original artwork")
	case "prepare":
		flags.StringVar(&output, "out", "", "new directory for the verified candidate (required)")
	case "package":
		flags.StringVar(&output, "out", "", "new release output directory (default: dist in repository)")
		flags.StringVar(&key, "key", "", "shiki-repo private key file")
		flags.StringVar(&keyEnv, "key-env", "", "read the private key from this environment variable")
		flags.StringVar(&baseline, "baseline", "", "complete, trusted directory of prior signed releases (required)")
		flags.StringVar(&name, "name", "Shiki 中文源", "repository name")
		flags.StringVar(&candidate, "candidate", "", "trusted output from pluginctl prepare")
		flags.StringVar(&candidateKey, "candidate-key", "", "trusted verification key from that prepare run")
	case "verify":
		flags.StringVar(&output, "dir", "dist", "signed repository directory")
	}
	if command == "package" || command == "verify" {
		flags.StringVar(&trustedKey, "public-key", "", "trusted repository public key file")
		flags.StringVar(&trustedKeyEnv, "public-key-env", "", "read the trusted public key from this environment variable")
	}
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() > 0 && command != "list" && command != "check" && command != "build" {
		return fmt.Errorf("%s does not accept positional arguments", command)
	}

	var publicKey string
	if command == "verify" || command == "package" {
		var err error
		publicKey, err = readPublicKey(trustedKey, trustedKeyEnv)
		if err != nil {
			return err
		}
	}
	if command == "verify" {
		index, err := VerifyRepository(output, publicKey)
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "Verified Ed25519 signature and artifact integrity for %d plugin(s)\n", len(index.Plugins))
		return nil
	}

	if repoPath == "" {
		repoPath = "."
	}
	absolute, err := filepath.Abs(repoPath)
	if err != nil {
		return err
	}
	root, err := findRoot(absolute)
	if err != nil {
		return err
	}
	plugins, err := loadCatalog(root)
	if err != nil {
		return err
	}
	selected, err := selectPlugins(plugins, flags.Args(), command == "package")
	if err != nil {
		return err
	}
	switch command {
	case "list":
		for _, p := range selected {
			fmt.Fprintf(stdout, "%s\t%s\n", p.ID, p.Status)
		}
		return nil
	case "icons":
		return updateIcons(root, write)
	}

	if jobs < 1 {
		return errors.New("--jobs must be positive")
	}
	if command == "prepare" && output == "" {
		return errors.New("prepare requires --out")
	}
	if (candidate == "") != (candidateKey == "") {
		return errors.New("--candidate and --candidate-key must be used together")
	}
	if keyEnv != "" && candidate == "" {
		return errors.New("--key-env requires a prepared candidate")
	}
	var releaseKey []byte
	if command == "package" {
		if baseline == "" {
			return errors.New("--baseline is required")
		}
		if _, err := VerifyRepository(baseline, publicKey); err != nil {
			return fmt.Errorf("verify release baseline: %w", err)
		}
		releaseKey, err = privateKey(key, keyEnv)
		if err != nil {
			return err
		}
		defer clear(releaseKey)
		if output == "" {
			output = filepath.Join(root, "dist")
		}
	}
	if command == "build" && output == "" {
		output = filepath.Join(root, "build", "wasm")
	}
	var stage *outputStage
	if output != "" {
		stage, err = newOutputStage(output)
		if err != nil {
			return err
		}
		defer stage.close()
	}
	work, err := os.MkdirTemp("", "pluginctl-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	wasmDir := filepath.Join(work, "wasm")
	if command == "build" {
		wasmDir = stage.dir
	} else if candidate == "" {
		if err := os.Mkdir(wasmDir, 0o755); err != nil {
			return err
		}
	}

	env, err := NewEnvironment(ctx, root, shiki)
	if err != nil {
		return err
	}
	defer env.Close()

	archive := ""
	if command == "prepare" || command == "package" {
		archive = "repository"
	}
	signed := filepath.Join(work, "temporary-index")
	if command == "prepare" {
		signed = filepath.Join(stage.dir, archive)
	}
	var checked checkedArtifacts
	var modules []string
	if candidate == "" {
		checked, err = checkArtifacts(ctx, root, env, work, wasmDir, signed, selected, jobs, command != "docs", stdout)
		modules = modulePaths(wasmDir, selected)
	} else {
		checked.index, modules, err = preparedModules(root, candidate, candidateKey, plugins, selected)
		if err == nil {
			checked.binary, err = env.BuildRepo(ctx, work)
		}
	}
	if err != nil {
		return err
	}
	if command == "docs" {
		return updateReadmes(root, plugins, checked.index, true)
	}
	if command == "check" && len(selected) == len(plugins) {
		return updateReadmes(root, plugins, checked.index, false)
	}
	if command == "prepare" {
		if err := updateReadmes(root, plugins, checked.index, false); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(signed, "verification.pub"), []byte(checked.publicKey), 0o644); err != nil {
			return err
		}
	}
	if command == "package" {
		if err := finishPackage(ctx, work, checked.binary, name, baseline, publicKey, releaseKey, filepath.Join(stage.dir, archive), modules, checked.index); err != nil {
			return err
		}
	}
	if stage != nil {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := stage.publish(archive); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "Verified output:", stage.output)
	}
	return nil
}

func readPublicKey(path, env string) (string, error) {
	switch {
	case path != "" && env == "":
		data, err := os.ReadFile(path)
		return string(data), err
	case path == "" && env != "":
		value := os.Getenv(env)
		if strings.TrimSpace(value) == "" {
			return "", fmt.Errorf("trusted public key environment variable %s is empty", env)
		}
		return value, nil
	default:
		return "", errors.New("provide exactly one of --public-key or --public-key-env")
	}
}

func privateKey(path, env string) ([]byte, error) {
	switch {
	case path != "" && env == "":
		return os.ReadFile(path)
	case path == "" && env != "":
		value, exists := os.LookupEnv(env)
		if !exists || strings.TrimSpace(value) == "" {
			return nil, fmt.Errorf("private key environment variable %s is empty", env)
		}
		// Keep the private key out of the environment of every subprocess.
		if err := os.Unsetenv(env); err != nil {
			return nil, err
		}
		return []byte(value), nil
	default:
		return nil, errors.New("provide exactly one of --key or --key-env")
	}
}

func preparedModules(root, dir, keyFile string, plugins, selected []plugin) (Index, []string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return Index{}, nil, err
	}
	key, err := readPublicKey(keyFile, "")
	if err != nil {
		return Index{}, nil, err
	}
	index, err := VerifyRepository(dir, key)
	if err != nil {
		return Index{}, nil, fmt.Errorf("verify prepared candidate: %w", err)
	}
	if len(index.Plugins) != len(plugins) {
		return Index{}, nil, errors.New("prepared candidate does not cover the full catalog")
	}
	byID := make(map[string]IndexPlugin, len(plugins))
	for _, entry := range index.Plugins {
		byID[entry.ID] = entry
	}
	for _, p := range plugins {
		if _, ok := byID[p.ID]; !ok {
			return Index{}, nil, fmt.Errorf("prepared candidate is missing %s", p.ID)
		}
	}
	release := Index{Format: index.Format}
	var modules []string
	for _, p := range selected {
		entry := byID[p.ID]
		if err := validateIcon(root, entry); err != nil {
			return Index{}, nil, fmt.Errorf("%s: %w", p.ID, err)
		}
		release.Plugins = append(release.Plugins, entry)
		modules = append(modules, filepath.Join(dir, entry.URL))
	}
	return release, modules, nil
}

func finishPackage(ctx context.Context, work, bin, name, baseline, publicKey string, private []byte, signed string, modules []string, candidate Index) error {
	if err := CheckHistory(baseline, candidate, publicKey); err != nil {
		return err
	}
	key := filepath.Join(work, "release.key")
	if err := os.WriteFile(key, private, 0o600); err != nil {
		return err
	}
	defer os.Remove(key)
	if err := signRepository(ctx, bin, key, name, signed, modules); err != nil {
		return err
	}
	index, err := VerifyRepository(signed, publicKey)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(index.Plugins, candidate.Plugins) {
		return errors.New("release assets differ from the verified candidate")
	}
	return CarryHistory(baseline, signed)
}

// A sibling staging directory lets publication use one rename on each OS.
type outputStage struct {
	output, lock, dir string
}

func newOutputStage(path string) (*outputStage, error) {
	output, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	parent := filepath.Dir(output)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return nil, err
	}
	lock := output + ".pluginctl-lock"
	if err := os.Mkdir(lock, 0o700); err != nil {
		return nil, fmt.Errorf("lock output %s: %w", output, err)
	}
	stage := &outputStage{output: output, lock: lock}
	if err := stage.requireNew(); err != nil {
		stage.close()
		return nil, err
	}
	stage.dir, err = os.MkdirTemp(parent, ".pluginctl-stage-")
	if err != nil {
		stage.close()
		return nil, err
	}
	return stage, nil
}

func (s *outputStage) requireNew() error {
	if _, err := os.Lstat(s.output); !errors.Is(err, os.ErrNotExist) {
		if err != nil {
			return err
		}
		return fmt.Errorf("output %s already exists; choose a new directory", s.output)
	}
	return nil
}

func (s *outputStage) publish(child string) error {
	if err := s.requireNew(); err != nil {
		return err
	}
	staged := filepath.Join(s.dir, child)
	if err := os.Chmod(staged, 0o755); err != nil {
		return err
	}
	return os.Rename(staged, s.output)
}

func (s *outputStage) close() {
	if s.dir != "" {
		os.RemoveAll(s.dir)
	}
	os.Remove(s.lock)
}
