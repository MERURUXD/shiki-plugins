package plugin_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MERURUXD/shiki/internal/model"
	"github.com/MERURUXD/shiki/internal/plugin"
)

type stageCase struct {
	ContentRating                                         string
	ID, Source, Query, MangaURL, ChapterURL, FirstPageURL string
	Routes                                                map[string]string // [METHOD ]host/path[?query] -> fixture file
	PopularPage, SearchPage                               int               // default 1
	PopularHasNext, SearchHasNext                         *bool
	SearchFilters, Preferences                            map[string]string // fictional fixture values only
	MihonIDs                                              *[]int64          // nil: unchecked; []: must claim none
	MihonImportAliases                                    []plugin.MihonImportAlias
	AllowMissingAuthor                                    bool
}

type stageRoute struct {
	method, hostPath, query string
	exactQuery              bool
}

// Old routes omit the method and query. An explicit trailing ? requires
// an empty query. Exact routes compare decoded values, not key order.
func parseStageRoute(s string) (stageRoute, error) {
	route := stageRoute{method: http.MethodGet}
	if method, endpoint, explicit := strings.Cut(s, " "); explicit {
		route.method, s = method, endpoint
	}
	if route.method == "" || strings.ContainsFunc(route.method, func(r rune) bool { return r < 'A' || r > 'Z' }) {
		return route, fmt.Errorf("bad fixture route method %q", route.method)
	}
	u, err := url.Parse("https://" + s)
	if err != nil || u.Hostname() == "" || u.Host != u.Hostname() || u.User != nil || !strings.HasPrefix(u.Path, "/") || u.Fragment != "" {
		return route, fmt.Errorf("invalid fixture endpoint %q, want host/path[?query]", s)
	}
	route.hostPath = strings.ToLower(u.Hostname()) + u.EscapedPath()
	route.exactQuery = u.ForceQuery || u.RawQuery != ""
	if route.exactQuery {
		values, err := url.ParseQuery(u.RawQuery)
		if err != nil {
			return route, fmt.Errorf("fixture endpoint query %q: %w", s, err)
		}
		route.query = values.Encode()
	}
	return route, nil
}

type stageTransport struct {
	files map[stageRoute][]byte
	t     *testing.T
}

func (f stageTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	key := stageRoute{method: r.Method, hostPath: strings.ToLower(r.URL.Hostname()) + r.URL.EscapedPath()}
	b, ok := f.files[key]
	if !ok {
		if values, err := url.ParseQuery(r.URL.RawQuery); err == nil {
			key.query, key.exactQuery = values.Encode(), true
			b, ok = f.files[key]
		}
	}
	if !ok {
		err := fmt.Errorf("unexpected fixture request: %s %s", r.Method, r.URL.Redacted())
		f.t.Error(err) // also fail if the plugin suppresses an optional request error.
		return nil, err
	}
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(b)), Request: r}, nil
}

func TestStagedPluginFixture(t *testing.T) {
	root, wasm := os.Getenv("SHIKI_SMOKE_PLUGIN_ROOT"), os.Getenv("SHIKI_SMOKE_WASM")
	data, err := os.ReadFile(os.Getenv("SHIKI_SMOKE_CASES"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []stageCase
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatal("no fixture cases")
	}
	fixtures, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer fixtures.Close()
	covered := make(map[string]map[string]bool)
	for _, c := range cases {
		if covered[c.ID] == nil {
			covered[c.ID] = make(map[string]bool)
		}
		covered[c.ID][c.Source] = true
	}
	aliases := make(map[int64]string)
	for _, c := range cases {
		t.Run(c.ID+"/"+c.Source, func(t *testing.T) {
			if !plugin.ValidID(c.ID) || !plugin.ValidID(c.Source) || c.Query == "" || c.MangaURL == "" || c.ChapterURL == "" || c.FirstPageURL == "" || len(c.Routes) == 0 {
				t.Fatal("invalid case")
			}
			if c.PopularPage < 0 || c.SearchPage < 0 {
				t.Fatal("page must be positive or omitted")
			}
			f := stageTransport{files: make(map[stageRoute][]byte, len(c.Routes)), t: t}
			queryMode := make(map[stageRoute]bool, len(c.Routes))
			for from, path := range c.Routes {
				route, err := parseStageRoute(from)
				if err != nil {
					t.Fatal(err)
				}
				base := stageRoute{method: route.method, hostPath: route.hostPath}
				if exact, ok := queryMode[base]; ok && exact != route.exactQuery {
					t.Fatalf("cannot mix exact and unchecked queries for %s %s", base.method, base.hostPath)
				}
				queryMode[base] = route.exactQuery
				if _, dup := f.files[route]; dup {
					t.Fatalf("duplicate fixture route after normalization: %s", from)
				}
				path, err = filepath.Localize(path)
				if err != nil {
					t.Fatal(err)
				}
				raw, err := fixtures.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				f.files[route] = raw
			}
			ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
			defer cancel()
			rt, err := plugin.NewRuntime(ctx, plugin.Config{Transport: f})
			if err != nil {
				t.Fatal(err)
			}
			defer rt.Close(context.Background())
			m, err := os.ReadFile(filepath.Join(wasm, c.ID+".wasm"))
			if err != nil {
				t.Fatal(err)
			}
			p, err := rt.Load(ctx, m)
			if err != nil {
				t.Fatal(err)
			}
			defer p.Close()
			manifest := p.Manifest()
			if manifest.ID != c.ID {
				t.Fatalf("manifest ID %q != %q", manifest.ID, c.ID)
			}
			sourceIndex := slices.IndexFunc(manifest.Sources, func(s plugin.SourceInfo) bool { return s.Key == c.Source })
			if sourceIndex < 0 {
				t.Fatalf("source %q not registered", c.Source)
			}
			src := manifest.Sources[sourceIndex]
			rating := model.NormalizeRating(src.ContentRating, src.NSFW)
			if rating != c.ContentRating || src.ContentRating != rating || src.NSFW != (rating != model.RatingSafe) {
				t.Fatalf("rating = %q, NSFW = %t, want %q with matching legacy flag", src.ContentRating, src.NSFW, c.ContentRating)
			}
			if c.MihonIDs != nil {
				got, want := slices.Clone(manifest.Sources[sourceIndex].MihonIDs), slices.Clone(*c.MihonIDs)
				slices.Sort(got)
				slices.Sort(want)
				if !slices.Equal(got, want) {
					t.Fatalf("Mihon aliases: got %v, want %v", got, want)
				}
			}
			if got := manifest.Sources[sourceIndex].MihonImportAliases; !slices.Equal(got, c.MihonImportAliases) {
				t.Fatalf("Mihon import-only aliases: got %+v, want %+v", got, c.MihonImportAliases)
			}
			for _, s := range manifest.Sources {
				if !covered[c.ID][s.Key] {
					t.Fatalf("source %q has no Runtime fixture", s.Key)
				}
				ids := slices.Clone(s.MihonIDs)
				for _, alias := range s.MihonImportAliases {
					ids = append(ids, alias.ID)
				}
				for _, id := range ids {
					name := c.ID + "/" + s.Key
					if prior, exists := aliases[id]; exists && prior != name {
						t.Fatalf("Mihon alias %d appears under both %s and %s", id, prior, name)
					}
					aliases[id] = name
				}
			}
			list, err := p.Popular(ctx, c.Source, c.Preferences, max(c.PopularPage, 1))
			if err != nil || !slices.ContainsFunc(list.Manga, func(m plugin.Manga) bool { return m.URL == c.MangaURL && m.Title != "" }) {
				t.Fatalf("popular: %+v, %v", list, err)
			}
			if c.PopularHasNext != nil && list.HasNext != *c.PopularHasNext {
				t.Fatalf("popular hasNext: got %v, want %v", list.HasNext, *c.PopularHasNext)
			}
			list, err = p.Search(ctx, c.Source, c.Preferences, plugin.SearchQuery{Query: c.Query, Page: max(c.SearchPage, 1), Filters: c.SearchFilters})
			if err != nil || !slices.ContainsFunc(list.Manga, func(m plugin.Manga) bool { return m.URL == c.MangaURL }) {
				t.Fatalf("search: %+v, %v", list, err)
			}
			if c.SearchHasNext != nil && list.HasNext != *c.SearchHasNext {
				t.Fatalf("search hasNext: got %v, want %v", list.HasNext, *c.SearchHasNext)
			}
			detail, err := p.Details(ctx, c.Source, c.Preferences, c.MangaURL)
			if err != nil || detail.URL != c.MangaURL || detail.Title == "" || (!c.AllowMissingAuthor && detail.Author == "") {
				t.Fatalf("details: %+v, %v", detail, err)
			}
			chapters, err := p.Chapters(ctx, c.Source, c.Preferences, detail.URL)
			if err != nil || len(chapters) == 0 || chapters[0].URL != c.ChapterURL {
				t.Fatalf("chapters: %+v, %v", chapters, err)
			}
			pages, err := p.Pages(ctx, c.Source, c.Preferences, chapters[0].URL)
			if err != nil || len(pages) == 0 || pages[0].URL != c.FirstPageURL {
				t.Fatalf("pages: %+v, %v", pages, err)
			}
			t.Logf("manifest, popular, search, details, chapters and page URLs passed with fixture-only transport")
		})
	}
}
