package main

import (
	"net/url"
	"testing"

	opt "github.com/lukasschwab/optional"
	"github.com/peterldowns/testy/assert"
)

func TestSharedLink(t *testing.T) {
	const page = "https://example.com/article"
	for _, tc := range []struct {
		name, title, text, url string
		wantTitle, wantURL     string
	}{
		{name: "explicit fields win", title: "Headline", text: "Other https://example.org", url: page, wantTitle: "Headline", wantURL: page},
		{name: "explicit title wins", title: "Headline", text: "Other " + page, wantTitle: "Headline", wantURL: page},
		{name: "combined text", text: "Headline\n" + page + "#heading:~:text=selection", wantTitle: "Headline", wantURL: page + "#heading"},
		{name: "URL only", url: page, wantTitle: page, wantURL: page},
		{name: "URL in text", text: page, wantTitle: page, wantURL: page},
		{name: "URL in title", title: "Headline " + page, wantTitle: "Headline", wantURL: page},
		{name: "missing link", text: "No link here"},
		{name: "relative URL", url: "/article"},
		{name: "unsupported scheme", url: "ftp://example.com/article"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			item, ok := sharedLink(url.Values{"title": {tc.title}, "text": {tc.text}, "url": {tc.url}})
			assert.Equal(t, tc.wantURL != "", ok)
			if ok {
				assert.Equal(t, tc.wantTitle, opt.ToString(item.Title))
				assert.Equal(t, tc.wantURL, opt.ToString(item.URL))
				assert.Equal(t, tc.wantURL, opt.ToString(item.ExternalURL))
			}
		})
	}
}
