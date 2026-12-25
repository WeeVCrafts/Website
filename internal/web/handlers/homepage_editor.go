package handlers

import (
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/wecratfs/commerce/internal/adapters/postgres"
	"github.com/wecratfs/commerce/internal/domain/storefront"
	"github.com/wecratfs/commerce/internal/ports"
	"github.com/wecratfs/commerce/internal/web/viewmodels"
	adminpages "github.com/wecratfs/commerce/web/admin"
)

const homepageEditorPath = "/super-admin/homepage"

func (h *LivePortalHandler) serveHomepageEditor(w http.ResponseWriter, r *http.Request) bool {
	if r.URL.Path != homepageEditorPath {
		return false
	}
	session, ok := h.session(r)
	if !ok {
		redirectToLogin(w, r)
		return true
	}
	if !h.hasRole(r, session.UserID, "super_admin") {
		denyPortalAccess(w, r)
		return true
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	repo := postgres.NewStorefrontRepository(h.pool)
	m := viewmodels.StorefrontEditor{Admin: viewmodels.AdminPage{
		ActorID: session.UserID, Active: "storefront", NavActive: "homepage",
		Title: "Homepage", Subtitle: "Edit sections and hero slides, preview, then publish.",
		PortalRoot: "/super-admin", PortalLabel: "Super Admin", RoleLabel: "Super Admin",
		DisplayName: h.userDisplayName(r, session.UserID), CSRFToken: session.CSRFToken,
		CanSecurity: true, Notice: r.URL.Query().Get("notice"),
	}}
	id, _ := strconv.ParseInt(r.URL.Query().Get("draft"), 10, 64)
	var err error
	if id > 0 {
		m.Draft, err = repo.Draft(r.Context(), session.UserID, id)
		if err != nil || !m.Draft.HomepageOnly {
			http.NotFound(w, r)
			return true
		}
	}
	if id > 0 {
		page := viewmodels.CustomerPage{Categories: (&LiveStorefrontHandler{pool: h.pool}).categories(r.Context())}
		if page.Categories == nil {
			m.CampaignWarnings = append(m.CampaignWarnings, "Stock could not be checked. Review campaign destinations before publishing.")
		} else {
			for _, slide := range m.Draft.Config.OrderedSlides() {
				for _, link := range []storefront.Link{slide.Button, slide.Secondary} {
					if !viewmodels.CollectionAvailable(page, link.URL) {
						m.CampaignWarnings = append(m.CampaignWarnings, fmt.Sprintf("%s — %s has no available products. The storefront will use a fallback or hide this link until stock returns.", slide.Title, link.Label))
					}
				}
			}
		}
	}
	status := http.StatusOK
	switch r.Method {
	case http.MethodPost:
		if slot := r.URL.Query().Get("upload"); slot != "" {
			if m.Draft.State != "draft" || (slot != "desktop" && slot != "mobile") ||
				!slices.ContainsFunc(m.Draft.Config.Slides, func(s storefront.Slide) bool { return s.ID == r.URL.Query().Get("slide") }) {
				http.NotFound(w, r)
				return true
			}
			h.storefrontUpload(w, r, session.UserID, session.CSRFToken, homepageEditorPath)
			return true
		}
		r.Body = http.MaxBytesReader(w, r.Body, 512<<10)
		var parseErr error
		if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
			parseErr = r.ParseMultipartForm(512 << 10)
			if r.MultipartForm != nil {
				defer r.MultipartForm.RemoveAll()
			}
		} else {
			parseErr = r.ParseForm()
		}
		if parseErr != nil {
			http.Error(w, "Invalid homepage form.", http.StatusBadRequest)
			return true
		}
		token := r.PostForm.Get("csrf_token")
		if token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(session.CSRFToken)) != 1 {
			http.Error(w, "Reload the page before saving.", http.StatusForbidden)
			return true
		}
		action := r.PostForm.Get("action")
		notice := "Draft saved. The public homepage is unchanged."
		switch {
		case action == "new":
			id, err = repo.NewHomepageDraft(r.Context(), session.UserID, formInt64(r, "restore"))
		case id == 0 || m.Draft.State != "draft":
			err = storefront.ErrLocked
		case formInt64(r, "version") != m.Draft.Version:
			err = storefront.ErrConflict
		case action == "publish":
			for _, slide := range m.Draft.Config.OrderedSlides() {
				if slide.Image == "" || strings.TrimSpace(slide.Alt) == "" {
					err = fmt.Errorf("Add a desktop image and description for %q.", slide.Title)
					break
				}
			}
			if err == nil {
				err = repo.Transition(r.Context(), session.UserID, id, m.Draft.Version, "publish", r.PostForm.Get("note"))
			}
			notice = "Homepage published."
		default:
			if err = h.applyHomepageEdit(r, &m); err == nil {
				err = repo.Save(r.Context(), session.UserID, id, m.Draft.Version, m.Draft.Config)
			}
		}
		if err == nil {
			q := url.Values{"draft": {fmt.Sprint(id)}, "notice": {notice}}
			http.Redirect(w, r, homepageEditorPath+"?"+q.Encode(), http.StatusSeeOther)
			return true
		}
		m.Error = err.Error()
		status = http.StatusUnprocessableEntity
		if errors.Is(err, storefront.ErrConflict) {
			status = http.StatusConflict
		}
	case http.MethodGet:
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "Method not allowed.", http.StatusMethodNotAllowed)
		return true
	}
	m.Drafts, m.Releases, err = repo.HomepageDrafts(r.Context(), session.UserID)
	if err != nil {
		http.Error(w, "Homepage history is temporarily unavailable.", http.StatusServiceUnavailable)
		return true
	}
	m.Selected = r.URL.Query().Get("slide")
	asset := r.URL.Query().Get("asset")
	for i := range m.Draft.Config.Slides {
		s := &m.Draft.Config.Slides[i]
		if r.Method != http.MethodGet || s.ID != m.Selected || asset == "" {
			continue
		}
		slot := r.URL.Query().Get("slot")
		var valid bool
		if err := h.pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM storefront_media WHERE id=$1 AND hero_slot=$2 AND hero_slot<>'')`, asset, slot).Scan(&valid); err == nil && valid {
			if slot == "mobile" {
				s.MobileImage = "/media/storefront/" + asset
			} else {
				s.Image = "/media/storefront/" + asset
			}
			m.Admin.Notice = "Image uploaded. Save the slide to keep it in the draft."
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = adminpages.HomepageEditor(m).Render(r.Context(), w)
	return true
}

func (h *LivePortalHandler) applyHomepageEdit(r *http.Request, m *viewmodels.StorefrontEditor) error {
	c := &m.Draft.Config
	switch r.PostForm.Get("action") {
	case "motion":
		motion := storefront.HeroMotion{Transition: r.PostForm.Get("transition"), Interval: formInt(r, "interval"), Manual: formBool(r, "manual")}
		if motion.Interval < 3 || motion.Interval > 12 || !slices.Contains([]string{"fade", "slide", "none"}, motion.Transition) {
			return errors.New("Choose a supported transition and an interval between 3 and 12 seconds.")
		}
		c.HeroMotion = motion
	case "add-slide":
		c.Slides = append(c.Slides, storefront.Slide{ID: editorID(), Title: "New collection", Order: (len(c.Slides) + 1) * 10, Hidden: true})
	case "add-section":
		kind := r.PostForm.Get("kind")
		if !slices.Contains([]string{"banner", "rich-text", "image-text", "products", "categories", "makers", "hero"}, kind) {
			return storefront.ErrValidation
		}
		c.Homepage = append(c.Homepage, storefrontPreset(kind, (len(c.Homepage)+1)*10))
	case "save-slide", "remove-slide":
		id := r.PostForm.Get("section")
		index := slices.IndexFunc(c.Slides, func(s storefront.Slide) bool { return s.ID == id })
		if index < 0 {
			return ports.ErrNotFound
		}
		if r.PostForm.Get("action") == "remove-slide" {
			c.Slides = slices.Delete(c.Slides, index, index+1)
			break
		}
		old := c.Slides[index]
		for _, field := range []struct{ name, old, slot string }{{"image", old.Image, "desktop"}, {"mobile_image", old.MobileImage, "mobile"}} {
			image := r.PostForm.Get(field.name)
			if image == field.old {
				continue
			}
			var valid bool
			const prefix = "/media/storefront/"
			if !strings.HasPrefix(image, prefix) {
				return fmt.Errorf("Upload the %s image using its fixed size.", field.slot)
			}
			if err := h.pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM storefront_media WHERE id=$1 AND hero_slot=$2)`, strings.TrimPrefix(image, prefix), field.slot).Scan(&valid); err != nil {
				return err
			}
			if !valid {
				return fmt.Errorf("Upload the %s image using its fixed size.", field.slot)
			}
		}
		m.Tab, m.Selected = "hero", id
		return applyEditorForm(r, m)
	case "save-section", "remove-section":
		id := r.PostForm.Get("section")
		index := slices.IndexFunc(c.Homepage, func(s storefront.Section) bool { return s.ID == id })
		if index < 0 {
			return ports.ErrNotFound
		}
		if r.PostForm.Get("action") == "remove-section" {
			c.Homepage = slices.Delete(c.Homepage, index, index+1)
			break
		}
		s := &c.Homepage[index]
		s.Title, s.Text = r.PostForm.Get("title"), r.PostForm.Get("text")
		s.Order, s.Hidden = formInt(r, "order"), formBool(r, "hidden")
	default:
		return storefront.ErrValidation
	}
	return c.Validate()
}
