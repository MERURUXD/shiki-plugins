package main

import (
	_ "embed"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/MERURUXD/shiki/sdk"
	"github.com/MERURUXD/shiki/sdk/sdktest"
)

//go:embed testdata/strips.json
var stripsJSON string

func fixture(t *testing.T, body string, status int) *sdk.Env {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/api/strips.json" || r.URL.RawQuery != "" {
			t.Errorf("unexpected API request: %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return sdktest.Env(t, source{}, sdktest.To(srv.URL), nil)
}

func TestTraditionalChineseReadingContract(t *testing.T) {
	s := source{}
	env := fixture(t, stripsJSON, http.StatusOK)
	p, err := s.Popular(env, 1)
	if err != nil || p.HasNext || len(p.Manga) != 1 || p.Manga[0].URL != "SINGLE" {
		t.Fatalf("listing: %+v %v", p, err)
	}
	result, err := s.Search(env, sdk.SearchQuery{Page: 1, Query: "XKCD"})
	if err != nil || len(result.Manga) != 1 {
		t.Fatalf("search: %+v %v", result, err)
	}
	result, err = s.Search(env, sdk.SearchQuery{Page: 1, Query: "not present"})
	if err != nil || len(result.Manga) != 0 {
		t.Fatalf("unmatched search: %+v %v", result, err)
	}
	m, err := s.Details(env, p.Manga[0].URL)
	if err != nil || m.WebURL != "https://xkcd.tw/" || !strings.Contains(m.Description, "CC BY-NC 2.5") {
		t.Fatalf("details: %+v %v", m, err)
	}
	ch, err := s.Chapters(env, m.URL)
	if err != nil || len(ch) != 2 || ch[0].URL != "/107" || ch[1].URL != "/106" || !ch[0].UploadedAt.Equal(time.Date(2026, 3, 12, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("chapter order/identity: %+v %v", ch, err)
	}
	pages, err := s.Pages(env, ch[0].URL)
	if err != nil || len(pages) != 2 || pages[0].URL != "https://xkcd.tw/strip/test-107.png" ||
		pages[1].Text == nil || !strings.Contains(pages[1].Text.Lines[0], " & ") {
		t.Fatalf("pages: %+v %v", pages, err)
	}
}

func TestDenialAndMalformedStripDoNotFallback(t *testing.T) {
	s := source{}
	if _, err := s.Details(nil, "2026"); err == nil {
		t.Fatal("grouped library identity was silently accepted")
	}
	if _, err := s.Latest(nil, 1); !errors.Is(err, sdk.ErrUnsupported) {
		t.Fatalf("latest: %v", err)
	}
	if _, err := s.Pages(nil, "/../107"); err == nil {
		t.Fatal("malformed strip accepted")
	}
	if _, err := s.Pages(fixture(t, stripsJSON, http.StatusOK), "/999"); err == nil {
		t.Fatal("unknown strip accepted")
	}
	for _, bad := range []string{"", "https://elsewhere.test/strip/test-107.png", "/strip/../test-107.png"} {
		body := strings.Replace(stripsJSON, "/strip/test-107.png", bad, 1)
		if p, err := s.Pages(fixture(t, body, http.StatusOK), "/107"); err == nil || len(p) != 0 {
			t.Fatalf("unsupported image returned pages: %+v %v", p, err)
		}
	}
	if _, err := s.Pages(fixture(t, "", http.StatusTooManyRequests), "/107"); err == nil {
		t.Fatal("quota denial hidden")
	} else {
		var status *sdk.StatusError
		if !errors.As(err, &status) || status.Status != http.StatusTooManyRequests {
			t.Fatalf("unexpected denial: %v", err)
		}
	}
}
