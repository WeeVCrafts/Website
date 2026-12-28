package components

import (
	"github.com/wecratfs/commerce/internal/web/viewmodels"
	"slices"
)

func NavigationCategories(p viewmodels.CustomerPage) []viewmodels.Category {
	result := []viewmodels.Category{}
	for _, category := range p.Categories {
		if category.ShowInNavigation || p.Mock {
			result = append(result, category)
		}
	}
	return result
}

// Keep navigation curated while exposing every public category with products
// in the filter. A category can be omitted from the top navigation without
// becoming undiscoverable in the catalogue.
func FilterCategories(p viewmodels.CustomerPage) []viewmodels.Category {
	result := []viewmodels.Category{}
	for _, category := range p.Categories {
		if category.ShowInNavigation || p.Mock || category.Products > 0 || category.Slug == p.Category || slices.Contains(p.Filters["category"], category.Slug) {
			result = append(result, category)
		}
	}
	return result
}
