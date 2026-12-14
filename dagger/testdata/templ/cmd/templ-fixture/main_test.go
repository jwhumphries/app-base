package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestHealthz(t *testing.T) {
	e := newServer(fstest.MapFS{})
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestIndexUsesManifest(t *testing.T) {
	e := newServer(fstest.MapFS{".vite/manifest.json": {Data: []byte(`{"src/islands/main.tsx":{"file":"assets/main-x.js"}}`)}})
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if !strings.Contains(rec.Body.String(), "/static/assets/main-x.js") {
		t.Errorf("body = %q, want the hashed entry", rec.Body.String())
	}
}
