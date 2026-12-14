package web

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/wecratfs/commerce/internal/adapters/photograph"
	"github.com/wecratfs/commerce/internal/ports"
)

func (h *Handler) publicMedia(w http.ResponseWriter, r *http.Request, mediaID string) {
	w.Header().Set("Cache-Control", "no-store")
	if (r.Method != http.MethodGet && r.Method != http.MethodHead) || h.mediaService == nil {
		h.notFound(w, r)
		return
	}
	id, err := strconv.ParseInt(mediaID, 10, 64)
	if err != nil || id <= 0 {
		h.notFound(w, r)
		return
	}
	media, err := h.mediaService.ResolvePublicMedia(r.Context(), id)
	if errors.Is(err, ports.ErrNotFound) {
		h.notFound(w, r)
		return
	}
	if err != nil {
		h.renderError(w, http.StatusServiceUnavailable, "Media unavailable", "This product image is temporarily unavailable.")
		return
	}
	info := media.Info()
	if width := photographWidth(r, info, true); width != 0 {
		preferWebP := photograph.SupportsWebP() && r.URL.Query().Get("fmt") != "jpeg" && r.URL.Query().Get("v") != "2" && r.URL.Query().Get("v") != ""
		photo, err := responsivePhotograph(r.Context(), media, width, preferWebP)
		if err != nil {
			h.renderError(w, http.StatusServiceUnavailable, "Media unavailable", "This product image is temporarily unavailable.")
			return
		}
		mediaHeaders(w, r, photo.contentType, true, true)
		w.Header().Set("Cache-Tag", fmt.Sprintf("product-media,product-media-%d", id))
		photographETag(w, photo.data)
		http.ServeContent(w, r, "product-photograph", time.Time{}, bytes.NewReader(photo.data))
		return
	}
	body, info, err := media.Open(r.Context())
	if err != nil {
		h.renderError(w, http.StatusServiceUnavailable, "Media unavailable", "This product image is temporarily unavailable.")
		return
	}
	h.serveMedia(w, r, id, body, info, true)
}

func (h *Handler) ownedMediaPreview(w http.ResponseWriter, r *http.Request, mediaID string) {
	w.Header().Set("Cache-Control", "private, no-store")
	if (r.Method != http.MethodGet && r.Method != http.MethodHead) || h.mediaService == nil {
		h.notFound(w, r)
		return
	}
	session, ok := h.sessionFromRequest(r)
	if !ok {
		h.notFound(w, r)
		return
	}
	id, err := strconv.ParseInt(mediaID, 10, 64)
	if err != nil || id <= 0 {
		h.notFound(w, r)
		return
	}
	body, info, err := h.mediaService.OpenOwnedMedia(r.Context(), session.UserID, id)
	if errors.Is(err, ports.ErrForbidden) || errors.Is(err, ports.ErrNotFound) {
		h.notFound(w, r)
		return
	}
	if err != nil {
		h.notFound(w, r)
		return
	}
	h.serveMedia(w, r, id, body, info, false)
}

func (h *Handler) serveMedia(w http.ResponseWriter, r *http.Request, mediaID int64, body io.ReadCloser, info ports.ObjectInfo, public bool) {
	defer body.Close()
	w.Header().Set("Cache-Control", "no-store")
	if info.ByteSize <= 0 || info.ByteSize > 25<<20 {
		h.notFound(w, r)
		return
	}
	// S3 objects implement ReadSeeker. ServeContent requests only the byte range
	// needed by the browser, so a video preview never buffers a whole 25 MiB file.
	if strings.HasPrefix(info.ContentType, "video/") {
		if seeker, ok := body.(io.ReadSeeker); ok {
			mediaHeaders(w, r, info.ContentType, public, false)
			if public {
				w.Header().Set("Cache-Tag", fmt.Sprintf("product-media,product-media-%d", mediaID))
			}
			http.ServeContent(w, r, "product-media-"+strconv.FormatInt(mediaID, 10), time.Time{}, seeker)
			return
		}
	}
	data, err := io.ReadAll(io.LimitReader(body, info.ByteSize+1))
	if err != nil || int64(len(data)) != info.ByteSize {
		h.renderError(w, http.StatusServiceUnavailable, "Media unavailable", "This product media is temporarily unavailable.")
		return
	}
	mediaHeaders(w, r, info.ContentType, public, false)
	if public {
		w.Header().Set("Cache-Tag", fmt.Sprintf("product-media,product-media-%d", mediaID))
		if strings.HasPrefix(info.ContentType, "image/") {
			photographETag(w, data)
		}
	}
	http.ServeContent(w, r, "product-media-"+strconv.FormatInt(mediaID, 10), time.Time{}, bytes.NewReader(data))
}

// Hash the delivered representation, so original and resized bytes never share
// a validator. ServeContent handles conditional GET, HEAD, and range requests.
func photographETag(w http.ResponseWriter, data []byte) {
	w.Header().Set("ETag", fmt.Sprintf(`"%x"`, sha256.Sum256(data)))
}

func photographWidth(r *http.Request, info ports.ObjectInfo, public bool) int {
	width, _ := strconv.Atoi(r.URL.Query().Get("w"))
	supported := info.ContentType == "image/jpeg" || info.ContentType == "image/png" || info.ContentType == "image/webp"
	if public && info.ByteSize > 0 && info.ByteSize <= 25<<20 && supported && (width == 320 || width == 480 || width == 640 || width == 960) {
		return width
	}
	return 0
}

func mediaHeaders(w http.ResponseWriter, r *http.Request, contentType string, public bool, resized bool) {
	query := r.URL.Query()
	switch {
	case !public:
		w.Header().Set("Cache-Control", "private, no-store")
	case query.Get("v") == "2" && query.Get("w") != "":
		if resized {
			// Legacy v=2 delivery preserves the 5m shared TTL expectation.
			w.Header().Set("Cache-Control", "public, max-age=300, s-maxage=300")
			w.Header().Set("CDN-Cache-Control", "max-age=300")
			w.Header().Set("Cloudflare-CDN-Cache-Control", "max-age=300")
		} else {
			// A thumbnail URL can also be requested for an original-only media type.
			w.Header().Set("Cache-Control", "no-store")
		}
	case query.Get("v") != "" && query.Get("w") != "":
		if resized {
			w.Header().Set("Cache-Control", "public, max-age=2592000, s-maxage=2592000, stale-while-revalidate=86400")
			w.Header().Set("CDN-Cache-Control", "max-age=2592000")
			w.Header().Set("Cloudflare-CDN-Cache-Control", "max-age=2592000")
		} else {
			w.Header().Set("Cache-Control", "no-store")
		}
	case query.Get("v") != "":
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		w.Header().Set("CDN-Cache-Control", "max-age=31536000")
		w.Header().Set("Cloudflare-CDN-Cache-Control", "max-age=31536000")
	default:
		w.Header().Set("Cache-Control", "public, max-age=86400, s-maxage=604800, stale-while-revalidate=86400")
		w.Header().Set("CDN-Cache-Control", "max-age=604800")
		w.Header().Set("Cloudflare-CDN-Cache-Control", "max-age=604800")
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", "inline")
	w.Header().Set("Accept-Ranges", "bytes")
}
