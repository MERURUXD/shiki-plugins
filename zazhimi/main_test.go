package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/MERURUXD/shiki/sdk"
	"github.com/MERURUXD/shiki/sdk/sdktest"
)

func fixture(t *testing.T, n string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + n + ".json")
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func fake(t *testing.T) *sdk.Env {
	t.Helper()
	list, search, issue := fixture(t, "list"), fixture(t, "search"), fixture(t, "issue")
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/index.php", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("p") {
		case "1":
			w.Write(list)
		case "2":
			w.Write([]byte(`{"status":200,"new":[]}`))
		case "3":
			w.Write([]byte(`{"status":"200"}`))
		default:
			w.WriteHeader(400)
		}
	})
	mux.HandleFunc("GET /api/search.php", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("k") != "虚构" {
			w.WriteHeader(400)
			return
		}
		w.Write(search)
	})
	mux.HandleFunc("GET /api/lists.php", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("c") != "127" {
			w.WriteHeader(400)
			return
		}
		w.Write(search)
	})
	mux.HandleFunc("GET /api/show.php", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("a") {
		case "100", "777":
			w.Write(issue)
		case "900":
			w.WriteHeader(http.StatusForbidden)
		default:
			w.WriteHeader(400)
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return sdktest.Env(t, source{}, sdktest.To(srv.URL), nil)
}

func TestCatalogAndStopping(t *testing.T) {
	s, env := source{}, fake(t)
	for _, fn := range []func() (sdk.MangaPage, error){
		func() (sdk.MangaPage, error) { return s.Popular(env, 1) },
		func() (sdk.MangaPage, error) { return s.Search(env, sdk.SearchQuery{Query: "虚构", Page: 1}) },
		func() (sdk.MangaPage, error) {
			return s.Search(env, sdk.SearchQuery{Filters: map[string]string{"category": "127"}, Page: 1})
		},
	} {
		res, err := fn()
		if err != nil || len(res.Manga) != 1 || res.HasNext || res.Manga[0].URL != "/show.php?a=100" {
			t.Fatalf("catalog = %#v %v", res, err)
		}
	}
	if res, err := s.Popular(env, 2); err != nil || res.HasNext || len(res.Manga) != 0 {
		t.Fatalf("last page %#v %v", res, err)
	}
	if _, err := s.Popular(env, 3); err == nil {
		t.Fatal("missing schema accepted")
	}
	if _, err := s.Latest(env, 1); !errors.Is(err, sdk.ErrUnsupported) {
		t.Fatalf("latest: %v", err)
	}
}

func TestBackupIdentityAndPages(t *testing.T) {
	s, env := source{}, fake(t)
	if ids := s.Info().MihonIDs; len(ids) != 1 || ids[0] != 6466445276541048432 {
		t.Fatalf("ids %v", ids)
	}
	const old = "/show.php?a=100"
	m, err := s.Details(env, old)
	if err != nil || m.URL != old || m.Author != "虚构杂志" {
		t.Fatalf("details %#v %v", m, err)
	}
	c, err := s.Chapters(env, m.URL)
	if err != nil || len(c) != 1 || c[0].URL != old {
		t.Fatalf("chapter %#v %v", c, err)
	}
	p, err := s.Pages(env, old)
	if err != nil || len(p) != 2 || p[0].URL != "https://img2020.zazhimi.net/fictional/001.jpg" || p[1].URL != "https://img2020.zazhimi.net/fictional/002.jpg" {
		t.Fatalf("pages %#v %v", p, err)
	}
	if _, err := s.Pages(nil, "/show.php?a=100&x=5"); err == nil {
		t.Fatal("wrong identity accepted")
	}
	if _, err := s.Pages(env, "/show.php?a=777"); err == nil {
		t.Fatal("different issue accepted")
	}
	if _, err := s.Pages(env, "/show.php?a=900"); err == nil {
		t.Fatal("refusal accepted")
	}
}
