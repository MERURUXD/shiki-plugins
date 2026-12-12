package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/MERURUXD/shiki/sdk"
	"github.com/MERURUXD/shiki/sdk/sdktest"
)

// fakeAPI answers like the CopyManga API with fictional data. Requests
// arrive with the host they were sent to as the first path segment.
type fakeAPI struct {
	t    *testing.T
	mu   sync.Mutex
	seen []string
}

func (f *fakeAPI) requests() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.seen...)
}

func results(w http.ResponseWriter, v string) {
	fmt.Fprintf(w, `{"code":200,"message":"请求成功","results":%s}`, v)
}

const listItem = `{"name":"虚构之书","path_word":"xugou","cover":"https://images.fiction.test/xugou.jpg","author":[{"name":"作者甲","path_word":"a"},{"name":"作者乙","path_word":"b"}],"theme":[{"name":"冒险","path_word":"maoxian"}],"status":0}`

func (f *fakeAPI) handler() http.Handler {
	mux := http.NewServeMux()
	api := "/api.copy3000.com/api/v3/"
	mux.HandleFunc("GET "+api+"comics", func(w http.ResponseWriter, r *http.Request) {
		results(w, `{"total":42,"limit":21,"offset":`+r.URL.Query().Get("offset")+`,"list":[`+listItem+`]}`)
	})
	for _, domain := range []string{"api.copy4000.com", "api.copy5000.com"} {
		mux.HandleFunc("GET /"+domain+"/api/v3/comics", func(w http.ResponseWriter, r *http.Request) {
			results(w, `{"total":1,"limit":21,"offset":0,"list":[`+listItem+`]}`)
		})
	}
	mux.HandleFunc("GET "+api+"update/newest", func(w http.ResponseWriter, r *http.Request) {
		results(w, `{"total":21,"limit":21,"offset":0,"list":[{"name":"x","comic":`+listItem+`}]}`)
	})
	mux.HandleFunc("GET "+api+"search/comic", func(w http.ResponseWriter, r *http.Request) {
		results(w, `{"total":0,"limit":21,"offset":0,"list":[]}`)
	})
	mux.HandleFunc("GET "+api+"comic2/{pw}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("pw") == "gone" {
			fmt.Fprint(w, `{"code":210,"message":"漫畫不存在","results":null}`)
			return
		}
		// Groups deliberately not in alphabetical order.
		results(w, `{"comic":{"name":"虚构之书","path_word":"xugou","cover":"https://images.fiction.test/xugou.jpg","brief":"一段简介","author":[{"name":"作者甲"}],"theme":[{"name":"冒险"}],"status":{"value":1,"display":"已完結"}},`+
			`"groups":{"default":{"path_word":"default","name":"默認"},"tankobon":{"path_word":"tankobon","name":"單行本"},"extra":{"path_word":"extra","name":"番外"}}}`)
	})
	mux.HandleFunc("GET "+api+"comic/xugou/group/{g}/chapters", func(w http.ResponseWriter, r *http.Request) {
		g, off := r.PathValue("g"), r.URL.Query().Get("offset")
		ch := func(uuid, name string, index int, date string) string {
			return fmt.Sprintf(`{"uuid":%q,"name":%q,"index":%d,"comic_path_word":"xugou","group_path_word":%q,"datetime_created":%q}`, uuid, name, index, g, date)
		}
		switch {
		case g == "default" && off == "0":
			results(w, `{"total":501,"limit":500,"offset":0,"list":[`+ch("u1", "第1话", 0, "2024-03-01")+`,`+ch("u2", "第2话", 1, "2024-03-08")+`]}`)
		case g == "default" && off == "500":
			results(w, `{"total":501,"limit":500,"offset":500,"list":[`+ch("u3", "第3话", 2, "not a date")+`]}`)
		case g == "tankobon":
			results(w, `{"total":1,"limit":500,"offset":0,"list":[`+ch("t1", "第01卷", 0, "2023-12-31")+`]}`)
		default:
			results(w, `{"total":0,"limit":500,"offset":0,"list":[]}`)
		}
	})
	mux.HandleFunc("GET "+api+"comic/xugou/chapter2/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		results(w, `{"chapter":{"uuid":"`+r.PathValue("uuid")+`","contents":[{"url":"https://images.fiction.test/c.webp"},{"url":"https://images.fiction.test/a.webp"},{"url":"https://images.fiction.test/b.webp"}],"words":[2,0,1]}}`)
	})
	mux.HandleFunc("GET "+api+"roasts", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("chapter_id") {
		case "u1":
			results(w, `{"total":2,"limit":100,"offset":0,"list":[{"comment":"第一条吐槽"},{"roast":"第二条吐槽"}]}`)
		case "u-empty":
			results(w, `{"total":0,"limit":100,"offset":0,"list":[]}`)
		case "u-err":
			http.Error(w, "boom", http.StatusInternalServerError)
		default:
			results(w, `{"total":0,"limit":100,"offset":0,"list":[]}`)
		}
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.seen = append(f.seen, r.URL.Path+"?"+r.URL.RawQuery)
		f.mu.Unlock()
		if r.URL.Query().Get("_update") != "true" || r.Header.Get("Platform") != "1" || r.Header.Get("Origin") != "https://copy20.com" {
			f.t.Errorf("%s sent without the API's headers and _update", r.URL.Path)
		}
		mux.ServeHTTP(w, r)
	})
}

func setup(t *testing.T, prefs map[string]string) (*fakeAPI, *sdk.Env) {
	t.Helper()
	f := &fakeAPI{t: t}
	srv := httptest.NewServer(f.handler())
	t.Cleanup(srv.Close)
	base, _ := url.Parse(srv.URL)
	client := &sdktest.Client{Rewrite: func(u *url.URL) *url.URL {
		v := *u
		v.Path = "/" + u.Host + u.Path
		v.Scheme, v.Host = base.Scheme, base.Host
		return &v
	}}
	return f, sdktest.Env(t, source{}, client, prefs)
}

// TestURLForms pins the manga and chapter URL forms the Mihon extension
// stores: imported backups depend on them byte for byte.
func TestURLForms(t *testing.T) {
	f, env := setup(t, nil)
	src := source{}
	m, err := src.Details(env, "/comic/xugou")
	if err != nil || m.URL != "/comic/xugou" {
		t.Fatalf("details = %+v, %v", m, err)
	}
	chs, err := src.Chapters(env, "/comic/xugou")
	if err != nil || chs[0].URL != "xugou/chapter/u3" {
		t.Fatalf("chapters = %+v, %v", chs, err)
	}
	for _, u := range []string{"xugou/chapter/u3", "/comic/xugou/chapter/u3"} {
		if ps, err := src.Pages(env, u); err != nil || len(ps) != 3 {
			t.Errorf("pages(%q) = %+v, %v", u, ps, err)
		}
	}
	got := f.requests()
	if got[0] != "/api.copy3000.com/api/v3/comic2/xugou?_update=true" || got[len(got)-1] != "/api.copy3000.com/api/v3/comic/xugou/chapter2/u3?_update=true" {
		t.Fatalf("requests = %q", got)
	}
	for _, bad := range []string{"", "u3", "xugou/u3", "xugou/chapter/", "/chapter/u3", "xugou/chapter2/u3"} {
		if _, err := src.Pages(env, bad); err == nil {
			t.Errorf("pages accepted %q", bad)
		}
	}
	for _, bad := range []string{"", "/comic/", "/comic/x?y"} {
		if _, err := src.Details(env, bad); err == nil {
			t.Errorf("details accepted %q", bad)
		}
	}
}

func TestDetails(t *testing.T) {
	_, env := setup(t, nil)
	m, err := source{}.Details(env, "/comic/xugou")
	want := sdk.Manga{URL: "/comic/xugou", WebURL: "https://www.copy3000.com/comic/xugou", Title: "虚构之书", Author: "作者甲", Description: "一段简介", Genres: []string{"冒险"},
		Status: sdk.StatusCompleted, ThumbnailURL: "https://images.fiction.test/xugou.jpg"}
	if err != nil || !reflect.DeepEqual(m, want) {
		t.Fatalf("details = %+v, %v", m, err)
	}
	if _, err := (source{}).Details(env, "/comic/gone"); err == nil || err.Error() != "漫畫不存在" {
		t.Fatalf("missing manga: %v", err)
	}
}

func TestChapters(t *testing.T) {
	f, env := setup(t, nil)
	chs, err := source{}.Chapters(env, "/comic/xugou")
	if err != nil {
		t.Fatal(err)
	}
	type row struct{ URL, Name, Scanlator, At string }
	var got []row
	for _, c := range chs {
		at := ""
		if !c.UploadedAt.IsZero() {
			at = c.UploadedAt.UTC().Format(time.RFC3339)
		}
		got = append(got, row{c.URL, c.Name, c.Scanlator, at})
	}
	want := []row{
		{"xugou/chapter/u3", "第3话", "", ""},
		{"xugou/chapter/u2", "第2话", "", "2024-03-07T16:00:00Z"},
		{"xugou/chapter/u1", "第1话", "", "2024-02-29T16:00:00Z"},
		{"xugou/chapter/t1", "第01卷", "單行本", "2023-12-30T16:00:00Z"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("chapters =\n%+v\nwant\n%+v", got, want)
	}
	wantReq := []string{
		"/api.copy3000.com/api/v3/comic/xugou/group/default/chapters?_update=true&limit=500&offset=0",
		"/api.copy3000.com/api/v3/comic/xugou/group/default/chapters?_update=true&limit=500&offset=500",
		"/api.copy3000.com/api/v3/comic/xugou/group/tankobon/chapters?_update=true&limit=500&offset=0",
		"/api.copy3000.com/api/v3/comic/xugou/group/extra/chapters?_update=true&limit=500&offset=0",
	}
	if got := f.requests()[1:]; !reflect.DeepEqual(got, wantReq) {
		t.Fatalf("chapter requests = %q", got)
	}
}

func TestPagesFollowWordOrder(t *testing.T) {
	_, env := setup(t, nil)
	ps, err := source{}.Pages(env, "xugou/chapter/u1")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range ps {
		got = append(got, p.URL)
	}
	want := []string{"https://images.fiction.test/a.webp", "https://images.fiction.test/b.webp", "https://images.fiction.test/c.webp"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("pages = %q", got)
	}
}

func TestListings(t *testing.T) {
	f, env := setup(t, nil)
	src := source{}
	check := func(name string, page sdk.MangaPage, err error, n int, next bool, req string) {
		t.Helper()
		if err != nil || len(page.Manga) != n || page.HasNext != next {
			t.Errorf("%s = %+v, %v", name, page, err)
		}
		if got := f.requests(); got[len(got)-1] != req {
			t.Errorf("%s requested %q, want %q", name, got[len(got)-1], req)
		}
	}
	p, err := src.Popular(env, 1)
	check("popular", p, err, 1, true, "/api.copy3000.com/api/v3/comics?_update=true&free_type=1&limit=21&offset=0&ordering=-popular")
	want := sdk.Manga{URL: "/comic/xugou", WebURL: "https://www.copy3000.com/comic/xugou", Title: "虚构之书", Author: "作者甲, 作者乙", Genres: []string{"冒险"}, ThumbnailURL: "https://images.fiction.test/xugou.jpg"}
	if !reflect.DeepEqual(p.Manga[0], want) {
		t.Errorf("listed manga = %+v", p.Manga[0])
	}
	p, err = src.Popular(env, 2)
	check("popular page 2", p, err, 1, false, "/api.copy3000.com/api/v3/comics?_update=true&free_type=1&limit=21&offset=21&ordering=-popular")
	p, err = src.Latest(env, 1)
	check("latest", p, err, 1, false, "/api.copy3000.com/api/v3/update/newest?_update=true&limit=21&offset=0")
	if p.Manga[0].URL != "/comic/xugou" {
		t.Errorf("latest manga = %+v", p.Manga[0])
	}
	p, err = src.Search(env, sdk.SearchQuery{Query: "书", Page: 1})
	check("search", p, err, 0, false, "/api.copy3000.com/api/v3/search/comic?_update=true&limit=21&offset=0&q=%E4%B9%A6&q_type=")
	p, err = src.Search(env, sdk.SearchQuery{Page: 1, Filters: map[string]string{"ordering": "-datetime_updated"}})
	check("sorted", p, err, 1, true, "/api.copy3000.com/api/v3/comics?_update=true&free_type=1&limit=21&offset=0&ordering=-datetime_updated")
}

func TestMirror(t *testing.T) {
	for _, domain := range []string{"copy4000.com", "copy5000.com"} {
		f, env := setup(t, map[string]string{"mirror": "www." + domain})
		p, err := (source{}).Popular(env, 1)
		if err != nil || len(p.Manga) != 1 {
			t.Fatalf("popular = %+v, %v", p, err)
		}
		if p.Manga[0].WebURL != "https://www."+domain+"/comic/xugou" || p.Manga[0].URL != "/comic/xugou" {
			t.Fatalf("mirror changed stored identity or did not change the browser link: %+v", p.Manga[0])
		}
		if got := f.requests(); got[0] != "/api."+domain+"/api/v3/comics?_update=true&free_type=1&limit=21&offset=0&ordering=-popular" {
			t.Fatalf("requests = %q", got)
		}
	}
	if hosts := (source{}).Info().Hosts; !reflect.DeepEqual(hosts, []string{"api.copy3000.com", "api.copy4000.com", "api.copy5000.com"}) {
		t.Fatalf("hosts = %q", hosts)
	}
}

func TestMihonIDs(t *testing.T) {
	info := (source{}).Info()
	if ids := info.MihonIDs; !reflect.DeepEqual(ids, []int64{7238667504044899585}) {
		t.Fatalf("mihon ids = %v", ids)
	}
	want := []sdk.MihonImportAlias{{ID: 6696312508930833206, ChapterURLRule: sdk.MihonChapterComicUUIDPath}}
	if !reflect.DeepEqual(info.MihonImportAliases, want) {
		t.Fatalf("mihon import aliases = %+v", info.MihonImportAliases)
	}
}

func TestCommentsPage(t *testing.T) {
	// Off by default: only the 3 image pages.
	_, envOff := setup(t, nil)
	pages, err := (source{}).Pages(envOff, "xugou/chapter/u1")
	if err != nil || len(pages) != 3 {
		t.Fatalf("Pages(off) = %d, %v", len(pages), err)
	}

	// Enabled: appends comments text page.
	_, envOn := setup(t, map[string]string{commentsPref: "true"})
	pages, err = (source{}).Pages(envOn, "xugou/chapter/u1")
	if err != nil || len(pages) != 4 {
		t.Fatalf("Pages(on) = %d, %v", len(pages), err)
	}
	want := &sdk.TextPage{Title: "章末吐槽：", Lines: []string{"第一条吐槽", "第二条吐槽"}}
	if !reflect.DeepEqual(pages[3].Text, want) || pages[3].URL != "" {
		t.Fatalf("comments page = %+v, want text %+v", pages[3], want)
	}

	// Empty list yields "没有吐槽".
	pages, err = (source{}).Pages(envOn, "xugou/chapter/u-empty")
	if err != nil || len(pages) != 4 {
		t.Fatalf("Pages(empty) = %d, %v", len(pages), err)
	}
	if got := pages[3].Text; got == nil || !reflect.DeepEqual(got.Lines, []string{"没有吐槽"}) {
		t.Fatalf("empty comments page = %+v", got)
	}

	// Roast endpoint error does not fail image pages.
	pages, err = (source{}).Pages(envOn, "xugou/chapter/u-err")
	if err != nil || len(pages) != 3 {
		t.Fatalf("Pages(err) = %d, %v (want 3 image pages)", len(pages), err)
	}
}

func TestCommentDisplayPreferences(t *testing.T) {
	for _, tt := range []struct {
		name, pattern, reverse string
		want                   []string
	}{
		{"reverse", "", "true", []string{"第二条吐槽", "第一条吐槽"}},
		{"block", "^第一", "false", []string{"第二条吐槽"}},
		{"block all", ".", "true", []string{"没有吐槽"}},
		{"invalid pattern", "[", "false", []string{"第一条吐槽", "第二条吐槽"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, env := setup(t, map[string]string{commentsPref: "true", commentsBlock: tt.pattern, commentsReverse: tt.reverse})
			pages, err := (source{}).Pages(env, "xugou/chapter/u1")
			if err != nil || len(pages) != 4 || pages[0].URL != "https://images.fiction.test/a.webp" {
				t.Fatalf("pages = %+v, %v", pages, err)
			}
			if page := pages[3].Text; page == nil || !reflect.DeepEqual(page.Lines, tt.want) {
				t.Fatalf("comments = %+v, want %q", page, tt.want)
			}
		})
	}
}

func TestMixedRating(t *testing.T) {
	info := (source{}).Info()
	if info.ContentRating != sdk.RatingMixed || !info.NSFW {
		t.Fatalf("rating = %q, NSFW = %t", info.ContentRating, info.NSFW)
	}
}
