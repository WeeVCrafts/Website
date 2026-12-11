package main

import (
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/a-h/templ"
	domaincommerce "github.com/wecratfs/commerce/internal/domain/commerce"
	"github.com/wecratfs/commerce/internal/domain/packaging"
	"github.com/wecratfs/commerce/internal/ports"
	"github.com/wecratfs/commerce/internal/web/viewmodels"
	adminpages "github.com/wecratfs/commerce/web/admin"
	"github.com/wecratfs/commerce/web/components"
	"github.com/wecratfs/commerce/web/pages"
	"github.com/wecratfs/commerce/web/selleradmin"
)

const confirmationOrder = "QA-PAYMENT"

func registerRecoveryRoutes(mux *http.ServeMux) {
	registerFulfillmentUpdateRoutes(mux)
	mux.HandleFunc("GET /qa/seller-box-fit", func(w http.ResponseWriter, r *http.Request) {
		options := []ports.SellerParcelOption{
			{ID: 101, Product: "Ceramic mug", SKU: "MUG-B"},
			{ID: 102, Product: "Coaster set", SKU: "COASTER"},
		}
		fitPage := viewmodels.SellerParcelPage{CSRFToken: "fixture", Setup: ports.SellerParcelSetup{Options: options, PackingPickups: []string{"Verified studio"}}}
		if r.URL.Query().Has("result") {
			fitPage.Values = url.Values{"first_option": {"101"}, "second_option": {"102"}}
			fitPage.BoxFit = &ports.SellerBoxFit{Pickup: "Verified studio", Box: packaging.Parcel{CartonID: 1, CartonName: "Small carton", Outside: packaging.Size{L: 220, W: 180, H: 140}, Weight: 850}}
		}
		page := viewmodels.SellerAdminPage{Active: "fulfillment", Title: "Seller parcel profiles", DisplayName: "Fixture seller", SellerName: "Fixture maker"}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := selleradmin.Document(page).Render(templ.WithChildren(r.Context(), components.SellerParcelWorkspace(fitPage)), w); err != nil {
			log.Print(err)
		}
	})
	mux.HandleFunc("GET /qa/seller-packing", func(w http.ResponseWriter, r *http.Request) {
		stage := viewmodels.MarketplacePage{ActionPath: "/seller-admin/fulfillment/action", CSRFToken: "fixture", Key: "fixture-packing-review", ShippingConfigured: true, BookingsEnabled: true}
		stage.Number = "QA-PACKING"
		stage.Lines = []ports.MarketplaceLine{{VariantID: 101, SellerID: 7, Name: "Ceramic mug", SKU: "MUG-B", Quantity: 2}}
		piece := ports.CheckoutParcel{Plan: packaging.Parcel{CartonName: "Small carton", Items: map[int64]int{101: 1}},
			Parcel: ports.Parcel{WeightGrams: 450, LengthCM: 12, WidthCM: 10, HeightCM: 9},
			Pickup: "Verified studio", Courier: "Fixture courier", CourierID: 8, RateCents: 6500, Days: 3}
		seller := ports.MarketplaceSellerOrder{SellerID: 7, Revision: 1, PackingPlan: []ports.CheckoutParcel{piece, piece}}
		if r.URL.Query().Has("review") {
			seller.PackingReviewKey = "reviewed-fixture"
			seller.PackingReviews = map[int]ports.PackingMeasurementReview{1: {Parcel: ports.Parcel{WeightGrams: 470, LengthCM: 12, WidthCM: 10, HeightCM: 9}, RateCents: 6300, Days: 3}}
		}
		page := viewmodels.SellerAdminPage{Active: "orders", Title: "Seller packing", DisplayName: "Fixture seller", SellerName: "Fixture maker"}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := selleradmin.Document(page).Render(templ.WithChildren(r.Context(), components.MarketplaceCheckoutPacking(stage, seller)), w); err != nil {
			log.Print(err)
		}
	})
	for _, route := range []string{"/super-admin/navigation-reference", "/super-admin/fulfillment"} {
		mux.HandleFunc("GET "+route, func(w http.ResponseWriter, r *http.Request) {
			p := fixtureAdminOrderPage(r)
			p.PortalRoot, p.PortalLabel, p.RoleLabel, p.CanSecurity = "/super-admin", "Super Admin", "Super Admin", true
			p.GuidedFulfillment = r.URL.Path == "/super-admin/fulfillment"
			p.Active, p.NavActive = "fulfillment", "fulfillment"
			selected := &ports.ShippingReadiness{VariantID: 101, SellerID: 7, InvoiceReady: true, PickupReady: true, TaxReady: true, Classified: true, WeightGrams: 750, LengthCM: 30, WidthCM: 20, HeightCM: 10, Stock: 5}
			setup := &ports.MarketplaceSetup{Query: ports.MarketplaceSetupQuery{SellerID: 7, VariantID: 101}, Product: "Fixture craft", Seller: "Fixture maker", Selected: selected}
			marketplace := viewmodels.MarketplacePage{Root: "/super-admin/fulfillment", ActionPath: "/super-admin/fulfillment/action", SetupStep: "pilot", Setup: setup}
			marketplace.Policy.ShippingMode = "off"
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			if err := adminpages.AdminDocument(p).Render(templ.WithChildren(r.Context(), components.MarketplaceSetupWorkspace(marketplace)), w); err != nil {
				log.Print(err)
			}
		})
	}
	mux.HandleFunc("GET /super-admin/support/email", func(w http.ResponseWriter, r *http.Request) {
		page := fixtureAdminOrderPage(r)
		page.Active, page.NavActive, page.Title, page.PortalRoot = "support", "support", "Email delivery history", "/super-admin"
		history := viewmodels.EmailDeliveryHistory{Rows: []domaincommerce.EmailDeliverySummary{
			{OrderNumber: "QA-EMAIL", Kind: "OrderPaid", State: "delivered", ProviderID: "a2df44b7-53bc-43c0-bdc8-4166d663a127", StateAt: time.Now()},
			{OrderNumber: "QA-EMAIL", Kind: "New paid order", State: "bounced", ProviderID: "48ff3c9f-c5db-4453-b998-3306301c33c4", StateAt: time.Now()},
		}}
		renderFixture(w, r, adminpages.EmailDeliveryPage(page, history))
	})

	mug := viewmodels.Product{
		ID: 1, VariantID: 101, Slug: "layout-mug", Name: "Ceramic mug",
		Price: "₹500", PriceCents: 50000, Seller: "Fixture maker", InStock: true, Available: 8,
		ImageURL: "/assets/images/customer/ceramic-mugs.webp",
		Variants: []viewmodels.ProductVariant{
			{ID: "101", Name: "Blue", SKU: "MUG-B", Price: "₹500", Available: "8", InStock: true},
			{ID: "102", Name: "Red", SKU: "MUG-R", Price: "₹500", Available: "2", InStock: true},
			{ID: "103", Name: "White", SKU: "MUG-W", Price: "₹500", Available: "0"},
		},
	}
	mux.HandleFunc("GET /products", func(w http.ResponseWriter, r *http.Request) {
		p := recoveryCustomerPage(r)
		p.Filters = r.URL.Query()
		p.Sort = p.Filters.Get("sort")
		p.Products = []viewmodels.Product{mug}
		p.Page, p.Pages = 1, 1
		renderFixture(w, r, pages.Listing(p))
	})
	mux.HandleFunc("GET /search", func(w http.ResponseWriter, r *http.Request) {
		p := recoveryCustomerPage(r)
		p.Query = r.URL.Query().Get("q")
		renderFixture(w, r, pages.Listing(p))
	})
	mux.HandleFunc("GET /products/layout-mug", func(w http.ResponseWriter, r *http.Request) {
		p := recoveryCustomerPage(r)
		p.Product = mug
		renderFixture(w, r, pages.ProductDetail(p))
	})
	mux.HandleFunc("GET /products/layout-gallery", func(w http.ResponseWriter, r *http.Request) {
		p := recoveryCustomerPage(r)
		product := mug
		product.Slug = "layout-gallery"
		product.Variants = append([]viewmodels.ProductVariant(nil), mug.Variants...)
		product.Variants[0].ShippingLength, product.Variants[0].ShippingWidth, product.Variants[0].ShippingHeight = "12", "10", "8"
		for _, photo := range []string{"terracotta-planter", "terracotta-lamp", "blue-tote", "brass-elephant", "wooden-box", "madhubani-tree", "black-cushion", "saree-blue"} {
			product.Media = append(product.Media, viewmodels.ProductMedia{URL: "/assets/images/customer/" + photo + ".webp", ContentType: "image/webp"})
		}
		product.Media = append(product.Media, viewmodels.ProductMedia{URL: "/qa-gallery-video.mp4", ContentType: "video/mp4", IsVideo: true})
		p.Product = product
		p.Products = []viewmodels.Product{mug}
		renderFixture(w, r, pages.ProductDetail(p))
	})
	mux.HandleFunc("GET /qa-gallery-video.mp4", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "tests/e2e/fixtures/flower.mp4")
	})
	mux.HandleFunc("GET /ui/search-suggest", func(w http.ResponseWriter, r *http.Request) {
		query := strings.TrimSpace(r.URL.Query().Get("q"))
		var products []viewmodels.Product
		switch query {
		case "ceramic":
			last := mug
			last.Name, last.Slug = "Ceramic bowl", "layout-bowl"
			products = []viewmodels.Product{mug, last}
		case "mugs":
			products = []viewmodels.Product{mug}
		}
		renderFixture(w, r, pages.SearchSuggestions(products, query))
	})
	mux.HandleFunc("GET /orders/"+confirmationOrder+"/confirmation", func(w http.ResponseWriter, r *http.Request) {
		renderFixture(w, r, pages.OrderConfirmation(recoveryPaymentPage(r)))
	})
	mux.HandleFunc("GET /ui/orders/status", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("order") != confirmationOrder {
			http.NotFound(w, r)
			return
		}
		renderFixture(w, r, pages.OrderConfirmationContent(recoveryPaymentPage(r)))
	})

	var orders sync.Map
	mux.HandleFunc("GET /seller-admin/orders/{order}", func(w http.ResponseWriter, r *http.Request) {
		number := r.PathValue("order")
		status, tracking, revision := "out_for_delivery", "QA-OLD-TRACKING", "7"
		if _, delivered := orders.Load(number); delivered {
			status, tracking, revision = "delivered", "QA-NEW-TRACKING", "8"
		}
		returnPage, _ := strconv.Atoi(r.URL.Query().Get("page"))
		order := viewmodels.SellerAdminOrderDetail{
			SellerID: "42", Number: number, Date: "14 November", Customer: "Fixture customer",
			OrderStatus: "paid", Status: status, Payment: "captured", Revision: revision,
			RecipientName: "Fixture customer", Line1: "1 Craft Lane", City: "Pune",
			State: "Maharashtra", PostalCode: "411001", CountryCode: "IN",
			Carrier: "India Post", TrackingNumber: tracking, Subtotal: "₹500",
			Items: []viewmodels.SellerAdminOrderItem{{Name: mug.Name, SKU: mug.Variants[0].SKU, Quantity: "1", UnitPrice: "₹500", LineTotal: "₹500"}},
		}
		if number == "QA-SHIPPING" {
			order.Status = "packing"
			order.Shiprocket = &viewmodels.SellerShiprocketView{PickupLocation: "Fixture depot", CanCreate: true, CanManage: true}
			if r.URL.Query().Has("created") || r.URL.Query().Get("couriers") == "1" {
				order.Shiprocket.CanCreate = false
				order.Shiprocket.Managed = true
				order.Shiprocket.Reference = "WC-FIXTURE"
				order.Shiprocket.Status = "new"
				order.Shiprocket.CanChooseCourier = true
			}
			if r.URL.Query().Get("couriers") == "1" {
				order.Shiprocket.CourierOptionsRequested = true
				order.Shiprocket.CourierOptions = []viewmodels.SellerCourierOption{{ID: "51", Name: "Xpressbees Surface", Rate: "₹54.00", Days: "4"}}
			}
			if r.URL.Query().Has("picked-up") {
				order.Shiprocket.CanCreate = false
				order.Shiprocket.CanChooseCourier = false
				order.Shiprocket.Managed = true
				order.Shiprocket.Reference = "WC-FIXTURE"
				order.Shiprocket.AWB = "TEST-WAYBILL"
				order.Shiprocket.PickupReference = "TEST-PICKUP"
				if r.URL.Query().Has("manifest") {
					order.Shiprocket.ManifestURL = "https://shiprocket.in/test-manifest.pdf"
				}
			}
		}
		p := viewmodels.SellerAdminPage{
			Active: "orders", Workspace: "orders", Title: "Seller order fixture", DisplayName: "Fixture seller",
			SellerName: "Fixture maker", SellerStatus: "active", RoleLabel: "Seller", CanOrders: true, CanFulfill: true,
			CSRFToken: "fixture-only", OrderDetail: &order, Query: r.URL.Query().Get("q"),
			Tab: r.URL.Query().Get("tab"), OrderReturnPage: returnPage,
		}
		renderFixture(w, r, selleradmin.PortalOrderDetail(p))
	})
	mux.HandleFunc("POST /seller-admin/orders/fulfill", func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("csrf_token") != "fixture-only" || r.FormValue("status") != "delivered" || r.FormValue("expected_revision") != "7" {
			http.Error(w, "Invalid fixture transition", http.StatusBadRequest)
			return
		}
		number := r.FormValue("order_number")
		if number == "" {
			http.Error(w, "Missing fixture order", http.StatusBadRequest)
			return
		}
		orders.Store(number, true)
		http.Redirect(w, r, "/seller-admin/orders/"+number, http.StatusSeeOther)
	})
	mux.HandleFunc("POST /seller-admin/orders/shiprocket", func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("csrf_token") != "fixture-only" || r.FormValue("order_number") != "QA-SHIPPING" {
			http.Error(w, "Invalid parcel fixture", http.StatusBadRequest)
			return
		}
		switch r.FormValue("action") {
		case "create":
			http.Redirect(w, r, "/seller-admin/orders/QA-SHIPPING?shiprocket&created", http.StatusSeeOther)
		case "manifest":
			http.Redirect(w, r, "/seller-admin/orders/QA-SHIPPING?picked-up&manifest", http.StatusSeeOther)
		default:
			http.Error(w, "Shiprocket declined this action.", http.StatusUnprocessableEntity)
		}
	})
	mux.HandleFunc("POST /admin/delivery-exceptions", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(8192); err != nil {
			http.Error(w, "Invalid queue fixture", http.StatusBadRequest)
			return
		}
		defer r.MultipartForm.RemoveAll()
		if r.FormValue("csrf_token") != "fixture-only" || r.FormValue("action") != "resolve" || r.FormValue("kind") != "cancelled_parcel" {
			http.Error(w, "Invalid resolution fixture", http.StatusBadRequest)
			return
		}
		http.Redirect(w, r, "/admin/delivery-exceptions?notice=saved", http.StatusSeeOther)
	})
	mux.HandleFunc("GET /admin/orders", func(w http.ResponseWriter, r *http.Request) {
		renderFixture(w, r, adminpages.PortalOrders(fixtureAdminOrderPage(r)))
	})
	mux.HandleFunc("GET /admin/delivery-exceptions", func(w http.ResponseWriter, r *http.Request) {
		p := fixtureAdminOrderPage(r)
		p.CSRFToken = "fixture-only"
		p.ActorID = 1
		cases := []ports.DeliveryException{{OrderID: 8, SellerID: 42, OrderNumber: "QA-SHIPPING", Kind: "cancelled_parcel", ShipmentStatus: "CANCELLED", CanResolve: true}}
		renderFixture(w, r, adminpages.DeliveryExceptions(p, cases))
	})
	mux.HandleFunc("GET /ui/admin/orders/status", func(w http.ResponseWriter, r *http.Request) {
		p := fixtureAdminOrderPage(r)
		if p.OrderQueueUnavailable {
			http.Error(w, "Order queue unavailable.", http.StatusServiceUnavailable)
			return
		}
		renderFixture(w, r, adminpages.OrderQueueRegion(p))
	})
}

func fixtureAdminOrderPage(r *http.Request) viewmodels.AdminPage {
	query := r.URL.Query()
	p := viewmodels.AdminPage{
		Active: "orders", NavActive: "orders", Workspace: "orders", PortalRoot: "/admin",
		Title: "Admin order queue fixture", CanManageDelivery: true, DisplayName: "Fixture operator", PortalLabel: "Admin", RoleLabel: "Admin",
		Query: query.Get("q"), OrderStage: query.Get("stage"), OrderQueueUnavailable: query.Has("unavailable"),
	}
	if query.Has("populated") {
		p.Orders = []viewmodels.AdminOrder{{Number: "QA-ADMIN-ORDER", Customer: "Fixture customer", Status: "paid"}}
	}
	return p
}

func recoveryCustomerPage(r *http.Request) viewmodels.CustomerPage {
	return viewmodels.CustomerPage{
		Route: r.URL.Path, Title: "Marketplace recovery fixture", Brand: "Weevcrafts",
		IsCustomer: true, Authenticated: true, AccountUserID: 42, UserName: "Fixture customer",
		CSRFToken: "fixture-only", PaymentReady: true, PaymentMode: "razorpay",
	}
}

func recoveryPaymentPage(r *http.Request) viewmodels.CustomerPage {
	p := recoveryCustomerPage(r)
	p.SelectedOrder = viewmodels.Order{Number: confirmationOrder, State: "pending_payment", PaymentState: "pending", PaymentInProgress: true, Total: "₹500"}
	if r.URL.Query().Get("fixture_payment") == "captured" {
		p.SelectedOrder.State = "paid"
		p.SelectedOrder.PaymentState = "captured"
		p.SelectedOrder.PaymentInProgress = false
	}
	return p
}

func renderFixture(w http.ResponseWriter, r *http.Request, component templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := component.Render(r.Context(), w); err != nil {
		log.Print(err)
	}
}
