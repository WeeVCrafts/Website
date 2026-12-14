package pages_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/wecratfs/commerce/internal/web/viewmodels"
	"github.com/wecratfs/commerce/web/admin"
	"github.com/wecratfs/commerce/web/assets"
	"github.com/wecratfs/commerce/web/pages"
	"github.com/wecratfs/commerce/web/selleradmin"
	"github.com/wecratfs/commerce/web/supportportal"
	"github.com/wecratfs/commerce/web/workspaces"
)

func TestDocumentsVersionDependencyURLsAndMatchFontPreloads(t *testing.T) {
	fontCSS, err := assets.FS.ReadFile("css/fonts.min.css")
	if err != nil {
		t.Fatal(err)
	}
	customerFontCSS, err := assets.FS.ReadFile("css/customer-fonts.min.css")
	if err != nil {
		t.Fatal(err)
	}
	versioned := func(name string) string {
		t.Helper()
		data, err := assets.FS.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256(data)
		return fmt.Sprintf("/assets/%s?v=%x", name, digest[:8])
	}
	for _, tc := range []struct {
		name        string
		document    templ.Component
		scripts     []string
		preloaded   []string
		inlineFonts bool
	}{
		{"storefront", pages.Document(viewmodels.CustomerPage{Route: "/products"}), []string{"htmx", "alpine"}, []string{"dm-sans-400", "playfair-display-500", "playfair-display-600"}, true},
		{"admin", admin.AdminDocument(viewmodels.AdminPage{}), []string{"htmx", "alpine"}, []string{"inter-latin", "roboto-latin"}, false},
		{"seller", selleradmin.Document(viewmodels.SellerAdminPage{}), []string{"htmx", "alpine"}, []string{"inter-latin", "roboto-latin"}, false},
		{"support", supportportal.SupportDocument(viewmodels.SupportPortalPage{}), []string{"alpine"}, []string{"inter-latin", "roboto-latin"}, false},
		{"workspaces", workspaces.Document(viewmodels.WorkspacePage{}), nil, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := tc.document.Render(context.Background(), &out); err != nil {
				t.Fatal(err)
			}
			html := out.String()
			for _, script := range tc.scripts {
				if !strings.Contains(html, `src="`+versioned("js/"+script+".min.js")+`"`) {
					t.Errorf("%s script must use its current content version", script)
				}
			}
			activeFontCSS := fontCSS
			if tc.inlineFonts {
				activeFontCSS = customerFontCSS
				if !strings.Contains(html, `data-asset="customer-fonts.min.css"`) || !strings.Contains(html, `font-family:"DM Sans"`) || strings.Contains(html, "material-symbols-ui.woff2") || strings.Contains(html, "@templ.Raw") {
					t.Error("storefront must inline customer-fonts.min.css without literal templ tags or icon font download")
				}
			} else if !strings.Contains(html, `href="`+versioned("css/fonts.min.css")+`"`) {
				t.Error("font stylesheet must use its current content version")
			}
			if tc.name == "storefront" && strings.Contains(html, `rel="preload" href="`+versioned("fonts/cormorant-garamond-600.woff2")+`"`) {
				t.Error("storefront must not preload its unused Cormorant Garamond font")
			}
			for _, font := range tc.preloaded {
				url := versioned("fonts/" + font + ".woff2")
				if !strings.Contains(html, `href="`+url+`"`) || !strings.Contains(string(activeFontCSS), url) {
					t.Errorf("%s font preload and CSS must request the same content URL", font)
				}
			}
		})
	}
}

func TestStorefrontCloudflareAnalyticsLoadsAsynchronouslyOnlyOutsidePreview(t *testing.T) {
	var out bytes.Buffer
	err := pages.Document(viewmodels.CustomerPage{
		Route:                    "/",
		CloudflareAnalyticsToken: "7e7ed33ecc854e72bab9730137cbcd1d",
	}).Render(context.Background(), &out)
	if err != nil {
		t.Fatal(err)
	}
	html := out.String()
	if !strings.Contains(html, `data-cf-analytics="7e7ed33ecc854e72bab9730137cbcd1d"`) || !strings.Contains(html, `requestIdleCallback`) {
		t.Fatal("expected deferred requestIdleCallback loader for Cloudflare analytics")
	}
	if strings.Contains(html, `<script src="https://static.cloudflareinsights.com/`) || strings.Contains(html, `<script defer src="https://static.cloudflareinsights.com/`) {
		t.Fatal("analytics beacon must not be injected as a blocking script tag")
	}

	out.Reset()
	err = pages.Document(viewmodels.CustomerPage{
		Route:                    "/",
		StorefrontPreview:        true,
		CloudflareAnalyticsToken: "7e7ed33ecc854e72bab9730137cbcd1d",
	}).Render(context.Background(), &out)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), `data-cf-analytics`) {
		t.Fatal("draft preview must suppress Cloudflare analytics beacon")
	}
	if !strings.Contains(html, `--brand-primary`) || strings.Contains(html, "@templ.Raw") {
		t.Fatal("homepage must inline compiled CSS rules without literal templ tags")
	}
}
