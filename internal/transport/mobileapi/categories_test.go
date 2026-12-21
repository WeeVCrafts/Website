package mobileapi

import (
	"net/http/httptest"
	"testing"
)

func TestCategoryRevalidationTracksStock(t *testing.T) {
	r := httptest.NewRequest("GET", "/api/v1/mobile/public/categories", nil)
	read := func(stock int) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		writeCategories(w, r, []map[string]any{{"slug": "gift", "in_stock_count": stock}})
		return w
	}
	w := read(1)
	if w.Code != 200 || w.Header().Get("Cache-Control") != "private, no-cache" || w.Header().Get("ETag") == "" {
		t.Fatal("missing private category validator")
	}
	r.Header.Set("If-None-Match", w.Header().Get("ETag"))
	if match := read(1); match.Code != 304 || match.Body.Len() != 0 {
		t.Fatal("unchanged response sent twice")
	}
	if changed := read(0); changed.Code != 200 || changed.Header().Get("ETag") == w.Header().Get("ETag") {
		t.Fatal("stale inventory")
	}
}
