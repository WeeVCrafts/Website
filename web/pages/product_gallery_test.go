package pages

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/wecratfs/commerce/internal/web/viewmodels"
)

func TestGalleryNavigationGeometryIsKnownBeforeScripts(t *testing.T) {
	for _, multiple := range []bool{false, true} {
		product := viewmodels.Product{Name: "Handmade piece", Slug: "piece", ImageURL: "/cover.webp", Media: []viewmodels.ProductMedia{{URL: "/cover.webp"}}}
		if multiple {
			product.Media = append(product.Media, viewmodels.ProductMedia{URL: "/detail.webp"})
		}
		var out bytes.Buffer
		if err := ProductDetail(viewmodels.CustomerPage{Route: "/products/piece", Product: product}).Render(context.Background(), &out); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out.String(), "data-gallery-single") == multiple {
			t.Fatal("server must reserve navigation only for multiple distinct media")
		}
	}
}

func TestProductDetailRendersVariantSizeWeightAndPreparationNote(t *testing.T) {
	product := viewmodels.Product{
		ID:        12,
		VariantID: 99,
		Name:      "Handwoven Stole",
		Slug:      "handwoven-stole",
		ImageURL:  "/cover.webp",
		Variants: []viewmodels.ProductVariant{{
			ID: "99", Name: "Standard", SKU: "ST-1", Price: "INR 1,200.00",
			ShippingLength: "20", ShippingWidth: "15", ShippingHeight: "4", ShippingWeight: "320",
			InStock: true,
		}},
	}
	var out bytes.Buffer
	if err := ProductDetail(viewmodels.CustomerPage{Route: "/products/handwoven-stole", Product: product}).Render(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	html := out.String()
	for _, want := range []string{"20 × 15 × 4 cm", "320 g", "Handmade preparation time"} {
		if !strings.Contains(html, want) {
			t.Fatalf("ProductDetail missing %q", want)
		}
	}
}
