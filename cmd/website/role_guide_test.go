package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRoleGuideRoutes(t *testing.T) {
	mux := http.NewServeMux()
	registerRoleGuide(mux)

	for _, asset := range []struct {
		path, contentType, body string
	}{
		{"/srsfile.html", "text/html", "Role guide"},
		{"/srsfile.css", "text/css", ".feature"},
		{"/srsfile.js", "javascript", "renderFeatures"},
	} {
		t.Run(asset.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, asset.path, nil))
			if w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Content-Type"), asset.contentType) || !strings.Contains(w.Body.String(), asset.body) {
				t.Fatalf("%s returned status %d, type %q, expected content %q: %t", asset.path, w.Code, w.Header().Get("Content-Type"), asset.body, strings.Contains(w.Body.String(), asset.body))
			}
		})
	}

	head := httptest.NewRecorder()
	mux.ServeHTTP(head, httptest.NewRequest(http.MethodHead, "/srsfile.html", nil))
	if head.Code != http.StatusOK || head.Body.Len() != 0 || head.Header().Get("X-Robots-Tag") != "noindex, follow" {
		t.Fatalf("HEAD guide returned status %d, body length %d, robots %q", head.Code, head.Body.Len(), head.Header().Get("X-Robots-Tag"))
	}
}
