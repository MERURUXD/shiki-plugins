// Ported from keiyoushi/extensions-source src/zh/woaimanhua (Apache-2.0).
// Changes: rewritten for Shiki; anonymous public chapters only, no login,
// no VIP, and no use of site mirrors. Manga/chapter paths stay domain-relative.
package main

import (
	"bytes"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/MERURUXD/shiki/sdk"
	"golang.org/x/net/html"
)

const base = "https://www.woimh.com"

var (
	origin, _   = url.Parse(base)
	bookPath    = regexp.MustCompile(`^/book/[A-Za-z0-9_-]+/?$`)
	chapterPath = regexp.MustCompile(`^/chapter/[A-Za-z0-9_-]+/?$`)
)

type source struct{}

func init() {
	sdk.Register(sdk.Plugin{ID: "woaimanhua", Version: "1.0.1", Sources: []sdk.Source{source{}}})
}
func main() {}

func (source) Info() sdk.SourceInfo {
	return sdk.SourceInfo{Key: "woaimanhua", Name: "我爱漫画", Lang: "zh", ContentRating: sdk.RatingSafe, Hosts: []string{"www.woimh.com", "woimh.com", "tu.petatt.cn"}, RateLimit: 1, HasLatest: true}
}

func attr(n *html.Node, key string) string {
	if n != nil {
		for _, a := range n.Attr {
			if a.Namespace == "" && a.Key == key {
				return a.Val
			}
		}
	}
	return ""
}
func hasClass(n *html.Node, class string) bool {
	return slices.Contains(strings.Fields(attr(n, "class")), class)
}
func isTag(n *html.Node, tag string) bool {
	return n != nil && n.Type == html.ElementNode && n.Data == tag
}
func pick(n *html.Node, match func(*html.Node) bool) []*html.Node {
	var out []*html.Node
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n == nil {
			return
		}
		if match(n) {
			out = append(out, n)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			visit(c)
		}
	}
	visit(n)
	return out
}
func first(n *html.Node, match func(*html.Node) bool) *html.Node {
	for _, v := range pick(n, match) {
		return v
	}
	return nil
}
func tag(n *html.Node, name string) *html.Node {
	return first(n, func(n *html.Node) bool { return isTag(n, name) })
}
func byClass(n *html.Node, class string) *html.Node {
	return first(n, func(n *html.Node) bool { return hasClass(n, class) })
}
func text(n *html.Node) string {
	var b strings.Builder
	for _, v := range pick(n, func(n *html.Node) bool { return n.Type == html.TextNode }) {
		b.WriteString(v.Data)
	}
	return strings.TrimSpace(b.String())
}
func siteHost(h string) bool { return h == "www.woimh.com" || h == "woimh.com" }

func localPath(raw string, pattern *regexp.Regexp) string {
	u, err := origin.Parse(strings.TrimSpace(raw))
	if err != nil || !siteHost(u.Host) || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") ||
		u.RawQuery != "" || u.Fragment != "" || !pattern.MatchString(u.EscapedPath()) {
		return ""
	}
	return u.EscapedPath()
}
func coverURL(raw string) string { return imageURL(raw, origin) }
func imageURL(raw string, relative *url.URL) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	u, err := relative.Parse(strings.TrimSpace(raw))
	if err != nil || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") ||
		(!siteHost(u.Host) && u.Host != "tu.petatt.cn") || u.Path == "" || u.Path == "/" {
		return ""
	}
	u.Scheme, u.Fragment = "https", ""
	return u.String()
}
func document(env *sdk.Env, path string) (*html.Node, error) {
	r, err := env.Fetch(&sdk.Request{URL: base + path, Header: map[string]string{"Accept": "text/html"}})
	if err != nil {
		return nil, err
	}
	if r.URL != "" {
		u, err := url.Parse(r.URL)
		if err != nil || u.Scheme != "https" || !siteHost(u.Host) || u.User != nil || strings.Contains(strings.ToLower(u.Path), "login") {
			return nil, fmt.Errorf("woaimanhua: public page unavailable")
		}
	}
	d, err := html.Parse(bytes.NewReader(r.Body))
	if err != nil {
		return nil, err
	}
	title := text(tag(d, "title"))
	if strings.Contains(title, "用户登录") || strings.Contains(title, "用戶登入") {
		return nil, fmt.Errorf("woaimanhua: this page requires sign-in")
	}
	return d, nil
}

func onePage(env *sdk.Env, p int, request, selector string) (sdk.MangaPage, error) {
	if p != 1 {
		return sdk.MangaPage{}, nil
	}
	d, err := document(env, request)
	if err != nil {
		return sdk.MangaPage{}, err
	}
	var out sdk.MangaPage
	var links []*html.Node
	switch selector {
	case "rank":
		rank := first(d, func(n *html.Node) bool { return attr(n, "id") == "rankList_2" })
		if rank == nil {
			return out, fmt.Errorf("woaimanhua: ranking markup missing")
		}
		for c := rank.FirstChild; c != nil; c = c.NextSibling {
			if isTag(c, "a") {
				links = append(links, c)
			}
		}
		if len(links) == 0 {
			return out, fmt.Errorf("woaimanhua: ranking contains no books")
		}
	case "search":
		list := byClass(d, "book-list")
		if list == nil {
			return out, fmt.Errorf("woaimanhua: search results markup missing")
		}
		for _, item := range pick(list, func(n *html.Node) bool { return hasClass(n, "book-list-cover") }) {
			links = append(links, tag(item, "a"))
		}
	}
	seen := map[string]bool{}
	for _, a := range links {
		id := localPath(attr(a, "href"), bookPath)
		name := strings.TrimSpace(attr(a, "title"))
		if name == "" {
			name = text(a)
		}
		if id == "" || name == "" {
			return sdk.MangaPage{}, fmt.Errorf("woaimanhua: invalid book entry")
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		out.Manga = append(out.Manga, sdk.Manga{URL: id, Title: name, WebURL: base + id, ThumbnailURL: coverURL(attr(tag(a, "img"), "data-original"))})
	}
	return out, nil
}

func (source) Popular(env *sdk.Env, p int) (sdk.MangaPage, error) {
	return onePage(env, p, "/rank", "rank")
}
func (source) Latest(env *sdk.Env, p int) (sdk.MangaPage, error) { return bookList(env, p, true) }
func (source) Search(env *sdk.Env, q sdk.SearchQuery) (sdk.MangaPage, error) {
	f := strings.TrimSpace(q.Query)
	if f == "" {
		return bookList(env, q.Page, false)
	}
	return onePage(env, q.Page, "/search?"+url.Values{"keyword": {f}}.Encode(), "search")
}
func bookList(env *sdk.Env, p int, latest bool) (sdk.MangaPage, error) {
	q := url.Values{"tag": {"全部"}, "area": {"-1"}, "end": {"-1"}, "page": {strconv.Itoa(max(p, 1))}}
	if latest {
		q.Set("last", "1")
	}
	d, err := document(env, "/booklist?"+q.Encode())
	if err != nil {
		return sdk.MangaPage{}, err
	}
	out := sdk.MangaPage{HasNext: first(d, func(n *html.Node) bool {
		return isTag(n, "a") && hasClass(n, "paginate-btn") && attr(n, "title") == "下一页"
	}) != nil}
	for _, item := range pick(d, func(n *html.Node) bool { return isTag(n, "li") && byClass(n, "manga-list-2-cover") != nil }) {
		title := byClass(item, "manga-list-2-title")
		id := localPath(attr(tag(title, "a"), "href"), bookPath)
		if id == "" || text(title) == "" {
			return sdk.MangaPage{}, fmt.Errorf("woaimanhua: invalid latest/catalog entry")
		}
		out.Manga = append(out.Manga, sdk.Manga{URL: id, Title: text(title), WebURL: base + id, ThumbnailURL: coverURL(attr(tag(item, "img"), "data-original"))})
	}
	if len(out.Manga) == 0 {
		return sdk.MangaPage{}, fmt.Errorf("woaimanhua: catalog contains no recognized books")
	}
	return out, nil
}
func bookDocument(env *sdk.Env, id string) (*html.Node, error) {
	if !bookPath.MatchString(id) {
		return nil, fmt.Errorf("woaimanhua: invalid book path")
	}
	return document(env, id)
}
func (source) Details(env *sdk.Env, id string) (sdk.Manga, error) {
	d, err := bookDocument(env, id)
	if err != nil {
		return sdk.Manga{}, err
	}
	name := text(byClass(d, "detail-main-info-title"))
	if name == "" {
		return sdk.Manga{}, fmt.Errorf("woaimanhua: book title missing")
	}
	m := sdk.Manga{URL: id, WebURL: base + id, Title: name, ThumbnailURL: coverURL(attr(tag(byClass(d, "detail-main-cover"), "img"), "src")), Description: text(byClass(d, "detail-desc"))}
	for _, v := range pick(d, func(n *html.Node) bool { return hasClass(n, "detail-main-info-author") }) {
		if strings.Contains(text(v), "作者") {
			if a := text(tag(v, "a")); a != "未知" {
				m.Author = a
			}
			break
		}
	}
	for _, a := range pick(byClass(d, "detail-main-info-class"), func(n *html.Node) bool { return isTag(n, "a") }) {
		if s := text(a); s != "" {
			m.Genres = append(m.Genres, s)
		}
	}
	switch text(byClass(d, "detail-list-title-1")) {
	case "连载中":
		m.Status = sdk.StatusOngoing
	case "已完结":
		m.Status = sdk.StatusCompleted
	}
	return m, nil
}
func (source) Chapters(env *sdk.Env, id string) ([]sdk.Chapter, error) {
	d, err := bookDocument(env, id)
	if err != nil {
		return nil, err
	}
	root := first(d, func(n *html.Node) bool { return attr(n, "id") == "detail-list-select" })
	if root == nil {
		return nil, fmt.Errorf("woaimanhua: chapter markup missing")
	}
	nodes := pick(root, func(n *html.Node) bool { return isTag(n, "li") })
	slices.Reverse(nodes)
	out := make([]sdk.Chapter, 0, len(nodes))
	seen := map[string]bool{}
	for _, li := range nodes {
		a := first(li, func(n *html.Node) bool { return isTag(n, "a") && hasClass(n, "chapteritem") })
		if a == nil {
			continue
		}
		path := localPath(attr(a, "href"), chapterPath)
		if path == "" || text(a) == "" {
			return nil, fmt.Errorf("woaimanhua: invalid chapter entry")
		}
		locked := byClass(li, "detail-list-3-info-right") != nil
		if seen[path] || locked {
			continue
		}
		c := sdk.Chapter{URL: path, Name: text(a)}
		if len(out) == 0 && li == nodes[0] {
			if t, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(strings.TrimSuffix(text(byClass(d, "detail-list-title-3")), "更新")), time.FixedZone("CST", 8*3600)); err == nil {
				c.UploadedAt = t
			}
		}
		seen[path] = true
		out = append(out, c)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("woaimanhua: no publicly listed chapters")
	}
	return out, nil
}
func (source) Pages(env *sdk.Env, id string) ([]sdk.Page, error) {
	if !chapterPath.MatchString(id) {
		return nil, fmt.Errorf("woaimanhua: invalid chapter path")
	}
	d, err := document(env, id)
	if err != nil {
		return nil, err
	}
	r := byClass(d, "readForm")
	imgs := pick(r, func(n *html.Node) bool { return isTag(n, "img") })
	if len(imgs) == 0 {
		return nil, fmt.Errorf("woaimanhua: public reader images not available")
	}
	ref := origin.ResolveReference(&url.URL{Path: id})
	var pages []sdk.Page
	for _, n := range imgs {
		image := imageURL(attr(n, "src"), ref)
		if image == "" {
			return nil, fmt.Errorf("woaimanhua: page image missing or outside allowed hosts")
		}
		pages = append(pages, sdk.Page{URL: image})
	}
	return pages, nil
}
