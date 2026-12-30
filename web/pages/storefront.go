package pages

import (
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/a-h/templ"
	"github.com/wecratfs/commerce/internal/domain/storefront"
	"github.com/wecratfs/commerce/internal/identity"
	"github.com/wecratfs/commerce/internal/web/viewmodels"
	"github.com/wecratfs/commerce/web/assets"
	"github.com/wecratfs/commerce/web/components"
)

func storefrontThemeStyle(p viewmodels.CustomerPage) string {
	if p.Storefront == nil {
		return ""
	}
	t := p.Storefront.Theme
	// Font names come from the validated allowlist. Unquoted CSS family names
	// avoid double entity escaping in templ's style-attribute sanitizer.
	return fmt.Sprintf("--brand-primary:%s;--forest:%s;--heading:%s;--brand-terracotta:%s;--terracotta:%s;--brand-surface:%s;--surface:%s;--paper:%s;--sans:%s,Arial,sans-serif;--serif:%s,Georgia,serif", t.Primary, t.Primary, t.Primary, t.Accent, t.Accent, t.Background, t.Background, t.Background, t.BodyFont, t.HeadingFont)
}
func storefrontPreviewID(p viewmodels.CustomerPage) string {
	if p.StorefrontPreview {
		return fmt.Sprint(p.StorefrontRevision)
	}
	return ""
}
func storefrontSectionStyle(s storefront.Section) string {
	r := s.Responsive
	desktop := r.DesktopColumns
	if desktop == 0 {
		desktop = 6
	}
	tablet := r.TabletColumns
	if tablet == 0 {
		tablet = 3
	}
	mobile := r.MobileColumns
	if mobile == 0 {
		mobile = 2
	}
	return fmt.Sprintf("--sf-columns:%d;--sf-tablet-columns:%d;--sf-mobile-columns:%d;--sf-spacing:%dpx;--sf-mobile-spacing:%dpx", desktop, tablet, mobile, r.Spacing, r.MobileSpacing)
}
func storefrontProductURL(p viewmodels.CustomerPage, s storefront.Section) string {
	if s.Selection.Mode == "featured" {
		return "/featured-products"
	}

	if s.Button.URL != "" {
		return campaignURL(p, s.Button.URL)
	}
	q := url.Values{}
	category := s.Selection.Category
	if category == "" && s.Selection.Mode == "category" {
		category = p.HomeSelectedCategory
	}
	if category != "" {
		q.Set("category", category)
	}
	if s.Selection.Mode == "newest" {
		q.Set("sort", "newest")
	}
	if s.Selection.Available || p.Route == "/" {
		q.Set("availability", "in-stock")
	}
	if s.Selection.MaxPrice == 149999 {
		q.Set("price", "under-1500")
	}
	q.Set("storefront_section", s.ID)
	if p.Route != "/" {
		if p.StorefrontPage != nil && slices.ContainsFunc(p.StorefrontPage.Sections, func(v storefront.Section) bool { return v.ID == s.ID }) {
			q.Set("storefront_page", p.StorefrontPage.Slug)
		} else if p.StorefrontTemplate.ID != "" {
			q.Set("storefront_template", p.StorefrontTemplate.ID)
		}
	}
	return "/products?" + q.Encode()
}

func storefrontCategoryURL(p viewmodels.CustomerPage, sectionID, category string) string {
	q := url.Values{}
	for key, values := range p.Filters {
		q[key] = append([]string(nil), values...)
	}
	q.Set("home_category", category)
	return p.Route + "?" + q.Encode() + "#section-" + sectionID
}
func contentParagraphs(text string) []string {
	return strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n\n")
}

func storefrontFeatureValue(p viewmodels.CustomerPage, name string) string {
	if p.Storefront == nil {
		return "true"
	}
	f := p.Storefront.Settings.Features
	enabled := true
	switch name {
	case "wishlist":
		enabled = f.Wishlist
	case "quick-view":
		enabled = f.QuickView
	case "reviews":
		enabled = f.Reviews
	case "coupons":
		enabled = f.Coupons
	}
	return fmt.Sprint(enabled)
}

func storefrontHeroMotion(p viewmodels.CustomerPage) storefront.HeroMotion {
	if p.Storefront != nil && p.Route == "/" {
		return p.Storefront.HeroMotion
	}
	return storefront.HeroMotion{}
}

func storefrontImagePosition(p viewmodels.CustomerPage, src string) string {
	if value := p.MediaPositions[src]; value != "" {
		return "object-position:" + value
	}
	return ""
}
func storefrontImageAlt(p viewmodels.CustomerPage, src, alt string) string {
	if alt != "" {
		return identity.DisplayName(alt)
	}
	return identity.DisplayName(p.MediaAlt[src])
}

func galleryStorefrontLogo(p []viewmodels.CustomerPage) string {
	if len(p) > 0 && p[0].Storefront != nil && p[0].Storefront.Theme.Logo != "" {
		return p[0].Storefront.Theme.Logo
	}
	return "/assets/images/brand/weevcrafts-logo.png"
}

func storefrontActionLabel(labels []string) string {
	if len(labels) > 0 && labels[0] != "" {
		return labels[0]
	}
	return "View all"
}

type storefrontTextSpan struct{ Kind, Text, URL string }

var storefrontInline = regexp.MustCompile(`\*\*([^*]+)\*\*|\*([^*]+)\*|\[([^\]]+)\]\(([^)]+)\)`)

func storefrontTextSpans(text string) []storefrontTextSpan {
	var spans []storefrontTextSpan
	offset := 0
	for _, match := range storefrontInline.FindAllStringSubmatchIndex(text, -1) {
		if match[0] > offset {
			spans = append(spans, storefrontTextSpan{Text: text[offset:match[0]]})
		}
		span := storefrontTextSpan{Text: text[match[0]:match[1]]}
		if match[2] >= 0 {
			span.Kind = "strong"
			span.Text = text[match[2]:match[3]]
		} else if match[4] >= 0 {
			span.Kind = "em"
			span.Text = text[match[4]:match[5]]
		} else {
			href := text[match[8]:match[9]]
			if storefront.SafeURL(href) {
				span.Kind = "link"
				span.Text = text[match[6]:match[7]]
				span.URL = href
			}
		}
		spans = append(spans, span)
		offset = match[1]
	}
	if offset < len(text) {
		spans = append(spans, storefrontTextSpan{Text: text[offset:]})
	}
	for i := range spans {
		spans[i].Text = identity.DisplayName(spans[i].Text)
	}
	return spans
}

func storefrontResponsivePosition(p viewmodels.CustomerPage, desktop, mobile string) string {
	d, m := p.MediaPositions[desktop], p.MediaPositions[mobile]
	if d == "" && m == "" {
		return ""
	}
	if d == "" {
		d = "50% 50%"
	}
	if m == "" {
		m = d
	}
	return "--sf-media-desktop:" + d + ";--sf-media-mobile:" + m + ";object-position:var(--sf-media-current," + d + ")"
}

func storefrontCollectionImage(image string) string {
	if strings.HasPrefix(image, "/") || strings.HasPrefix(image, "https://") {
		return image
	}
	return "/assets/images/customer/" + image
}

func storefrontTemplateImage(p viewmodels.CustomerPage, fallback string) string {
	if p.StorefrontTemplate.Image != "" {
		return p.StorefrontTemplate.Image
	}
	return fallback
}
func storefrontNativeHeading(p viewmodels.CustomerPage, fallback string) string {
	if p.StorefrontTemplate.Title != "" {
		return identity.DisplayName(p.StorefrontTemplate.Title)
	}
	return identity.DisplayName(html.UnescapeString(fallback))
}
func storefrontNativeDescription(p viewmodels.CustomerPage, fallback string) string {
	if p.StorefrontTemplate.Description != "" {
		return identity.DisplayName(p.StorefrontTemplate.Description)
	}
	return identity.DisplayName(html.UnescapeString(fallback))
}

type heroPreload struct {
	DesktopSrc, DesktopSrcSet, DesktopMedia string
	MobileSrc, MobileSrcSet, MobileMedia    string
}

func heroPreloadImages(p viewmodels.CustomerPage) heroPreload {
	if p.Route != "/" {
		return heroPreload{}
	}
	if p.Storefront != nil {
		slides := p.Storefront.OrderedSlides()
		if len(slides) == 0 || slides[0].Image == "" {
			return heroPreload{}
		}
		s := slides[0]
		out := heroPreload{
			DesktopSrc:    components.MediaDeliveryURL(s.Image),
			DesktopSrcSet: components.ResponsiveImageSrcSet(s.Image, ""),
		}
		if s.MobileImage != "" {
			out.DesktopMedia = "(min-width:801px)"
			out.MobileSrc = components.MediaDeliveryURL(s.MobileImage)
			out.MobileSrcSet = components.ResponsiveImageSrcSet(s.MobileImage, "")
			out.MobileMedia = "(max-width:800px)"
		}
		return out
	}
	return heroPreload{
		DesktopSrc:    "/assets/images/customer/craft-banner.webp",
		DesktopSrcSet: components.ResponsiveImageSrcSet("/assets/images/customer/craft-banner.webp", ""),
		DesktopMedia:  "(min-width:600px)",
		MobileSrc:     "/assets/images/customer/craft-mobile-banner.webp",
		MobileSrcSet:  components.ResponsiveImageSrcSet("/assets/images/customer/craft-mobile-banner.webp", ""),
		MobileMedia:   "(max-width:599px)",
	}
}

func needsFirebaseUpfront(route string) bool {
	return isAuthPage(route) || route == "/forgot-password" || route == "/reset-password" || route == "/verify-email" || strings.HasPrefix(route, "/account")
}

func cfAnalyticsTokenJSON(token string) string {
	encoded, _ := json.Marshal(token)
	return string(encoded)
}

func inlineStyleAsset(asset, includes string) templ.Component {
	rawCSS := strings.ReplaceAll(string(assets.CSS("css/"+asset)), "</style", `<\/style`)
	if includes != "" {
		return templ.Raw(fmt.Sprintf(`<style data-asset="%s" data-includes="%s">%s</style>`, html.EscapeString(asset), html.EscapeString(includes), rawCSS))
	}
	return templ.Raw(fmt.Sprintf(`<style data-asset="%s">%s</style>`, html.EscapeString(asset), rawCSS))
}

// Hide discovery links to category filters with no published products.
func collectionAvailable(p viewmodels.CustomerPage, target string) bool {
	return viewmodels.CollectionAvailable(p, target)
}

func campaignURL(p viewmodels.CustomerPage, target string) string {
	if !collectionAvailable(p, target) {
		return "/products?availability=in-stock"
	}
	return target
}

func displaySection(p viewmodels.CustomerPage, s storefront.Section) bool {
	if s.Hidden {
		return false
	}
	if p.Route != "/" || p.Mock || p.StorefrontPreview {
		return true
	}
	if s.Type == "products" && p.SectionProducts != nil && len(p.SectionProducts[s.ID]) == 0 && !(s.Selection.Mode == "category" && s.Selection.Category == "") {
		return false
	}
	if s.Type == "collections" {
		for _, item := range s.Items {
			if collectionAvailable(p, item.URL) {
				return true
			}
		}
		return false
	}
	return true
}

// Reuse the published artwork without promoting domestic-only campaigns.
func usHero(p viewmodels.CustomerPage) []storefront.Slide {
	if p.Storefront == nil {
		return nil
	}
	slides := p.Storefront.OrderedSlides()
	if len(slides) == 0 {
		return nil
	}
	s := slides[0]
	s.Kicker = "United States collection"
	s.Title = "Made in India. Delivered to the US."
	s.Text = "Shop Indian makers in US dollars. See shipping, duties and taxes before you pay."
	s.Button = storefront.Link{Label: "Shop the US collection", URL: "/products"}
	s.Secondary = storefront.Link{}
	return []storefront.Slide{s}
}
