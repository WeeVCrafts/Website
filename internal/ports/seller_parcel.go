package ports

import "github.com/wecratfs/commerce/internal/domain/packaging"

type SellerParcelProfile struct {
	ID   int64
	Name string
	Parcel
}

type SellerParcelOption struct {
	ID                       int64
	Product, SKU, Source     string
	ProfileID                int64
	FollowsDefault, Measured bool
}

type SellerParcelSetup struct {
	Drafts                                          []ParcelDraft
	BoxStarters                                     []BoxStarter
	TotalVariants, WrappedVariants, MissingVariants int
	Profiles                                        []SellerParcelProfile
	Options                                         []SellerParcelOption
	DefaultID, Next                                 int64
	Cartons                                         []packaging.Carton
	PackingPickups                                  []string
}

type SellerParcelChange struct {
	Action        string
	ProfileID     int64
	OptionIDs     []int64
	FollowDefault bool
}

type SellerParcelPreview struct {
	Change  SellerParcelChange
	Options []SellerParcelOption
	Profile SellerParcelProfile
	Token   string
}

type SellerBoxFit struct {
	Box             packaging.Parcel
	Pickup          string
	MissingWrap     bool
	SeparateOrigins bool
}

type BoxStarter struct {
	Name                            string
	L, W, H, Tare, Filler, MaxGross int
}
type ParcelDraft struct {
	Variant      int64
	Product, SKU string
	Parcel       Parcel
}
