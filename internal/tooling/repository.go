package tooling

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Index is the projection of shiki-repo output used for offline verification.
type Index struct {
	Format  int           `json:"format"`
	Name    string        `json:"name"`
	Plugins []IndexPlugin `json:"plugins"`
}

type IndexPlugin struct {
	ID      string        `json:"id"`
	Version string        `json:"version"`
	ABI     int           `json:"abi"`
	SHA256  string        `json:"sha256"`
	Size    int64         `json:"size"`
	URL     string        `json:"url"`
	Sources []IndexSource `json:"sources"`
	Icon    *IndexFile    `json:"icon,omitempty"`
}

type IndexFile struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
}

type IndexSource struct {
	Key           string `json:"key"`
	Name          string `json:"name"`
	Lang          string `json:"lang"`
	NSFW          bool   `json:"nsfw,omitempty"`
	ContentRating string `json:"contentRating,omitempty"`
}

const (
	repositoryID      = `[a-z0-9]+(?:[._-][a-z0-9]+)*`
	repositoryNumber  = `(?:0|[1-9][0-9]*)`
	repositoryVersion = repositoryNumber + `\.` + repositoryNumber + `\.` + repositoryNumber
)

var (
	repositoryIDPattern      = regexp.MustCompile(`^` + repositoryID + `$`)
	repositoryVersionPattern = regexp.MustCompile(`^` + repositoryVersion + `$`)
	historyAssetPattern      = regexp.MustCompile(`^` + repositoryID + `-` + repositoryVersion + `\.(?:wasm|png|jpg|webp)$`)
)

// publicKeyFile is where a distribution publishes its key, so that Shiki can
// add it by its index URL alone. It proves nothing to a verifier, who brings
// the key from elsewhere.
const publicKeyFile = "repo.pub"

// publishPublicKey writes the trusted key into a distribution, in the form
// Shiki reads whether or not the file given had the prefix.
func publishPublicKey(dir, publicKey string) error {
	key := "ed25519:" + strings.TrimPrefix(strings.TrimSpace(publicKey), "ed25519:")
	return os.WriteFile(filepath.Join(dir, publicKeyFile), []byte(key+"\n"), 0o644)
}

// verifyPublishedKey checks that a distribution publishes the trusted key.
func verifyPublishedKey(dir, publicKey string) error {
	published, err := os.ReadFile(filepath.Join(dir, publicKeyFile))
	if err != nil {
		return fmt.Errorf("published public key: %w", err)
	}
	trim := func(s string) string { return strings.TrimPrefix(strings.TrimSpace(s), "ed25519:") }
	if trim(string(published)) != trim(publicKey) {
		return fmt.Errorf("%s differs from the trusted public key", publicKeyFile)
	}
	return nil
}

// VerifyRepository verifies a local shiki-repo output against an independently
// trusted key, then checks every module and icon referenced by the index.
func VerifyRepository(dir, publicKey string) (Index, error) {
	key, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(strings.TrimSpace(publicKey), "ed25519:"))
	if err != nil || len(key) != ed25519.PublicKeySize {
		return Index{}, errors.New("public key must be ed25519:<base64 of 32 bytes>")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return Index{}, err
	}
	defer root.Close()
	data, err := readAsset(root, "index.json")
	if err != nil {
		return Index{}, err
	}
	signature, err := readAsset(root, "index.json.sig")
	if err != nil {
		return Index{}, err
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(signature)))
	if err != nil || !ed25519.Verify(ed25519.PublicKey(key), data, sig) {
		return Index{}, errors.New("repository index signature does not verify against the trusted key")
	}
	var index Index
	if err := json.Unmarshal(data, &index); err != nil {
		return Index{}, fmt.Errorf("repository index: %w", err)
	}
	if index.Format != 1 || len(index.Plugins) == 0 {
		return Index{}, fmt.Errorf("expected a nonempty format-1 repository index, got format %d with %d plugins", index.Format, len(index.Plugins))
	}
	ids := make(map[string]bool, len(index.Plugins))
	for _, plugin := range index.Plugins {
		if !validRepositoryID(plugin.ID) || ids[plugin.ID] {
			return Index{}, fmt.Errorf("invalid or duplicate plugin ID %q", plugin.ID)
		}
		ids[plugin.ID] = true
		if err := verifyIndexPlugin(root, plugin); err != nil {
			return Index{}, fmt.Errorf("plugin %s: %w", plugin.ID, err)
		}
	}
	return index, nil
}

func verifyIndexPlugin(root *os.Root, plugin IndexPlugin) error {
	if !repositoryVersionPattern.MatchString(plugin.Version) || plugin.ABI <= 0 || plugin.Size <= 0 || len(plugin.Sources) == 0 {
		return errors.New("invalid version, ABI, module size or source list")
	}
	keys := make(map[string]bool, len(plugin.Sources))
	for _, source := range plugin.Sources {
		if !validRepositoryID(source.Key) || keys[source.Key] || strings.TrimSpace(source.Name) == "" {
			return fmt.Errorf("invalid or duplicate source %q", source.Key)
		}
		keys[source.Key] = true
	}
	stem := plugin.ID + "-" + plugin.Version
	if plugin.URL != stem+".wasm" {
		return fmt.Errorf("unexpected module path %q", plugin.URL)
	}
	digest, size, err := hashAsset(root, plugin.URL)
	if err != nil {
		return err
	}
	if digest != plugin.SHA256 || size != plugin.Size {
		return fmt.Errorf("%s does not match signed SHA-256 or size", plugin.URL)
	}
	if plugin.Icon == nil {
		return nil
	}
	switch plugin.Icon.URL {
	case stem + ".png", stem + ".jpg", stem + ".webp":
	default:
		return fmt.Errorf("unexpected icon path %q", plugin.Icon.URL)
	}
	digest, _, err = hashAsset(root, plugin.Icon.URL)
	if err != nil {
		return err
	}
	if digest != plugin.Icon.SHA256 {
		return fmt.Errorf("%s does not match signed SHA-256", plugin.Icon.URL)
	}
	return nil
}

func validRepositoryID(id string) bool {
	return len(id) <= 64 && repositoryIDPattern.MatchString(id)
}

func openRegularAsset(root *os.Root, name string) (*os.File, error) {
	before, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: expected a regular file", name)
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	after, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, err
	}
	if !after.Mode().IsRegular() || !os.SameFile(before, after) {
		file.Close()
		return nil, fmt.Errorf("%s: file changed while opening", name)
	}
	return file, nil
}

func readAsset(root *os.Root, name string) ([]byte, error) {
	file, err := openRegularAsset(root, name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(file)
}

func hashAsset(root *os.Root, name string) (string, int64, error) {
	file, err := openRegularAsset(root, name)
	if err != nil {
		return "", 0, err
	}
	defer file.Close()
	hash := sha256.New()
	size, err := io.Copy(hash, file)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(hash.Sum(nil)), size, nil
}

// CheckHistory checks a verified candidate against a complete, trusted
// publication snapshot. The pinned key authenticates the baseline index; the
// caller supplies the full historical snapshot from a trusted source.
func CheckHistory(previousDir string, current Index, publicKey string) error {
	_, err := verifiedHistory(previousDir, current, publicKey)
	return err
}

func verifiedHistory(previousDir string, current Index, publicKey string) (Index, error) {
	previous, err := VerifyRepository(previousDir, publicKey)
	if err != nil {
		return Index{}, fmt.Errorf("verify release baseline: %w", err)
	}
	root, err := os.OpenRoot(previousDir)
	if err != nil {
		return Index{}, err
	}
	defer root.Close()
	for _, plugin := range current.Plugins {
		assets := []IndexFile{{URL: plugin.URL, SHA256: plugin.SHA256}}
		if plugin.Icon != nil {
			assets = append(assets, *plugin.Icon)
		}
		for _, asset := range assets {
			digest, _, err := hashAsset(root, asset.URL)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return Index{}, fmt.Errorf("read historical asset %s: %w", asset.URL, err)
			}
			if digest != asset.SHA256 {
				return Index{}, versionConflict(asset.URL, digest, asset.SHA256)
			}
		}
	}
	return previous, nil
}

func versionConflict(name, historical, candidate string) error {
	return fmt.Errorf("%s already exists with different content (historical SHA-256 %s, candidate SHA-256 %s); publish a new plugin version", name, historical, candidate)
}

// CarryHistory copies versioned modules and icons into a private release stage,
// leaving its newly signed index, signature, and matching assets in place.
func CarryHistory(previousDir, stagedDir string) error {
	previous, err := os.OpenRoot(previousDir)
	if err != nil {
		return err
	}
	defer previous.Close()
	stage, err := os.OpenRoot(stagedDir)
	if err != nil {
		return err
	}
	defer stage.Close()
	entries, err := fs.ReadDir(previous.FS(), ".")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if !historyAssetPattern.MatchString(name) {
			continue
		}
		if err := carryAsset(previous, stage, name); err != nil {
			return fmt.Errorf("copy historical %s: %w", name, err)
		}
	}
	return nil
}

func carryAsset(previous, stage *os.Root, name string) error {
	source, err := openRegularAsset(previous, name)
	if err != nil {
		return err
	}
	defer source.Close()
	dest, err := stage.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		historical, _, err := hashAsset(previous, name)
		if err != nil {
			return err
		}
		candidate, _, err := hashAsset(stage, name)
		if err != nil {
			return err
		}
		if historical != candidate {
			return versionConflict(name, historical, candidate)
		}
		return nil
	}
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(dest, source)
	if err := errors.Join(copyErr, dest.Close()); err != nil {
		return errors.Join(err, stage.Remove(name))
	}
	return nil
}
