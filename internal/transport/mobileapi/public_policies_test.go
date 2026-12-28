package mobileapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPublicLanguagePrefersSupportedQueryAndFallsBack(t *testing.T) {
	tests := []struct {
		name   string
		query  string
		header string
		want   string
	}{
		{name: "query", query: "?lang=te", header: "hi-IN, en;q=0.8", want: "te"},
		{name: "accept language", header: "hi-IN, en;q=0.8", want: "hi"},
		{name: "unsupported", query: "?lang=fr", header: "te-IN", want: "en"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/mobile/public/policies"+test.query, nil)
			req.Header.Set("Accept-Language", test.header)
			if got := publicLanguage(req); got != test.want {
				t.Fatalf("publicLanguage() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestLocalizedPublicPoliciesStayComplete(t *testing.T) {
	for _, language := range []string{"en", "hi", "te", "unsupported"} {
		sections, faq := localizedPublicPolicies(language)
		if len(sections) != 4 || len(faq) != 3 {
			t.Fatalf("language %q returned %d sections and %d FAQ entries", language, len(sections), len(faq))
		}
		for _, section := range sections {
			if section["slug"] == "" || section["title"] == "" || section["summary"] == "" {
				t.Fatalf("language %q has incomplete section: %#v", language, section)
			}
		}
	}
}
