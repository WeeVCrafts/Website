package handlers

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/wecratfs/commerce/internal/domain/storefront"
)

func TestPublicBrowseScope(t *testing.T) {
	for _, path := range []string{"/", "/products?availability=in-stock", "/products/hat"} {
		r := httptest.NewRequest("GET", path, nil)
		if !publicBrowse(r) {
			t.Fatal(path)
		}
		for _, name := range []string{guestCartCookieName, "wecratfs_session"} {
			private := r.Clone(r.Context())
			private.AddCookie(&http.Cookie{Name: name, Value: "private"})
			if publicBrowse(private) {
				t.Fatal(name)
			}
		}
		if publicBrowse(r.WithContext(storefront.WithRevision(r.Context(), storefront.Revision{Preview: true}))) {
			t.Fatal("draft")
		}
		r.Header.Set("HX-Request", "true")
		if publicBrowse(r) {
			t.Fatal("fragment")
		}
	}
	for _, path := range []string{"/checkout", "/account", "/cart", "/products/hat?variant_id=3", "/?notice=private", "/products?q=private"} {
		if publicBrowse(httptest.NewRequest("GET", path, nil)) {
			t.Fatal(path)
		}
	}
}

func TestBrowseIsolationAndExpiry(t *testing.T) {
	var c browseCache
	calls := 0
	load := func(context.Context) ([][]byte, error) {
		calls++
		return [][]byte{[]byte("before"), []byte("after")}, nil
	}
	get := func(key string) [][]byte {
		p, err := c.get(t.Context(), key, load)
		if err != nil {
			t.Fatal(err)
		}
		return p.parts
	}
	for _, token := range []string{"first", "second"} {
		if string(bytes.Join(get("1"), []byte(token))) != "before"+token+"after" {
			t.Fatal("token shared")
		}
	}
	if calls != 1 {
		t.Fatal(calls)
	}
	get("2")
	c.mu.Lock()
	entry := c.entries["1"]
	entry.expires = time.Now().Add(-time.Second)
	c.entries["1"] = entry
	c.mu.Unlock()
	get("1")
	if calls != 3 {
		t.Fatal(calls)
	}
	fail := errors.New("interrupted")
	_, err := c.get(t.Context(), "3", func(context.Context) ([][]byte, error) { return nil, fail })
	if !errors.Is(err, fail) {
		t.Fatal(err)
	}
	get("3")
	if calls != 4 {
		t.Fatal("cached failure")
	}
}

func TestBrowseGzip(t *testing.T) {
	for _, parts := range [][][]byte{
		{nil, nil},
		{[]byte("a"), []byte("b"), nil, []byte("c")},
		{bytes.Repeat([]byte("crafts"), 40000), nil, bytes.Repeat([]byte("page"), 16000)},
	} {
		m := newBrowseMarkup(parts)
		for _, encoding := range []string{"gzip, deflate, br", "gzip;q=0", "identity", "gzip"} {
			for _, value := range []string{"a", "b"} {
				token := []byte(strings.Repeat(value, 43))
				r := httptest.NewRequest("GET", "/", nil)
				r.Header.Set("Accept-Encoding", encoding)
				w := httptest.NewRecorder()
				m.write(w, r, token)
				var body io.Reader = w.Body
				if encoding == "gzip" || encoding == "gzip, deflate, br" {
					if w.Header().Get("Content-Encoding") != "gzip" {
						t.Fatal("missing gzip")
					}
					z, err := gzip.NewReader(body)
					if err != nil {
						t.Fatal(err)
					}
					defer z.Close()
					body = z
				} else if w.Header().Get("Content-Encoding") != "" {
					t.Fatal("unexpected encoding")
				}
				got, err := io.ReadAll(body)
				if err != nil || !bytes.Equal(got, bytes.Join(parts, token)) {
					t.Fatalf("incorrect body for %s: %v", encoding, err)
				}
			}
		}
	}
}
