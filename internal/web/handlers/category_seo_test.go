package handlers

import (
	"github.com/wecratfs/commerce/internal/web/viewmodels"
	"net/url"
	"testing"
)

func TestRetiredCategoryFilter(t *testing.T) {
	for _, tc := range []struct {
		slug    string
		missing bool
	}{
		{"home-living", true}, {"crafts", false}, {"offers", false}, {"sarees", false},
	} {
		p := viewmodels.CustomerPage{Route: "/products", Category: tc.slug, Filters: url.Values{"category": {tc.slug}}, Categories: []viewmodels.Category{{Slug: "crafts"}, {Slug: "textiles"}}}
		if missingCategory(p) != tc.missing {
			t.Errorf("unexpected missing category status for %s", tc.slug)
		}
		p.TotalResults = 1
		if missingCategory(p) {
			t.Error("populated category must stay available")
		}
		p.TotalResults = 0
		p.Filters.Add("category", "crafts")
		if missingCategory(p) {
			t.Error("multi-select filters should remain usable")
		}
	}
}
