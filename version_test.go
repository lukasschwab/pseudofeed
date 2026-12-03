package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestVersionEndpoint(t *testing.T) {
	mux := newMux()
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/version", nil))
	if res.Code != http.StatusOK {
		t.Fatalf("GET /version: got status %d, want 200", res.Code)
	}
	if got := res.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	if got := res.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}

	// Test binaries need not contain Git metadata or a build package path.
	var body struct {
		Go       string            `json:"go"`
		Path     *string           `json:"path"`
		Settings map[string]string `json:"settings"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Go == "" || body.Path == nil || body.Settings == nil {
		t.Errorf("incomplete build information: %+v", body)
	}

	res = httptest.NewRecorder()
	mux.ServeHTTP(res, httptest.NewRequest(http.MethodPost, "/version", nil))
	if res.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST /version: got status %d, want 405", res.Code)
	}
}
