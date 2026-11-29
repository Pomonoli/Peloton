package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestSPAHandlerCachePolicies(t *testing.T) {
	root := fstest.MapFS{
		"index.html":            {Data: []byte("<!doctype html>Peloton")},
		"manifest.webmanifest":  {Data: []byte("{}")},
		"service-worker.js":     {Data: []byte("// worker")},
		"_app/version.json":     {Data: []byte("{}")},
		"_app/immutable/app.js": {Data: []byte("// app")},
	}
	handler := spaHandler(root)
	for _, tc := range []struct {
		path, cache, body string
		status            int
	}{
		{"/", "public, no-cache", "<!doctype html>Peloton", http.StatusOK},
		{"/settings", "public, no-cache", "<!doctype html>Peloton", http.StatusOK},
		{"/manifest.webmanifest", "public, no-cache", "{}", http.StatusOK},
		{"/service-worker.js", "public, no-cache", "// worker", http.StatusOK},
		{"/_app/version.json", "public, no-cache", "{}", http.StatusOK},
		{"/_app/immutable/app.js", "public, max-age=31536000, immutable", "// app", http.StatusOK},
		{"/_app/immutable/old.js", "no-store", "404 page not found\n", http.StatusNotFound},
	} {
		t.Run(tc.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if w.Code != tc.status || w.Header().Get("Cache-Control") != tc.cache || w.Body.String() != tc.body {
				t.Fatalf("status = %d, cache = %q, body = %q", w.Code, w.Header().Get("Cache-Control"), w.Body)
			}
			if tc.path == "/manifest.webmanifest" && w.Header().Get("Content-Type") != "application/manifest+json" {
				t.Fatalf("manifest Content-Type = %q", w.Header().Get("Content-Type"))
			}
		})
	}
}

func TestSPAHandlerPreservesPrivateCachePolicy(t *testing.T) {
	handler := spaHandler(fstest.MapFS{"index.html": {Data: []byte("<!doctype html>Peloton")}})
	w := httptest.NewRecorder()
	w.Header().Set("Cache-Control", "private, no-store")
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/share/token", nil))
	if w.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("Cache-Control = %q", w.Header().Get("Cache-Control"))
	}
}
