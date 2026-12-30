package viewmodels

import domaincommerce "github.com/wecratfs/commerce/internal/domain/commerce"

type InternationalCommercePage struct {
	SelectedID  int64
	Selected    domaincommerce.InternationalListing
	Title       string
	RoleLabel   string
	DisplayName string
	PortalRoot  string
	CSRFToken   string
	Status      string
	Notice      string
	Error       string
	IsAdmin     bool
	Listings    []domaincommerce.InternationalListing
	Products    []InternationalSellerProduct
	Settings    domaincommerce.InternationalCommerceSettings
	HasSettings bool
}

// InternationalSellerProduct is the small, approved India-catalogue slice
// needed by the export-listing form. Keeping this separate from ManagedProduct
// prevents the international page from accidentally exposing seller-editing
// fields or inventory internals to the template.
type InternationalSellerProduct struct {
	ID     int64
	Name   string
	SKU    string
	Status string
}
