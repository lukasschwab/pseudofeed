package main

import (
	"bytes"
	"encoding/json"
	"image/png"
	"mime"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func shareTestMux(t *testing.T) http.Handler {
	t.Helper()
	oldFile := file
	file = filepath.Join(t.TempDir(), "feed.json")
	t.Cleanup(func() { file = oldFile })
	if err := os.WriteFile(file, []byte(`{"version":"https://jsonfeed.org/version/1.1","title":"Test feed","items":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	return newMux()
}

func shareTestGet(mux http.Handler, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w
}

func TestShareManifest(t *testing.T) {
	mux := shareTestMux(t)
	w := shareTestGet(mux, "/")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `/static/site.webmanifest`) {
		t.Fatalf("index does not advertise manifest: HTTP %d, %s", w.Code, w.Body)
	}
	w = shareTestGet(mux, "/static/site.webmanifest")
	mediaType, _, _ := mime.ParseMediaType(w.Header().Get("Content-Type"))
	if w.Code != http.StatusOK || mediaType != "application/manifest+json" {
		t.Fatalf("manifest: HTTP %d, Content-Type %q", w.Code, w.Header().Get("Content-Type"))
	}
	var manifest struct {
		ShareTarget struct {
			Action  string            `json:"action"`
			Method  string            `json:"method"`
			Enctype string            `json:"enctype"`
			Params  map[string]string `json:"params"`
		} `json:"share_target"`
		Icons []struct {
			Src   string `json:"src"`
			Sizes string `json:"sizes"`
		} `json:"icons"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &manifest); err != nil {
		t.Fatal(err)
	}
	target := manifest.ShareTarget
	if target.Action != "/share" || target.Method != "POST" || target.Enctype != "application/x-www-form-urlencoded" {
		t.Fatalf("unexpected share_target: %+v", target)
	}
	for _, field := range []string{"title", "text", "url"} {
		if target.Params[field] != field {
			t.Errorf("share_target params[%q] = %q", field, target.Params[field])
		}
	}
	for _, size := range []struct {
		label string
		px    int
	}{{"192x192", 192}, {"512x512", 512}} {
		t.Run(size.label, func(t *testing.T) {
			for _, icon := range manifest.Icons {
				if icon.Sizes != size.label {
					continue
				}
				w := shareTestGet(mux, icon.Src)
				if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/png" {
					t.Fatalf("icon %q: HTTP %d, Content-Type %q", icon.Src, w.Code, w.Header().Get("Content-Type"))
				}
				cfg, err := png.DecodeConfig(bytes.NewReader(w.Body.Bytes()))
				if err != nil || cfg.Width != size.px || cfg.Height != size.px {
					t.Fatalf("icon %q: decoded dimensions %dx%d, error %v", icon.Src, cfg.Width, cfg.Height, err)
				}
				return
			}
			t.Fatalf("manifest has no %s icon", size.label)
		})
	}
}

func shareTestAssertFeed(t *testing.T, mux http.Handler, wantURL, wantTitle string) {
	t.Helper()
	w := shareTestGet(mux, "/feed.json")
	if w.Code != http.StatusOK {
		t.Fatalf("GET /feed.json: HTTP %d, %s", w.Code, w.Body)
	}
	var feed struct {
		Items []struct {
			URL         string `json:"url"`
			Title       string `json:"title"`
			ExternalURL string `json:"external_url"`
		} `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &feed); err != nil {
		t.Fatal(err)
	}
	if wantURL == "" {
		if len(feed.Items) != 0 {
			t.Fatalf("rejected share changed feed: %+v", feed.Items)
		}
		return
	}
	if len(feed.Items) != 1 {
		t.Fatalf("want one feed item, got %+v", feed.Items)
	}
	if got := feed.Items[0]; got.URL != wantURL || got.ExternalURL != wantURL || got.Title != wantTitle {
		t.Errorf("item = %+v, want URL and external URL %q, title %q", got, wantURL, wantTitle)
	}
}

func TestSharePost(t *testing.T) {
	const page = "https://example.com/article"
	for _, tc := range []struct {
		name, title, text, url, site string
		status                       int
		wantURL, wantTitle           string
	}{
		{name: "explicit fields win over text", title: "Explicit title", text: "Text title https://example.org/other", url: page, site: "none", status: 303, wantURL: page, wantTitle: "Explicit title"},
		{name: "explicit title wins over inferred title", title: "Explicit title", text: "Text title " + page, site: "none", status: 303, wantURL: page, wantTitle: "Explicit title"},
		{name: "combined text", text: "Article title\n" + page + "#heading:~:text=selection", site: "none", status: 303, wantURL: page + "#heading", wantTitle: "Article title"},
		{name: "URL-only share", url: page, site: "none", status: 303, wantURL: page, wantTitle: page},
		{name: "URL only in text", text: page, site: "none", status: 303, wantURL: page, wantTitle: page},
		{name: "URL in title as last resort", title: "Title field headline " + page, site: "none", status: 303, wantURL: page, wantTitle: "Title field headline"},
		{name: "missing link", title: "Headline", text: "No link here", site: "none", status: 400},
		{name: "relative URL", url: "/article", site: "none", status: 400},
		{name: "unsupported scheme", url: "ftp://example.com/article", site: "none", status: 400},
		{name: "cross-site form", url: page, site: "cross-site", status: 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mux := shareTestMux(t)
			form := url.Values{"title": {tc.title}, "text": {tc.text}, "url": {tc.url}}
			req := httptest.NewRequest(http.MethodPost, "/share", strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("Sec-Fetch-Site", tc.site)
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, req)
			if w.Code != tc.status {
				t.Fatalf("POST /share: HTTP %d, want %d; %s", w.Code, tc.status, w.Body)
			}
			if tc.status == http.StatusSeeOther && w.Header().Get("Location") != "/" {
				t.Errorf("POST /share redirected to %q, want /", w.Header().Get("Location"))
			}
			shareTestAssertFeed(t, mux, tc.wantURL, tc.wantTitle)
		})
	}
}

func TestShareLegacyCreateAPI(t *testing.T) {
	mux := shareTestMux(t)
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"url":"Article title https://example.com/article"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("POST /: HTTP %d, want 201; %s", w.Code, w.Body)
	}
	shareTestAssertFeed(t, mux, "https://example.com/article", "Article title")
}
