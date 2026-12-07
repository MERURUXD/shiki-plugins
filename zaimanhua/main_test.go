package main

import (
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MERURUXD/shiki/sdk"
	"github.com/MERURUXD/shiki/sdk/sdktest"
)

// fakeAPI answers like the 再漫画 API with fictional data and records each
// request's path, query and Platform header.
type fakeAPI struct {
	t    *testing.T
	mu   sync.Mutex
	seen []string
	// canRead and hidden shape the chapter answers.
	canRead, hidden bool
	// auth is the Authorization header of each request.
	auth []string
}

func (f *fakeAPI) record(r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seen = append(f.seen, r.URL.Path+"?"+r.URL.RawQuery+" "+r.Header.Get("Platform"))
	f.auth = append(f.auth, r.Header.Get("Authorization"))
}

func (f *fakeAPI) auths() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.auth...)
}

// The fictional account the fake site's login takes.
const testUser, testPassword = "fictional-user", "fictional-pass"

// jwt is a token in the site's form that expires at exp; its signature is
// not checked.
func jwt(exp int64) string {
	claims := base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf(`{"uid":1,"exp":%d}`, exp)))
	return "eyJhbGciOiJIUzI1NiJ9." + claims + ".c2ln"
}

func (f *fakeAPI) requests() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.seen...)
}

const fixedNow = 1_780_000_000 // the test's "now", unix seconds

func (f *fakeAPI) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/login/passwd", func(w http.ResponseWriter, r *http.Request) {
		sum := md5.Sum([]byte(testPassword))
		if r.PostFormValue("username") != testUser || r.PostFormValue("passwd") != hex.EncodeToString(sum[:]) {
			fmt.Fprint(w, `{"errno":1,"errmsg":"用户名或密码错误","data":{}}`)
			return
		}
		fmt.Fprintf(w, `{"errno":0,"errmsg":"","data":{"user":{"uid":1,"token":%q}}}`, jwt(fixedNow+3600))
	})
	mux.HandleFunc("GET /app/v1/comic/rank/list", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") == "2" {
			fmt.Fprint(w, `{"errno":0,"errmsg":"","data":[]}`)
			return
		}
		fmt.Fprint(w, `{"errno":0,"errmsg":"","data":[{"comic_id":101,"title":"虚构之书","authors":"作者甲/作者乙","types":"冒险/热血","status":"连载中","cover":"https://images.fiction.test/101.jpg"}]}`)
	})
	mux.HandleFunc("GET /app/v1/comic/update/list/0/{page}", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"errno":0,"errmsg":"","data":[{"id":0,"comic_id":102,"title":"更新之书","status":"已完结"}]}`)
	})
	mux.HandleFunc("GET /app/v1/search/index", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"errno":0,"errmsg":"","data":{"list":[{"id":103,"comic_id":0,"title":"搜到之书"}],"page":1,"size":20,"total":21}}`)
	})
	mux.HandleFunc("GET /app/v1/comic/filter/list", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"errno":0,"errmsg":"","data":{"comicList":[{"id":104,"name":"分类之书"}],"totalNum":20}}`)
	})
	mux.HandleFunc("GET /app/v1/viewpoint/list", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("chapterId") {
		case "200":
			fmt.Fprint(w, `{"errno":0,"errmsg":"","data":{"list":[[1,10,"第一条吐槽"],[2,5,"第二条吐槽"]]}}`)
		case "201":
			fmt.Fprint(w, `{"errno":0,"errmsg":"","data":{"list":[]}}`)
		case "202":
			http.Error(w, "boom", http.StatusInternalServerError)
		default:
			fmt.Fprint(w, `{"errno":0,"errmsg":"","data":{"list":[]}}`)
		}
	})
	mux.HandleFunc("GET /app/v1/comic/detail/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		switch {
		case id == "404":
			fmt.Fprint(w, `{"errno":1,"errmsg":"漫画不存在","data":{}}`)
		case r.Header.Get("Platform") != "pc":
			fmt.Fprintf(w, `{"errno":0,"errmsg":"","data":{"data":{"id":%s,"title":"虚构之书","cover":"https://images.fiction.test/%s.jpg","description":"一段简介","types":[{"tag_name":"冒险"},{"tag_name":"热血"}],"status":[{"tag_name":"连载中"}],"authors":[{"tag_name":"作者甲"}]}}}`, id, id)
		case id == "500":
			fmt.Fprint(w, `{"errno":0,"errmsg":"","data":{"data":{"id":500,"last_update_chapter_id":0,"last_updatetime":0,"chapters":[]}}}`)
		default:
			fmt.Fprintf(w, `{"errno":0,"errmsg":"","data":{"data":{"id":%s,"last_update_chapter_id":3,"last_updatetime":%d,"isHideChapter":%d,"canRead":%t,"chapters":[`+
				`{"title":"连载","data":[{"chapter_id":3,"chapter_title":"3","updatetime":%d},{"chapter_id":2,"chapter_title":"连载2","updatetime":%d},{"chapter_id":1,"chapter_title":"第1话 开端","updatetime":1700000000}]},`+
				`{"title":"单行本","data":[{"chapter_id":9,"chapter_title":"1卷"}]}]}}}`,
				id, fixedNow-3600, b2i(f.hidden), f.canRead, fixedNow, fixedNow-1)
		}
	})
	mux.HandleFunc("GET /api/v1/comic2/comic/detail", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"errno":0,"errmsg":"","data":{"data":{"id":%s,"lastUpdateChapterId":4,"lastUpdateTime":%d,"chapterList":[{"title":"连载","data":[{"chapter_id":4,"chapter_title":"4","updatetime":1700000400},{"chapter_id":3,"chapter_title":"3","updatetime":1700000300}]}]}}}`,
			r.URL.Query().Get("id"), fixedNow)
	})
	mux.HandleFunc("GET /app/v1/comic/chapter/{manga}/{chapter}", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"errno":0,"errmsg":"","data":{"data":{"canRead":%t,"page_url_hd":["https://images.fiction.test/%s/%s/1.webp","https://images.fiction.test/%s/%s/2.webp"]}}}`,
			f.canRead, r.PathValue("manga"), r.PathValue("chapter"), r.PathValue("manga"), r.PathValue("chapter"))
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.record(r)
		if r.Header.Get("User-Agent") == "" || r.Header.Get("Referer") != "https://manhua.zaimanhua.com/" {
			f.t.Errorf("%s sent without browser headers", r.URL.Path)
		}
		mux.ServeHTTP(w, r)
	})
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func setup(t *testing.T) (*fakeAPI, *sdk.Env) {
	t.Helper()
	return setupWith(t, nil)
}

// setupWith is setup with the source's preferences set to prefs.
func setupWith(t *testing.T, prefs map[string]string) (*fakeAPI, *sdk.Env) {
	t.Helper()
	f := &fakeAPI{t: t, canRead: true}
	srv := httptest.NewServer(f.handler())
	t.Cleanup(srv.Close)
	saved := now
	now = func() time.Time { return time.Unix(fixedNow, 0) }
	t.Cleanup(func() { now = saved })
	return f, sdktest.Env(t, source{}, sdktest.To(srv.URL), prefs)
}

func TestLogin(t *testing.T) {
	f, env := setup(t)
	if _, err := (source{}).Login(env, map[string]string{"username": testUser, "password": "wrong"}); err == nil || err.Error() != "用户名或密码错误" {
		t.Fatalf("wrong password: %v", err)
	}
	if _, err := (source{}).Login(env, map[string]string{"username": testUser, "password": ""}); err == nil {
		t.Fatal("login without a password")
	}
	keep, err := source{}.Login(env, map[string]string{"username": " " + testUser + " ", "password": testPassword})
	if err != nil || !reflect.DeepEqual(keep, map[string]string{"token": jwt(fixedNow + 3600)}) {
		t.Fatalf("login = %v, %v", keep, err)
	}
	if got := f.auths(); len(got) != 2 || got[0] != "" || got[1] != "" {
		t.Fatalf("login sent a token: %q", got)
	}
}

// TestToken checks that a usable token goes with every API request, and
// that a missing, expired or broken one goes with none and says why when
// a chapter needs it.
func TestToken(t *testing.T) {
	good := jwt(fixedNow + 60)
	f, env := setupWith(t, map[string]string{"token": good})
	if _, err := (source{}).Popular(env, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := (source{}).Pages(env, "101/3"); err != nil {
		t.Fatal(err)
	}
	f.canRead = false
	if _, err := (source{}).Pages(env, "101/3"); err == nil || err.Error() != "用户权限不足，请提升用户等级" {
		t.Fatalf("a logged-in account that may not read: %v", err)
	}
	for _, a := range f.auths() {
		if a != "Bearer "+good {
			t.Fatalf("authorization = %q", f.auths())
		}
	}

	for token, want := range map[string]string{
		"":                   "这一话需要登录后阅读，请在源设置里登录",
		jwt(fixedNow):        "登录已过期，请重新登录",
		"not-a-jwt":          "令牌无效，请重新登录",
		"a.bm90IGpzb24.c2ln": "令牌无效，请重新登录",
	} {
		f, env := setupWith(t, map[string]string{"token": token})
		if _, err := (source{}).Popular(env, 1); err != nil {
			t.Fatal(err)
		}
		f.canRead = false
		if _, err := (source{}).Pages(env, "101/3"); err == nil || err.Error() != want {
			t.Errorf("token %q: pages = %v, want %s", token, err, want)
		}
		if got := f.auths(); got[0] != "" || got[1] != "" {
			t.Errorf("token %q sent: %q", token, got)
		}
	}
}

// TestURLForms pins the manga and chapter URL forms the Mihon extension
// stores: imported backups depend on them byte for byte.
func TestURLForms(t *testing.T) {
	f, env := setup(t)
	src := source{}
	m, err := src.Details(env, "101")
	if err != nil || m.URL != "101" {
		t.Fatalf("details = %+v, %v", m, err)
	}
	chs, err := src.Chapters(env, "101")
	if err != nil || chs[0].URL != "101/3" || chs[3].URL != "101/9" {
		t.Fatalf("chapters = %+v, %v", chs, err)
	}
	pages, err := src.Pages(env, "101/3")
	if err != nil || len(pages) != 2 || pages[1].URL != "https://images.fiction.test/101/3/2.webp" || src.Info().ImageHeaders["Referer"] == "" {
		t.Fatalf("pages = %+v, %v", pages, err)
	}
	want := []string{
		"/app/v1/comic/detail/101?_v=2.2.5 ",
		"/app/v1/comic/detail/101?_v=2.2.5 pc",
		"/app/v1/comic/chapter/101/3?_v=2.2.5 h5",
	}
	if got := f.requests(); !reflect.DeepEqual(got, want) {
		t.Fatalf("requests = %q", got)
	}
	for _, bad := range []string{"", "/comic/101", "abc", "0", "101/", "101/x", "/101/3", "101/3/4"} {
		if _, err := src.Pages(env, bad); err == nil {
			t.Errorf("pages accepted %q", bad)
		}
	}
	for _, bad := range []string{"", "101/3", "-1", "https://manhua.zaimanhua.com/101"} {
		if _, err := src.Details(env, bad); err == nil {
			t.Errorf("details accepted %q", bad)
		}
	}
}

func TestDetails(t *testing.T) {
	_, env := setup(t)
	m, err := source{}.Details(env, "101")
	want := sdk.Manga{URL: "101", WebURL: "https://m.zaimanhua.com/pages/comic/detail?id=101", Title: "虚构之书", Author: "作者甲", Description: "一段简介", Genres: []string{"冒险", "热血"},
		Status: sdk.StatusOngoing, ThumbnailURL: "https://images.fiction.test/101.jpg"}
	if err != nil || !reflect.DeepEqual(m, want) {
		t.Fatalf("details = %+v, %v", m, err)
	}
	if _, err := (source{}).Details(env, "404"); err == nil || !strings.Contains(err.Error(), "漫画不存在") {
		t.Fatalf("missing manga: %v", err)
	}
}

func TestChapters(t *testing.T) {
	_, env := setup(t)
	chs, err := source{}.Chapters(env, "101")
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
		if c.Number != nil {
			t.Errorf("%s has a number; Shiki recognises it from the name", c.URL)
		}
		got = append(got, row{c.URL, c.Name, c.Scanlator, at})
	}
	want := []row{
		// Upload time equal to "now": the newest chapter takes the manga's
		// update time.
		{"101/3", "第3话", "连载", time.Unix(fixedNow-3600, 0).UTC().Format(time.RFC3339)},
		// Within ten seconds of now and not the newest: no time.
		{"101/2", "第2话", "连载", ""},
		{"101/1", "第1话 开端", "连载", "2023-11-14T22:13:20Z"},
		{"101/9", "第1卷", "单行本", ""},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("chapters =\n%+v\nwant\n%+v", got, want)
	}
	if _, err := (source{}).Chapters(env, "500"); err == nil {
		t.Fatal("an empty chapter list must fail, not wipe the list")
	}
}

func TestHiddenChapters(t *testing.T) {
	f, env := setup(t)
	f.hidden = true
	chs, err := source{}.Chapters(env, "101")
	if err != nil || len(chs) != 2 || chs[0].URL != "101/4" {
		t.Fatalf("chapters = %+v, %v", chs, err)
	}
	if got := f.requests(); got[1] != "/api/v1/comic2/comic/detail?id=101 pc" {
		t.Fatalf("requests = %q", got)
	}
	f.canRead = false
	if chs, err := (source{}).Chapters(env, "101"); err != nil || len(chs) != 4 {
		t.Fatalf("hidden chapters without access = %+v, %v", chs, err)
	}
	if _, err := (source{}).Pages(env, "101/3"); err == nil {
		t.Fatal("pages of a chapter the account cannot read")
	}
}

func TestListings(t *testing.T) {
	f, env := setup(t)
	src := source{}
	check := func(name string, page sdk.MangaPage, err error, url string, next bool, req string) {
		t.Helper()
		if err != nil || len(page.Manga) != 1 || page.Manga[0].URL != url || page.HasNext != next {
			t.Errorf("%s = %+v, %v", name, page, err)
		}
		if got := f.requests(); got[len(got)-1] != req {
			t.Errorf("%s requested %q, want %q", name, got[len(got)-1], req)
		}
	}
	p, err := src.Popular(env, 1)
	check("popular", p, err, "101", true, "/app/v1/comic/rank/list?page=1&tag_id=0 ")
	if p.Manga[0].Author != "作者甲, 作者乙" || !reflect.DeepEqual(p.Manga[0].Genres, []string{"冒险", "热血"}) {
		t.Errorf("popular manga = %+v", p.Manga[0])
	}
	if p, err := src.Popular(env, 2); err != nil || len(p.Manga) != 0 || p.HasNext {
		t.Errorf("past the last page = %+v, %v", p, err)
	}
	p, err = src.Latest(env, 3)
	check("latest", p, err, "102", true, "/app/v1/comic/update/list/0/3? ")
	p, err = src.Search(env, sdk.SearchQuery{Query: "书", Page: 1})
	check("search", p, err, "103", true, "/app/v1/search/index?keyword=%E4%B9%A6&page=1&size=20&source=0 ")
	p, err = src.Search(env, sdk.SearchQuery{Page: 1, Filters: map[string]string{"theme": "4", "zone": "2304"}})
	check("genre", p, err, "104", false, "/app/v1/comic/filter/list?cate=0&page=1&size=20&sortType=1&status=0&theme=4&zone=2304 ")
	if p.Manga[0].Title != "分类之书" {
		t.Errorf("genre manga = %+v", p.Manga[0])
	}
	p, err = src.Search(env, sdk.SearchQuery{Page: 1, Filters: map[string]string{"by_time": "1", "rank_type": "2"}})
	check("ranking", p, err, "101", true, "/app/v1/comic/rank/list?by_time=1&page=1&rank_type=2&tag_id=0 ")
	p, err = src.Search(env, sdk.SearchQuery{Query: "105", Page: 1, Filters: map[string]string{"by_id": "true"}})
	check("by id", p, err, "105", false, "/app/v1/comic/detail/105?_v=2.2.5 ")
	p, err = src.Search(env, sdk.SearchQuery{Query: "105", Page: 1})
	check("digits without by id", p, err, "103", true, "/app/v1/search/index?keyword=105&page=1&size=20&source=0 ")
}

func TestChapterName(t *testing.T) {
	for in, want := range map[string]string{
		"12": "第12话", "12.5": "第12.5话", "连载12": "第12话", "连载版3": "第3话", "2卷": "第2卷", "1话": "第1话",
		"第1话": "第1话", "番外": "番外", "12 上": "12 上", "": "",
	} {
		if got := chapterName(in); got != want {
			t.Errorf("chapterName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestInfo(t *testing.T) {
	info := source{}.Info()
	keys := map[string]bool{}
	for _, f := range info.Filters {
		keys[f.Key] = true
		if f.Type == sdk.FieldSelect && len(f.Options) == 0 {
			t.Errorf("%s has no options", f.Key)
		}
	}
	if len(keys) != len(info.Filters) {
		t.Fatal("duplicate filter keys")
	}
}

func TestCommentsPage(t *testing.T) {
	// Off by default: no comment page appended.
	_, env := setup(t)
	pages, err := (source{}).Pages(env, "101/200")
	if err != nil {
		t.Fatalf("Pages(off): %v", err)
	}
	for _, pg := range pages {
		if pg.Text != nil {
			t.Fatalf("unexpected text page when comments disabled: %+v", pg)
		}
	}

	// Enabled: appends comments text page.
	_, envOn := setupWith(t, map[string]string{commentsPref: "true"})
	pages, err = (source{}).Pages(envOn, "101/200")
	if err != nil {
		t.Fatalf("Pages(on): %v", err)
	}
	last := pages[len(pages)-1]
	want := &sdk.TextPage{Title: "章末吐槽：", Lines: []string{"第一条吐槽", "第二条吐槽"}}
	if !reflect.DeepEqual(last.Text, want) || last.URL != "" {
		t.Fatalf("last page = %+v, want text %+v", last, want)
	}

	// Empty comments list yields "没有吐槽".
	pages, err = (source{}).Pages(envOn, "101/201")
	if err != nil {
		t.Fatalf("Pages(empty comments): %v", err)
	}
	if got := pages[len(pages)-1].Text; got == nil || !reflect.DeepEqual(got.Lines, []string{"没有吐槽"}) {
		t.Fatalf("empty comments page = %+v", got)
	}

	// Comment endpoint error is skipped without failing the chapter pages.
	pages, err = (source{}).Pages(envOn, "101/202")
	if err != nil {
		t.Fatalf("Pages(comment error) should succeed, got: %v", err)
	}
	if pages[len(pages)-1].Text != nil {
		t.Fatalf("expected comment page to be skipped on error, got %+v", pages[len(pages)-1])
	}
}
