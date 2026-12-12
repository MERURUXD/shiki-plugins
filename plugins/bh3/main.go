// Command bh3 serves public works from the official 《崩坏3》 comic site.
// Ported from Apache-2.0 Keiyoushi src/zh/bh3 and rewritten for Shiki.
package main

import (
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/MERURUXD/shiki/sdk"
)

const base = "https://comic.bh3.com"
const cdn = "act-webstatic.mihoyo.com"

var (
	anchors = regexp.MustCompile(`(?is)<a\b([^>]*)>(.*?)</a\s*>`)
	tagRe   = regexp.MustCompile(`(?is)<(/?)([a-z][a-z0-9:-]*)(\s[^>]*)?\s*>`)
	attrRe  = regexp.MustCompile(`(?is)(?:^|\s)([a-z][a-z0-9_:-]*)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s<>"'=]+))`)
	entryRe = regexp.MustCompile(`^javascript:enterBookApp\(.*[, ]'(/book/[0-9]+)'\)$`)
)

type source struct{}

var _ sdk.Source = source{}

func main() {}

func init() { sdk.Register(sdk.Plugin{ID: "bh3", Version: "1.0.1", Sources: []sdk.Source{source{}}}) }

func (source) Info() sdk.SourceInfo {
	return sdk.SourceInfo{Key: "bh3", Name: "《崩坏3》IP站", Lang: "zh", ContentRating: sdk.RatingSafe,
		Hosts: []string{"comic.bh3.com", cdn}, RateLimit: 1}
}

func attrs(s string) map[string]string {
	out := make(map[string]string)
	for _, m := range attrRe.FindAllStringSubmatch(s, -1) {
		v := m[2]
		if v == "" {
			v = m[3]
		}
		if v == "" {
			v = m[4]
		}
		out[strings.ToLower(m[1])] = html.UnescapeString(v)
	}
	return out
}

func hasClass(a map[string]string, cls string) bool {
	return slices.Contains(strings.Fields(a["class"]), cls)
}

func plain(s string) string {
	return strings.Join(strings.Fields(html.UnescapeString(tagRe.ReplaceAllString(s, " "))), " ")
}

// textClass captures the text of a class-matched container, retaining
// nesting so the site's empty inline title button cannot end the text early.
func textClass(s, name, cls string) string {
	depth, start := 0, 0
	for _, m := range tagRe.FindAllStringSubmatchIndex(s, -1) {
		if !strings.EqualFold(s[m[4]:m[5]], name) {
			continue
		}
		closes := m[2] != m[3]
		if depth > 0 {
			if closes {
				depth--
				if depth == 0 {
					return plain(s[start:m[0]])
				}
			} else {
				depth++
			}
		} else if !closes && m[6] >= 0 && hasClass(attrs(s[m[6]:m[7]]), cls) {
			start, depth = m[1], 1
		}
	}
	return ""
}

func getPage(env *sdk.Env, path string) (string, error) {
	r, err := env.Fetch(&sdk.Request{URL: base + path, Header: map[string]string{"Accept": "text/html"}})
	if err != nil {
		return "", err
	}
	if u, e := url.Parse(r.URL); r.URL != "" && (e != nil || u.Scheme != "https" || u.Host != "comic.bh3.com" || u.User != nil ||
		(!strings.HasPrefix(u.Path, "/book/") && u.Path != "/book")) {
		return "", fmt.Errorf("崩坏3漫画页面重定向到未支持的位置")
	}
	return string(r.Body), nil
}

func imageLink(s string) string {
	u, err := url.Parse(s)
	if err != nil || s == "" || u.User != nil || u.Fragment != "" {
		return ""
	}
	if u.Host == cdn && u.Scheme == "" {
		u.Scheme = "https"
	}
	if u.Scheme != "https" || u.Host != cdn || !strings.HasPrefix(u.Path, "/new_static_v2/comic/") {
		return ""
	}
	return u.String()
}

func cover(s, cls string) string {
	for _, m := range tagRe.FindAllStringSubmatch(s, -1) {
		if m[1] != "" || !strings.EqualFold(m[2], "img") {
			continue
		}
		a := attrs(m[3])
		if cls == "" || hasClass(a, cls) {
			return imageLink(a["src"])
		}
	}
	return ""
}

func positiveID(s string) (int, bool) {
	n, e := strconv.ParseInt(s, 10, 32)
	return int(n), e == nil && n > 0 && strconv.FormatInt(n, 10) == s
}

func bookPath(p string) (int, bool) {
	s, ok := strings.CutPrefix(p, "/book/")
	if !ok {
		return 0, false
	}
	return positiveID(s)
}

func (source) Popular(env *sdk.Env, page int) (sdk.MangaPage, error) {
	out := sdk.MangaPage{Manga: []sdk.Manga{}}
	if page > 1 {
		return out, nil
	}
	body, err := getPage(env, "/book")
	if err != nil {
		return out, err
	}
	seen := make(map[string]bool)
	for _, m := range anchors.FindAllStringSubmatch(body, -1) {
		path := attrs(m[1])["href"]
		if j := entryRe.FindStringSubmatch(path); j != nil {
			path = j[1]
		}
		if _, ok := bookPath(path); !ok || seen[path] {
			continue
		}
		title := textClass(m[2], "div", "container-title")
		if title == "" {
			continue
		}
		seen[path] = true
		out.Manga = append(out.Manga, sdk.Manga{URL: path, Title: title, ThumbnailURL: cover(m[2], ""), WebURL: base + path})
	}
	if len(out.Manga) == 0 {
		return out, fmt.Errorf("崩坏3漫画目录中没有可识别的作品")
	}
	return out, nil
}

func (source) Latest(_ *sdk.Env, _ int) (sdk.MangaPage, error) {
	return sdk.MangaPage{}, sdk.ErrUnsupported
}

func (s source) Search(env *sdk.Env, q sdk.SearchQuery) (sdk.MangaPage, error) {
	out, err := s.Popular(env, q.Page)
	if err != nil {
		return out, err
	}
	query := strings.ToLower(strings.TrimSpace(q.Query))
	out.Manga = slices.DeleteFunc(out.Manga, func(m sdk.Manga) bool { return !strings.Contains(strings.ToLower(m.Title), query) })
	return out, nil
}

func (source) Details(env *sdk.Env, path string) (sdk.Manga, error) {
	if _, ok := bookPath(path); !ok {
		return sdk.Manga{}, fmt.Errorf("崩坏3漫画作品路径无效")
	}
	body, err := getPage(env, path)
	if err != nil {
		return sdk.Manga{}, err
	}
	title := textClass(body, "div", "title")
	if title == "" {
		return sdk.Manga{}, fmt.Errorf("崩坏3漫画页面中没有可识别的作品资料")
	}
	return sdk.Manga{URL: path, WebURL: base + path, Title: title, ThumbnailURL: cover(body, "cover"),
		Description: textClass(body, "div", "detail_info1")}, nil
}

type chapter struct {
	Book  json.Number `json:"bookid"`
	ID    json.Number `json:"chapterid"`
	Name  string      `json:"title"`
	Stamp string      `json:"timestamp"`
}

func (source) Chapters(env *sdk.Env, path string) ([]sdk.Chapter, error) {
	book, ok := bookPath(path)
	if !ok {
		return nil, fmt.Errorf("崩坏3漫画作品路径无效")
	}
	var data []chapter
	if err := env.GetJSON(base+path+"/get_chapter", map[string]string{"Accept": "application/json"}, &data); err != nil {
		return nil, err
	}
	if data == nil {
		return nil, fmt.Errorf("崩坏3漫画未返回有效章节列表")
	}
	out := make([]sdk.Chapter, 0, len(data))
	seen := make(map[int]bool)
	for _, c := range data {
		b, bookOK := positiveID(c.Book.String())
		id, idOK := positiveID(c.ID.String())
		if !bookOK || b != book || !idOK || strings.TrimSpace(c.Name) == "" || seen[id] {
			continue
		}
		seen[id] = true
		at, _ := time.ParseInLocation("2006-01-02 15:04:05", c.Stamp, time.FixedZone("UTC+08", 8*3600))
		out = append(out, sdk.Chapter{URL: path + "/" + strconv.Itoa(id), Name: c.Name, Number: sdk.Num(float64(id)), UploadedAt: at})
	}
	if len(data) > 0 && len(out) == 0 {
		return nil, fmt.Errorf("崩坏3漫画章节列表格式无效")
	}
	slices.SortFunc(out, func(a, b sdk.Chapter) int { return int(*b.Number - *a.Number) })
	return out, nil
}

func (source) Pages(env *sdk.Env, path string) ([]sdk.Page, error) {
	book, id, split := strings.Cut(strings.TrimPrefix(path, "/book/"), "/")
	_, bookOK := positiveID(book)
	_, chapterOK := positiveID(id)
	if !strings.HasPrefix(path, "/book/") || !split || !bookOK || !chapterOK {
		return nil, fmt.Errorf("崩坏3漫画章节路径无效")
	}
	body, err := getPage(env, path)
	if err != nil {
		return nil, err
	}
	var out []sdk.Page
	for _, m := range tagRe.FindAllStringSubmatch(body, -1) {
		if m[1] != "" || !strings.EqualFold(m[2], "img") {
			continue
		}
		a := attrs(m[3])
		if !hasClass(a, "comic_img") || !hasClass(a, "lazy") {
			continue
		}
		link := imageLink(a["data-original"])
		if link == "" {
			return nil, fmt.Errorf("崩坏3漫画章节含有不受支持的图片")
		}
		out = append(out, sdk.Page{URL: link})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("崩坏3漫画页面没有公开图片")
	}
	return out, nil
}
