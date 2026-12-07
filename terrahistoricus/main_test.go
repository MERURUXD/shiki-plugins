package main

import (
	"embed"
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
	const manga = "/api/comic/fictional-1"
	const chapter = manga + "/episode/new"
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		names := map[string]string{
			"/api/comic?topicKey=terra-historicus":        "list",
			"/api/comic?topicKey=talos-ii-historicus":     "list",
			"/api/recentUpdate?topicKey=terra-historicus": "latest",
			manga: "details", chapter: "episode",
			chapter + "/page?pageNum=1": "page1", chapter + "/page?pageNum=2": "page2",
		}
		n, ok := names[r.URL.RequestURI()]
		if !ok {
			t.Errorf("unexpected operation %s", r.URL.RequestURI())
			http.NotFound(w, r)
			return
		}
		b, err := fixtures.ReadFile("testdata/" + n + ".json")
		if err != nil {
			t.Error(err)
			return
		}
		w.Write(b)
	}))
	defer h.Close()
	s := source{}
	env := sdktest.Env(t, s, sdktest.To(h.URL), nil)
	for _, page := range []int{1, 2} {
		p, err := s.Popular(env, page)
		if err != nil || p.HasNext != (page == 1) || len(p.Manga) != 1 || p.Manga[0].URL != manga || p.Manga[0].ThumbnailURL == "" {
			t.Fatalf("popular %d: %+v, %v", page, p, err)
		}
	}
	if p, err := s.Popular(env, 3); err != nil || p.HasNext || len(p.Manga) != 0 {
		t.Fatalf("end of catalogue: %+v %v", p, err)
	}
	if p, err := s.Latest(env, 1); err != nil || !p.HasNext || len(p.Manga) != 1 || p.Manga[0].URL != manga {
		t.Fatalf("latest: %+v %v", p, err)
	}
	if p, err := s.Search(env, sdk.SearchQuery{Page: 1, Query: "泰拉"}); err != nil || len(p.Manga) != 1 {
		t.Fatalf("search: %+v %v", p, err)
	}
	if p, err := s.Search(env, sdk.SearchQuery{Page: 1, Query: "没有匹配"}); err != nil || len(p.Manga) != 0 || !p.HasNext {
		t.Fatalf("empty first topic: %+v %v", p, err)
	}
	m, err := s.Details(env, manga)
	if err != nil || m.URL != manga || m.Title != "虚构泰拉" || m.Description != "虚构简介" {
		t.Fatalf("details: %+v %v", m, err)
	}
	ch, err := s.Chapters(env, m.URL)
	if err != nil || len(ch) != 2 || ch[0].URL != chapter || ch[0].Name != "第2话 下卷" || ch[0].UploadedAt.Unix() != 1760000000 {
		t.Fatalf("chapters: %+v %v", ch, err)
	}
	p, err := s.Pages(env, ch[0].URL)
	want := []sdk.Page{{URL: "https://res01.hycdn.cn/fictitious/comic/fixture/page1.jpg"}, {URL: "https://res01.hycdn.cn/fictitious/comic/fixture/page2.jpg"}}
	if err != nil || !reflect.DeepEqual(p, want) {
		t.Fatalf("pages: %+v %v", p, err)
	}
	if _, err := s.Details(env, "/api/comic/../escape"); err == nil {
		t.Fatal("accepted malformed manga path")
	}
	if _, err := s.Pages(env, chapter+"/page"); err == nil {
		t.Fatal("accepted malformed chapter path")
	}
}

func TestFailureIsNotEmptySuccess(t *testing.T) {
	for _, tt := range []struct {
		name     string
		response string
		page     bool
	}{
		{"chapter list missing", `{"code":0,"data":{"cid":"id","title":"some title"}}`, false},
		{"provider rejected", `{"code":403,"data":null}`, true},
		{"no readable image", `{"code":0,"data":{"pageInfos":[]}}`, true},
		{"unknown CDN", `{"code":0,"data":{"url":"https://unapproved.invalid/not-fetched.jpg"}}`, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tt.name == "unknown CDN" && r.URL.Query().Get("pageNum") == "" {
					fmt.Fprint(w, `{"code":0,"data":{"pageInfos":[{}]}}`)
					return
				}
				fmt.Fprint(w, tt.response)
			}))
			defer h.Close()
			s := source{}
			env := sdktest.Env(t, s, sdktest.To(h.URL), nil)
			var err error
			if tt.page {
				_, err = s.Pages(env, "/api/comic/id/episode/episode")
			} else {
				_, err = s.Chapters(env, "/api/comic/id")
			}
			if err == nil {
				t.Fatal("expected error, not success")
			}
		})
	}
}
