// Command copymanga is the Shiki source for 拷贝漫画 (CopyManga).
//
// Ported from aar0u/manga-extensions src/zh/copy3000 (Apache-2.0), a fork of
// keiyoushi/extensions-source. Changes from the original: rewritten in Go
// against the Shiki SDK; the mirror is a preference instead of a build-time
// list; the keyword filter that hides chapters is left out, because chapter
// lists are shared by every user and hiding belongs in the reader.
//
// Manga and chapter URLs keep the extension's forms, "/comic/<pathWord>" and
// "<pathWord>/chapter/<uuid>", so manga backed up from Mihon resolve
// unchanged. Both read only the trailing path words, as the extension does.
package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/MERURUXD/shiki/sdk"
)

const (
	pageSize        = 21
	chapterPageSize = 500
	commentsPref    = "comments"
	commentsReverse = "comments_reverse"
	commentsBlock   = "comments_block"

	// The chapter API caps mobile user agents at five pages.
	userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/113.0.0.0 Safari/537.36"
)

// icon is a plain geometric mark, not the site's logo; icons.go draws it.
//
//go:embed icon.png
var icon []byte

func init() {
	sdk.Register(sdk.Plugin{ID: "copymanga", Version: "1.3.1", Sources: []sdk.Source{source{}}, Icon: icon})
}

func main() {}

type source struct{}

var mirrors = []sdk.Option{
	{Value: "www.copy3000.com", Name: "copy3000.com"},
	{Value: "www.copy4000.com", Name: "copy4000.com"},
	{Value: "www.copy5000.com", Name: "copy5000.com"},
}

var sortFilter = sdk.Field{Key: "ordering", Type: sdk.FieldSelect, Name: "排序（搜索时无效）", Options: []sdk.Option{
	{Value: "-popular", Name: "熱度"},
	{Value: "-datetime_updated", Name: "更新時間"},
}}

func (source) Info() sdk.SourceInfo {
	var hosts []string
	for _, m := range mirrors {
		hosts = append(hosts, apiHost(m.Value))
	}
	return sdk.SourceInfo{
		Key: "copymanga", Name: "拷贝漫画", Lang: "zh", ContentRating: sdk.RatingMixed, NSFW: true,
		// Export to Copy3000. A host that understands this separate alias
		// can also adopt old Copy20 rows and normalize their UUID paths.
		MihonIDs: []int64{7238667504044899585},
		MihonImportAliases: []sdk.MihonImportAlias{
			{ID: 6696312508930833206, ChapterURLRule: sdk.MihonChapterComicUUIDPath},
		},
		Hosts:     hosts,
		RateLimit: 10,
		// Covers are fetched with the API's user agent, as Mihon does.
		ImageHeaders: map[string]string{"User-Agent": userAgent},
		HasLatest:    true,
		Filters:      []sdk.Field{sortFilter},
		Preferences: []sdk.Field{
			{Key: "mirror", Type: sdk.FieldSelect, Name: "线路",
				Summary: "访问不了时换一个", Options: mirrors},
			{Key: commentsPref, Type: sdk.FieldToggle, Name: "章末吐槽页",
				Summary: "在每话末尾附加一页读者吐槽；修改后对未缓存的章节立即生效。"},
			{Key: commentsReverse, Type: sdk.FieldToggle, Name: "倒序显示吐槽",
				Summary: "反转章末吐槽的原始顺序。"},
			{Key: commentsBlock, Type: sdk.FieldText, Name: "吐槽屏蔽正则",
				Summary: "隐藏匹配的吐槽（Go/RE2 语法）；留空或无效时不屏蔽。"},
		},
	}
}

func apiHost(mirror string) string { return "api." + strings.TrimPrefix(mirror, "www.") }

func header() map[string]string {
	return map[string]string{
		"User-Agent": userAgent,
		"Accept":     "application/json",
		"Origin":     "https://copy20.com",
		"Version":    "2025.05.09",
		"Platform":   "1",
		"Region":     "0",
		"Webp":       "1",
	}
}

// get fetches an API path and decodes its "results" into v.
func get(env *sdk.Env, path string, q url.Values, v any) error {
	if q == nil {
		q = url.Values{}
	}
	q.Set("_update", "true")
	u := "https://" + apiHost(env.Pref("mirror")) + "/api/v3/" + path + "?" + q.Encode()
	var r struct {
		Code    int             `json:"code"`
		Message string          `json:"message"`
		Results json.RawMessage `json:"results"`
	}
	if err := env.GetJSON(u, header(), &r); err != nil {
		return err
	}
	if len(r.Results) == 0 || string(r.Results) == "null" {
		if r.Message != "" {
			return errors.New(r.Message)
		}
		return fmt.Errorf("no results from %s", path)
	}
	if err := json.Unmarshal(r.Results, v); err != nil {
		return fmt.Errorf("decode %s: %w", path, err)
	}
	return nil
}

type pageResult[T any] struct {
	Total  int `json:"total"`
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
	List   []T `json:"list"`
}

func (p pageResult[T]) hasNext() bool { return p.Offset+p.Limit < p.Total }

type named struct {
	Name string `json:"name"`
}

func names(ns []named) []string {
	out := make([]string, 0, len(ns))
	for _, n := range ns {
		out = append(out, n.Name)
	}
	return out
}

// comic is a manga as listings give it.
type comic struct {
	Name     string  `json:"name"`
	PathWord string  `json:"path_word"`
	Cover    string  `json:"cover"`
	Author   []named `json:"author"`
	Theme    []named `json:"theme"`
}

func (c comic) manga(mirror string) sdk.Manga {
	return sdk.Manga{
		URL: "/comic/" + c.PathWord, Title: c.Name, Author: strings.Join(names(c.Author), ", "),
		Genres: names(c.Theme), ThumbnailURL: c.Cover,
		WebURL: "https://" + mirror + "/comic/" + url.PathEscape(c.PathWord),
	}
}

// detailComic is a manga as its detail page gives it.
type detailComic struct {
	comic
	Brief  string `json:"brief"`
	Status struct {
		Value *int `json:"value"`
	} `json:"status"`
}

func (c detailComic) manga(mirror string) sdk.Manga {
	m := c.comic.manga(mirror)
	m.Description = c.Brief
	if v := c.Status.Value; v != nil {
		switch *v {
		case 0:
			m.Status = sdk.StatusOngoing
		case 1:
			m.Status = sdk.StatusCompleted
		}
	}
	return m
}

func offset(page int) string { return strconv.Itoa((page - 1) * pageSize) }

func comicList(env *sdk.Env, page int, ordering string) (sdk.MangaPage, error) {
	q := url.Values{"free_type": {"1"}, "limit": {strconv.Itoa(pageSize)}, "offset": {offset(page)}, "ordering": {ordering}}
	return listing[comic](env, "comics", q, func(c comic) comic { return c })
}

func listing[T any](env *sdk.Env, path string, q url.Values, pick func(T) comic) (sdk.MangaPage, error) {
	var p pageResult[T]
	if err := get(env, path, q, &p); err != nil {
		return sdk.MangaPage{}, err
	}
	out := sdk.MangaPage{HasNext: p.hasNext()}
	for _, it := range p.List {
		out.Manga = append(out.Manga, pick(it).manga(env.Pref("mirror")))
	}
	return out, nil
}

func (source) Popular(env *sdk.Env, page int) (sdk.MangaPage, error) {
	return comicList(env, page, "-popular")
}

func (source) Latest(env *sdk.Env, page int) (sdk.MangaPage, error) {
	q := url.Values{"limit": {strconv.Itoa(pageSize)}, "offset": {offset(page)}}
	return listing(env, "update/newest", q, func(it struct {
		Comic comic `json:"comic"`
	}) comic {
		return it.Comic
	})
}

func (source) Search(env *sdk.Env, q sdk.SearchQuery) (sdk.MangaPage, error) {
	if strings.TrimSpace(q.Query) == "" {
		ordering := q.Filters[sortFilter.Key]
		if ordering == "" {
			ordering = sortFilter.Options[0].Value
		}
		return comicList(env, q.Page, ordering)
	}
	v := url.Values{"limit": {strconv.Itoa(pageSize)}, "offset": {offset(q.Page)}, "q": {q.Query}, "q_type": {""}}
	return listing(env, "search/comic", v, func(c comic) comic { return c })
}

// pathWord reads a manga's path word: the last segment of its URL.
func pathWord(mangaURL string) (string, error) {
	pw := mangaURL[strings.LastIndexByte(mangaURL, '/')+1:]
	if pw == "" || strings.ContainsAny(pw, "?#") {
		return "", fmt.Errorf("not a 拷贝漫画 manga URL: %q", mangaURL)
	}
	return pw, nil
}

type group struct {
	PathWord string `json:"path_word"`
	Name     string `json:"name"`
}

type detail struct {
	Comic  detailComic `json:"comic"`
	Groups orderedJSON `json:"groups"`
}

func getDetail(env *sdk.Env, mangaURL string) (string, detail, error) {
	pw, err := pathWord(mangaURL)
	if err != nil {
		return "", detail{}, err
	}
	var d detail
	err = get(env, "comic2/"+url.PathEscape(pw), nil, &d)
	return pw, d, err
}

func (source) Details(env *sdk.Env, mangaURL string) (sdk.Manga, error) {
	_, d, err := getDetail(env, mangaURL)
	if err != nil {
		return sdk.Manga{}, err
	}
	return d.Comic.manga(env.Pref("mirror")), nil
}

type chapterInfo struct {
	UUID          string  `json:"uuid"`
	Name          string  `json:"name"`
	Index         int     `json:"index"`
	ComicPathWord string  `json:"comic_path_word"`
	GroupPathWord *string `json:"group_path_word"`
	Created       string  `json:"datetime_created"`
}

// siteZone is where the site's dates are local.
var siteZone = time.FixedZone("CST", 8*3600)

// Chapters lists each group, in the site's group order, newest first
// within a group.
func (source) Chapters(env *sdk.Env, mangaURL string) ([]sdk.Chapter, error) {
	pw, d, err := getDetail(env, mangaURL)
	if err != nil {
		return nil, err
	}
	var groups []group
	if err := d.Groups.each(func(raw json.RawMessage) error {
		var g group
		if err := json.Unmarshal(raw, &g); err != nil {
			return err
		}
		groups = append(groups, g)
		return nil
	}); err != nil {
		return nil, fmt.Errorf("decode groups: %w", err)
	}
	var out []sdk.Chapter
	for _, g := range groups {
		var chs []chapterInfo
		for off := 0; ; off += chapterPageSize {
			var p pageResult[chapterInfo]
			q := url.Values{"limit": {strconv.Itoa(chapterPageSize)}, "offset": {strconv.Itoa(off)}}
			if err := get(env, "comic/"+url.PathEscape(pw)+"/group/"+url.PathEscape(g.PathWord)+"/chapters", q, &p); err != nil {
				return nil, err
			}
			chs = append(chs, p.List...)
			if !p.hasNext() || len(p.List) == 0 {
				break
			}
		}
		slices.SortStableFunc(chs, func(a, b chapterInfo) int { return b.Index - a.Index })
		for _, c := range chs {
			ch := sdk.Chapter{URL: c.ComicPathWord + "/chapter/" + c.UUID, Name: c.Name}
			if c.GroupPathWord != nil && *c.GroupPathWord != "default" {
				ch.Scanlator = g.Name
			}
			if t, err := time.ParseInLocation(time.DateOnly, c.Created, siteZone); err == nil {
				ch.UploadedAt = t
			}
			out = append(out, ch)
		}
	}
	return out, nil
}

// chapterPath reads "<pathWord>/chapter/<uuid>" off the end of a chapter URL.
func chapterPath(chapterURL string) (pw, uuid string, err error) {
	parts := strings.Split(chapterURL, "/")
	n := len(parts)
	if n < 3 || parts[n-2] != "chapter" || parts[n-3] == "" || parts[n-1] == "" {
		return "", "", fmt.Errorf("not a 拷贝漫画 chapter URL: %q", chapterURL)
	}
	return parts[n-3], parts[n-1], nil
}

func (source) Pages(env *sdk.Env, chapterURL string) ([]sdk.Page, error) {
	pw, uuid, err := chapterPath(chapterURL)
	if err != nil {
		return nil, err
	}
	var r struct {
		Chapter struct {
			Contents []struct {
				URL string `json:"url"`
			} `json:"contents"`
			Words []int `json:"words"`
		} `json:"chapter"`
	}
	if err := get(env, "comic/"+url.PathEscape(pw)+"/chapter2/"+url.PathEscape(uuid), nil, &r); err != nil {
		return nil, err
	}
	// Page order is in "words", not in the order of "contents": chapters
	// spliced from several sources come back shuffled.
	type page struct {
		url  string
		word int
	}
	n := min(len(r.Chapter.Contents), len(r.Chapter.Words))
	ps := make([]page, n)
	for i := range n {
		ps[i] = page{r.Chapter.Contents[i].URL, r.Chapter.Words[i]}
	}
	slices.SortStableFunc(ps, func(a, b page) int { return a.word - b.word })
	out := make([]sdk.Page, n)
	for i, p := range ps {
		out[i] = sdk.Page{URL: p.url}
	}
	if env.Pref(commentsPref) == "true" {
		if comments, err := chapterComments(env, uuid); err == nil {
			out = append(out, sdk.Page{Text: &sdk.TextPage{Title: "章末吐槽：", Lines: comments}})
		}
	}
	return out, nil
}

func chapterComments(env *sdk.Env, uuid string) ([]string, error) {
	type roastItem struct {
		Comment string `json:"comment"`
		Roast   string `json:"roast"`
	}
	var p pageResult[roastItem]
	q := url.Values{"chapter_id": {uuid}, "limit": {"100"}, "offset": {"0"}}
	if err := get(env, "roasts", q, &p); err != nil {
		return nil, err
	}
	var block *regexp.Regexp
	if pattern := env.Pref(commentsBlock); pattern != "" {
		block, _ = regexp.Compile(pattern)
	}
	var out []string
	for _, it := range p.List {
		text := strings.TrimSpace(it.Comment)
		if text == "" {
			text = strings.TrimSpace(it.Roast)
		}
		if text != "" && (block == nil || !block.MatchString(text)) {
			out = append(out, text)
		}
	}
	if len(out) == 0 {
		return []string{"没有吐槽"}, nil
	}
	if env.Pref(commentsReverse) == "true" {
		slices.Reverse(out)
	}
	return out, nil
}

// orderedJSON is a JSON object kept as written, so its members can be
// visited in the site's order; Go maps would lose it.
type orderedJSON json.RawMessage

func (o *orderedJSON) UnmarshalJSON(b []byte) error {
	*o = append((*o)[:0], b...)
	return nil
}

func (o orderedJSON) each(fn func(json.RawMessage) error) error {
	if len(o) == 0 || string(o) == "null" {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(o))
	if t, err := dec.Token(); err != nil {
		return err
	} else if t != json.Delim('{') {
		return fmt.Errorf("want an object, got %v", t)
	}
	for dec.More() {
		if _, err := dec.Token(); err != nil { // member name
			return err
		}
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return err
		}
		if err := fn(v); err != nil {
			return err
		}
	}
	return nil
}
