package main

import (
	"encoding/json"
	"net/http"
	"runtime/debug"
)

type versionInfo struct {
	Go       string            `json:"go"`
	Path     string            `json:"path"`
	Settings map[string]string `json:"settings"`
}

func readVersion() (versionInfo, bool) {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return versionInfo{}, false
	}
	settings := make(map[string]string, len(info.Settings))
	for _, setting := range info.Settings {
		settings[setting.Key] = setting.Value
	}
	return versionInfo{Go: info.GoVersion, Path: info.Path, Settings: settings}, true
}

func handleVersion(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	info, ok := readVersion()
	if !ok {
		writeJSONError(w, http.StatusInternalServerError, "build information unavailable", nil)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(info)
}
