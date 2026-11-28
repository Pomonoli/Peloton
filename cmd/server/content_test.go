package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRequestMetricLabelsUseRegisteredPatterns(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /content/{token}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	for _, tc := range []struct {
		method, path, wantMethod, wantPath string
	}{
		{http.MethodGet, "/content/sample-token", http.MethodGet, "/content/{token}"},
		{http.MethodGet, "/content/other-token", http.MethodGet, "/content/{token}"},
		{http.MethodHead, "/content/sample-token", http.MethodHead, "/content/{token}"},
		{"OTHER", "/unregistered", "other", "unmatched"},
	} {
		r := httptest.NewRequest(tc.method, tc.path, nil)
		mux.ServeHTTP(httptest.NewRecorder(), r)
		method, path := requestMetricLabels(r)
		if method != tc.wantMethod || path != tc.wantPath {
			t.Errorf("%s %s: labels = %q %q, want %q %q", tc.method, tc.path, method, path, tc.wantMethod, tc.wantPath)
		}
	}
}
