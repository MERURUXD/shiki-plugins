package main

import (
	"github.com/MERURUXD/shiki/sdk"
	"github.com/MERURUXD/shiki/sdk/sdktest"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

const testManga = "/FANTASY/fictional/list?title_no=17"
const testChapter = "/FANTASY/fictional/episode-1/viewer?title_no=17&episode_no=9"

func testEnv(t *testing.T, missing bool) *sdk.Env {
	t.Helper()
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var f string
		switch r.URL.RequestURI() {
		case "/dailySchedule", "/search?keyword=%E7%94%BB%E5%86%8C":
			f = "catalog.html"
		case testManga:
			f = "detail.html"
		case testChapter:
			if missing {
				w.Write([]byte("<p>无公开图片</p>"))
				return
			}
			f = "chapter.html"
		default:
			t.Errorf("unexpected route: %v", r.URL)
			http.NotFound(w, r)
			return
		}
		b, err := os.ReadFile("testdata/" + f)
		if err != nil {
			t.Error(err)
			w.WriteHeader(500)
			return
		}
		w.Write(b)
	})
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	return sdktest.Env(t, source{}, sdktest.To(s.URL), nil)
}
func TestPublicMapping(t *testing.T) {
	s := source{}
	e := testEnv(t, false)
	m, err := s.Popular(e, 1)
	if err != nil || len(m.Manga) != 1 || m.Manga[0].URL != testManga || m.HasNext {
		t.Fatalf("popular: %+v %v", m, err)
	}
	find, err := s.Search(e, sdk.SearchQuery{Query: "画册", Page: 1})
	if err != nil || len(find.Manga) != 1 || find.Manga[0].URL != testManga {
		t.Fatalf("search: %+v %v", find, err)
	}
	d, err := s.Details(e, testManga)
	if err != nil || d.Author != "虚构作者" || d.Description != "虚构简介" {
		t.Fatalf("detail: %+v %v", d, err)
	}
	c, err := s.Chapters(e, testManga)
	if err != nil || len(c) != 1 || c[0].URL != testChapter {
		t.Fatalf("chapters: %+v %v", c, err)
	}
	p, err := s.Pages(e, testChapter)
	if err != nil || len(p) != 2 || p[0].URL != "https://cdn.dongmanmanhua.cn/fixture/a.png" {
		t.Fatalf("pages: %+v %v", p, err)
	}
}
func TestNoPagesIsAnError(t *testing.T) {
	p, err := (source{}).Pages(testEnv(t, true), testChapter)
	if err == nil || len(p) != 0 {
		t.Fatalf("unexpected successful result: %+v", p)
	}
}
