// Command terrahistoricus is the Shiki source for the official 泰拉记事社
// and 塔罗斯记事社 public comics. Ported from Apache-2.0 Keiyoushi source
// src/zh/terrahistoricus; see README.md. No expired-image retry.
package main

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/MERURUXD/shiki/sdk"
)

const (
	base     = "https://comic.hypergryph.com"
	api      = "/api/comic"
	maxPages = 120
)

var topics = []string{"terra-historicus", "talos-ii-historicus"}
var idPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)

type source struct{}

var _ sdk.Source = source{}

func main() {}

func init() {
	sdk.Register(sdk.Plugin{ID: "terrahistoricus", Version: "1.0.1", Sources: []sdk.Source{source{}}})
}

func (source) Info() sdk.SourceInfo {
	return sdk.SourceInfo{Key: "terrahistoricus", Name: "泰拉记事社", Lang: "zh", ContentRating: sdk.RatingSafe, HasLatest: true, RateLimit: 3,
		Hosts: []string{"comic.hypergryph.com", "web.hycdn.cn", "res01.hycdn.cn"}}
}

type response[T any] struct {
	Code *int `json:"code"`
	Data *T   `json:"data"`
}

func get[T any](env *sdk.Env, path string) (T, error) {
	var r response[T]
	var zero T
	if err := env.GetJSON(base+path, map[string]string{"Accept": "application/json"}, &r); err != nil {
		return zero, err
	}
	if r.Code == nil || *r.Code != 0 || r.Data == nil {
		return zero, fmt.Errorf("泰拉记事社未返回有效数据")
	}
	return *r.Data, nil
}

type comic struct {
	ID          string     `json:"cid"`
	Type        int        `json:"type"`
	Title       string     `json:"title"`
	Cover       string     `json:"cover"`
	Subtitle    string     `json:"subtitle"`
	Description string     `json:"introduction"`
	Authors     []string   `json:"authors"`
	Keywords    []string   `json:"keywords"`
	Episodes    *[]episode `json:"episodes"`
}
type episode struct {
	ID        string     `json:"cid"`
	Type      int        `json:"type"`
	Name      string     `json:"title"`
	Short     string     `json:"shortTitle"`
	Published int64      `json:"displayTime"`
	Pages     []struct{} `json:"pageInfos"`
}
type update struct {
	ID    string `json:"comicCid"`
	Title string `json:"title"`
	Cover string `json:"coverUrl"`
}

func cdn(s string) string {
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Fragment != "" {
		return ""
	}
	if u.Host == "web.hycdn.cn" && strings.HasPrefix(u.Path, "/comic/") ||
		u.Host == "res01.hycdn.cn" && strings.Contains(u.Path, "/comic/") {
		return u.String()
	}
	return ""
}

func (c comic) manga(topic string) sdk.Manga {
	d := strings.TrimSpace(c.Description)
	if c.Subtitle != "" {
		d = strings.TrimSpace("「" + c.Subtitle + "」\n" + d)
	}
	var kinds []string
	switch c.Type {
	case 2:
		kinds = append(kinds, "相簿")
	case 3:
		kinds = append(kinds, "四格")
	}
	m := sdk.Manga{URL: api + "/" + c.ID, Title: c.Title, Author: strings.Join(c.Authors, "、"),
		Description: d, Genres: append(kinds, c.Keywords...), ThumbnailURL: cdn(c.Cover)}
	if topic != "" {
		m.WebURL = base + "/" + topic + "/comic/" + c.ID
	}
	return m
}

func (source) Popular(env *sdk.Env, page int) (sdk.MangaPage, error) {
	return listing(env, page, "")
}

func listing(env *sdk.Env, page int, query string) (sdk.MangaPage, error) {
	out := sdk.MangaPage{Manga: []sdk.Manga{}}
	page = max(page, 1)
	if page > len(topics) {
		return out, nil
	}
	topic := topics[page-1]
	comics, err := get[[]comic](env, api+"?topicKey="+topic)
	if err != nil {
		return out, err
	}
	seen := make(map[string]bool)
	for _, c := range comics {
		if !idPattern.MatchString(c.ID) || strings.TrimSpace(c.Title) == "" || seen[c.ID] {
			continue
		}
		seen[c.ID] = true
		if strings.Contains(strings.ToLower(c.Title), query) {
			out.Manga = append(out.Manga, c.manga(topic))
		}
	}
	if len(comics) > 0 && len(seen) == 0 {
		return out, fmt.Errorf("泰拉记事社作品列表格式无效")
	}
	out.HasNext = page < len(topics)
	return out, nil
}

func (source) Latest(env *sdk.Env, page int) (sdk.MangaPage, error) {
	out := sdk.MangaPage{Manga: []sdk.Manga{}}
	page = max(page, 1)
	if page > len(topics) {
		return out, nil
	}
	topic := topics[page-1]
	updates, err := get[[]update](env, "/api/recentUpdate?topicKey="+topic)
	if err != nil {
		return out, err
	}
	seen := make(map[string]bool)
	for _, u := range updates {
		if !idPattern.MatchString(u.ID) || strings.TrimSpace(u.Title) == "" || seen[u.ID] {
			continue
		}
		seen[u.ID] = true
		out.Manga = append(out.Manga, sdk.Manga{URL: api + "/" + u.ID, Title: u.Title,
			ThumbnailURL: cdn(u.Cover), WebURL: base + "/" + topic + "/comic/" + u.ID})
	}
	if len(updates) > 0 && len(seen) == 0 {
		return out, fmt.Errorf("泰拉记事社更新列表格式无效")
	}
	out.HasNext = page < len(topics)
	return out, nil
}

func (source) Search(env *sdk.Env, q sdk.SearchQuery) (sdk.MangaPage, error) {
	return listing(env, q.Page, strings.ToLower(strings.TrimSpace(q.Query)))
}

func comicAt(env *sdk.Env, path string) (comic, error) {
	id, ok := strings.CutPrefix(path, api+"/")
	if !ok || !idPattern.MatchString(id) {
		return comic{}, fmt.Errorf("泰拉记事社作品路径无效")
	}
	c, err := get[comic](env, path)
	if err != nil {
		return comic{}, err
	}
	if c.ID != id || strings.TrimSpace(c.Title) == "" {
		return comic{}, fmt.Errorf("泰拉记事社作品资料不匹配")
	}
	return c, nil
}

func (source) Details(env *sdk.Env, path string) (sdk.Manga, error) {
	c, err := comicAt(env, path)
	if err != nil {
		return sdk.Manga{}, err
	}
	m := c.manga("")
	return m, nil
}

func (source) Chapters(env *sdk.Env, path string) ([]sdk.Chapter, error) {
	c, err := comicAt(env, path)
	if err != nil {
		return nil, err
	}
	if c.Episodes == nil {
		return nil, fmt.Errorf("泰拉记事社作品缺少章节列表")
	}
	out := make([]sdk.Chapter, 0, len(*c.Episodes))
	seen := make(map[string]bool)
	for _, e := range *c.Episodes {
		if !idPattern.MatchString(e.ID) || strings.TrimSpace(e.Name) == "" || seen[e.ID] {
			continue
		}
		seen[e.ID] = true
		label := strings.TrimSpace(e.Short)
		switch e.Type {
		case 2:
			label = "番外"
		case 3:
			label = "贺图"
		case 4:
			label = "公告"
		}
		ch := sdk.Chapter{URL: path + "/episode/" + e.ID, Name: strings.TrimSpace(label + " " + e.Name)}
		if e.Published > 0 {
			ch.UploadedAt = time.Unix(e.Published, 0).UTC()
		}
		out = append(out, ch)
	}
	if len(*c.Episodes) > 0 && len(out) == 0 {
		return nil, fmt.Errorf("泰拉记事社章节列表格式无效")
	}
	return out, nil
}

func (source) Pages(env *sdk.Env, path string) ([]sdk.Page, error) {
	tail, ok := strings.CutPrefix(path, api+"/")
	c, e, split := strings.Cut(tail, "/episode/")
	if !ok || !split || !idPattern.MatchString(c) || !idPattern.MatchString(e) {
		return nil, fmt.Errorf("泰拉记事社章节路径无效")
	}
	info, err := get[episode](env, path)
	if err != nil {
		return nil, err
	}
	n := len(info.Pages)
	if n == 0 || n > maxPages {
		return nil, fmt.Errorf("泰拉记事社章节没有可用公开图片，或超过单次页数上限")
	}
	out := make([]sdk.Page, 0, n)
	for i := 1; i <= n; i++ {
		p, err := get[struct {
			URL string `json:"url"`
		}](env, path+"/page?pageNum="+strconv.Itoa(i))
		if err != nil {
			return nil, err
		}
		u := cdn(p.URL)
		if u == "" {
			return nil, fmt.Errorf("泰拉记事社第 %d 页未返回允许的公开图片", i)
		}
		out = append(out, sdk.Page{URL: u})
	}
	return out, nil
}
