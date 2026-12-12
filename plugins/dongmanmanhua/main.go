// Command dongmanmanhua ports the anonymous HTML paths from
// keiyoushi/extensions-source src/zh/dongmanmanhua, Apache-2.0.
package main

import (
	"bytes"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/MERURUXD/shiki/sdk"
	"golang.org/x/net/html"
)

const host = "www.dongmanmanhua.cn"
const origin = "https://" + host

type source struct{}

func init() {
	sdk.Register(sdk.Plugin{ID: "dongmanmanhua", Version: "1.0.1", Sources: []sdk.Source{source{}}})
}
func main() {}
func (source) Info() sdk.SourceInfo {
	return sdk.SourceInfo{Key: "dongmanmanhua", Name: "咚漫", Lang: "zh", ContentRating: sdk.RatingSafe, Hosts: []string{host}, RateLimit: 3}
}
func attr(n *html.Node, k string) string {
	for _, a := range n.Attr {
		if a.Key == k {
			return a.Val
		}
	}
	return ""
}
func class(n *html.Node, c string) bool {
	for _, s := range strings.Fields(attr(n, "class")) {
		if s == c {
			return true
		}
	}
	return false
}
func tag(n *html.Node, t string) bool { return n.Type == html.ElementNode && n.Data == t }
func by(n *html.Node, p func(*html.Node) bool) []*html.Node {
	var a []*html.Node
	var f func(*html.Node)
	f = func(n *html.Node) {
		if n == nil {
			return
		}
		if p(n) {
			a = append(a, n)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			f(c)
		}
	}
	f(n)
	return a
}
func first(n *html.Node, p func(*html.Node) bool) *html.Node {
	if v := by(n, p); len(v) > 0 {
		return v[0]
	}
	return nil
}
func cid(id string) func(*html.Node) bool {
	return func(n *html.Node) bool { return attr(n, "id") == id }
}
func cl(c string) func(*html.Node) bool { return func(n *html.Node) bool { return class(n, c) } }
func el(t string) func(*html.Node) bool { return func(n *html.Node) bool { return tag(n, t) } }
func words(n *html.Node) string {
	var b strings.Builder
	for _, v := range by(n, func(z *html.Node) bool { return z.Type == html.TextNode }) {
		b.WriteString(v.Data)
		b.WriteByte(' ')
	}
	return strings.Join(strings.Fields(b.String()), " ")
}
func fetch(e *sdk.Env, path string) (*html.Node, error) {
	r, err := e.Fetch(&sdk.Request{URL: origin + path, Header: map[string]string{"Accept": "text/html"}})
	if err != nil {
		return nil, err
	}
	return html.Parse(bytes.NewReader(r.Body))
}

var pathPattern = regexp.MustCompile(`^/[A-Za-z0-9_-]+/[A-Za-z0-9_-]+/(?:list|[\pL\pN_-]+/viewer)$`)

func uri(raw, kind string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Fragment != "" || (u.Host != "" && u.Host != host) || (u.Scheme != "" && u.Scheme != "https") || !pathPattern.MatchString(u.Path) || !strings.HasSuffix(u.Path, "/"+kind) {
		return "", fmt.Errorf("invalid %s path", kind)
	}
	q := u.Query()
	for k, v := range q {
		if len(v) != 1 || k != "title_no" && k != "episode_no" && k != "page" {
			return "", fmt.Errorf("invalid %s query", kind)
		}
		if n, err := strconv.Atoi(v[0]); err != nil || n <= 0 {
			return "", fmt.Errorf("invalid %s value", k)
		}
	}
	if q.Get("title_no") == "" || kind == "viewer" && q.Get("episode_no") == "" || kind == "list" && q.Get("episode_no") != "" {
		return "", fmt.Errorf("missing or unexpected episode identifier")
	}
	// Keep the original query ordering: Mihon stores paths without the domain.
	return u.RequestURI(), nil
}
func asset(raw string) string {
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "//") {
		raw = "https:" + raw
	}
	if strings.HasPrefix(raw, "/") {
		raw = origin + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return ""
	}
	h := u.Hostname()
	if h != host && !strings.HasSuffix(h, ".dongmanmanhua.cn") && !strings.HasSuffix(h, ".dmcdn.cn") && !strings.HasSuffix(h, ".pstatic.net") {
		return ""
	}
	return u.String()
}
func fromList(root *html.Node) []sdk.Manga {
	out := []sdk.Manga{}
	seen := map[string]bool{}
	for _, a := range by(root, el("a")) {
		p, err := uri(attr(a, "href"), "list")
		name := words(first(a, cl("subj")))
		if err != nil || seen[p] || name == "" {
			continue
		}
		seen[p] = true
		img := first(a, el("img"))
		cover := ""
		if img != nil {
			cover = asset(attr(img, "src"))
		}
		out = append(out, sdk.Manga{URL: p, WebURL: origin + p, Title: name, ThumbnailURL: cover})
	}
	return out
}
func (source) Popular(e *sdk.Env, page int) (sdk.MangaPage, error) {
	if page != 1 {
		return sdk.MangaPage{}, nil
	}
	d, err := fetch(e, "/dailySchedule")
	if err != nil {
		return sdk.MangaPage{}, err
	}
	root := first(d, cid("dailyList"))
	if root == nil {
		return sdk.MangaPage{}, fmt.Errorf("daily catalog missing")
	}
	m := fromList(root)
	if len(m) == 0 {
		return sdk.MangaPage{}, fmt.Errorf("daily catalog has no recognizable entries")
	}
	return sdk.MangaPage{Manga: m}, nil
}
func (source) Latest(_ *sdk.Env, _ int) (sdk.MangaPage, error) {
	return sdk.MangaPage{}, sdk.ErrUnsupported
}
func (s source) Search(e *sdk.Env, q sdk.SearchQuery) (sdk.MangaPage, error) {
	if strings.TrimSpace(q.Query) == "" {
		return s.Popular(e, q.Page)
	}
	v := url.Values{"keyword": {q.Query}}
	if q.Page > 1 {
		v.Set("page", strconv.Itoa(q.Page))
	}
	doc, err := fetch(e, "/search?"+v.Encode())
	if err != nil {
		return sdk.MangaPage{}, err
	}
	root := first(doc, cid("content"))
	if root == nil {
		return sdk.MangaPage{}, fmt.Errorf("search content missing")
	}
	return sdk.MangaPage{Manga: fromList(root), HasNext: next(root) != nil || first(root, cl("more_area")) != nil}, nil
}
func (source) Details(e *sdk.Env, p string) (sdk.Manga, error) {
	p, err := uri(p, "list")
	if err != nil {
		return sdk.Manga{}, err
	}
	doc, err := fetch(e, p)
	if err != nil {
		return sdk.Manga{}, err
	}
	title := words(first(doc, func(n *html.Node) bool { return (tag(n, "h1") || tag(n, "h3")) && class(n, "subj") }))
	if title == "" {
		return sdk.Manga{}, fmt.Errorf("details unavailable")
	}
	header := first(doc, cl("detail_header"))
	author := words(first(header, cl("author")))
	if author == "" {
		author = words(first(header, cl("author_area")))
	}
	side := first(doc, cid("_asideDetail"))
	st := sdk.StatusUnknown
	status := words(first(side, cl("day_info")))
	if strings.Contains(status, "完结") {
		st = sdk.StatusCompleted
	} else if strings.Contains(status, "更新") {
		st = sdk.StatusOngoing
	}
	var genres []string
	for _, g := range by(header, cl("genre")) {
		if v := words(g); v != "" {
			genres = append(genres, v)
		}
	}
	return sdk.Manga{URL: p, WebURL: origin + p, Title: title, Author: author, Genres: genres, Status: st, Description: words(first(side, cl("summary")))}, nil
}
func next(d *html.Node) *html.Node {
	for _, box := range by(d, cl("paginate")) {
		for _, a := range by(box, el("a")) {
			if attr(a, "onclick") == "" {
				continue
			}
			for n := a.NextSibling; n != nil; n = n.NextSibling {
				if n.Type != html.ElementNode {
					continue
				}
				if tag(n, "a") {
					return n
				}
				break
			}
		}
	}
	return nil
}
func lid(p string) string { u, _ := url.Parse(p); return u.Query().Get("title_no") }
func (source) Chapters(e *sdk.Env, p string) ([]sdk.Chapter, error) {
	p, err := uri(p, "list")
	if err != nil {
		return nil, err
	}
	visited := map[string]bool{}
	seen := map[string]bool{}
	out := []sdk.Chapter{}
	for i := 0; i < 25; i++ {
		if visited[p] {
			return nil, fmt.Errorf("chapter pagination loop")
		}
		visited[p] = true
		d, err := fetch(e, p)
		if err != nil {
			return nil, err
		}
		list := first(d, cid("_listUl"))
		if list == nil {
			return nil, fmt.Errorf("chapter list missing")
		}
		for _, n := range by(list, el("li")) {
			a := first(n, el("a"))
			if a == nil {
				continue
			}
			u, err := uri(attr(a, "href"), "viewer")
			if err != nil || lid(u) != lid(p) || seen[u] {
				continue
			}
			if first(n, func(z *html.Node) bool {
				return class(z, "ico_lock") || class(z, "ico_pay") || attr(z, "data-locked") == "true"
			}) != nil {
				continue
			}
			title := words(first(n, cl("subj")))
			if title == "" {
				continue
			}
			t, _ := time.Parse("2006-1-2", words(first(n, cl("date"))))
			out = append(out, sdk.Chapter{URL: u, Name: title, UploadedAt: t})
			seen[u] = true
		}
		a := next(d)
		if a == nil {
			return out, nil
		}
		u, err := uri(attr(a, "href"), "list")
		if err != nil || lid(u) != lid(p) {
			return nil, fmt.Errorf("invalid chapter pagination")
		}
		p = u
	}
	return nil, fmt.Errorf("chapter pagination limit reached")
}
func (source) Pages(e *sdk.Env, p string) ([]sdk.Page, error) {
	p, err := uri(p, "viewer")
	if err != nil {
		return nil, err
	}
	d, err := fetch(e, p)
	if err != nil {
		return nil, err
	}
	root := first(d, cid("_imageList"))
	if root == nil {
		return nil, fmt.Errorf("no anonymous public reader")
	}
	out := []sdk.Page{}
	for img := root.FirstChild; img != nil; img = img.NextSibling {
		if tag(img, "img") {
			u := asset(attr(img, "data-url"))
			if u == "" {
				return nil, fmt.Errorf("unsupported reader image URL")
			}
			out = append(out, sdk.Page{URL: u})
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("public reader has no images")
	}
	return out, nil
}
