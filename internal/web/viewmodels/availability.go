package viewmodels

import (
	"net/url"
	"slices"
	"strings"
)

func CollectionAvailable(p CustomerPage, target string) bool {
	if p.Mock || p.StorefrontPreview || len(p.Categories) == 0 {
		return true
	}
	link, err := url.Parse(target)
	if err != nil || link.Host != "" || link.Scheme != "" {
		return true
	}
	var category string
	if link.Path == "/products" {
		category = link.Query().Get("category")
	} else if strings.HasPrefix(link.Path, "/categories/") {
		category = strings.TrimPrefix(link.Path, "/categories/")
	}
	if category == "" || category == "offers" {
		return true
	}
	if category == "sarees" {
		category = "textiles"
	}
	return slices.ContainsFunc(p.Categories, func(c Category) bool {
		return c.Slug == category && c.Products > 0 && (c.InStock == nil || *c.InStock > 0)
	})
}
