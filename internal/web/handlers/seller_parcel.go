package handlers

import (
	"errors"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/wecratfs/commerce/internal/domain/packaging"
	"github.com/wecratfs/commerce/internal/ports"
	"github.com/wecratfs/commerce/internal/web/viewmodels"
	"github.com/wecratfs/commerce/web/components"
)

const sellerParcelURL = "/seller-admin/setup?kind=parcel"

func (h *MarketplaceHandler) serveSellerParcelSetup(w http.ResponseWriter, r *http.Request, actor int64, csrf string, a ports.CommerceActor) {
	p := viewmodels.SellerParcelPage{CSRFToken: csrf}
	if r.Method == "POST" {
		p.Values = r.PostForm
		phase := p.Values.Get("phase")
		var err error
		num := func(key string) int { n, _ := strconv.Atoi(p.Values.Get(key)); return n }
		cmOrMM := func(keyCM, keyMM string) int {
			if raw := strings.TrimSpace(p.Values.Get(keyCM)); raw != "" {
				v, parseErr := strconv.ParseFloat(raw, 64)
				if parseErr != nil || v <= 0 {
					return -1
				}
				return int(math.Round(v * 10))
			}
			return num(keyMM)
		}
		rupeesOrCents := func(keyRupees, keyCents string) int {
			if raw := strings.TrimSpace(p.Values.Get(keyRupees)); raw != "" {
				v, parseErr := strconv.ParseFloat(raw, 64)
				if parseErr != nil || v < 0 {
					return -1
				}
				return int(math.Round(v * 100))
			}
			return num(keyCents)
		}
		dimensions := func(prefix string) packaging.Size {
			return packaging.Size{
				L: cmOrMM(prefix+"_l_cm", prefix+"_l"),
				W: cmOrMM(prefix+"_w_cm", prefix+"_w"),
				H: cmOrMM(prefix+"_h_cm", prefix+"_h"),
			}
		}
		switch phase {
		case "confirm_missing":
			if p.Value("verified") != "yes" {
				err = ports.ErrShippingInput
				break
			}
			err = h.Repository.ConfirmMissingParcel(r.Context(), actor, int64(num("variant_id")), ports.Parcel{WeightGrams: num("weight_grams"), LengthCM: num("length_cm"), WidthCM: num("width_cm"), HeightCM: num("height_cm")})
		case "create":
			err = h.Repository.CreateSellerParcel(r.Context(), actor, p.Values.Get("profile_name"), ports.Parcel{
				WeightGrams: num("weight_grams"), LengthCM: num("length_cm"), WidthCM: num("width_cm"), HeightCM: num("height_cm"),
			})
		case "save_carton":
			if p.Values.Get("verified") != "yes" {
				err = ports.ErrShippingInput
				break
			}
			carton := packaging.Carton{Name: p.Value("carton_name"), Pickup: p.Value("packing_pickup"), Inside: dimensions("inner"), Outside: dimensions("outer"),
				Tare: num("tare"), Filler: num("filler"), MaxGross: num("gross"), MaterialCents: rupeesOrCents("material_rupees", "material_cents")}
			if stock := p.Value("stock"); stock != "" {
				count, parseErr := strconv.Atoi(stock)
				if parseErr != nil {
					err = ports.ErrShippingInput
					break
				}
				carton.Available = &count
			}
			err = h.Repository.SaveSellerCarton(r.Context(), actor, carton)
		case "archive_carton":
			err = h.Repository.ArchiveSellerCarton(r.Context(), actor, int64(num("carton_id")))
		case "check_box_fit":
			var fit ports.SellerBoxFit
			fit, err = h.Repository.PreviewSellerBoxFit(r.Context(), actor, int64(num("first_option")), int64(num("second_option")))
			if err == nil {
				p.BoxFit = &fit
			}
		case "save_wrap":
			rotation := p.Value("rotation")
			if p.Value("verified") != "yes" || (rotation != "fixed" && rotation != "upright" && rotation != "any") {
				err = ports.ErrShippingInput
				break
			}
			item := packaging.Item{Variant: int64(num("variant_id")), Pickup: p.Value("packing_pickup"), Product: dimensions("raw"), Wrapped: dimensions("wrap"),
				Weight: num("raw_weight"), WrappedWeight: num("wrap_weight"), TopLoad: num("top_load"),
				Separate: p.Value("separate") == "yes", Fragile: p.Value("fragile") == "yes",
				TurnUpright: rotation == "upright", FullRotation: rotation == "any"}
			if raw := p.Value("preparation_days"); raw != "" {
				item.PreparationDays, err = strconv.Atoi(raw)
				if err != nil || item.PreparationDays < 0 || item.PreparationDays > 14 {
					err = ports.ErrShippingInput
					break
				}
			}
			if p.Value("same_as_raw") == "yes" {
				item.Wrapped, item.WrappedWeight = item.Product, item.Weight
			}
			err = h.Repository.SaveVariantPackaging(r.Context(), actor, item)
		case "preview", "save":
			var change ports.SellerParcelChange
			change, err = parseSellerParcelChange(p.Values)
			if err == nil && phase == "preview" {
				var preview ports.SellerParcelPreview
				preview, err = h.Repository.PreviewSellerParcelChange(r.Context(), actor, change)
				if err == nil {
					p.Preview = &preview
				}
			} else if err == nil {
				err = h.Repository.SaveSellerParcelChange(r.Context(), actor, change, p.Values.Get("preview_token"))
			}
		default:
			err = ports.ErrShippingInput
		}
		switch {
		case err == nil && phase != "preview" && phase != "check_box_fit":
			http.Redirect(w, r, sellerParcelURL+"&saved=1", http.StatusSeeOther)
			return
		case errors.Is(err, ports.ErrFulfillmentConflict):
			if phase == "create" {
				p.Error = "A profile with this name already exists. Choose another name."
			} else {
				p.Error = "One or more options changed. Review the current measurements and preview your selection again."
			}
		case errors.Is(err, ports.ErrShippingInput), errors.Is(err, ports.ErrNotFound):
			p.Error = "Check the measurements, verification, and selected option. Cartons require a verified Shiprocket pickup."
		case err != nil:
			marketplaceHTTPError(w, err)
			return
		}
	} else if r.Method != "GET" && r.Method != "HEAD" {
		w.Header().Set("Allow", "GET, HEAD, POST")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	var err error
	p.Setup, err = h.Repository.SellerParcelSetup(r.Context(), actor, before)
	if err != nil {
		marketplaceHTTPError(w, err)
		return
	}
	if r.Method == "GET" {
		for _, box := range p.Setup.BoxStarters {
			if box.Name != r.URL.Query().Get("starter") {
				continue
			}
			p.Values = url.Values{"phase": {"save_carton"}, "carton_name": {box.Name}}
			for k, v := range map[string]int{"inner_l_cm": box.L - 1, "inner_w_cm": box.W - 1, "inner_h_cm": box.H - 1, "outer_l_cm": box.L, "outer_w_cm": box.W, "outer_h_cm": box.H, "tare": box.Tare, "filler": box.Filler, "gross": box.MaxGross} {
				p.Values.Set(k, strconv.Itoa(v))
			}
		}
	}
	if r.URL.Query().Get("saved") == "1" {
		p.Notice = "Saved. New delivery quotes use the updated packaging for eligible options."
	}
	if p.Error != "" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusUnprocessableEntity)
	}
	h.renderCommerceShell(w, r, a, csrf, "Parcel profiles", "fulfillment", components.SellerParcelWorkspace(p))
}

func parseSellerParcelChange(values url.Values) (ports.SellerParcelChange, error) {
	target := values.Get("profile")
	change := ports.SellerParcelChange{Action: values.Get("action"), FollowDefault: target == "default"}
	if target != "default" && target != "none" {
		id, err := strconv.ParseInt(target, 10, 64)
		if err != nil || id <= 0 {
			return change, ports.ErrShippingInput
		}
		change.ProfileID = id
	}
	if len(values["option_id"]) > 25 {
		return change, ports.ErrShippingInput
	}
	for _, raw := range values["option_id"] {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			return change, ports.ErrShippingInput
		}
		change.OptionIDs = append(change.OptionIDs, id)
	}
	return change, nil
}
