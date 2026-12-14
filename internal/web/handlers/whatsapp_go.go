package handlers

import (
	"net/http"
	"strings"

	"github.com/wecratfs/commerce/internal/domain/communication"
)

// WhatsAppGoHandler safely resolves compact alphanumeric /go/{slug} links from
// Meta Cloud API CTA buttons into authenticated internal WeevCrafts routes.
func WhatsAppGoHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		slug := strings.TrimPrefix(r.URL.Path, "/go/")
		target, ok := communication.ResolveWhatsAppGoTarget(slug)
		if !ok {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, target, http.StatusSeeOther)
	})
}
