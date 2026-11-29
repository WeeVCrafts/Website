package main

import (
	"net/http"
	"time"

	"github.com/a-h/templ"
	"github.com/wecratfs/commerce/internal/ports"
	"github.com/wecratfs/commerce/internal/web/viewmodels"
	adminpages "github.com/wecratfs/commerce/web/admin"
	"github.com/wecratfs/commerce/web/components"
	"github.com/wecratfs/commerce/web/pages"
	sellerpages "github.com/wecratfs/commerce/web/selleradmin"
)

func registerFulfillmentUpdateRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /orders/QA-DELIVERY", func(w http.ResponseWriter, r *http.Request) {
		p := fulfillmentUpdateOrder(r, "customer", "/account/fulfillment")
		scanned := time.Date(2026, 11, 26, 10, 30, 0, 0, time.UTC)
		p.Packages = []ports.MarketplacePackage{{
			ID: 42, Status: "ndr", Shipment: ports.Shipment{AWB: "QA123"},
			LastScanAt: &scanned, LastScanLocation: "Hyderabad",
			Scans:                    []ports.TrackingScan{{ScannedAt: scanned, Activity: "Delivery attempted", Location: "Hyderabad"}},
			CanCustomerRescheduleNDR: !r.URL.Query().Has("pending"),
			NDRRequestPending:        r.URL.Query().Has("pending"),
		}}
		p.PackingVideos = []ports.MarketplacePackingVideo{
			{ID: 19, PackageID: 42, Filename: "parcel.mp4", CreatedAt: scanned},
		}
		customer := recoveryCustomerPage(r)
		body := pages.CustomerCommerceBody(customer, "orders", components.CommerceOrderWorkspace(p))
		renderFixture(w, r.WithContext(templ.WithChildren(r.Context(), body)), pages.Document(customer))
	})
	mux.HandleFunc("GET /seller-admin/orders/QA-DELIVERY", func(w http.ResponseWriter, r *http.Request) {
		p := fulfillmentUpdateOrder(r, "seller", "/seller-admin/fulfillment")
		p.Sellers = []ports.MarketplaceSellerOrder{{SellerID: 7, Revision: 3, Name: "Fixture maker", Status: "accepted", DeliveryMethod: "manual"}}
		p.Lines = []ports.MarketplaceLine{{ID: 9, SellerID: 7, Name: "Ceramic mug", Quantity: 2}}
		p.Packages = []ports.MarketplacePackage{{ID: 42, Status: "created", Shipment: ports.Shipment{SellerID: 7}, DeliveryMethod: "manual"}}
		p.PackingVideoUploads = true
		r = r.WithContext(templ.WithChildren(r.Context(), components.CommerceOrderWorkspace(p)))
		renderFixture(w, r, sellerpages.Document(viewmodels.SellerAdminPage{Active: "orders", Title: "Orders", CSRFToken: p.CSRFToken, OwnContentHeading: true}))
	})
	mux.HandleFunc("GET /super-admin/fulfillment-preview", func(w http.ResponseWriter, r *http.Request) {
		admin := fixtureAdminOrderPage(r)
		admin.PortalRoot, admin.PortalLabel, admin.RoleLabel = "/super-admin", "Super Admin", "Super Admin"
		p := viewmodels.MarketplacePage{Root: r.URL.Path, Back: "/super-admin", ActionPath: "/super-admin/fulfillment/action", Tab: "operations"}
		p.Role = "super_admin"
		p.Jobs = []ports.MarketplaceJobSummary{{ID: 42, Kind: "cancel_items", Status: "queued", NextRunAt: time.Now(), CanRun: true}}
		if r.URL.Query().Get("tab") == "analytics" {
			p.Tab = "analytics"
			p.Analytics = &ports.FulfillmentAnalytics{CourierLanes: []ports.CourierLaneMetric{
				{Courier: "Fixture courier", DestinationState: "Telangana", DeliveredCount: 2, TotalShipments: 3, OnTimeCount: 1, EDDTrackedCount: 2},
			}}
		}
		r = r.WithContext(templ.WithChildren(r.Context(), components.MarketplaceWorkspace(p)))
		renderFixture(w, r, adminpages.AdminDocument(admin))
	})
}

func fulfillmentUpdateOrder(r *http.Request, role, root string) viewmodels.MarketplacePage {
	tab := r.URL.Query().Get("tab")
	if tab == "" {
		tab = "packages"
	}
	return viewmodels.MarketplacePage{
		MarketplaceView: ports.MarketplaceView{Number: "QA-DELIVERY", Role: role, Status: "paid", Payment: "captured", WorkflowVersion: 2, NewReturnPolicy: true},
		Summary:         &ports.CommerceOrderSummary{}, Root: root, ActionPath: root + "/action", OrderURL: r.URL.Path, OrderTab: tab,
		Workspace: true, Key: "layout-fixture-request", CSRFToken: "fixture-only",
	}
}
