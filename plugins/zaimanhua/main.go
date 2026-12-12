// Command zaimanhua is the Shiki source for 再漫画 (zaimanhua.com).
//
// Ported from keiyoushi/extensions-source src/zh/zaimanhua (Apache-2.0).
// Changes from the original: rewritten in Go against the Shiki SDK; the
// account logs in only when an admin does, and the password is never kept,
// so an expired token is reported instead of renewed behind the admin's
// back; no expired-image retry; empty listings end the listing instead of
// failing.
//
// Manga and chapter URLs keep the extension's forms, "<mangaId>" and
// "<mangaId>/<chapterId>", so manga backed up from Mihon resolve unchanged.
package main

import (
	"crypto/md5"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/MERURUXD/shiki/sdk"
)

const (
	webURL   = "https://manhua.zaimanhua.com"
	apiURL   = "https://v4api.zaimanhua.com/app/v1"
	pcAPIURL = webURL + "/api/v1/comic2"
	// accountURL logs in.
	accountURL = "https://account-api.zaimanhua.com/v1"
	appVer     = "2.2.5"
	pageSize   = 20

	userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36"
)

// icon is a plain geometric mark, not the site's logo; icons.go draws it.
//
//go:embed icon.png
var icon []byte

func init() {
	sdk.Register(sdk.Plugin{ID: "zaimanhua", Version: "1.3.1", Sources: []sdk.Source{source{}}, Icon: icon})
}

func main() {}

// now is replaced by tests.
var now = time.Now

type source struct{}

func selectField(key, name string, opts ...string) sdk.Field {
	f := sdk.Field{Key: key, Type: sdk.FieldSelect, Name: name}
	for i := 0; i+1 < len(opts); i += 2 {
		f.Options = append(f.Options, sdk.Option{Name: opts[i], Value: opts[i+1]})
	}
	return f
}

// noRanking is the 榜单 value that browses the genre filter instead.
const noRanking = "none"

var filters = []sdk.Field{
	{Key: "by_id", Type: sdk.FieldToggle, Name: "启用ID跳转（搜索纯数字时）"},
	selectField("by_time", "榜单（搜索时无效）", "不查看榜单", noRanking, "日排行", "0", "周排行", "1", "月排行", "2", "总排行", "3"),
	selectField("rank_type", "榜单排序", "人气", "0", "吐槽", "1", "订阅", "2"),
	selectField("sort_type", "排序（搜索/查看排行榜时无效）", "更新排序", "1", "人气排序", "2"),
	selectField("status", "进度", "全部", "0", "连载中", "2309", "已完结", "2310", "短篇", "29205"),
	selectField("cate", "读者群", "全部", "0", "少年漫画", "3262", "少女漫画", "3263", "青年漫画", "3264", "女青漫画", "13626"),
	selectField("zone", "地区", "全部", "0", "日本", "2304", "韩国", "2305", "欧美", "2306", "港台", "2307", "内地", "2308", "其他", "8435"),
	selectField("theme", "题材", "全部", "0",
		"冒险", "4", "欢乐向", "5", "格斗", "6", "科幻", "7", "爱情", "8", "侦探", "9", "竞技", "10", "魔法", "11",
		"神鬼", "12", "校园", "13", "惊悚", "14", "其他", "16", "四格", "17", "亲情", "3242", "ゆり", "3243",
		"秀吉", "3244", "悬疑", "3245", "纯爱", "3246", "热血", "3248", "泛爱", "3249", "历史", "3250", "战争", "3251",
		"萌系", "3252", "宅系", "3253", "治愈", "3254", "励志", "3255", "武侠", "3324", "机战", "3325",
		"音乐舞蹈", "3326", "美食", "3327", "职场", "3328", "西方魔幻", "3365", "高清单行", "4459", "TS", "4518",
		"东方", "5077", "魔幻", "5806", "奇幻", "5848", "节操", "6219", "轻小说", "6316", "颜艺", "6437",
		"搞笑", "7568", "仙侠", "7900", "舰娘", "13627", "动画", "17192", "AA", "18522", "福瑞", "23323",
		"生存", "23388", "日常", "30788", "画集", "31137"),
}

func (source) Info() sdk.SourceInfo {
	return sdk.SourceInfo{
		Key: "zaimanhua", Name: "再漫画", Lang: "zh", ContentRating: sdk.RatingSafe,
		MihonIDs:  []int64{524579092615598717},
		Hosts:     []string{"v4api.zaimanhua.com", "manhua.zaimanhua.com", "account-api.zaimanhua.com"},
		RateLimit: 5,
		// Covers and pages are fetched the way the site's pages load them.
		ImageHeaders: map[string]string{"Referer": webURL + "/", "User-Agent": userAgent},
		HasLatest:    true,
		Filters:      filters,
		Preferences: []sdk.Field{
			{Key: commentsPref, Type: sdk.FieldToggle, Name: "章末吐槽页",
				Summary: "在每话末尾附加一页读者吐槽；修改后对未缓存的章节立即生效。"},
			{Key: tokenPref, Type: sdk.FieldSecret, Name: "令牌(Token)",
				Summary: "登录后自动保存，也可以直接粘贴；清空即退出登录。令牌过期后需要重新登录。"},
		},
		Login: []sdk.Field{
			{Key: "username", Type: sdk.FieldText, Name: "用户名"},
			{Key: "password", Type: sdk.FieldSecret, Name: "密码", Summary: "只用来向再漫画换取令牌，不会保存。"},
		},
	}
}

const (
	tokenPref    = "token"
	commentsPref = "comments"
)

// header is what the site's own pages send; token, when there is one,
// logs the request in, as the original sends it to every API request
// (images go without).
func header(token, platform string) map[string]string {
	h := map[string]string{"User-Agent": userAgent, "Referer": webURL + "/", "Accept": "application/json, text/plain, */*"}
	if platform != "" {
		h["Platform"] = platform
	}
	if token != "" {
		h["Authorization"] = "Bearer " + token
	}
	return h
}

// authToken returns the stored token if it can still be used, and
// otherwise why not. An unusable token is not sent: public content reads
// the same without one.
func authToken(env *sdk.Env) (token, problem string) {
	t := strings.TrimSpace(env.Pref(tokenPref))
	if t == "" {
		return "", ""
	}
	exp, ok := jwtExpiry(t)
	switch {
	case !ok:
		return "", "令牌无效，请重新登录"
	case !now().Before(exp):
		return "", "登录已过期，请重新登录"
	}
	return t, ""
}

// jwtExpiry reads the exp claim of a JWT without checking its signature,
// which only the site can.
func jwtExpiry(token string) (time.Time, bool) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return time.Time{}, false
	}
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return time.Time{}, false
	}
	var claims struct {
		Exp int64 `json:"exp"`
	}
	if json.Unmarshal(b, &claims) != nil || claims.Exp <= 0 {
		return time.Time{}, false
	}
	return time.Unix(claims.Exp, 0), true
}

// Login trades the user name and password for the site's token. The site
// takes the password's MD5, which logs in as well as the password does,
// so neither is kept.
func (source) Login(env *sdk.Env, form map[string]string) (map[string]string, error) {
	user, pass := strings.TrimSpace(form["username"]), form["password"]
	if user == "" || pass == "" {
		return nil, errors.New("请填写用户名和密码")
	}
	sum := md5.Sum([]byte(pass))
	h := header("", "")
	h["Content-Type"] = "application/x-www-form-urlencoded"
	resp, err := env.Fetch(&sdk.Request{Method: "POST", URL: accountURL + "/login/passwd", Header: h,
		Body: []byte(query("username", user, "passwd", hex.EncodeToString(sum[:])))})
	if err != nil {
		return nil, err
	}
	type account struct {
		Token string `json:"token"`
	}
	var r response[struct {
		User     *account `json:"user"`
		UserInfo *account `json:"userInfo"`
	}]
	if err := json.Unmarshal(resp.Body, &r); err != nil {
		return nil, fmt.Errorf("decode login answer: %w", err)
	}
	if r.Errmsg != "" {
		return nil, errors.New(r.Errmsg)
	}
	var token string
	for _, a := range []*account{r.Data.User, r.Data.UserInfo} {
		if a != nil && a.Token != "" {
			token = a.Token
		}
	}
	if exp, ok := jwtExpiry(token); !ok || !now().Before(exp) {
		return nil, errors.New("登录失败：再漫画没有给出可用的令牌")
	}
	return map[string]string{tokenPref: token}, nil
}

// response is the envelope of every API answer.
type response[T any] struct {
	Errno  int    `json:"errno"`
	Errmsg string `json:"errmsg"`
	Data   T      `json:"data"`
}

// wrapped is the inner object some endpoints nest their payload in, under
// "data" or "comicInfo".
type wrapped[T any] struct {
	Data      *T `json:"data"`
	ComicInfo *T `json:"comicInfo"`
}

func getWrapped[T any](env *sdk.Env, u, platform string) (*T, error) {
	var r response[wrapped[T]]
	token, _ := authToken(env)
	if err := env.GetJSON(u, header(token, platform), &r); err != nil {
		return nil, err
	}
	if r.Errmsg != "" {
		return nil, errors.New(r.Errmsg)
	}
	v := r.Data.Data
	if v == nil {
		v = r.Data.ComicInfo
	}
	if v == nil {
		return nil, fmt.Errorf("empty answer from %s", u)
	}
	return v, nil
}

func parseStatus(s string) sdk.Status {
	switch s {
	case "连载中":
		return sdk.StatusOngoing
	case "已完结":
		return sdk.StatusCompleted
	}
	return sdk.StatusUnknown
}

// splitList splits the site's "a/b" lists.
func splitList(s string) []string {
	var out []string
	for p := range strings.SplitSeq(s, "/") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// item is a manga in a listing. Which id field is set depends on the
// listing: genre has id, ranking comic_id, latest both with id 0, search
// both with comic_id 0.
type item struct {
	ID      int64  `json:"id"`
	ComicID int64  `json:"comic_id"`
	Title   string `json:"title"`
	Name    string `json:"name"` // genre listing
	Authors string `json:"authors"`
	Status  string `json:"status"`
	Cover   string `json:"cover"`
	Types   string `json:"types"`
}

func mangaWebURL(id string) string {
	return "https://m.zaimanhua.com/pages/comic/detail?" + query("id", id)
}

func (it item) manga() sdk.Manga {
	id := it.ComicID
	if id == 0 {
		id = it.ID
	}
	title := it.Title
	if title == "" {
		title = it.Name
	}
	return sdk.Manga{
		URL: strconv.FormatInt(id, 10), WebURL: mangaWebURL(strconv.FormatInt(id, 10)), Title: title, Author: strings.Join(splitList(it.Authors), ", "),
		Genres: splitList(it.Types), Status: parseStatus(it.Status), ThumbnailURL: it.Cover,
	}
}

// pageOf is a paged listing (search, genre filter).
type pageOf struct {
	List      []item `json:"list"`
	ComicList []item `json:"comicList"` // genre listing
	Page      int    `json:"page"`
	Size      int    `json:"size"`
	Total     int    `json:"total"`
	TotalNum  int    `json:"totalNum"` // genre listing
}

func (p pageOf) mangaPage(page int) sdk.MangaPage {
	list := p.List
	if len(list) == 0 {
		list = p.ComicList
	}
	if p.Page != 0 {
		page = p.Page
	}
	size := p.Size
	if size == 0 {
		size = pageSize
	}
	total := max(p.Total, p.TotalNum)
	out := sdk.MangaPage{HasNext: len(list) > 0 && page*size < total}
	for _, it := range list {
		out.Manga = append(out.Manga, it.manga())
	}
	return out
}

// unpaged fetches a listing that answers with a bare list and no total; it
// has more pages until one comes back empty.
func unpaged(env *sdk.Env, u string) (sdk.MangaPage, error) {
	var r response[[]item]
	token, _ := authToken(env)
	if err := env.GetJSON(u, header(token, ""), &r); err != nil {
		return sdk.MangaPage{}, err
	}
	if len(r.Data) == 0 && r.Errmsg != "" {
		return sdk.MangaPage{}, errors.New(r.Errmsg)
	}
	out := sdk.MangaPage{HasNext: len(r.Data) > 0}
	for _, it := range r.Data {
		out.Manga = append(out.Manga, it.manga())
	}
	return out, nil
}

func paged(env *sdk.Env, u string, page int) (sdk.MangaPage, error) {
	var r response[pageOf]
	token, _ := authToken(env)
	if err := env.GetJSON(u, header(token, ""), &r); err != nil {
		return sdk.MangaPage{}, err
	}
	if r.Errmsg != "" {
		return sdk.MangaPage{}, errors.New(r.Errmsg)
	}
	return r.Data.mangaPage(page), nil
}

func query(pairs ...string) string {
	v := url.Values{}
	for i := 0; i+1 < len(pairs); i += 2 {
		v.Set(pairs[i], pairs[i+1])
	}
	return v.Encode()
}

func (source) Popular(env *sdk.Env, page int) (sdk.MangaPage, error) {
	return unpaged(env, apiURL+"/comic/rank/list?"+query("tag_id", "0", "page", strconv.Itoa(page)))
}

func (source) Latest(env *sdk.Env, page int) (sdk.MangaPage, error) {
	return unpaged(env, fmt.Sprintf("%s/comic/update/list/0/%d", apiURL, page))
}

func filterValue(q sdk.SearchQuery, key string) string {
	if v, ok := q.Filters[key]; ok {
		return v
	}
	for _, f := range filters {
		if f.Key != key {
			continue
		}
		if f.Default != "" {
			return f.Default
		}
		if len(f.Options) > 0 {
			return f.Options[0].Value
		}
	}
	return ""
}

func (s source) Search(env *sdk.Env, q sdk.SearchQuery) (sdk.MangaPage, error) {
	page := strconv.Itoa(q.Page)
	switch {
	case q.Query == "" && filterValue(q, "by_time") != noRanking:
		return unpaged(env, apiURL+"/comic/rank/list?"+query("tag_id", "0",
			"by_time", filterValue(q, "by_time"), "rank_type", filterValue(q, "rank_type"), "page", page))
	case q.Query == "":
		return paged(env, apiURL+"/comic/filter/list?"+query("size", strconv.Itoa(pageSize),
			"sortType", filterValue(q, "sort_type"), "status", filterValue(q, "status"), "cate", filterValue(q, "cate"),
			"zone", filterValue(q, "zone"), "theme", filterValue(q, "theme"), "page", page), q.Page)
	}
	if filterValue(q, "by_id") == "true" {
		if id, err := strconv.ParseInt(strings.TrimSpace(q.Query), 10, 64); err == nil && id > 0 {
			m, err := s.Details(env, strconv.FormatInt(id, 10))
			if err != nil {
				return sdk.MangaPage{}, err
			}
			return sdk.MangaPage{Manga: []sdk.Manga{m}}, nil
		}
	}
	return paged(env, apiURL+"/search/index?"+query("source", "0", "size", strconv.Itoa(pageSize),
		"keyword", q.Query, "page", page), q.Page)
}

func mangaID(u string) (string, error) {
	if id, err := strconv.ParseInt(u, 10, 64); err != nil || id <= 0 {
		return "", fmt.Errorf("not a 再漫画 manga URL: %q", u)
	}
	return u, nil
}

func detailURL(id string) string { return apiURL + "/comic/detail/" + id + "?_v=" + appVer }

type tag struct {
	Name string `json:"tag_name"`
}

func tagNames(ts []tag) []string {
	out := make([]string, 0, len(ts))
	for _, t := range ts {
		out = append(out, t.Name)
	}
	return out
}

type detail struct {
	Title       string `json:"title"`
	Cover       string `json:"cover"`
	Description string `json:"description"`
	Types       []tag  `json:"types"`
	Status      []tag  `json:"status"`
	Authors     []tag  `json:"authors"`
}

func (source) Details(env *sdk.Env, mangaURL string) (sdk.Manga, error) {
	id, err := mangaID(mangaURL)
	if err != nil {
		return sdk.Manga{}, err
	}
	d, err := getWrapped[detail](env, detailURL(id), "")
	if err != nil {
		return sdk.Manga{}, err
	}
	status := ""
	if len(d.Status) > 0 {
		status = d.Status[0].Name
	}
	return sdk.Manga{
		URL: id, WebURL: mangaWebURL(id), Title: d.Title, Author: strings.Join(tagNames(d.Authors), ", "),
		Description: d.Description, Genres: tagNames(d.Types), Status: parseStatus(status), ThumbnailURL: d.Cover,
	}, nil
}

// chapterData is the chapter part of a detail answer. The app API and the
// PC API name the same fields differently.
type chapterData struct {
	LastUpdateChapter  int64          `json:"lastUpdateChapterId"`
	LastUpdateChapter2 int64          `json:"last_update_chapter_id"`
	LastUpdateTime     int64          `json:"lastUpdateTime"`
	LastUpdateTime2    int64          `json:"last_updatetime"`
	ChapterList        []chapterGroup `json:"chapterList"`
	Chapters           []chapterGroup `json:"chapters"`
	IsHideChapter      int            `json:"isHideChapter"`
	CanRead            *bool          `json:"canRead"`
}

type chapterGroup struct {
	Title string        `json:"title"`
	Data  []chapterItem `json:"data"`
}

type chapterItem struct {
	ID         int64  `json:"chapter_id"`
	Title      string `json:"chapter_title"`
	UpdateTime int64  `json:"updatetime"`
}

var chapterNameRe = regexp.MustCompile(`^(?:连载版?)?(\d[.\d]*)([话卷])?$`)

// chapterName turns the site's bare "12" or "连载12" into "第12话".
func chapterName(s string) string {
	m := chapterNameRe.FindStringSubmatch(s)
	if m == nil {
		return s
	}
	kind := m[2]
	if kind == "" {
		kind = "话"
	}
	return "第" + m[1] + kind
}

func (d *chapterData) chapters(mangaID string) []sdk.Chapter {
	groups := d.ChapterList
	if len(groups) == 0 {
		groups = d.Chapters
	}
	last, lastTime := max(d.LastUpdateChapter, d.LastUpdateChapter2), max(d.LastUpdateTime, d.LastUpdateTime2)
	current := now()
	var out []sdk.Chapter
	for _, g := range groups {
		for _, c := range g.Data {
			var at time.Time
			if c.UpdateTime != 0 {
				at = time.Unix(c.UpdateTime, 0)
			}
			// Some chapters carry the time of the request as their upload
			// time; the newest chapter then takes the manga's update time
			// and the others none.
			if current.Sub(at) < 10*time.Second {
				at = time.Time{}
				if c.ID == last && lastTime != 0 {
					at = time.Unix(lastTime, 0)
				}
			}
			out = append(out, sdk.Chapter{
				URL:  mangaID + "/" + strconv.FormatInt(c.ID, 10),
				Name: chapterName(c.Title), Scanlator: g.Title, UploadedAt: at,
			})
		}
	}
	return out
}

func (source) Chapters(env *sdk.Env, mangaURL string) ([]sdk.Chapter, error) {
	id, err := mangaID(mangaURL)
	if err != nil {
		return nil, err
	}
	d, err := getWrapped[chapterData](env, detailURL(id), "pc")
	if err != nil {
		return nil, err
	}
	// Hidden chapters are listed only by the PC API, for accounts that
	// may read them.
	if d.IsHideChapter == 1 && d.CanRead != nil && *d.CanRead {
		if d, err = getWrapped[chapterData](env, pcAPIURL+"/comic/detail?"+query("id", id), "pc"); err != nil {
			return nil, err
		}
	}
	if len(d.ChapterList) == 0 && len(d.Chapters) == 0 {
		if _, problem := authToken(env); problem != "" {
			return nil, errors.New("章节列表为空：" + problem)
		}
		return nil, errors.New("章节列表为空，用户权限不足或漫画不存在")
	}
	return d.chapters(id), nil
}

type images struct {
	Images  []string `json:"page_url_hd"`
	CanRead bool     `json:"canRead"`
}

func (source) Pages(env *sdk.Env, chapterURL string) ([]sdk.Page, error) {
	mid, cid, ok := strings.Cut(chapterURL, "/")
	if _, err := mangaID(mid); !ok || err != nil {
		return nil, fmt.Errorf("not a 再漫画 chapter URL: %q", chapterURL)
	}
	if _, err := mangaID(cid); err != nil {
		return nil, fmt.Errorf("not a 再漫画 chapter URL: %q", chapterURL)
	}
	d, err := getWrapped[images](env, apiURL+"/comic/chapter/"+mid+"/"+cid+"?_v="+appVer, "h5")
	if err != nil {
		return nil, err
	}
	if !d.CanRead {
		token, problem := authToken(env)
		switch {
		case problem != "":
			return nil, errors.New(problem)
		case token == "":
			return nil, errors.New("这一话需要登录后阅读，请在源设置里登录")
		}
		return nil, errors.New("用户权限不足，请提升用户等级")
	}
	out := make([]sdk.Page, len(d.Images))
	for i, u := range d.Images {
		out[i] = sdk.Page{URL: u}
	}
	if env.Pref(commentsPref) == "true" {
		if comments, err := chapterComments(env, mid, cid); err == nil {
			out = append(out, sdk.Page{Text: &sdk.TextPage{Title: "章末吐槽：", Lines: comments}})
		}
	}
	return out, nil
}

func chapterComments(env *sdk.Env, mid, cid string) ([]string, error) {
	var r response[struct {
		List [][]json.RawMessage `json:"list"`
	}]
	token, _ := authToken(env)
	u := apiURL + "/viewpoint/list?" + query("comicId", mid, "chapterId", cid)
	if err := env.GetJSON(u, header(token, ""), &r); err != nil {
		return nil, err
	}
	if r.Errmsg != "" {
		return nil, errors.New(r.Errmsg)
	}
	var out []string
	for _, item := range r.Data.List {
		if len(item) == 0 {
			continue
		}
		var text string
		if err := json.Unmarshal(item[len(item)-1], &text); err == nil {
			if text = strings.TrimSpace(text); text != "" {
				out = append(out, text)
			}
		}
	}
	if len(out) == 0 {
		return []string{"没有吐槽"}, nil
	}
	return out, nil
}
