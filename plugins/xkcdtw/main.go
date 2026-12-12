// Command xkcdtw is the traditional Chinese xkcd translation source for Shiki.
//
// Adapted from Keiyoushi src/all/xkcd under Apache-2.0. The port keeps
// the default SINGLE manga ID and /<number> chapter URLs, reads the translator's
// published JSON image paths and dates directly, and does not import app grouping
// preferences or claim the legacy Mihon source ID. See README for media credits.
package main

import (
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

const (
	baseURL    = "https://xkcd.tw"
	archiveURL = baseURL + "/api/strips.json"
	seriesID   = "SINGLE"
	credits    = "蘭德爾·門羅（Randall Munroe）原作，CQD 等貢獻者非官方中文翻譯。漫畫與翻譯採 CC BY-NC 2.5，僅供非商業使用：https://creativecommons.org/licenses/by-nc/2.5/"
)

var artworkName = regexp.MustCompile(`^[A-Za-z0-9._-]+\.(?:png|jpg|jpeg|gif|webp)$`)

type source struct{}

func init() {
	sdk.Register(sdk.Plugin{ID: "xkcdtw", Version: "1.0.1", Sources: []sdk.Source{source{}}})
}
func main() {}

func (source) Info() sdk.SourceInfo {
	return sdk.SourceInfo{Key: "xkcdtw", Name: "xkcd 中文翻譯", Lang: "zh-Hant", ContentRating: sdk.RatingSafe, Hosts: []string{"xkcd.tw"}, RateLimit: 1}
}
func (source) Popular(_ *sdk.Env, page int) (sdk.MangaPage, error) {
	if page != 1 {
		return sdk.MangaPage{}, nil
	}
	return sdk.MangaPage{Manga: []sdk.Manga{series()}}, nil
}
func (source) Latest(_ *sdk.Env, _ int) (sdk.MangaPage, error) {
	return sdk.MangaPage{}, sdk.ErrUnsupported
}
func (s source) Search(env *sdk.Env, q sdk.SearchQuery) (sdk.MangaPage, error) {
	k := strings.ToLower(strings.TrimSpace(q.Query))
	if k == "" || strings.Contains("xkcd 中文翻譯", k) || strings.Contains("xkcd 中文翻译", k) ||
		strings.Contains("randall munroe", k) || strings.Contains("蘭德爾·門羅", k) {
		return s.Popular(env, q.Page)
	}
	return sdk.MangaPage{}, nil
}
func (source) Details(_ *sdk.Env, mangaURL string) (sdk.Manga, error) {
	if mangaURL != seriesID {
		return sdk.Manga{}, fmt.Errorf("unknown xkcd 中文翻譯 series %q", mangaURL)
	}
	return series(), nil
}
func series() sdk.Manga {
	return sdk.Manga{URL: seriesID, Title: "xkcd 中文翻譯", Author: "Randall Munroe", Artist: "Randall Munroe",
		Description: "關於浪漫、諷刺、數學與語言的網路漫畫。\n" + credits, Status: sdk.StatusOngoing, WebURL: baseURL + "/"}
}

type strip struct {
	ID      int    `json:"id"`
	Title   string `json:"title"`
	Caption string `json:"caption"`
	Date    string `json:"date"`
	Image   string `json:"img_url"`
}

func archive(env *sdk.Env) (map[string]strip, error) {
	var data map[string]strip
	if err := env.GetJSON(archiveURL, nil, &data); err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("xkcd 中文翻譯 returned an empty index")
	}
	return data, nil
}
func (s source) Chapters(env *sdk.Env, mangaURL string) ([]sdk.Chapter, error) {
	if _, err := s.Details(env, mangaURL); err != nil {
		return nil, err
	}
	data, err := archive(env)
	if err != nil {
		return nil, err
	}
	list := make([]strip, 0, len(data))
	for key, row := range data {
		if row.ID <= 0 || strconv.Itoa(row.ID) != key || strings.TrimSpace(row.Title) == "" {
			return nil, fmt.Errorf("invalid xkcd 中文翻譯 index entry %q", key)
		}
		list = append(list, row)
	}
	slices.SortFunc(list, func(a, b strip) int {
		if a.ID > b.ID {
			return -1
		}
		if a.ID < b.ID {
			return 1
		}
		return 0
	})
	out := make([]sdk.Chapter, 0, len(list))
	for _, row := range list {
		// Index date is the original publication date; there is no reliable
		// translated publication date for every strip.
		at, _ := time.Parse(time.DateOnly, row.Date)
		out = append(out, sdk.Chapter{URL: "/" + strconv.Itoa(row.ID), Name: fmt.Sprintf("%d: %s", row.ID, html.UnescapeString(row.Title)),
			Number: sdk.Num(float64(row.ID)), UploadedAt: at})
	}
	return out, nil
}

func (s source) Pages(env *sdk.Env, chapterURL string) ([]sdk.Page, error) {
	key, ok := strings.CutPrefix(chapterURL, "/")
	id, err := strconv.Atoi(key)
	if !ok || err != nil || id <= 0 || strconv.Itoa(id) != key {
		return nil, fmt.Errorf("invalid xkcd 中文翻譯 strip URL %q", chapterURL)
	}
	data, err := archive(env)
	if err != nil {
		return nil, err
	}
	row, ok := data[key]
	if !ok || row.ID != id {
		return nil, fmt.Errorf("strip %d is absent from the translation index", id)
	}
	link, decodeErr := url.PathUnescape(row.Image)
	if decodeErr != nil {
		return nil, fmt.Errorf("invalid xkcd 中文翻譯 image path for strip %d", id)
	}
	name, found := strings.CutPrefix(link, "/strip/")
	if !found || !artworkName.MatchString(name) {
		return nil, fmt.Errorf("strip %d has no supported static translation; open %s/%d in your browser", id, baseURL, id)
	}
	lines := make([]string, 0, 4)
	if alt := strings.TrimSpace(html.UnescapeString(row.Caption)); alt != "" {
		lines = append(lines, alt, "")
	}
	lines = append(lines, credits, "本集及翻譯署名："+baseURL+"/"+key, "原版：https://xkcd.com/"+key+"/")
	return []sdk.Page{
		{URL: baseURL + "/strip/" + url.PathEscape(name)},
		{Text: &sdk.TextPage{Title: "翻譯註解與署名", Lines: lines}},
	}, nil
}
