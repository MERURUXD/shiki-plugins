package main

import (
	"embed"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MERURUXD/shiki/sdk"
	"github.com/MERURUXD/shiki/sdk/sdktest"
)

//go:embed testdata
var fixtures embed.FS

func fake(t *testing.T) *sdk.Env {
	t.Helper()
	mux := http.NewServeMux()
	for path, filename := range map[string]string{
		"/rank": "rank", "/search": "search", "/book/mh10": "book", "/chapter/10-33": "chapter", "/booklist": "catalog",
	} {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			if path == "/search" && r.URL.Query().Get("keyword") != "画册 + 日常" {
				t.Error("wrong search query")
			}
			if path == "/booklist" && r.URL.Query().Get("last") != "1" {
				t.Error("wrong latest sort")
			}
			b, err := fixtures.ReadFile("testdata/" + filename + ".html")
			if err != nil {
				t.Error(err)
				w.WriteHeader(500)
				return
			}
			_, _ = w.Write(b)
		})
	}
	mux.HandleFunc("GET /chapter/10-34", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/user/login", http.StatusFound) })
	mux.HandleFunc("GET /user/login", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<title>用户登录-我爱漫画</title>"))
	})
	mux.HandleFunc("GET /chapter/10-35", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<div class='readForm'><img src='https://unlisted.test/test.png'></div>"))
	})
	s := httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return sdktest.Env(t, source{}, sdktest.To(s.URL), nil)
}
func TestPublicReadingChain(t *testing.T) {
	s, env := source{}, fake(t)
	popular, err := s.Popular(env, 1)
	if err != nil || len(popular.Manga) != 1 || popular.Manga[0].URL != "/book/mh10" || popular.HasNext {
		t.Fatalf("popular: %+v, %v", popular, err)
	}
	results, err := s.Search(env, sdk.SearchQuery{Query: "画册 + 日常", Page: 1})
	if err != nil || len(results.Manga) != 1 || results.Manga[0].URL != popular.Manga[0].URL {
		t.Fatalf("search: %+v, %v", results, err)
	}
	latest, err := s.Latest(env, 1)
	if err != nil || len(latest.Manga) != 1 || !latest.HasNext {
		t.Fatalf("latest: %+v, %v", latest, err)
	}
	d, err := s.Details(env, popular.Manga[0].URL)
	if err != nil || d.Author != "测试作者" || d.Description != "虚构的简介" || len(d.Genres) != 2 || d.Status != sdk.StatusOngoing {
		t.Fatalf("details: %+v, %v", d, err)
	}
	ch, err := s.Chapters(env, d.URL)
	if err != nil || len(ch) != 2 || ch[0].URL != "/chapter/10-33" || !ch[0].UploadedAt.IsZero() {
		t.Fatalf("public chapters: %+v, %v", ch, err)
	}
	p, err := s.Pages(env, ch[0].URL)
	if err != nil || len(p) != 2 || p[0].URL != "https://tu.petatt.cn/shiki-test/page-1.jpg" {
		t.Fatalf("pages: %+v, %v", p, err)
	}
}
func TestPublicViewFailsClosed(t *testing.T) {
	s, env := source{}, fake(t)
	for _, id := range []string{"/chapter/10-34", "/chapter/10-35", "/chapter/../book/mh10", "https://elsewhere.test/chapter/10-3"} {
		if p, err := s.Pages(env, id); err == nil || len(p) != 0 {
			t.Errorf("%s yielded %+v, %v", id, p, err)
		}
	}
}
