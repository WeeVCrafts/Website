package selleradmin

import (
	"bytes"
	"strings"
	"testing"

	"github.com/wecratfs/commerce/internal/web/viewmodels"
)

func TestStudioOrdersContinuePackingOpensPackages(t *testing.T) {
	var output bytes.Buffer
	page := viewmodels.SellerAdminPage{Orders: []viewmodels.SellerAdminOrder{
		{Number: "WC-ACCEPTED", RawStatus: "accepted", CanPack: true},
		{Number: "WC-PACKING", RawStatus: "packing", CanPack: true},
	}}
	if err := StudioOrders(page).Render(t.Context(), &output); err != nil {
		t.Fatal(err)
	}
	html := output.String()
	if strings.Count(html, `name="decision" value="pack"`) != 1 ||
		!strings.Contains(html, `href="/seller-admin/orders/WC-PACKING?tab=packages">Continue packing</a>`) {
		t.Fatal("only the accepted order should submit a transition; the packing order should link to Packages")
	}
}
