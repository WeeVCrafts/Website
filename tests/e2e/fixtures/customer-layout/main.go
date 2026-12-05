// A loopback-only rendering fixture. Browser tests stub the API separately;
// this process has no database, credentials, or payment integration.
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"strconv"

	"github.com/wecratfs/commerce/internal/domain/storefront"
	"github.com/wecratfs/commerce/internal/web/viewmodels"
	"github.com/wecratfs/commerce/web/pages"
)

func main() {
	port := flag.Int("port", 18086, "loopback fixture port")
	host := flag.String("host", "127.0.0.1", "fixture bind address")
	flag.Parse()
	mux := http.NewServeMux()
	mux.Handle("/assets/", http.StripPrefix("/assets/", http.FileServer(http.Dir("web/assets"))))
	registerRecoveryRoutes(mux)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		page := recoveryCustomerPage(r)
		config := storefront.Defaults()
		page.Storefront = &config
		if r.URL.Query().Get("fixture_delivery") == "live" {
			page.LiveDeliveryRates = true
			switch r.URL.Query().Get("fixture_address") {
			case "guest":
				page.Authenticated, page.IsCustomer, page.AccountUserID = false, false, 0
			case "available":
				page.Address.PostalCode = "500079"
			case "unavailable":
				page.Address.PostalCode = "110030"
			}
			product := viewmodels.Product{ID: 1, VariantID: 101, Slug: "layout-mug", Name: "Ceramic mug", Seller: "Fixture maker",
				Price: "₹500", PriceCents: 50000, CompareAt: "₹600", Discount: "Save ₹100", InStock: true, ImageURL: "/assets/images/customer/ceramic-mugs.webp"}
			page.SectionProducts = make(map[string][]viewmodels.Product)
			for _, section := range config.Homepage {
				if section.Type == "products" {
					page.SectionProducts[section.ID] = []viewmodels.Product{product}
				}
			}
		}
		renderFixture(w, r, pages.Home(page))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/cart" && r.URL.Path != "/checkout" {
			http.NotFound(w, r)
			return
		}
		quantity := 1
		if cookie, err := r.Cookie("layout_quantity"); err == nil {
			if value, err := strconv.Atoi(cookie.Value); err == nil && value >= 0 && value <= 3 {
				quantity = value
			}
		}
		p := viewmodels.CustomerPage{
			Route: r.URL.Path, Title: "Customer layout fixture", Brand: "Weevcrafts",
			UserName: "Layout customer", UserPhone: "9876543210", AccountUserID: 42, IsCustomer: true, Authenticated: true,
			CSRFToken: "layout-only", PaymentReady: true, PaymentMode: "razorpay",
			LiveDeliveryRates: r.URL.Query().Get("fixture_delivery") == "live",
			CartCount:         quantity, ItemsTotal: "INR 99,999.00", ShippingTotal: "INR 99.00", DiscountTotal: "INR 0.00", Total: "INR 1,00,098.00",
		}
		if quantity > 0 {
			p.Cart = []viewmodels.CartItem{{
				Product:     viewmodels.Product{ID: 1, VariantID: 101, Slug: "layout-mug", Name: "Hand painted ceramic coffee mug with traditional floral patterns", Seller: "Independent Indian Ceramics Workshop", Location: "India", Badge: "In stock", Price: "INR 99,999.00", CompareAt: "INR 1,09,999.00", ImageURL: "/assets/images/customer/ceramic-mugs.webp"},
				VariantName: "Standard", Quantity: quantity, Delivery: "Delivery to serviceable PIN codes in India",
			}}
		}
		if p.LiveDeliveryRates && r.URL.Query().Get("fixture_address") == "available" {
			p.Address.PostalCode = "500079"
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.URL.Path == "/cart" {
			_ = pages.Cart(p).Render(r.Context(), w)
		} else {
			_ = pages.Checkout(p).Render(r.Context(), w)
		}
	})
	log.Fatal(http.ListenAndServe(fmt.Sprintf("%s:%d", *host, *port), mux))
}
