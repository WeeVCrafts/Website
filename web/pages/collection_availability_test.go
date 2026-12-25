package pages

import (
	"testing"

	"github.com/wecratfs/commerce/internal/web/viewmodels"
)

func TestDiscoveryLinksUseCatalogueCounts(t *testing.T) {
	page := viewmodels.CustomerPage{Categories: []viewmodels.Category{
		{Slug: "home"},
		{Slug: "textiles", Products: 2},
	}}
	for _, tc := range []struct {
		target string
		show   bool
	}{
		{"/products?category=home", false},
		{"/products?category=home-living", false},
		{"/categories/textiles", true},
		{"/products?category=sarees", true},
		{"/products?category=offers", true},
		{"/products?q=ceramic", true},
	} {
		if got := collectionAvailable(page, tc.target); got != tc.show {
			t.Errorf("%s visibility = %v, want %v", tc.target, got, tc.show)
		}
	}
}

func TestCampaignStockRecovery(t *testing.T) {
	stock := 0
	page := viewmodels.CustomerPage{Route: "/", Categories: []viewmodels.Category{{Slug: "gifts", Products: 2, InStock: &stock}}}
	const url = "/products?category=gifts"
	if campaignURL(page, url) != "/products?availability=in-stock" {
		t.Fatal("out of stock category promoted")
	}
	stock = 1
	if campaignURL(page, url) != url {
		t.Fatal("restocked category still hidden")
	}
}
