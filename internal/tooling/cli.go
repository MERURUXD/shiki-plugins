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
)

const (
	defaultRepositoryName = "Shiki 中文源"
	releaseArchive        = "repository"
)

const usage = `Usage: pluginctl COMMAND [flags] [plugin ...]

  list       List discovered plugins and lifecycle states
  check      Run native and WASM fixtures and verify a temporary signed index
  build      Export verified WASM reactors to a new directory
  docs       Refresh both README plugin tables from the runtime Manifests
  icons      Check the generated artwork (--write to regenerate)
  preflight  Stage a temporary signed release if changed, or reproduce the baseline
  package    Build and sign release-eligible plugins for local distribution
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
	case "list", "check", "build", "docs", "icons", "preflight", "package", "verify":
	default:
		return fmt.Errorf("unknown command %q (see pluginctl -h)", command)
	}

	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(stderr)
	release := command == "package" || command == "preflight"
	var repoPath, shiki, output, key, trustedKey, baseline, name string
	var jobs int
	var write, firstRelease, reproduce bool
	if command != "verify" {
		flags.StringVar(&repoPath, "root", "", "plugin repository (default: discover from working directory)")
	}
	switch command {
	case "check", "build", "docs":
		flags.StringVar(&shiki, "shiki", "", "local Shiki checkout instead of the pinned SDK and runtime")
	}
	switch command {
	case "check", "build", "docs", "preflight", "package":
		flags.IntVar(&jobs, "jobs", min(runtime.GOMAXPROCS(0), 4), "maximum parallel plugin builds")
	}
	switch command {
	case "build":
		flags.StringVar(&output, "out", "", "new WASM output directory (default: build/wasm in repository)")
	case "icons":
		flags.BoolVar(&write, "write", false, "regenerate the original artwork")
	case "preflight":
		flags.StringVar(&output, "out", "", "new directory for current release assets (required)")
		flags.BoolVar(&reproduce, "reproduce", false, "stage only an unchanged release and fail if it differs")
	case "package":
		flags.StringVar(&output, "out", "", "new release output directory (default: dist in repository)")
		flags.StringVar(&key, "key", "", "shiki-repo private key file")
		flags.BoolVar(&firstRelease, "first-release", false, "initialize a repository with no previously distributed versions")
		flags.StringVar(&name, "name", defaultRepositoryName, "repository name")
	case "verify":
		flags.StringVar(&output, "dir", "dist", "signed repository directory")
	}
	if release {
		flags.StringVar(&baseline, "baseline", "", "distribution directory containing the complete release history")
	}
	if release || command == "verify" {
		flags.StringVar(&trustedKey, "public-key", "", "trusted repository public key file")
	}
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() > 0 && command != "list" && command != "check" && command != "build" {
		return fmt.Errorf("%s does not accept positional arguments", command)
	}

	if command == "preflight" {
		if baseline == "" {
			return errors.New("--baseline is required")
		}
		if output == "" {
			return errors.New("--out is required")
		}
	}
	if command == "package" {
		if firstRelease == (baseline != "") {
			return errors.New("provide exactly one of --baseline DIR or --first-release")
		}
		if key == "" {
			return errors.New("--key is required")
		}
		info, err := os.Stat(key)
		if err != nil {
			return fmt.Errorf("signing key: %w", err)
		}
		if !info.Mode().IsRegular() {
			return errors.New("signing key must be a regular file")
		}
	}
	var publicKey string
	if release || command == "verify" {
		var err error
		publicKey, err = readPublicKey(trustedKey)
		if err != nil {
			return err
		}
	}
	if command == "verify" {
		index, err := VerifyRepository(output, publicKey)
		if err != nil {
			return err
		}
		if err := verifyPublishedKey(output, publicKey); err != nil {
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
	selected, err := selectPlugins(plugins, flags.Args(), release)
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
	if command == "package" && output == "" {
		output = filepath.Join(root, "dist")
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
	} else if err := os.Mkdir(wasmDir, 0o755); err != nil {
		return err
	}

	env, err := NewEnvironment(ctx, root, shiki)
	if err != nil {
		return err
	}
	defer env.Close()

	// Stage the throwaway repository itself for preflight. The key and
	// unversioned builds stay in the private work directory.
	signed := filepath.Join(work, "temporary-index")
	if command == "preflight" {
		signed = filepath.Join(stage.dir, releaseArchive)
	}
	checked, err := checkArtifacts(ctx, root, env, work, wasmDir, signed, selected, jobs, command != "docs", stdout)
	if err != nil {
		return err
	}
	if command == "docs" {
		return updateReadmes(root, plugins, checked.index, true)
	}
	if command == "check" && len(selected) == len(plugins) {
		return updateReadmes(root, plugins, checked.index, false)
	}
	if command == "preflight" {
		return finishPreflight(ctx, checked, baseline, publicKey, stage, reproduce, stdout)
	}
	archive := ""
	if command == "package" {
		archive = releaseArchive
		out := filepath.Join(stage.dir, archive)
		if err := finishPackage(ctx, checked, key, name, baseline, publicKey, out); err != nil {
			return err
		}
	}
	if stage != nil {
		return stage.publishVerified(ctx, archive, stdout)
	}
	return nil
}

func readPublicKey(path string) (string, error) {
	if path == "" {
		return "", errors.New("--public-key is required")
	}
	data, err := os.ReadFile(path)
	return string(data), err
}

func finishPreflight(ctx context.Context, checked checkedArtifacts, baseline, publicKey string, stage *outputStage, reproduce bool, stdout io.Writer) error {
	previous, err := verifiedHistory(baseline, checked.index, publicKey)
	if err != nil {
		return err
	}
	if err := verifyPublishedKey(baseline, publicKey); err != nil {
		return err
	}
	unchanged := reflect.DeepEqual(previous, checked.index)
	if reproduce && !unchanged {
		return errors.New("release differs from the baseline, refusing to reproduce it")
	}
	if unchanged && !reproduce {
		fmt.Fprintln(stdout, "Release unchanged")
		return nil
	}
	if err := publishPublicKey(filepath.Join(stage.dir, releaseArchive), checked.temporaryPublicKey); err != nil {
		return err
	}
	return stage.publishVerified(ctx, releaseArchive, stdout)
}

func finishPackage(ctx context.Context, checked checkedArtifacts, key, name, baseline, publicKey, out string) error {
	if baseline != "" {
		if err := CheckHistory(baseline, checked.index, publicKey); err != nil {
			return err
		}
	}
	if err := signRepository(ctx, checked.binary, key, name, out, checked.modules); err != nil {
		return err
	}
	index, err := VerifyRepository(out, publicKey)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(index.Plugins, checked.index.Plugins) {
		return errors.New("release assets differ from the verified build")
	}
	if err := publishPublicKey(out, publicKey); err != nil {
		return err
	}
	if baseline != "" {
		return CarryHistory(baseline, out)
	}
	return nil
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

func (s *outputStage) publishVerified(ctx context.Context, child string, stdout io.Writer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := s.publish(child); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "Verified output:", s.output)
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
