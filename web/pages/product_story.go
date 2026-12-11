package pages

import (
	"fmt"
	"strings"

	"github.com/wecratfs/commerce/internal/web/viewmodels"
	"github.com/wecratfs/commerce/web/components"
)

func productStoryPreview(story string) string {
	words := strings.Fields(story)
	const maxWords = 38
	if len(words) <= maxWords {
		return strings.Join(words, " ")
	}
	return strings.Join(words[:maxWords], " ") + "…"
}

func activeProductVariant(product viewmodels.Product) (viewmodels.ProductVariant, bool) {
	for _, variant := range product.Variants {
		if selectedProductVariant(variant, product) {
			return variant, true
		}
	}
	if len(product.Variants) > 0 {
		return product.Variants[0], true
	}
	return viewmodels.ProductVariant{}, false
}

// productSizeDimensions resolves L, W, H (cm) from the selected variant first, falling back to product description specs.
func productSizeDimensions(product viewmodels.Product) (string, string, string) {
	if variant, ok := activeProductVariant(product); ok && variant.ShippingLength != "" && variant.ShippingWidth != "" && variant.ShippingHeight != "" {
		return variant.ShippingLength, variant.ShippingWidth, variant.ShippingHeight
	}
	if info, ok := components.ProductDimensionInfo(product); ok && info.Length != "" && info.Width != "" && info.Height != "" {
		return info.Length, info.Width, info.Height
	}
	return "", "", ""
}

// productWeightDisplay formats the selected variant weight in grams or falls back to the product Weight specification.
func productWeightDisplay(product viewmodels.Product) string {
	if variant, ok := activeProductVariant(product); ok {
		if text := variantWeightText(variant); text != "" {
			return text
		}
	}
	return components.SpecificationValue(product.Description, "Weight")
}

func variantDimensionsText(variant viewmodels.ProductVariant) string {
	if variant.ShippingLength != "" && variant.ShippingWidth != "" && variant.ShippingHeight != "" {
		return fmt.Sprintf("%s × %s × %s cm", variant.ShippingLength, variant.ShippingWidth, variant.ShippingHeight)
	}
	return ""
}

func variantWeightText(variant viewmodels.ProductVariant) string {
	if w := strings.TrimSpace(variant.ShippingWeight); w != "" {
		return w + " g"
	}
	return ""
}
