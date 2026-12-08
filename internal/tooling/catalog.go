package tooling

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type plugin struct {
	ID     string
	Status string
}

func findRoot(start string) (string, error) {
	for dir := start; ; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "catalog.json")); err == nil {
			if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
				return dir, nil
			}
		}
		if filepath.Dir(dir) == dir {
			return "", fmt.Errorf("cannot find the plugin repository from %s", start)
		}
	}
}

func loadCatalog(root string) ([]plugin, error) {
	path := filepath.Join(root, "catalog.json")
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	d := json.NewDecoder(file)
	if start, err := d.Token(); err != nil || start != json.Delim('{') {
		return nil, fmt.Errorf("%s: expected an object of plugin IDs and lifecycle states", path)
	}

	entries := make(map[string]string)
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		id, ok := token.(string)
		if !ok || !validRepositoryID(id) {
			return nil, fmt.Errorf("%s: invalid plugin ID %q", path, token)
		}
		if _, exists := entries[id]; exists {
			return nil, fmt.Errorf("%s: duplicate plugin %q", path, id)
		}
		var status string
		if err := d.Decode(&status); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		switch status {
		case "release", "experimental", "deprecated", "paused":
			entries[id] = status
		default:
			return nil, fmt.Errorf("%s: unknown lifecycle %q for %s", path, status, id)
		}
	}
	if _, err := d.Token(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, fmt.Errorf("%s: trailing data", path)
	}

	dirs, err := os.ReadDir(filepath.Join(root, "plugins"))
	if err != nil {
		return nil, err
	}
	var plugins []plugin
	for _, dir := range dirs {
		id := dir.Name()
		if id == ".DS_Store" && dir.Type().IsRegular() {
			continue
		}
		if !dir.IsDir() {
			return nil, fmt.Errorf("plugins/%s: expected a plugin directory", id)
		}
		status, exists := entries[id]
		if !exists {
			return nil, fmt.Errorf("plugins/%s is missing from catalog.json", id)
		}
		for _, name := range []string{"main.go", "README.md"} {
			path := filepath.Join(root, "plugins", id, name)
			info, err := os.Lstat(path)
			if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
				return nil, fmt.Errorf("plugins/%s/%s must be a nonempty regular file", id, name)
			}
		}
		plugins = append(plugins, plugin{ID: id, Status: status})
		delete(entries, id)
	}
	if len(entries) > 0 {
		var missing []string
		for id := range entries {
			missing = append(missing, id)
		}
		slices.Sort(missing)
		return nil, fmt.Errorf("catalog entries missing plugin directories: %s", strings.Join(missing, ", "))
	}
	if len(plugins) == 0 {
		return nil, fmt.Errorf("no plugins found")
	}
	return plugins, nil
}

func selectPlugins(plugins []plugin, ids []string, releaseOnly bool) ([]plugin, error) {
	if len(ids) == 0 && !releaseOnly {
		return plugins, nil
	}
	if releaseOnly {
		var release []plugin
		for _, p := range plugins {
			if p.Status == "release" {
				release = append(release, p)
			}
		}
		if len(release) == 0 {
			return nil, fmt.Errorf("catalog has no plugins eligible for release")
		}
		return release, nil
	}
	byID := make(map[string]plugin)
	for _, p := range plugins {
		byID[p.ID] = p
	}
	selected := make([]plugin, 0, len(ids))
	for _, id := range ids {
		p, exists := byID[id]
		if !exists {
			return nil, fmt.Errorf("unknown or repeated plugin %q", id)
		}
		selected = append(selected, p)
		delete(byID, id)
	}
	return selected, nil
}
