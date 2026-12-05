package main

import (
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"mime"
	"slices"
	"strings"

	"html/template"
	"net/http"
	neturl "net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
	"github.com/lukasschwab/go-jsonfeed"
	opt "github.com/lukasschwab/optional"
)

const (
	ApplicationName = "pseudofeed"
)

//go:embed templates/html.tmpl
var htmlTemplate string

//go:embed static
var staticFiles embed.FS

type app struct {
	feedPath             string
	tmpl                 *template.Template
	formOriginProtection http.CrossOriginProtection
}

func initFeed(feedPath string) error {
	// Initialize the feed file if it doesn't exist.
	if _, err := os.Stat(feedPath); !os.IsNotExist(err) {
		return err
	}
	log.Println("Creating new feed file: " + feedPath)
	feed := jsonfeed.NewFeed("Pseudofeed Pages", []jsonfeed.Item{})
	data, err := feed.ToJSON()
	if err != nil {
		return err
	}
	return os.WriteFile(feedPath, data, 0644)
}

func main() {
	port := flag.String("port", "8081", "Port to run the server on")
	version := flag.Bool("version", false, "Print build information as JSON and exit")
	flag.Parse()
	if *version {
		info, ok := readVersion()
		if !ok {
			log.Fatal("build information unavailable")
		}
		if err := json.NewEncoder(os.Stdout).Encode(info); err != nil {
			log.Fatal(err)
		}
		return
	}
	if port == nil || *port == "" {
		panic("Port is required")
	}
	if !strings.HasPrefix(*port, ":") {
		*port = ":" + *port
	}

	userConfigDir, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	feedPath := filepath.Join(userConfigDir, ApplicationName)
	mux, err := newMux(feedPath)
	if err != nil {
		log.Fatal(err)
	}
	log.Println("Using feed file: " + feedPath)

	log.Printf("Listening on %s", *port)
	if err := http.ListenAndServe(*port, loggingMiddleware(mux)); err != nil {
		panic(err)
	}
}

func newMux(feedPath string) (*http.ServeMux, error) {
	tmpl, err := template.New("html").Parse(htmlTemplate)
	if err != nil {
		return nil, fmt.Errorf("parsing index template: %w", err)
	}
	if err := initFeed(feedPath); err != nil {
		return nil, fmt.Errorf("initializing feed: %w", err)
	}
	a := &app{feedPath: feedPath, tmpl: tmpl}
	mux := http.NewServeMux()
	assets := http.FileServerFS(staticFiles)
	mux.Handle("GET /static/", assets)
	mux.HandleFunc("GET /sw.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript")
		http.ServeFileFS(w, r, staticFiles, "static/sw.js")
	})
	mux.HandleFunc("GET /static/site.webmanifest", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/manifest+json")
		assets.ServeHTTP(w, r)
	})
	mux.HandleFunc("GET /feed.json", a.handleFeedJSON)
	mux.HandleFunc("GET /version", handleVersion)
	mux.HandleFunc("GET /{$}", a.handleIndex)
	mux.HandleFunc("POST /{$}", a.handleCreate)
	mux.HandleFunc("POST /share", a.handleShare)
	return mux, nil
}

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start))
	})
}

func writeJSONError(w http.ResponseWriter, status int, errMsg string, raw error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	resp := map[string]string{"error": errMsg}
	if raw != nil {
		resp["raw"] = raw.Error()
	}
	json.NewEncoder(w).Encode(resp)
}

func (a *app) handleFeedJSON(w http.ResponseWriter, r *http.Request) {
	raw, err := os.ReadFile(a.feedPath)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Error reading file", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(raw)
}

func (a *app) handleIndex(w http.ResponseWriter, r *http.Request) {
	raw, err := os.ReadFile(a.feedPath)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Error reading file", err)
		return
	}

	feed, err := jsonfeed.Parse(raw)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Error parsing JSON", err)
		return
	}

	slices.Reverse(feed.Items)
	// Make the dates human-readable.
	for i := range feed.Items {
		feed.Items[i].DatePublished = parseDate(feed.Items[i].DatePublished)
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := a.tmpl.Execute(w, feed.Items); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Error executing template", err)
		return
	}
}

func (a *app) handleCreate(w http.ResponseWriter, r *http.Request) {
	type Request struct {
		URL string `json:"url"`
	}

	var req Request
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	isForm := mediaType == "application/x-www-form-urlencoded"
	if isForm {
		if err := a.formOriginProtection.Check(r); err != nil {
			writeJSONError(w, http.StatusForbidden, "Submit the form from the pseudofeed page", nil)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		if err := r.ParseForm(); err != nil {
			writeJSONError(w, http.StatusBadRequest, "Invalid request", err)
			return
		}
		req.URL = r.PostForm.Get("url")
	} else if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request", err)
		return
	}
	if req.URL == "" {
		writeJSONError(w, http.StatusBadRequest, "URL is required", nil)
		return
	}

	if err := a.saveItem(toNewItem(req.URL, time.Now())); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Could not save item", err)
		return
	}
	if isForm {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

func (a *app) saveItem(item jsonfeed.Item) error {
	raw, err := os.ReadFile(a.feedPath)
	if err != nil {
		return err
	}

	feed, err := jsonfeed.Parse(raw)
	if err != nil {
		return fmt.Errorf("parsing stored feed: %w", err)
	}

	feed.Items = append(feed.Items, item)
	if err := feed.Validate(); err != nil {
		return fmt.Errorf("validating feed: %w", err)
	}

	bytes, err := json.MarshalIndent(feed, "", "\t")
	if err != nil {
		return err
	}

	return os.WriteFile(a.feedPath, bytes, 0644)
}

func toNewItem(data string, now time.Time) jsonfeed.Item {
	title, url, ok := parseSharedFromAndroid(data)
	if !ok {
		// We can't split an Android share string, so just treat the whole data
		// as the URL and also use the URL as a title.
		//
		// We can also attempt to parse and normalize the URL, but if data isn't
		// a parseable URL just pass it on unchanged.
		if parsed, err := neturl.Parse(url); err == nil {
			parsed.Fragment, _, _ = strings.Cut(parsed.Fragment, ":~:")
			data = parsed.String()
		}
		title, url = data, data
	}
	return jsonfeed.Item{
		ID:            uuid.New().String(),
		Title:         title,
		URL:           url,
		ExternalURL:   url,
		DatePublished: now,
	}
}

// parseSharedFromAndroid compensates for Android's default share-from-chrome
// behavior. Sharing a Wikipedia page to pseudofeed via [HTTP Shortcuts] yields
// a "data" string like this rather than a raw URL:
//
//	Enver Hoxha - Wikipedia https://en.m.wikipedia.org/wiki/Enver_Hoxha
//
// This function separates a title (`Enver Hoxha - Wikipedia`) and a URL from
// that data. I'm hoping for a consistent format, where the token after the last
// space is always the URL.
//
// [HTTP Shortcuts]: https://http-shortcuts.rmy.ch/
func parseSharedFromAndroid(data string) (title, url string, ok bool) {
	data = strings.TrimSpace(data)
	lastSpace := strings.LastIndex(data, " ")
	if lastSpace == -1 {
		return "", data, false
	}
	title, url = data[:lastSpace], data[lastSpace+1:]

	// Sanity-check the and normalize the extracted URL.
	parsed, err := neturl.Parse(url)
	if err != nil {
		log.Printf("Failed parsing URL: %v", err)
		return "", data, false
	} else if parsed.Host == "" {
		log.Println("Failed parsing URL: no host")
		return "", data, false
	}
	parsed.Fragment, _, _ = strings.Cut(parsed.Fragment, ":~:")
	url = parsed.String()

	return title, url, true
}

// parseDate is unsafe.
func parseDate(datestring opt.String) opt.String {
	s := opt.ToString(datestring)
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}

	return (opt.String)(t.Format(time.DateTime))
}
