package components

import (
	"net/url"
	"testing"

	"github.com/wecratfs/commerce/internal/web/viewmodels"
)

func TestFilterCategoriesIncludesPublicProductCategoriesWithoutChangingNavigation(t *testing.T) {
	p := viewmodels.CustomerPage{
		Categories: []viewmodels.Category{
			{Slug: "arts", Name: "Arts", ShowInNavigation: true, Products: 2},
			{Slug: "crafts", Name: "Crafts", ShowInNavigation: false, Products: 4},
			{Slug: "empty", Name: "Empty", ShowInNavigation: false, Products: 0},
		},
		Filters: url.Values{},
	}

	got := FilterCategories(p)
	if len(got) != 2 || got[0].Slug != "arts" || got[1].Slug != "crafts" {
		t.Fatalf("FilterCategories() = %#v, want navigation and populated public categories", got)
	}

	navigation := NavigationCategories(p)
	if len(navigation) != 1 || navigation[0].Slug != "arts" {
		t.Fatalf("NavigationCategories() = %#v, want only curated navigation categories", navigation)
	}
}
