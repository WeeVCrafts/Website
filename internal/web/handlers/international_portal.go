package handlers

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	domaincommerce "github.com/wecratfs/commerce/internal/domain/commerce"
	domainidentity "github.com/wecratfs/commerce/internal/domain/identity"
	"github.com/wecratfs/commerce/internal/ports"
	"github.com/wecratfs/commerce/internal/web/viewmodels"
	adminpages "github.com/wecratfs/commerce/web/admin"
	sellerpages "github.com/wecratfs/commerce/web/selleradmin"
)

func (h *LivePortalHandler) serveInternationalCommerce(w http.ResponseWriter, r *http.Request, actorID int64, role domainidentity.Role, csrf string) {
	isAdmin := r.URL.Path == "/super-admin/international/listings"
	if (isAdmin && role != domainidentity.RoleSuperAdmin) || (!isAdmin && role != domainidentity.RoleSeller) || h.international == nil {
		denyPortalAccess(w, r)
		return
	}
	page := viewmodels.InternationalCommercePage{Title: "US export catalogue", RoleLabel: roleLabel(role), DisplayName: h.userDisplayName(r, actorID), PortalRoot: map[bool]string{true: "/super-admin", false: "/seller-admin"}[isAdmin], CSRFToken: csrf, IsAdmin: isAdmin, Status: strings.TrimSpace(r.URL.Query().Get("status"))}
	controls, hasControls := h.international.(ports.InternationalCommerceControlsStore)
	if isAdmin && hasControls {
		if settings, err := controls.GetInternationalCommerceSettings(r.Context()); err == nil {
			page.Settings, page.HasSettings = settings, true
		} else {
			page.Error = "International commerce controls are temporarily unavailable."
		}
	}
	if !isAdmin && h.sellerCatalog != nil {
		products, err := h.sellerCatalog.SellerProducts(r.Context(), actorID)
		if err != nil {
			page.Error = "Your India catalogue is temporarily unavailable."
		} else {
			for _, product := range products {
				if strings.EqualFold(strings.TrimSpace(product.Status), "approved") {
					page.Products = append(page.Products, viewmodels.InternationalSellerProduct{ID: product.ID, Name: product.Name, SKU: product.SKU, Status: product.Status})
				}
			}
		}
	}
	if r.Method == http.MethodPost {
		if !commerceSafePost(r, csrf) {
			page.Error = "Reload the page before saving this international commerce change."
		} else if isAdmin && r.PostForm.Get("action") == "save_settings" {
			if !hasControls {
				page.Error = "International commerce controls are unavailable."
			} else {
				fx, _ := strconv.ParseInt(strings.TrimSpace(r.PostForm.Get("fx_rate_micros")), 10, 64)
				duty, _ := strconv.ParseInt(strings.TrimSpace(r.PostForm.Get("duty_minor")), 10, 64)
				tax, _ := strconv.ParseInt(strings.TrimSpace(r.PostForm.Get("tax_minor")), 10, 64)
				brokerage, _ := strconv.ParseInt(strings.TrimSpace(r.PostForm.Get("brokerage_minor")), 10, 64)
				settings := domaincommerce.InternationalCommerceSettings{
					USEnabled: r.PostForm.Get("us_enabled") == "true", EmergencyDisabled: r.PostForm.Get("emergency_disabled") == "true",
					PaymentProvider: r.PostForm.Get("payment_provider"), FXSource: r.PostForm.Get("fx_source"), FXRateMicros: fx,
					DDPCurrency: r.PostForm.Get("ddp_currency"), DDPProvider: r.PostForm.Get("ddp_provider"), DDPGuaranteed: r.PostForm.Get("ddp_guaranteed") == "true", SellerSettlementCurrency: r.PostForm.Get("seller_settlement_currency"), DutyMinor: duty, TaxMinor: tax, BrokerageMinor: brokerage,
				}
				if err := controls.SaveInternationalCommerceSettings(r.Context(), actorID, settings); err != nil {
					page.Error = "International commerce controls could not be saved. Check the provider, FX and DDP values."
				} else {
					page.Settings, page.HasSettings, page.Notice = settings, true, "International commerce controls saved."
				}
			}
		} else if isAdmin && r.PostForm.Get("action") == "verify_handover" {
			sellerID, _ := strconv.ParseInt(r.PostForm.Get("seller_id"), 10, 64)
			err := h.international.VerifyInternationalHandover(r.Context(), actorID, strings.TrimSpace(r.PostForm.Get("order_number")), sellerID, strings.TrimSpace(r.PostForm.Get("reason")))
			if err != nil {
				page.Error = "The handover could not be verified. Check the order, seller and current fulfilment state."
			} else {
				page.Notice = "Indian handover verified; seller purchase-price payout is now eligible for dispatch review."
			}
		} else if isAdmin && r.PostForm.Get("action") == "update_fulfillment" {
			if updater, ok := h.international.(interface {
				UpdateInternationalFulfillment(context.Context, int64, domaincommerce.InternationalFulfillmentUpdate) error
			}); !ok {
				page.Error = "International fulfilment operations are unavailable."
			} else {
				sellerID, _ := strconv.ParseInt(r.PostForm.Get("seller_id"), 10, 64)
				err := updater.UpdateInternationalFulfillment(r.Context(), actorID, domaincommerce.InternationalFulfillmentUpdate{OrderNumber: strings.TrimSpace(r.PostForm.Get("order_number")), SellerID: sellerID, Status: strings.TrimSpace(r.PostForm.Get("status")), Carrier: strings.TrimSpace(r.PostForm.Get("carrier")), TrackingNumber: strings.TrimSpace(r.PostForm.Get("tracking_number")), ExceptionReason: strings.TrimSpace(r.PostForm.Get("exception_reason"))})
				if err != nil {
					page.Error = "The fulfilment update could not be saved. Check the current state, carrier and tracking details."
				} else {
					page.Notice = "International fulfilment status updated."
				}
			}
		} else if r.PostForm.Get("action") == "recommend_price" {
			if recommender, ok := h.international.(interface {
				RecommendInternationalRetailPrice(context.Context, int64, int64, domaincommerce.RetailPriceRecommendationRequest) (domaincommerce.InternationalListing, error)
			}); !ok {
				page.Error = "Price recommendations are temporarily unavailable."
			} else {
				productID, _ := strconv.ParseInt(r.PostForm.Get("product_id"), 10, 64)
				shipping, _ := strconv.ParseInt(r.PostForm.Get("shipping_minor"), 10, 64)
				feeBPS, _ := strconv.ParseInt(r.PostForm.Get("payment_fee_bps"), 10, 64)
				fulfillment, _ := strconv.ParseInt(r.PostForm.Get("fulfillment_minor"), 10, 64)
				risk, _ := strconv.ParseInt(r.PostForm.Get("risk_reserve_minor"), 10, 64)
				_, err := recommender.RecommendInternationalRetailPrice(r.Context(), actorID, productID, domaincommerce.RetailPriceRecommendationRequest{ShippingMinor: shipping, PaymentFeeBPS: feeBPS, FulfillmentMinor: fulfillment, RiskReserveMinor: risk})
				if err != nil {
					page.Error = "The price recommendation could not be calculated. Check the cost inputs and listing state."
				} else {
					page.Notice = "Price recommendation calculated and recorded for Super Admin review."
				}
			}
		} else if isAdmin {
			productID, _ := strconv.ParseInt(r.PostForm.Get("product_id"), 10, 64)
			decision := r.PostForm.Get("decision")
			if productID <= 0 || (decision != "approved" && decision != "rejected") {
				page.Error = "Choose a valid listing decision."
			} else if err := h.international.ReviewInternationalListing(r.Context(), actorID, productID, decision, strings.TrimSpace(r.PostForm.Get("reason"))); err != nil {
				page.Error = "The listing decision could not be saved. Reload and check its current status."
			} else {
				page.Notice = "International listing review saved."
			}
		} else {
			productID, _ := strconv.ParseInt(r.PostForm.Get("product_id"), 10, 64)
			exportPrice, _ := strconv.ParseInt(r.PostForm.Get("export_purchase_price_minor"), 10, 64)
			retailPrice, _ := strconv.ParseInt(r.PostForm.Get("retail_price_minor"), 10, 64)
			lengthMM, _ := strconv.ParseInt(r.PostForm.Get("length_mm"), 10, 64)
			widthMM, _ := strconv.ParseInt(r.PostForm.Get("width_mm"), 10, 64)
			heightMM, _ := strconv.ParseInt(r.PostForm.Get("height_mm"), 10, 64)
			weightG, _ := strconv.ParseInt(r.PostForm.Get("weight_g"), 10, 64)
			deliveryDays, _ := strconv.Atoi(r.PostForm.Get("delivery_promise_days"))
			_, err := h.international.SaveInternationalListing(r.Context(), actorID, productID, domaincommerce.InternationalListingInput{
				ExportPurchaseMinor: exportPrice, ExportCurrency: "INR", RetailPriceMinor: retailPrice, RetailCurrency: "USD",
				HSCode: strings.TrimSpace(r.PostForm.Get("hs_code")), OriginCountry: strings.TrimSpace(r.PostForm.Get("origin_country")), Materials: strings.TrimSpace(r.PostForm.Get("materials")), CustomsDescription: strings.TrimSpace(r.PostForm.Get("customs_description")),
				Dimensions: map[string]int64{"length_mm": lengthMM, "width_mm": widthMM, "height_mm": heightMM, "weight_g": weightG}, RestrictedItem: r.PostForm.Get("restricted_item") == "true", RestrictionReason: strings.TrimSpace(r.PostForm.Get("restriction_reason")), DeliveryPromiseDays: deliveryDays,
			})
			if err != nil {
				page.Error = "The export listing could not be saved. Check the product, prices and customs fields."
			} else {
				page.Notice = "Saved for Super Admin review."
			}
		}
	}
	listings, err := h.international.ListInternationalListings(r.Context(), actorID, page.Status)
	if err != nil {
		page.Error = "International listings are temporarily unavailable."
	} else {
		page.Listings = listings
	}
	ctx := templ.WithChildren(r.Context(), adminpages.InternationalCommercePage(page))
	var doc templ.Component
	if isAdmin {
		doc = adminpages.AdminDocument(viewmodels.AdminPage{OwnContentHeading: true, Title: page.Title, Active: "products", NavActive: "products", PortalRoot: "/super-admin", PortalLabel: "Super Admin", RoleLabel: "Super Admin", DisplayName: page.DisplayName, CSRFToken: csrf, CanFinance: true, CanManageCatalog: true, CanSecurity: true, Notice: page.Notice, DataWarning: page.Error})
	} else {
		doc = sellerpages.Document(viewmodels.SellerAdminPage{OwnContentHeading: true, Title: page.Title, Active: "products", DisplayName: page.DisplayName, RoleLabel: "Seller", CSRFToken: csrf, CanProducts: true})
	}
	if err := doc.Render(ctx, w); err != nil {
		http.Error(w, fmt.Sprintf("render international commerce page: %v", err), http.StatusInternalServerError)
	}
}
