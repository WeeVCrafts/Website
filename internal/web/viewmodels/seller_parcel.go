package viewmodels

import (
	"net/url"

	"github.com/wecratfs/commerce/internal/ports"
)

type SellerParcelPage struct {
	Setup                    ports.SellerParcelSetup
	Preview                  *ports.SellerParcelPreview
	BoxFit                   *ports.SellerBoxFit
	CSRFToken, Notice, Error string
	Values                   url.Values
}

func (p SellerParcelPage) Value(key string) string { return p.Values.Get(key) }
