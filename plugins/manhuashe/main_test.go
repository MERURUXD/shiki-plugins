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
	b, err := os.ReadFile("testdata/" + n + ".html")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func fake(t *testing.T) *sdk.Env {
	t.Helper()
	list, detail, pages := fixture(t, "catalog"), fixture(t, "detail"), fixture(t, "pages")
	mux := http.NewServeMux()
	for _, path := range []string{"/category/order/hits/page/1", "/category/order/addtime/page/1", "/search/虚构/1"} {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, _ *http.Request) { w.Write(list) })
	}
	mux.HandleFunc("GET /category/order/hits/page/2", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(`<div class="comic-list"></div>`)) })
	mux.HandleFunc("GET /comic_100.html", func(w http.ResponseWriter, _ *http.Request) { w.Write(detail) })
	mux.HandleFunc("GET /comic_999.html", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`<div class="interstitial">No valid catalog</div>`))
	})
	mux.HandleFunc("GET /chapter_100_501.html", func(w http.ResponseWriter, _ *http.Request) { w.Write(pages) })
	mux.HandleFunc("GET /chapter_100_900.html", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) })
	mux.HandleFunc("GET /chapter_100_901.html", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`<div class="comic-content"><img src="https://manhua.5um.net/x"><img src="https://unexpected.test/file"></div>`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return sdktest.Env(t, source{}, sdktest.To(srv.URL), nil)
}

func TestListSearchAndLatest(t *testing.T) {
	s, env := source{}, fake(t)
	for _, f := range []func() (sdk.MangaPage, error){
		func() (sdk.MangaPage, error) { return s.Popular(env, 1) },
		func() (sdk.MangaPage, error) { return s.Latest(env, 1) },
		func() (sdk.MangaPage, error) { return s.Search(env, sdk.SearchQuery{Query: "虚构", Page: 1}) },
	} {
		p, e := f()
		if e != nil || len(p.Manga) != 1 || p.Manga[0].URL != "/comic_100.html" || p.Manga[0].Title != "虚构之书" || !p.HasNext {
			t.Fatalf("list: %#v %v", p, e)
		}
	}
	p, e := s.Popular(env, 2)
	if e != nil || len(p.Manga) != 0 || p.HasNext {
		t.Fatalf("last page: %#v %v", p, e)
	}
}

func TestBackupIdentityAndReading(t *testing.T) {
	s, env := source{}, fake(t)
	// Exact ID from the pinned released catalog, with domainless Kotlin backup paths.
	id := s.Info().MihonIDs
	if len(id) != 1 || id[0] != 6230622879116184108 {
		t.Fatalf("IDs %v", id)
	}
	m, e := s.Details(env, "/comic_100.html")
	if e != nil || m.URL != "/comic_100.html" || m.Title != "虚构之书" || m.Author != "作者甲" || m.Status != sdk.StatusOngoing || len(m.Genres) != 2 {
		t.Fatalf("details: %#v %v", m, e)
	}
	c, e := s.Chapters(env, m.URL)
	if e != nil || len(c) != 2 || c[0].URL != "/chapter_100_501.html" || c[1].URL != "/chapter_100_500.html" {
		t.Fatalf("chapters: %#v %v", c, e)
	}
	p, e := s.Pages(env, "/chapter_100_501.html")
	if e != nil || len(p) != 2 || p[0].URL != "https://manhua.5um.net/tests/page-1.webp" || p[1].URL != "https://manhua.5um.net/tests/page-2.webp" {
		t.Fatalf("pages: %#v %v", p, e)
	}
}
func TestRefusalOrBrokenMarkupDoesNotLookLikeSuccess(t *testing.T) {
	s, env := source{}, fake(t)
	if _, e := s.Details(nil, "https://www.311s.com/comic_100.html"); e == nil {
		t.Fatal("absolute manga id accepted")
	}
	if _, e := s.Chapters(env, "/comic_999.html"); e == nil {
		t.Fatal("missing list treated as empty valid list")
	}
	var status *sdk.StatusError
	if _, e := s.Pages(env, "/chapter_100_900.html"); !errors.As(e, &status) || status.Status != 403 {
		t.Fatalf("bad status %v", e)
	}
	if p, e := s.Pages(env, "/chapter_100_901.html"); e == nil || len(p) != 0 {
		t.Fatalf("unexpected host caused partial success %v %v", p, e)
	}
}

func TestMixedRating(t *testing.T) {
	info := (source{}).Info()
	if info.ContentRating != sdk.RatingMixed || !info.NSFW {
		t.Fatalf("rating = %q, NSFW = %t", info.ContentRating, info.NSFW)
	}
}
