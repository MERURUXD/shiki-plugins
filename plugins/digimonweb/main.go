// Command digimonweb provides the Chinese Digimon Dreamers source for Shiki.
// Port of Keiyoushi's Apache-2.0 DigimonWeb extension at c9a6cffc8f20150359f59372dc176afb83afe52d.
// This port handles only the official Chinese catalog, validates all URLs and
// fails closed on missing chapter/page markup. No third-party artwork is bundled.
package main

import (
	"bytes"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/MERURUXD/shiki/sdk"
	"golang.org/x/net/html"
)

const (
	key     = "digimonweb-zh"
	home    = "https://digimon.net"
	catalog = "/digimondreamers/cn/"
	mihonID = int64(3133590428988410706)
)

func init() {
	sdk.Register(sdk.Plugin{ID: "digimonweb", Version: "1.0.1", Sources: []sdk.Source{source{}}})
}

func main() {}

type source struct{}

func (source) Info() sdk.SourceInfo {
	return sdk.SourceInfo{Key: key, Lang: "zh", ContentRating: sdk.RatingSafe, Name: "Digimon Web",
		MihonIDs: []int64{mihonID}, Hosts: []string{"digimon.net", "www.digimon.net"},
		RateLimit: 1}
}

func (s source) Popular(env *sdk.Env, page int) (sdk.MangaPage, error) {
	if page != 1 {
		return sdk.MangaPage{}, nil
	}
	m, err := s.Details(env, catalog)
	if err != nil {
		return sdk.MangaPage{}, err
	}
	return sdk.MangaPage{Manga: []sdk.Manga{m}}, nil
}

func (source) Latest(*sdk.Env, int) (sdk.MangaPage, error) {
	return sdk.MangaPage{}, sdk.ErrUnsupported
}

func (s source) Search(env *sdk.Env, q sdk.SearchQuery) (sdk.MangaPage, error) {
	m, err := s.Popular(env, q.Page)
	if err != nil || len(m.Manga) == 0 {
		return m, err
	}
	query := strings.ToLower(strings.TrimSpace(q.Query))
	if strings.Contains(strings.ToLower(m.Manga[0].Title), query) {
		return m, nil
	}
	return sdk.MangaPage{}, nil
}

func (source) Details(env *sdk.Env, mangaURL string) (sdk.Manga, error) {
	if mangaURL != catalog {
		return sdk.Manga{}, fmt.Errorf("unknown Digimon Dreamers series URL")
	}
	doc, err := fetch(env, catalog)
	if err != nil {
		return sdk.Manga{}, err
	}
	title, _, _ := strings.Cut(nodeText(first(doc, hasTag("title"))), " | ")
	if title == "" || episodeList(doc) == nil {
		return sdk.Manga{}, fmt.Errorf("Digimon Dreamers catalog markup missing")
	}
	cover := first(doc, func(n *html.Node) bool {
		return n.Data == "img" && strings.Contains(attr(n, "src"), "img_comic_vol")
	})
	if cover == nil {
		head := first(doc, taggedClass("h3", "pg-tit"))
		cover = first(head, hasTag("img"))
	}
	thumb := ""
	if u, ok := siteURL(home+catalog, attr(cover, "src")); ok {
		thumb = u.String()
	}
	author := credit(doc, "pg-tit__explanation--draft")
	artist := credit(doc, "pg-tit__explanation--author")
	switch {
	case author == "":
		author = artist
	case artist != "" && artist != author:
		author += ", " + artist
	}
	return sdk.Manga{URL: catalog, WebURL: home + catalog, Title: strings.TrimSpace(title),
		Author: author, Artist: artist, ThumbnailURL: thumb,
		Description: nodeText(first(doc, func(n *html.Node) bool { return hasClass(n, "pg-intro__text--01") }))}, nil
}

func (source) Chapters(env *sdk.Env, mangaURL string) ([]sdk.Chapter, error) {
	if mangaURL != catalog {
		return nil, fmt.Errorf("unknown Digimon Dreamers series URL")
	}
	doc, err := fetch(env, catalog)
	if err != nil {
		return nil, err
	}
	ch := make([]sdk.Chapter, 0, 32)
	seen := map[string]bool{}
	for _, n := range all(episodeList(doc), hasTag("a")) {
		u, ok := siteURL(home+catalog, attr(n, "href"))
		if !ok || !episodePath(u) {
			return nil, fmt.Errorf("Digimon Dreamers chapter link is not an official Chinese episode")
		}
		href := u.RequestURI()
		name := nodeText(n)
		if name == "" {
			return nil, fmt.Errorf("Digimon Dreamers chapter name missing")
		}
		if !seen[href] {
			ch = append(ch, sdk.Chapter{URL: href, Name: name})
			seen[href] = true
		}
	}
	if len(ch) == 0 {
		return nil, fmt.Errorf("Digimon Dreamers chapter list missing or empty")
	}
	slices.Reverse(ch)
	return ch, nil
}

var pageName = regexp.MustCompile(`^img_comic_([0-9]+)\.(avif|gif|jpe?g|png|webp)$`)

func (source) Pages(env *sdk.Env, chapterURL string) ([]sdk.Page, error) {
	u, err := url.Parse(chapterURL)
	if err != nil || u.Host != "" || u.Scheme != "" || u.Fragment != "" || !episodePath(u) {
		return nil, fmt.Errorf("invalid Digimon Dreamers chapter URL")
	}
	doc, err := fetch(env, u.RequestURI())
	if err != nil {
		return nil, err
	}
	base := home + u.RequestURI()
	numbers := make([]int, 0, 32)
	pages := map[int]string{}
	for _, n := range all(doc, hasTag("img")) {
		raw := attr(n, "src")
		if !strings.Contains(raw, "/img_comic_") {
			continue
		}
		img, ok := siteURL(base, raw)
		if !ok {
			return nil, fmt.Errorf("Digimon Dreamers image is not on the official host")
		}
		m := pageName.FindStringSubmatch(path.Base(img.Path))
		if m == nil {
			continue
		}
		num, err := strconv.Atoi(m[1])
		if err != nil {
			return nil, fmt.Errorf("invalid Digimon Dreamers page number")
		}
		if prev := pages[num]; prev != "" {
			if prev != img.String() {
				return nil, fmt.Errorf("conflicting images for Digimon Dreamers page %d", num)
			}
			continue
		}
		pages[num] = img.String()
		numbers = append(numbers, num)
	}
	if len(numbers) == 0 {
		return nil, fmt.Errorf("Digimon Dreamers episode has no public pages")
	}
	slices.Sort(numbers)
	out := make([]sdk.Page, 0, len(numbers))
	for i, num := range numbers {
		if i > 0 && num != numbers[i-1]+1 {
			return nil, fmt.Errorf("missing Digimon Dreamers page before %d", num)
		}
		out = append(out, sdk.Page{URL: pages[num]})
	}
	return out, nil
}

func fetch(env *sdk.Env, requestURI string) (*html.Node, error) {
	res, err := env.Fetch(&sdk.Request{URL: home + requestURI, Header: map[string]string{"Accept": "text/html"}})
	if err != nil {
		return nil, err
	}
	return html.Parse(bytes.NewReader(res.Body))
}

var episodeID = regexp.MustCompile(`^/digimondreamers/cn/ep_[0-9]+/$`)

func episodePath(u *url.URL) bool {
	return u.RawQuery == "" && u.RawPath == "" && episodeID.MatchString(u.Path)
}

func siteURL(base, ref string) (*url.URL, bool) {
	if strings.TrimSpace(ref) == "" {
		return nil, false
	}
	b, err := url.Parse(base)
	if err != nil {
		return nil, false
	}
	r, err := url.Parse(strings.TrimSpace(ref))
	if err != nil {
		return nil, false
	}
	u := b.ResolveReference(r)
	return u, u.Scheme == "https" && u.User == nil && (u.Host == "digimon.net" || u.Host == "www.digimon.net") && u.Fragment == ""
}

func hasTag(tag string) func(*html.Node) bool {
	return func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == tag }
}

func taggedClass(tag, class string) func(*html.Node) bool {
	return func(n *html.Node) bool { return hasTag(tag)(n) && hasClass(n, class) }
}

func hasClass(n *html.Node, class string) bool {
	return slices.Contains(strings.Fields(attr(n, "class")), class)
}

func episodeList(n *html.Node) *html.Node {
	return first(n, taggedClass("ul", "pg-episodesList"))
}

func credit(n *html.Node, class string) string {
	return nodeText(first(first(n, func(cur *html.Node) bool { return hasClass(cur, class) }), hasTag("dd")))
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

func first(n *html.Node, cond func(*html.Node) bool) *html.Node {
	if n == nil {
		return nil
	}
	for cur := range n.Descendants() {
		if cond(cur) {
			return cur
		}
	}
	return nil
}

func all(n *html.Node, cond func(*html.Node) bool) []*html.Node {
	if n == nil {
		return nil
	}
	var results []*html.Node
	for cur := range n.Descendants() {
		if cond(cur) {
			results = append(results, cur)
		}
	}
	return results
}

func nodeText(n *html.Node) string {
	if n == nil {
		return ""
	}
	var parts []string
	for cur := range n.Descendants() {
		if cur.Type == html.TextNode {
			parts = append(parts, strings.Fields(cur.Data)...)
		}
	}
	return strings.Join(parts, " ")
}
