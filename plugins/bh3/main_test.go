package main

import (
	"embed"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/MERURUXD/shiki/sdk"
	"github.com/MERURUXD/shiki/sdk/sdktest"
)

//go:embed testdata/*
var fixtures embed.FS

func TestSourceFlow(t *testing.T) {
	const manga = "/book/1234"
	const chapter = manga + "/2"
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		names := map[string]string{"/book": "catalog.html", manga: "details.html", manga + "/get_chapter": "chapters.json", chapter: "episode.html"}
		n, ok := names[r.URL.Path]
		if !ok {
			t.Errorf("unexpected request %s", r.URL.RequestURI())
			http.NotFound(w, r)
			return
		}
		b, err := fixtures.ReadFile("testdata/" + n)
		if err != nil {
			t.Error(err)
			return
		}
		w.Write(b)
	}))
	defer h.Close()
	s := source{}
	env := sdktest.Env(t, s, sdktest.To(h.URL), nil)
	p, err := s.Popular(env, 1)
	if err != nil || p.HasNext || len(p.Manga) != 2 || p.Manga[0].URL != manga || p.Manga[0].Title != "虚构 & 作品" || p.Manga[0].ThumbnailURL == "" {
		t.Fatalf("catalogue: %+v %v", p, err)
	}
	if q, err := s.Popular(env, 2); err != nil || q.HasNext || len(q.Manga) != 0 {
		t.Fatalf("extra page: %+v %v", q, err)
	}
	if _, err := s.Latest(env, 1); !errors.Is(err, sdk.ErrUnsupported) || s.Info().HasLatest {
		t.Fatalf("latest: %v", err)
	}
	if q, err := s.Search(env, sdk.SearchQuery{Page: 1, Query: "虚构"}); err != nil || len(q.Manga) != 1 || q.Manga[0].URL != manga {
		t.Fatalf("search: %+v %v", q, err)
	}
	if q, err := s.Search(env, sdk.SearchQuery{Page: 1, Query: "没有结果"}); err != nil || len(q.Manga) != 0 {
		t.Fatalf("empty search: %+v %v", q, err)
	}
	d, err := s.Details(env, manga)
	if err != nil || d.Title != p.Manga[0].Title || d.ThumbnailURL != p.Manga[0].ThumbnailURL || d.Description != "样例 简介" {
		t.Fatalf("details: %+v %v", d, err)
	}
	ch, err := s.Chapters(env, d.URL)
	if err != nil || len(ch) != 2 || ch[0].URL != chapter || ch[0].Name != "虚构第二话" || ch[0].Number == nil ||
		*ch[0].Number != 2 || ch[0].UploadedAt.IsZero() {
		t.Fatalf("chapters: %+v %v", ch, err)
	}
	pg, err := s.Pages(env, ch[0].URL)
	want := []sdk.Page{{URL: "https://act-webstatic.mihoyo.com/new_static_v2/comic/fixture/page1.jpg"}, {URL: "https://act-webstatic.mihoyo.com/new_static_v2/comic/fixture/page2.jpg"}}
	if err != nil || !reflect.DeepEqual(pg, want) {
		t.Fatalf("pages: %+v %v", pg, err)
	}
	if _, err := s.Details(env, "/book/001"); err == nil {
		t.Fatal("accepted malformed manga ID")
	}
	if _, err := s.Pages(env, "/book/1234/2/extra"); err == nil {
		t.Fatal("accepted malformed chapter ID")
	}
}

func TestFailureDoesNotEraseChaptersOrReturnWrongImages(t *testing.T) {
	for _, tt := range []struct{ name, body string }{
		{"no image", `<html>not an episode</html>`},
		{"foreign image", `<img class="lazy comic_img" data-original="https://untrusted.invalid/new_static_v2/comic/f.jpg">`},
		{"bad chapters", `null`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, tt.body) }))
			defer h.Close()
			s := source{}
			env := sdktest.Env(t, s, sdktest.To(h.URL), nil)
			var err error
			if tt.name == "bad chapters" {
				_, err = s.Chapters(env, "/book/1234")
			} else {
				_, err = s.Pages(env, "/book/1234/2")
			}
			if err == nil {
				t.Fatal("expected failure")
			}
		})
	}
}
