package main

import (
	"log"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/lukasschwab/go-jsonfeed"
)

func (a *app) handleShare(w http.ResponseWriter, r *http.Request) {
	// Accept an OS-initiated navigation or our own form, not a form
	// posted by another website (even one on the same tailnet).
	switch r.Header.Get("Sec-Fetch-Site") {
	case "none", "same-origin":
	default:
		http.Error(w, "Share from the installed app or the pseudofeed page over HTTPS.", http.StatusForbidden)
		return
	}
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mediaType != "application/x-www-form-urlencoded" {
		http.Error(w, "Expected a URL-encoded form.", http.StatusUnsupportedMediaType)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Could not read the shared form.", http.StatusBadRequest)
		return
	}
	item, ok := sharedLink(r.PostForm)
	if !ok {
		http.Error(w, "Nothing saved: share an HTTP or HTTPS link.", http.StatusBadRequest)
		return
	}

	if err := a.saveItem(item); err != nil {
		log.Printf("Saving shared link: %v", err)
		http.Error(w, "Could not save the shared link.", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func sharedLink(form url.Values) (jsonfeed.Item, bool) {
	title := strings.TrimSpace(form.Get("title"))
	// Some Android senders provide "Article title\nhttps://…" in text
	// instead of populating the dedicated URL field.
	for _, field := range []string{"url", "text", "title"} {
		value := strings.TrimSpace(form.Get(field))
		for _, word := range strings.Fields(value) {
			u, err := url.Parse(word)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
				continue
			}
			if field == "title" || (title == "" && field == "text") {
				title = strings.TrimSpace(value[:strings.Index(value, word)])
			}
			item := toNewItem(word, time.Now())
			if title != "" {
				item.Title = title
			}
			return item, true
		}
	}
	return jsonfeed.Item{}, false
}
