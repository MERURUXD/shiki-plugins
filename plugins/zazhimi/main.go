// Command zazhimi ports Keiyoushi src/zh/zazhimi (Apache-2.0) to Shiki.
// Only the anonymous public catalog and reader API are used.
package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/MERURUXD/shiki/sdk"
)

const api = "https://android2026.zazhimi.net/api"
const legacyID int64 = 6466445276541048432

var digits = regexp.MustCompile(`^[1-9][0-9]{0,15}$`)

type source struct{}

func init() {
	sdk.Register(sdk.Plugin{ID: "zazhimi", Version: "1.0.1", Sources: []sdk.Source{source{}}})
}
func main() {}

var categories = sdk.Field{Key: "category", Name: "分类", Type: sdk.FieldSelect, Options: []sdk.Option{
	{Value: "6", Name: "女装服饰"}, {Value: "8", Name: "美妆美发"}, {Value: "9", Name: "时尚男士"},
	{Value: "10", Name: "娱乐明星"}, {Value: "127", Name: "手工制作"}, {Value: "168", Name: "居家生活"},
}}

func (source) Info() sdk.SourceInfo {
	return sdk.SourceInfo{Key: "zazhimi", Name: "杂志迷", Lang: "zh", ContentRating: sdk.RatingSafe, MihonIDs: []int64{legacyID},
		Hosts: []string{"android2026.zazhimi.net", "api.zazhimi.net", "img2020.zazhimi.net", "www.zazhimi.net"}, RateLimit: 2, Filters: []sdk.Field{categories}}
}

type item struct {
	ID      string `json:"magId"`
	Name    string `json:"magName"`
	Cover   string `json:"magCover"`
	Picture string `json:"magPic"`
}
type payload struct {
	Status   json.RawMessage `json:"status"`
	New      *[]item         `json:"new"`
	Magazine *[]item         `json:"magazine"`
	Content  *[]item         `json:"content"`
}

func fetch(env *sdk.Env, path string, query url.Values) (payload, error) {
	target := api + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	var p payload
	if err := env.GetJSON(target, map[string]string{"Accept": "application/json"}, &p); err != nil {
		return p, err
	}
	if s := string(p.Status); s != "200" && s != `"200"` {
		return p, fmt.Errorf("杂志迷: source did not return a successful API status")
	}
	return p, nil
}
func image(ref string) string {
	u, err := url.Parse(ref)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Fragment != "" || u.Path == "" ||
		!slices.Contains([]string{"android2026.zazhimi.net", "api.zazhimi.net", "img2020.zazhimi.net", "www.zazhimi.net"}, u.Hostname()) {
		return ""
	}
	return u.String()
}
func locator(id string) string { return "/show.php?a=" + id }
func identity(path string) (string, error) {
	id, ok := strings.CutPrefix(path, "/show.php?a=")
	if !ok || !digits.MatchString(id) {
		return "", fmt.Errorf("invalid 杂志迷 issue locator")
	}
	return id, nil
}
func manga(m item) sdk.Manga {
	title := strings.TrimSpace(m.Name)
	author, _, _ := strings.Cut(title, " ")
	cover := image(m.Cover)
	if cover == "" {
		cover = image(m.Picture)
	}
	return sdk.Manga{URL: locator(m.ID), Title: title, Author: author, ThumbnailURL: cover, Status: sdk.StatusCompleted}
}
func convert(rows *[]item) (sdk.MangaPage, error) {
	out := sdk.MangaPage{Manga: []sdk.Manga{}}
	if rows == nil {
		return out, fmt.Errorf("杂志迷: missing catalog payload")
	}
	seen := map[string]bool{}
	for _, m := range *rows {
		if !digits.MatchString(m.ID) || strings.TrimSpace(m.Name) == "" {
			return sdk.MangaPage{}, fmt.Errorf("杂志迷: invalid catalog item")
		}
		if seen[m.ID] {
			continue
		}
		seen[m.ID] = true
		out.Manga = append(out.Manga, manga(m))
	}
	// Upstream pages are 20 results. Do not keep paginating an empty/partial response.
	out.HasNext = len(*rows) >= 20
	return out, nil
}
func pagination(page int) url.Values {
	return url.Values{"p": {strconv.Itoa(max(page, 1))}, "s": {"20"}}
}
func (source) Popular(env *sdk.Env, page int) (sdk.MangaPage, error) {
	p, err := fetch(env, "/index.php", pagination(page))
	if err != nil {
		return sdk.MangaPage{}, err
	}
	return convert(p.New)
}
func (source) Latest(*sdk.Env, int) (sdk.MangaPage, error) {
	return sdk.MangaPage{}, sdk.ErrUnsupported
}
func (source) Search(env *sdk.Env, q sdk.SearchQuery) (sdk.MangaPage, error) {
	v, path := pagination(q.Page), "/search.php"
	if k := strings.TrimSpace(q.Query); k != "" {
		if len(k) > 256 {
			return sdk.MangaPage{}, fmt.Errorf("invalid 杂志迷 search text")
		}
		v.Set("k", k)
	} else {
		path = "/lists.php"
		v.Set("c", "6")
		for _, option := range categories.Options {
			if q.Filters["category"] == option.Value {
				v.Set("c", option.Value)
				break
			}
		}
		v.Set("m", "")
	}
	p, err := fetch(env, path, v)
	if err != nil {
		return sdk.MangaPage{}, err
	}
	return convert(p.Magazine)
}

func issue(env *sdk.Env, path string) ([]item, error) {
	id, err := identity(path)
	if err != nil {
		return nil, err
	}
	p, err := fetch(env, "/show.php", url.Values{"a": {id}})
	if err != nil {
		return nil, err
	}
	if p.Content == nil || len(*p.Content) == 0 {
		return nil, fmt.Errorf("杂志迷: no public issue pages")
	}
	if (*p.Content)[0].ID != id || strings.TrimSpace((*p.Content)[0].Name) == "" {
		return nil, fmt.Errorf("杂志迷: issue response does not match")
	}
	return *p.Content, nil
}
func (source) Details(env *sdk.Env, path string) (sdk.Manga, error) {
	ms, err := issue(env, path)
	if err != nil {
		return sdk.Manga{}, err
	}
	return manga(ms[0]), nil
}
func (source) Chapters(env *sdk.Env, path string) ([]sdk.Chapter, error) {
	if _, err := issue(env, path); err != nil {
		return nil, err
	}
	return []sdk.Chapter{{URL: path, Name: "全本", Number: sdk.Num(1)}}, nil
}
func (source) Pages(env *sdk.Env, path string) ([]sdk.Page, error) {
	ms, err := issue(env, path)
	if err != nil {
		return nil, err
	}
	out := make([]sdk.Page, 0, len(ms))
	for _, m := range ms {
		u := image(m.Picture)
		if u == "" {
			return nil, fmt.Errorf("杂志迷: a published page has no permitted image URL")
		}
		out = append(out, sdk.Page{URL: u})
	}
	return out, nil
}
