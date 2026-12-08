package main

import (
	"embed"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/MERURUXD/shiki/sdk"
	"github.com/MERURUXD/shiki/sdk/sdktest"
)

//go:embed testdata/*
var samples embed.FS

const chapter = catalog + "ep_006/"

func testSite(t *testing.T, mutate func(string) string) *sdk.Env {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f := ""
		switch r.URL.Path {
		case catalog:
			f = "catalog.html"
		case chapter:
			f = "episode.html"
		default:
			t.Errorf("unexpected request: %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		b, err := samples.ReadFile("testdata/" + f)
		if err != nil {
			t.Error(err)
			http.Error(w, "fixture missing", http.StatusInternalServerError)
			return
		}
		body := string(b)
		if mutate != nil {
			body = mutate(body)
		}
		fmt.Fprint(w, body)
	}))
	t.Cleanup(srv.Close)
	return sdktest.Env(t, source{}, sdktest.To(srv.URL), nil)
}

func TestCatalogSearchAndLegacyIdentity(t *testing.T) {
	env := testSite(t, nil)
	s := source{}
	if !slices.Equal(s.Info().MihonIDs, []int64{3133590428988410706}) {
		t.Fatalf("released Chinese ID changed: %+v", s.Info())
	}
	p, err := s.Popular(env, 1)
	if err != nil || p.HasNext || len(p.Manga) != 1 {
		t.Fatalf("popular = %+v, %v", p, err)
	}
	m, err := s.Details(env, "/digimondreamers/cn/")
	if err != nil || m.URL != p.Manga[0].URL || m.Title != "虛構數碼冒險" ||
		m.Author != "原案甲, 漫畫乙" || m.Artist != "漫畫乙" ||
		m.ThumbnailURL != home+catalog+"img/cover.jpg" || m.Description != "虛構劇情。" {
		t.Fatalf("details = %+v, %v", m, err)
	}
	for _, tt := range []struct {
		q          string
		page, want int
	}{
		{"冒險", 1, 1}, {"未知", 1, 0}, {"", 2, 0},
	} {
		got, err := s.Search(env, sdk.SearchQuery{Page: tt.page, Query: tt.q})
		if err != nil || len(got.Manga) != tt.want || got.HasNext {
			t.Errorf("search(%+v) = %+v, %v", tt, got, err)
		}
	}
	if _, err := s.Latest(nil, 1); !errors.Is(err, sdk.ErrUnsupported) {
		t.Fatal(err)
	}
	if _, err := s.Details(nil, "/digimondreamers/en/"); err == nil {
		t.Fatal("English ID accepted by Chinese source")
	}
}

func TestChapterRoundTripAndPageOrdering(t *testing.T) {
	env := testSite(t, nil)
	s := source{}
	chapters, err := s.Chapters(env, catalog)
	if err != nil || len(chapters) != 2 || chapters[0].URL != chapter || chapters[1].URL != catalog+"ep_005/" {
		t.Fatalf("chapters = %+v, %v", chapters, err)
	}
	p, err := s.Pages(env, chapters[0].URL)
	if err != nil || len(p) != 2 {
		t.Fatalf("pages = %+v, %v", p, err)
	}
	for i := range p {
		want := fmt.Sprintf("%s/digimondreamers/images/cn/comic/ep_006/img_comic_%02d.jpg", home, i+1)
		if p[i].URL != want {
			t.Errorf("page %d = %s, want %s", i+1, p[i].URL, want)
		}
	}
	for _, bad := range []string{"https://external.example/ep_006/", catalog + "../ep_006/", catalog + "%2Fep_006/", catalog} {
		if _, err := s.Pages(nil, bad); err == nil {
			t.Errorf("invalid chapter accepted: %s", bad)
		}
	}
}

func TestChangedMarkupFailsClosed(t *testing.T) {
	s := source{}
	env := testSite(t, func(x string) string { return strings.ReplaceAll(x, "pg-episodesList", "missing") })
	if _, err := s.Chapters(env, catalog); err == nil {
		t.Fatal("changed catalog treated as successful empty chapters")
	}
	env = testSite(t, func(x string) string { return strings.ReplaceAll(x, "img_comic_02.jpg", "img_comic_05.jpg") })
	if _, err := s.Pages(env, chapter); err == nil {
		t.Fatal("missing pages treated as successful incomplete episode")
	}
	env = testSite(t, func(x string) string {
		return strings.ReplaceAll(x, "/digimondreamers/images/cn/comic/ep_006/img_comic_02.jpg", "https://external.example/img_comic_02.jpg")
	})
	if _, err := s.Pages(env, chapter); err == nil {
		t.Fatal("external page accepted")
	}
}
