package commerce

import (
	"context"
	"errors"
	"strings"
	"testing"

	domaincommerce "github.com/wecratfs/commerce/internal/domain/commerce"
	domainidentity "github.com/wecratfs/commerce/internal/domain/identity"
	"github.com/wecratfs/commerce/internal/ports"
)

type catalogRepository struct{}

type roleChecker struct {
	roles       map[int64]map[domainidentity.Role]bool
	permissions map[int64]map[string]bool
}

func (r roleChecker) HasAnyRole(_ context.Context, userID int64, roles ...domainidentity.Role) (bool, error) {
	for _, role := range roles {
		if r.roles[userID][role] {
			return true, nil
		}
	}
	return false, nil
}

func (r roleChecker) HasSellerPermission(_ context.Context, userID int64, permission string) (bool, error) {
	return r.permissions[userID][permission], nil
}

func (catalogRepository) EnsureSeller(context.Context, int64, string) (domaincommerce.Seller, error) {
	return domaincommerce.Seller{ID: 1}, nil
}
func (catalogRepository) GetSeller(context.Context, int64) (domaincommerce.Seller, error) {
	return domaincommerce.Seller{ID: 1, Status: "active"}, nil
}
func (catalogRepository) UpdateSellerProfile(context.Context, int64, string, string) error {
	return nil
}
func (catalogRepository) CreateDraft(context.Context, int64, domaincommerce.ProductDraftInput) (domaincommerce.ManagedProduct, error) {
	return domaincommerce.ManagedProduct{ID: 1}, nil
}
func (catalogRepository) GetSellerProduct(context.Context, int64, int64) (domaincommerce.ManagedProduct, error) {
	return domaincommerce.ManagedProduct{ID: 1, Status: "draft"}, nil
}
func (catalogRepository) UpdateDraft(context.Context, int64, int64, domaincommerce.ProductDraftInput) (domaincommerce.ManagedProduct, error) {
	return domaincommerce.ManagedProduct{ID: 1, Status: "draft"}, nil
}
func (catalogRepository) CreateAdminProduct(context.Context, int64, int64, domaincommerce.ProductDraftInput) (domaincommerce.ManagedProduct, error) {
	return domaincommerce.ManagedProduct{ID: 2, Status: "draft"}, nil
}
func (catalogRepository) GetAdminProduct(context.Context, int64, int64) (domaincommerce.ManagedProduct, error) {
	return domaincommerce.ManagedProduct{ID: 1, Status: "approved"}, nil
}
func (catalogRepository) UpdateAdminProduct(context.Context, int64, int64, domaincommerce.ProductDraftInput) (domaincommerce.ManagedProduct, error) {
	return domaincommerce.ManagedProduct{ID: 1, Status: "approved"}, nil
}
func (catalogRepository) ListSellerProductVariants(context.Context, int64, int64) ([]domaincommerce.ProductVariant, error) {
	return nil, nil
}
func (catalogRepository) CreateSellerProductVariant(context.Context, int64, int64, domaincommerce.ProductVariantInput) (domaincommerce.ProductVariant, error) {
	return domaincommerce.ProductVariant{ID: 1, Status: "active"}, nil
}
func (catalogRepository) UpdateSellerProductVariant(context.Context, int64, int64, int64, domaincommerce.ProductVariantInput) (domaincommerce.ProductVariant, error) {
	return domaincommerce.ProductVariant{ID: 1, Status: "active"}, nil
}
func (catalogRepository) ArchiveSellerProductVariant(context.Context, int64, int64, int64, string) error {
	return nil
}
func (catalogRepository) RestoreSellerProductVariant(context.Context, int64, int64, int64, string) error {
	return nil
}
func (catalogRepository) ListAdminProductVariants(context.Context, int64, int64) ([]domaincommerce.ProductVariant, error) {
	return nil, nil
}
func (catalogRepository) CreateAdminProductVariant(context.Context, int64, int64, domaincommerce.ProductVariantInput) (domaincommerce.ProductVariant, error) {
	return domaincommerce.ProductVariant{ID: 2, Status: "active"}, nil
}
func (catalogRepository) UpdateAdminProductVariant(context.Context, int64, int64, int64, domaincommerce.ProductVariantInput) (domaincommerce.ProductVariant, error) {
	return domaincommerce.ProductVariant{ID: 2, Status: "active"}, nil
}
func (catalogRepository) ArchiveAdminProductVariant(context.Context, int64, int64, int64, string) error {
	return nil
}
func (catalogRepository) RestoreAdminProductVariant(context.Context, int64, int64, int64, string) error {
	return nil
}
func (catalogRepository) ArchiveSellerProduct(context.Context, int64, int64, string) error {
	return nil
}
func (catalogRepository) RestoreSellerProduct(context.Context, int64, int64, string) error {
	return nil
}
func (catalogRepository) ArchiveAdminProduct(context.Context, int64, int64, string) error { return nil }
func (catalogRepository) SubmitProduct(context.Context, int64, int64) error               { return nil }
func (catalogRepository) SubmitAdminProduct(context.Context, int64, int64) error          { return nil }
func (catalogRepository) RestoreAdminProduct(context.Context, int64, int64, string) error { return nil }
func (catalogRepository) ApproveProduct(context.Context, int64, int64, bool, string) error {
	return nil
}
func (catalogRepository) ListSellerProducts(context.Context, int64) ([]domaincommerce.ManagedProduct, error) {
	return nil, nil
}

func TestCatalogServiceAppliesRolePolicyBeforeRepository(t *testing.T) {
	checker := roleChecker{roles: map[int64]map[domainidentity.Role]bool{
		10: {domainidentity.RoleCustomer: true},
		11: {domainidentity.RoleSeller: true},
		13: {domainidentity.Role("seller_staff"): true},
		12: {domainidentity.RoleAdmin: true},
		14: {domainidentity.RoleSuperAdmin: true},
	}, permissions: map[int64]map[string]bool{13: {domaincommerce.SellerPermissionProductWrite: true}}}
	service := NewCatalogServiceWithRoles(catalogRepository{}, checker)
	if _, err := service.EnsureSeller(context.Background(), 10, "Customer self promotion"); !errors.Is(err, ports.ErrForbidden) {
		t.Fatalf("customer self-assigned seller access: %v", err)
	}

	if _, err := service.CreateDraft(context.Background(), 10, validDraft()); !errors.Is(err, ports.ErrForbidden) {
		t.Fatalf("customer created a draft without seller role: %v", err)
	}
	if _, err := service.CreateDraft(context.Background(), 11, validDraft()); err != nil {
		t.Fatalf("seller owner was denied draft creation: %v", err)
	}
	if _, err := service.CreateDraft(context.Background(), 13, validDraft()); !errors.Is(err, ports.ErrForbidden) {
		t.Fatalf("product writer seeded stock without inventory permission: %v", err)
	}
	if err := service.ApproveProduct(context.Background(), 11, 1, true, ""); !errors.Is(err, ports.ErrForbidden) {
		t.Fatalf("seller owner approved a product: %v", err)
	}
	if err := service.ApproveProduct(context.Background(), 12, 1, true, "reviewed"); !errors.Is(err, ports.ErrForbidden) {
		t.Fatalf("ordinary admin approved a listing: %v", err)
	}
	if err := service.ApproveProduct(context.Background(), 14, 1, true, "reviewed"); err != nil {
		t.Fatalf("Super Admin was denied approval: %v", err)
	}
}

func TestCatalogServiceRestrictsAdministratorProductManagementToSuperAdmin(t *testing.T) {
	checker := roleChecker{roles: map[int64]map[domainidentity.Role]bool{
		10: {domainidentity.RoleCustomer: true},
		12: {domainidentity.RoleAdmin: true},
		14: {domainidentity.RoleSuperAdmin: true},
	}, permissions: map[int64]map[string]bool{}}
	service := NewCatalogServiceWithRoles(catalogRepository{}, checker)
	if _, err := service.CreateAdminProduct(context.Background(), 10, 1, validDraft()); !errors.Is(err, ports.ErrForbidden) {
		t.Fatalf("customer created an administrator product: %v", err)
	}
	if _, err := service.CreateAdminProduct(context.Background(), 14, 1, validDraft()); err != nil {
		t.Fatalf("super admin could not create a product: %v", err)
	}
	if _, err := service.UpdateAdminProduct(context.Background(), 10, 1, validDraft()); !errors.Is(err, ports.ErrForbidden) {
		t.Fatalf("unauthorized user updated a product directly: %v", err)
	}
	if err := service.ArchiveAdminProduct(context.Background(), 10, 1, "remove listing"); !errors.Is(err, ports.ErrForbidden) {
		t.Fatalf("unauthorized user archived a product: %v", err)
	}
	if err := service.ArchiveAdminProduct(context.Background(), 14, 1, "remove listing"); err != nil {
		t.Fatalf("super admin could not archive a product: %v", err)
	}
}

func TestCatalogServiceRequiresProductWriteToArchiveSellerProducts(t *testing.T) {
	checker := roleChecker{roles: map[int64]map[domainidentity.Role]bool{
		11: {domainidentity.RoleSeller: true},
		12: {domainidentity.Role("seller_staff"): true},
	}, permissions: map[int64]map[string]bool{
		12: {domaincommerce.SellerPermissionProductRead: true},
	}}
	service := NewCatalogServiceWithRoles(catalogRepository{}, checker)
	if err := service.ArchiveSellerProduct(context.Background(), 12, 1, "remove listing"); !errors.Is(err, ports.ErrForbidden) {
		t.Fatalf("read-only staff archived a product: %v", err)
	}
	if err := service.ArchiveSellerProduct(context.Background(), 11, 1, "remove listing"); err != nil {
		t.Fatalf("seller owner could not archive their product: %v", err)
	}
}

func validDraft() domaincommerce.ProductDraftInput {
	return domaincommerce.ProductDraftInput{
		Slug: "handmade-soap", BrandSlug: "earth-studio", BrandName: "Earth Studio",
		CategorySlug: "natural-care", CategoryName: "Natural Care", Name: "Neem Soap",
		Description: "Handmade botanical soap", PriceCents: 12900, SKU: "SOAP-001", InitialStock: 10,
	}
}
func (catalogRepository) ListPendingProducts(context.Context, int64) ([]domaincommerce.ManagedProduct, error) {
	return nil, nil
}

func TestCatalogServiceRejectsInvalidSlugsAndPrices(t *testing.T) {
	service := NewCatalogService(catalogRepository{})
	_, err := service.CreateDraft(context.Background(), 1, domaincommerce.ProductDraftInput{Name: "Soap", Slug: "Not Valid", BrandSlug: "brand", BrandName: "Brand", CategorySlug: "care", CategoryName: "Care", Description: "details", PriceCents: 100, SKU: "SKU", InitialStock: 1})
	if !errors.Is(err, ErrInvalidProduct) {
		t.Fatalf("expected invalid product, got %v", err)
	}
	compareAt := int64(99)
	_, err = service.CreateDraft(context.Background(), 1, domaincommerce.ProductDraftInput{Name: "Soap", Slug: "soap", BrandSlug: "brand", BrandName: "Brand", CategorySlug: "care", CategoryName: "Care", Description: "details", PriceCents: 100, CompareAtCents: &compareAt, SKU: "SKU", InitialStock: 1})
	if !errors.Is(err, ErrInvalidProduct) {
		t.Fatalf("expected invalid compare-at price, got %v", err)
	}
}

func TestNormalizeDraftEnforcesTextFieldLimits(t *testing.T) {
	tests := []struct {
		name   string
		change func(*domaincommerce.ProductDraftInput)
	}{
		{name: "name", change: func(input *domaincommerce.ProductDraftInput) { input.Name = strings.Repeat("n", 181) }},
		{name: "brand name", change: func(input *domaincommerce.ProductDraftInput) { input.BrandName = strings.Repeat("b", 121) }},
		{name: "category name", change: func(input *domaincommerce.ProductDraftInput) { input.CategoryName = strings.Repeat("c", 121) }},
		{name: "description", change: func(input *domaincommerce.ProductDraftInput) { input.Description = strings.Repeat("d", 10001) }},
		{name: "sku", change: func(input *domaincommerce.ProductDraftInput) { input.SKU = strings.Repeat("s", 121) }},
		{name: "delivery label", change: func(input *domaincommerce.ProductDraftInput) { input.DeliveryLabel = strings.Repeat("l", 181) }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input := validDraft()
			test.change(&input)
			if _, err := normalizeDraft(input); !errors.Is(err, ErrInvalidProduct) {
				t.Fatalf("over-limit %s was accepted: %v", test.name, err)
			}
		})
	}
	input := validDraft()
	input.Name = strings.Repeat("n", 180)
	input.BrandName = strings.Repeat("b", 120)
	input.CategoryName = strings.Repeat("c", 120)
	input.Description = strings.Repeat("d", 10000)
	input.SKU = strings.Repeat("s", 120)
	input.DeliveryLabel = strings.Repeat("l", 180)
	if _, err := normalizeDraft(input); err != nil {
		t.Fatalf("maximum valid text limits were rejected: %v", err)
	}
}

func TestCatalogServiceProtectsSellerDraftEditing(t *testing.T) {
	checker := roleChecker{roles: map[int64]map[domainidentity.Role]bool{
		11: {domainidentity.RoleSeller: true},
		12: {domainidentity.Role("seller_staff"): true},
	}, permissions: map[int64]map[string]bool{
		12: {domaincommerce.SellerPermissionProductRead: true, domaincommerce.SellerPermissionProductWrite: true},
	}}
	service := NewCatalogServiceWithRoles(catalogRepository{}, checker)

	if _, err := service.GetSellerProduct(context.Background(), 12, 1); !errors.Is(err, ports.ErrForbidden) {
		t.Fatalf("retired staff read was accepted: %v", err)
	}
	if _, err := service.UpdateDraft(context.Background(), 12, 1, validDraft()); !errors.Is(err, ports.ErrForbidden) {
		t.Fatalf("retired staff write was accepted: %v", err)
	}
	checker.permissions[12][domaincommerce.SellerPermissionProductWrite] = false
	if _, err := service.UpdateDraft(context.Background(), 12, 1, validDraft()); !errors.Is(err, ports.ErrForbidden) {
		t.Fatalf("seller staff without product-write permission edited a draft: %v", err)
	}
	if _, err := service.UpdateDraft(context.Background(), 11, 1, validDraft()); err != nil {
		t.Fatalf("seller owner was denied draft edit: %v", err)
	}
	if _, err := service.UpdateDraft(context.Background(), 11, 1, domaincommerce.ProductDraftInput{Slug: "invalid slug"}); !errors.Is(err, ErrInvalidProduct) {
		t.Fatalf("invalid draft edit returned %v", err)
	}
}

func TestCatalogServiceProtectsSellerVariantManagementAndValidatesFields(t *testing.T) {
	checker := roleChecker{roles: map[int64]map[domainidentity.Role]bool{
		11: {domainidentity.RoleSeller: true},
		12: {domainidentity.Role("seller_staff"): true},
	}, permissions: map[int64]map[string]bool{
		12: {domaincommerce.SellerPermissionProductRead: true},
	}}
	service := NewCatalogServiceWithRoles(catalogRepository{}, checker)
	input := domaincommerce.ProductVariantInput{Name: "Peacock Blue", SKU: "blue-001", PriceCents: 2000, InitialStock: 3}
	if _, err := service.CreateSellerProductVariant(context.Background(), 12, 5, input); !errors.Is(err, ports.ErrForbidden) {
		t.Fatalf("read-only staff created a variant: %v", err)
	}
	checker.permissions[12][domaincommerce.SellerPermissionProductWrite] = true
	if _, err := service.CreateSellerProductVariant(context.Background(), 12, 5, input); !errors.Is(err, ports.ErrForbidden) {
		t.Fatalf("product-only staff could create variant inventory: %v", err)
	}
	input.InitialStock = 0
	if _, err := service.CreateSellerProductVariant(context.Background(), 11, 5, input); err != nil {
		t.Fatalf("product writer could not create a zero-stock variant: %v", err)
	}
	if _, err := service.UpdateSellerProductVariant(context.Background(), 11, 5, 1, input); err != nil {
		t.Fatalf("product writer could not update a variant: %v", err)
	}
	if err := service.ArchiveSellerProductVariant(context.Background(), 11, 5, 1, "retire blue option"); err != nil {
		t.Fatalf("product writer could not archive a variant: %v", err)
	}
	if err := service.RestoreSellerProductVariant(context.Background(), 11, 5, 1, "restore blue option"); err != nil {
		t.Fatalf("product writer could not restore a variant: %v", err)
	}
	if err := service.RestoreSellerProductVariant(context.Background(), 11, 5, 1, "no"); !errors.Is(err, ErrInvalidProductVariant) {
		t.Fatalf("short restore reason passed validation: %v", err)
	}
	attrInput := domaincommerce.ProductVariantInput{
		SKU: "attr-001", PriceCents: 2000, Attributes: map[string]string{"color": "Indigo", "size": "6.2m"},
	}
	if _, err := service.CreateSellerProductVariant(context.Background(), 11, 5, attrInput); err != nil {
		t.Fatalf("attribute-composed variant name failed: %v", err)
	}
	draftMulti := validDraft()
	draftMulti.Variants = []domaincommerce.ProductVariantInput{
		{Name: "Indigo", SKU: "SAR-IND", PriceCents: 2500, InitialStock: 2},
		{Name: "Maroon", SKU: "SAR-MRN", PriceCents: 2800, InitialStock: 0},
	}
	if _, err := service.CreateDraft(context.Background(), 11, draftMulti); err != nil {
		t.Fatalf("multi-variant CreateDraft failed: %v", err)
	}
	draftMulti.Variants[1].SKU = "SAR-IND"
	if _, err := service.CreateDraft(context.Background(), 11, draftMulti); !errors.Is(err, ports.ErrDuplicateSKU) {
		t.Fatalf("duplicate staged variant SKU returned %v, expected ErrDuplicateSKU", err)
	}
	checker.permissions[12][domaincommerce.SellerPermissionInventoryWrite] = true
	input.InitialStock = 3
	if _, err := service.CreateSellerProductVariant(context.Background(), 11, 5, input); err != nil {
		t.Fatalf("product and inventory writer could not create a stocked variant: %v", err)
	}
	input.InitialStock = -1
	if _, err := service.CreateSellerProductVariant(context.Background(), 11, 5, input); !errors.Is(err, ErrInvalidProductVariant) {
		t.Fatalf("negative initial stock passed validation: %v", err)
	}
	input.InitialStock, input.PriceCents = 0, 2000
	compare := int64(1999)
	input.CompareAtCents = &compare
	if _, err := service.CreateSellerProductVariant(context.Background(), 11, 5, input); !errors.Is(err, ErrInvalidProductVariant) {
		t.Fatalf("compare price under sale price passed validation: %v", err)
	}
}

func TestCatalogServiceRestrictsAdminVariantManagementToSuperAdmin(t *testing.T) {
	checker := roleChecker{roles: map[int64]map[domainidentity.Role]bool{
		10: {domainidentity.RoleCustomer: true},
		12: {domainidentity.RoleAdmin: true},
		14: {domainidentity.RoleSuperAdmin: true},
	}, permissions: map[int64]map[string]bool{}}
	service := NewCatalogServiceWithRoles(catalogRepository{}, checker)
	input := domaincommerce.ProductVariantInput{Name: "Small", SKU: "tee-small", PriceCents: 2500}
	if _, err := service.CreateAdminProductVariant(context.Background(), 10, 5, input); !errors.Is(err, ports.ErrForbidden) {
		t.Fatalf("customer created a direct product variant: %v", err)
	}
	if _, err := service.CreateAdminProductVariant(context.Background(), 14, 5, input); err != nil {
		t.Fatalf("super admin was denied variant creation: %v", err)
	}
	if _, err := service.AdminProductVariants(context.Background(), 10, 5); !errors.Is(err, ports.ErrForbidden) {
		t.Fatalf("customer read direct product variants: %v", err)
	}
}

func TestCatalogServiceRequiresActorForPendingProducts(t *testing.T) {
	service := NewCatalogService(catalogRepository{})
	if _, err := service.PendingProducts(context.Background(), 0); !errors.Is(err, ports.ErrForbidden) {
		t.Fatalf("expected forbidden pending-product read, got %v", err)
	}
}

type orderRepository struct {
	address domaincommerce.AddressInput
}

func (r *orderRepository) CreateOrder(_ context.Context, _, _ int64, _ string, address domaincommerce.AddressInput) (domaincommerce.Order, error) {
	r.address = address
	return domaincommerce.Order{}, nil
}
func (*orderRepository) ListOrders(context.Context, int64, int) ([]domaincommerce.Order, error) {
	return nil, nil
}
func (*orderRepository) GetOrder(context.Context, int64, string) (domaincommerce.OrderDetail, error) {
	return domaincommerce.OrderDetail{}, nil
}
func (*orderRepository) CancelOrder(context.Context, int64, string) error { return nil }

func TestOrderServiceRequiresStrongIdempotencyKeyAndAddress(t *testing.T) {
	service := NewOrderService(&orderRepository{})
	_, err := service.Create(context.Background(), 1, 1, "short", domaincommerce.AddressInput{RecipientName: "A", Line1: "B", City: "C", State: "D", PostalCode: "E"})
	if !errors.Is(err, ports.ErrForbidden) {
		t.Fatalf("expected key validation, got %v", err)
	}
	_, err = service.Create(context.Background(), 1, 1, "idempotency-key-1234", domaincommerce.AddressInput{RecipientName: "", Line1: "B", City: "C", State: "D", PostalCode: "E"})
	if !errors.Is(err, ErrInvalidAddress) {
		t.Fatalf("expected address validation, got %v", err)
	}
}

func TestOrderServiceSupportsIndiaAndUSAddressesWithCountryPostalRules(t *testing.T) {
	repository := &orderRepository{}
	service := NewOrderService(repository)
	address := domaincommerce.AddressInput{
		RecipientName: "Test Buyer", Phone: "+91 98765 43210", Line1: "12 Local Street", City: "Bengaluru", State: "Karnataka", PostalCode: "560034", CountryCode: "in",
	}
	if _, err := service.Create(context.Background(), 1, 1, "india-checkout-key-1234", address); err != nil {
		t.Fatalf("valid Indian delivery address was rejected: %v", err)
	}
	if repository.address.CountryCode != "IN" {
		t.Fatalf("country code was not canonicalized before persistence: %q", repository.address.CountryCode)
	}
	legacyAddress := address
	legacyAddress.Phone = ""
	if _, err := service.Create(context.Background(), 1, 1, "india-checkout-key-legacy", legacyAddress); !errors.Is(err, ErrInvalidPhone) {
		t.Fatalf("checkout without required phone field was not rejected as a phone error: %v", err)
	}

	for _, phone := range []string{"123456", "1234567890123456"} {
		invalidPhone := address
		invalidPhone.Phone = phone
		if _, err := service.Create(context.Background(), 1, 1, "india-checkout-key-1234", invalidPhone); !errors.Is(err, ErrInvalidPhone) {
			t.Errorf("expected field-specific phone validation for %q, got %v", phone, err)
		}
	}
	for _, phone := range []string{"1234567", "123456789012345"} {
		validPhone := address
		validPhone.Phone = phone
		if _, err := service.Create(context.Background(), 1, 1, "india-checkout-key-1234", validPhone); err != nil {
			t.Errorf("valid phone boundary %q was rejected: %v", phone, err)
		}
	}

	us := address
	us.CountryCode = "us"
	us.City = "Austin"
	us.State = "Texas"
	us.PostalCode = "78701-1234"
	if _, err := service.Create(context.Background(), 1, 1, "us-checkout-key-1234", us); err != nil {
		t.Fatalf("valid US delivery address was rejected: %v", err)
	}
	if repository.address.CountryCode != "US" || repository.address.PostalCode != "787011234" {
		t.Fatalf("US address was not canonicalized before persistence: %+v", repository.address)
	}

	for _, invalid := range []domaincommerce.AddressInput{
		{RecipientName: "Test Buyer", Phone: "9876543210", Line1: "12 Local Street", City: "Bengaluru", State: "Karnataka", PostalCode: "560034", CountryCode: "CA"},
		{RecipientName: "Test Buyer", Phone: "9876543210", Line1: "12 Local Street", City: "Bengaluru", State: "Karnataka", PostalCode: "012345", CountryCode: "IN"},
		{RecipientName: "Test Buyer", Phone: "9876543210", Line1: "12 Local Street", City: "Bengaluru", State: "Karnataka", PostalCode: "ABCDE", CountryCode: "IN"},
		{RecipientName: "Test Buyer", Phone: "12", Line1: "12 Local Street", City: "Bengaluru", State: "Karnataka", PostalCode: "560034", CountryCode: "IN"},
	} {
		if _, err := service.Create(context.Background(), 1, 1, "india-checkout-key-1234", invalid); !errors.Is(err, ErrInvalidAddress) {
			t.Errorf("expected India delivery validation error for %+v; got %v", invalid, err)
		}
	}
	for _, postal := range []string{"1234", "ABCDE", "123456"} {
		invalid := us
		invalid.PostalCode = postal
		if _, err := service.Create(context.Background(), 1, 1, "us-checkout-key-1234", invalid); !errors.Is(err, ErrInvalidAddress) {
			t.Errorf("expected US postal validation error for %q; got %v", postal, err)
		}
	}
}

func TestCartServiceRequiresAuthenticatedWishlistOwner(t *testing.T) {
	service := NewCartService(nil)
	if err := service.AddWishlist(context.Background(), 0, 1); !errors.Is(err, ports.ErrForbidden) {
		t.Fatalf("expected forbidden wishlist write, got %v", err)
	}
	if _, err := service.ListWishlist(context.Background(), 0); !errors.Is(err, ports.ErrForbidden) {
		t.Fatalf("expected forbidden wishlist read, got %v", err)
	}
}
