package pages

import (
	"bytes"
	"testing"

	"github.com/wecratfs/commerce/internal/web/viewmodels"
)

func TestPolicySectionsCoverSupportedLanguages(t *testing.T) {
	for _, language := range []string{"en", "hi", "te", "fr"} {
		sections := policySections(viewmodels.CustomerPage{Route: "/privacy", UserLanguage: language})
		if len(sections) != 7 {
			t.Fatalf("language %q returned %d privacy sections, want 7", language, len(sections))
		}
		for _, section := range sections {
			if section.Title == "" || section.Copy == "" {
				t.Fatalf("language %q has incomplete policy section: %#v", language, section)
			}
		}
	}
}

func TestFAQEntriesCoverSupportedLanguages(t *testing.T) {
	for _, language := range []string{"en", "hi", "te", "fr"} {
		entries := faqEntries(language)
		if len(entries) != 5 {
			t.Fatalf("language %q returned %d FAQ entries, want 5", language, len(entries))
		}
	}
}

func TestRenderedPolicyUsesSelectedLanguage(t *testing.T) {
	for _, test := range []struct {
		language string
		want     string
	}{
		{language: "hi", want: "हम क्या उपयोग करते हैं"},
		{language: "te", want: "మేము ఉపయోగించే సమాచారం"},
	} {
		var output bytes.Buffer
		if err := PolicyContent(viewmodels.CustomerPage{Route: "/privacy", UserLanguage: test.language}).Render(t.Context(), &output); err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(output.Bytes(), []byte(test.want)) {
			t.Fatalf("language %q did not render translated policy heading", test.language)
		}
	}
}
