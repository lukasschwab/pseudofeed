package main

import (
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/lukasschwab/go-jsonfeed"
	opt "github.com/lukasschwab/optional"
	"github.com/peterldowns/testy/assert"
)

func TestCreate(t *testing.T) {
	const formURL = "https://example.com/article?q=a+b&lang=en"
	form := url.Values{"url": {formURL}}.Encode()
	for _, tc := range []struct {
		name, contentType, body, fetchSite, wantURL string
		wantStatus                                  int
	}{
		{"form", "application/x-www-form-urlencoded", form, "same-origin", formURL, http.StatusSeeOther},
		{"form with charset", "application/x-www-form-urlencoded; charset=UTF-8", form, "", formURL, http.StatusSeeOther},
		{"missing form URL", "application/x-www-form-urlencoded", "url=", "", "", http.StatusBadRequest},
		{"malformed form", "application/x-www-form-urlencoded", "url=%zz", "", "", http.StatusBadRequest},
		{"cross-origin form", "application/x-www-form-urlencoded", form, "same-site", "", http.StatusForbidden},
		{"JSON", "application/json", `{"url":"https://example.com/json"}`, "", "https://example.com/json", http.StatusCreated},
		{"JSON without content type", "", `{"url":"https://example.com/json"}`, "", "https://example.com/json", http.StatusCreated},
	} {
		t.Run(tc.name, func(t *testing.T) {
			oldFile, oldTemplate := file, tmpl
			t.Cleanup(func() { file, tmpl = oldFile, oldTemplate })
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			initFeed()
			mux := newMux()

			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", tc.contentType)
			if tc.fetchSite != "" {
				req.Header.Set("Sec-Fetch-Site", tc.fetchSite)
			}
			res := httptest.NewRecorder()
			mux.ServeHTTP(res, req)
			assert.Equal(t, tc.wantStatus, res.Code)

			feed := httptest.NewRecorder()
			mux.ServeHTTP(feed, httptest.NewRequest(http.MethodGet, "/feed.json", nil))
			assert.Equal(t, http.StatusOK, feed.Code)
			saved, err := jsonfeed.Parse(feed.Body.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			if tc.wantURL == "" {
				assert.Equal(t, 0, len(saved.Items))
				return
			}
			if len(saved.Items) != 1 {
				t.Fatalf("got %d saved items, want 1", len(saved.Items))
			}
			assert.Equal(t, tc.wantURL, opt.ToString(saved.Items[0].URL))
			if tc.wantStatus == http.StatusSeeOther {
				location := res.Header().Get("Location")
				assert.Equal(t, "/", location)
				index := httptest.NewRecorder()
				mux.ServeHTTP(index, httptest.NewRequest(http.MethodGet, location, nil))
				assert.Equal(t, http.StatusOK, index.Code)
				assert.True(t, strings.Contains(html.UnescapeString(index.Body.String()), `href="`+tc.wantURL+`"`))
			}
		})
	}
}

func TestToNewItem(t *testing.T) {
	t.Run("text fragment", func(t *testing.T) {
		item := toNewItem("https://example.com/page#:~:text=foo", time.Now())
		assert.Equal(t, "https://example.com/page", item.Title)
		assert.Equal(t, "https://example.com/page", item.URL)
	})

	t.Run("fragment and text fragment", func(t *testing.T) {
		item := toNewItem("https://example.com/page#header:~:text=foo", time.Now())
		assert.Equal(t, "https://example.com/page#header", item.Title)
		assert.Equal(t, "https://example.com/page#header", item.URL)
	})
}

func TestParseSharedFromAndroid(t *testing.T) {
	t.Run("standard wikipedia", func(t *testing.T) {
		title, url, ok := parseSharedFromAndroid("The Life and Opinions of Tristram Shandy, Gentleman - Wikipedia https://en.m.wikipedia.org/wiki/The_Life_and_Opinions_of_Tristram_Shandy,_Gentleman")
		assert.True(t, ok)
		assert.Equal(t, "The Life and Opinions of Tristram Shandy, Gentleman - Wikipedia", title)
		assert.Equal(t, "https://en.m.wikipedia.org/wiki/The_Life_and_Opinions_of_Tristram_Shandy,_Gentleman", url)
	})

	t.Run("weird", func(t *testing.T) {
		title, url, ok := parseSharedFromAndroid("On Seeing A Piece Of Our Artillery Brought Into Action by Wilfred Owen - Famous poems, famous poets. - All Poetry https://allpoetry.com/on-seeing-a-piece-of-our-artillery-brought-into-action")
		assert.True(t, ok)
		assert.Equal(t, "On Seeing A Piece Of Our Artillery Brought Into Action by Wilfred Owen - Famous poems, famous poets. - All Poetry", title)
		assert.Equal(t, "https://allpoetry.com/on-seeing-a-piece-of-our-artillery-brought-into-action", url)
	})

	t.Run("malformed URL", func(t *testing.T) {
		data := "abc def"
		_, _, ok := parseSharedFromAndroid(data)
		assert.False(t, ok)
	})

	t.Run("URL only", func(t *testing.T) {
		data := "https://en.m.wikipedia.org/wiki/The_Life_and_Opinions_of_Tristram_Shandy,_Gentleman"
		_, _, ok := parseSharedFromAndroid(data)
		assert.False(t, ok)
	})

	t.Run("URL only, no schee", func(t *testing.T) {
		data := "en.m.wikipedia.org/wiki/The_Life_and_Opinions_of_Tristram_Shandy,_Gentleman"
		_, _, ok := parseSharedFromAndroid(data)
		assert.False(t, ok)
	})

	t.Run("text fragment", func(t *testing.T) {
		title, url, ok := parseSharedFromAndroid("Some Title https://example.com/page#:~:text=foo")
		assert.True(t, ok)
		assert.Equal(t, "Some Title", title)
		assert.Equal(t, "https://example.com/page", url)
	})

	t.Run("fragment and text fragment", func(t *testing.T) {
		title, url, ok := parseSharedFromAndroid("Some Title https://example.com/page#header:~:text=foo")
		assert.True(t, ok)
		assert.Equal(t, "Some Title", title)
		assert.Equal(t, "https://example.com/page#header", url)
	})
}
