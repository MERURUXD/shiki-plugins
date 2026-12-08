package tooling

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	catalogBegin = "<!-- pluginctl:catalog:start -->"
	catalogEnd   = "<!-- pluginctl:catalog:end -->"
)

var readmes = []struct {
	name, heading string
	status        map[string]string
}{
	{
		name:    "README.md",
		heading: "| Source | Source key | Version | Language | Status |",
		status:  map[string]string{"release": "Release eligible", "experimental": "Experimental", "deprecated": "Deprecated", "paused": "Paused"},
	},
	{
		name:    "README.zh-CN.md",
		heading: "| 来源 | Source Key | 版本 | 语言 | 状态 |",
		status:  map[string]string{"release": "可正式打包", "experimental": "实验性", "deprecated": "已弃用", "paused": "暂停维护"},
	},
}

func catalogTable(heading string, statuses map[string]string, plugins []plugin, index Index) string {
	byID := make(map[string]IndexPlugin, len(index.Plugins))
	for _, m := range index.Plugins {
		byID[m.ID] = m
	}
	var table strings.Builder
	fmt.Fprintln(&table, heading)
	fmt.Fprintln(&table, "| --- | --- | --- | --- | --- |")
	for _, p := range plugins {
		m := byID[p.ID]
		for _, source := range m.Sources {
			name := strings.NewReplacer("|", "\\|", "[", "\\[", "]", "\\]", "\r", "", "\n", " ").Replace(source.Name)
			fmt.Fprintf(&table, "| [%s](plugins/%s/) | `%s` | %s | `%s` | %s |\n",
				name, p.ID, source.Key, m.Version, source.Lang, statuses[p.Status])
		}
	}
	return table.String()
}

func replaceTable(data []byte, table string) ([]byte, error) {
	normalized := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(normalized, "\n")
	begin, end := slices.Index(lines, catalogBegin), slices.Index(lines, catalogEnd)
	if begin < 0 || end <= begin || strings.Count(normalized, catalogBegin) != 1 || strings.Count(normalized, catalogEnd) != 1 {
		return nil, fmt.Errorf("expected one pair of pluginctl catalog markers")
	}
	head, tail := strings.Join(lines[:begin+1], "\n"), strings.Join(lines[end:], "\n")
	return []byte(head + "\n\n" + table + "\n" + tail), nil
}

func updateReadmes(root string, plugins []plugin, index Index, write bool) error {
	for _, readme := range readmes {
		path := filepath.Join(root, readme.name)
		before, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		after, err := replaceTable(before, catalogTable(readme.heading, readme.status, plugins, index))
		if err != nil {
			return fmt.Errorf("%s: %w", readme.name, err)
		}
		normalized := bytes.ReplaceAll(before, []byte("\r\n"), []byte("\n"))
		if bytes.Equal(normalized, after) {
			continue
		}
		if !write {
			return fmt.Errorf("%s plugin table is out of date; run go run ./cmd/pluginctl docs", readme.name)
		}
		if err := os.WriteFile(path, after, 0o644); err != nil {
			return err
		}
	}
	return nil
}
