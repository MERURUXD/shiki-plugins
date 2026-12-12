// Command manhuashe is the Shiki port of Keiyoushi's 漫画社 source plumbing.
// Upstream: keiyoushi/extensions-source, src/zh/manhuashe (Apache-2.0).
// The port reads only directly published, anonymous HTML on the primary host.
package main

import (
	"bytes"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/MERURUXD/shiki/sdk"
	"golang.org/x/net/html"
)

const base = "https://www.311s.com"

const mihonID = 6230622879116184108

var (
	mangaPath   = regexp.MustCompile(`^/comic_([0-9]+)\.html$`)
	chapterPath = regexp.MustCompile(`^/chapter_([0-9]+)_[0-9]+\.html$`)
)

type source struct{}

func init() {
	sdk.Register(sdk.Plugin{ID: "manhuashe", Version: "1.0.1", Sources: []sdk.Source{source{}}})
}
func main() {}

func (source) Info() sdk.SourceInfo {
	return sdk.SourceInfo{Key: "manhuashe", Name: "漫画社", Lang: "zh", ContentRating: sdk.RatingMixed, NSFW: true,
		MihonIDs: []int64{mihonID}, HasLatest: true, RateLimit: 2,
		Hosts: []string{"www.311s.com", "comic.5um.net", "manhua.5um.net"}}
}

func attr(n *html.Node, key string) string {
	if n != nil {
		for _, a := range n.Attr {
			if a.Key == key {
				return a.Val
			}
		}
	}
	return ""
}
func hasClass(n *html.Node, class string) bool {
	return slices.Contains(strings.Fields(attr(n, "class")), class)
}
func nodes(n *html.Node, match func(*html.Node) bool) []*html.Node {
	var found []*html.Node
	if n == nil {
		return found
	}
	var walk func(*html.Node)
	walk = func(p *html.Node) {
		if p.Type == html.ElementNode && match(p) {
			found = append(found, p)
		}
		for c := p.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return found
}
func find(n *html.Node, kind, class string) *html.Node {
	choices := nodes(n, func(p *html.Node) bool { return (kind == "" || p.Data == kind) && (class == "" || hasClass(p, class)) })
	if len(choices) == 0 {
		return nil
	}
	return choices[0]
}
func plain(n *html.Node) string {
	if n == nil {
		return ""
	}
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(p *html.Node) {
		if p.Type == html.TextNode {
			b.WriteString(p.Data)
			return
		}
		for c := p.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return strings.Join(strings.Fields(b.String()), " ")
}

func resolve(at, ref string) *url.URL {
	if ref == "" {
		return nil
	}
	u, err := url.Parse(at)
	if err != nil {
		return nil
	}
	v, err := u.Parse(ref)
	if err != nil || v.Scheme != "https" || v.User != nil || v.Port() != "" || v.Fragment != "" {
		return nil
	}
	return v
}

func localPath(at, ref string, pattern *regexp.Regexp) string {
	u := resolve(at, ref)
	if u == nil || u.Hostname() != "www.311s.com" || u.RawQuery != "" || !pattern.MatchString(u.EscapedPath()) {
		return ""
	}
	return u.EscapedPath()
}

func image(at, ref string) string {
	u := resolve(at, ref)
	if u == nil || !slices.Contains([]string{"www.311s.com", "comic.5um.net", "manhua.5um.net"}, u.Hostname()) {
		return ""
	}
	return u.String()
}

func get(env *sdk.Env, path string) (*html.Node, error) {
	resp, err := env.Fetch(&sdk.Request{URL: base + path, Header: map[string]string{"Accept": "text/html"}})
	if err != nil {
		return nil, err
	}
	return html.Parse(bytes.NewReader(resp.Body))
}

func browse(env *sdk.Env, path string) (sdk.MangaPage, error) {
	out := sdk.MangaPage{Manga: []sdk.Manga{}}
	doc, err := get(env, path)
	if err != nil {
		return out, err
	}
	list := find(doc, "div", "comic-list")
	if list == nil {
		return out, fmt.Errorf("漫画社: missing catalog")
	}
	seen := map[string]bool{}
	for _, card := range nodes(list, func(p *html.Node) bool { return hasClass(p, "comic-item") }) {
		a := find(find(card, "h3", ""), "a", "")
		u := localPath(base+path, attr(a, "href"), mangaPath)
		title := plain(a)
		if u == "" || title == "" || seen[u] {
			continue
		}
		seen[u] = true
		out.Manga = append(out.Manga, sdk.Manga{URL: u, WebURL: base + u, Title: title,
			Author: plain(find(card, "", "comic-author")), ThumbnailURL: image(base+path, attr(find(card, "img", ""), "src"))})
	}
	if len(out.Manga) == 0 && find(list, "", "comic-item") != nil {
		return sdk.MangaPage{}, fmt.Errorf("漫画社: no recognizable catalog entries")
	}
	pager := find(doc, "div", "pagination")
	next := resolve(base+path, attr(find(pager, "a", "next"), "href"))
	current := resolve(base+path, attr(find(pager, "a", "on"), "href"))
	out.HasNext = len(out.Manga) > 0 && next != nil && next.Hostname() == "www.311s.com" && next.Path != "" && next.EscapedPath() != path && (current == nil || next.RequestURI() != current.RequestURI())
	return out, nil
}

func (source) Popular(env *sdk.Env, page int) (sdk.MangaPage, error) {
	return browse(env, "/category/order/hits/page/"+strconv.Itoa(max(1, page)))
}
func (source) Latest(env *sdk.Env, page int) (sdk.MangaPage, error) {
	return browse(env, "/category/order/addtime/page/"+strconv.Itoa(max(1, page)))
}
func (s source) Search(env *sdk.Env, q sdk.SearchQuery) (sdk.MangaPage, error) {
	term := strings.TrimSpace(q.Query)
	if term == "" {
		return s.Popular(env, q.Page)
	}
	if term == "." || term == ".." || len(term) > 180 {
		return sdk.MangaPage{}, fmt.Errorf("invalid 漫画社 search text")
	}
	return browse(env, "/search/"+url.PathEscape(term)+"/"+strconv.Itoa(max(1, q.Page)))
}

func (source) Details(env *sdk.Env, mangaURL string) (sdk.Manga, error) {
	if !mangaPath.MatchString(mangaURL) {
		return sdk.Manga{}, fmt.Errorf("invalid 漫画社 manga path")
	}
	doc, err := get(env, mangaURL)
	if err != nil {
		return sdk.Manga{}, err
	}
	meta := find(doc, "div", "comic-meta-info")
	title := plain(find(meta, "h1", ""))
	if title == "" {
		return sdk.Manga{}, fmt.Errorf("漫画社: missing title")
	}
	m := sdk.Manga{URL: mangaURL, WebURL: base + mangaURL, Title: title,
		ThumbnailURL: image(base+mangaURL, attr(find(find(doc, "div", "comic-cover-large"), "img", ""), "src")),
		Description:  plain(find(find(doc, "div", "comic-description"), "p", ""))}
	for _, x := range nodes(find(meta, "div", "comic-stats"), func(p *html.Node) bool { return hasClass(p, "stat-item") }) {
		if a, ok := strings.CutPrefix(plain(x), "作者："); ok {
			m.Author = strings.TrimSpace(a)
			break
		}
	}
	if tags := find(meta, "div", "comic-tags"); tags != nil {
		m.Genres = []string{}
		for _, t := range nodes(tags, func(p *html.Node) bool { return p.Data == "span" }) {
			switch p := plain(t); p {
			case "连载", "连载中":
				m.Status = sdk.StatusOngoing
			case "完结", "已完结":
				m.Status = sdk.StatusCompleted
			default:
				m.Genres = append(m.Genres, strings.Fields(p)...)
			}
		}
	}
	return m, nil
}

func (source) Chapters(env *sdk.Env, mangaURL string) ([]sdk.Chapter, error) {
	m := mangaPath.FindStringSubmatch(mangaURL)
	if m == nil {
		return nil, fmt.Errorf("invalid 漫画社 manga path")
	}
	doc, err := get(env, mangaURL)
	if err != nil {
		return nil, err
	}
	lists := nodes(doc, func(p *html.Node) bool { return attr(p, "id") == "chapter-list" })
	if len(lists) == 0 {
		return nil, fmt.Errorf("漫画社: missing chapter list")
	}
	out := []sdk.Chapter{}
	seen := map[string]bool{}
	items := nodes(lists[0], func(p *html.Node) bool { return hasClass(p, "chapter-item") })
	for _, item := range items {
		a := find(item, "a", "")
		u := localPath(base+mangaURL, attr(a, "href"), chapterPath)
		parts := chapterPath.FindStringSubmatch(u)
		if parts == nil || parts[1] != m[1] || plain(a) == "" || seen[u] {
			continue
		}
		seen[u] = true
		out = append(out, sdk.Chapter{URL: u, Name: plain(a)})
	}
	if len(out) == 0 && len(items) > 0 {
		return nil, fmt.Errorf("漫画社: no recognizable chapters")
	}
	slices.Reverse(out)
	return out, nil
}

func (source) Pages(env *sdk.Env, chapterURL string) ([]sdk.Page, error) {
	if !chapterPath.MatchString(chapterURL) {
		return nil, fmt.Errorf("invalid 漫画社 chapter path")
	}
	doc, err := get(env, chapterURL)
	if err != nil {
		return nil, err
	}
	images := nodes(find(doc, "div", "comic-content"), func(p *html.Node) bool { return p.Data == "img" })
	if len(images) == 0 {
		return nil, fmt.Errorf("漫画社: public pages unavailable")
	}
	out := make([]sdk.Page, 0, len(images))
	for _, n := range images {
		u := image(base+chapterURL, attr(n, "src"))
		if u == "" {
			return nil, fmt.Errorf("漫画社: unexpected published page address")
		}
		out = append(out, sdk.Page{URL: u})
	}
	return out, nil
}
