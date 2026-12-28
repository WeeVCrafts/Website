package handlers

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/wecratfs/commerce/internal/adapters/postgres"
	applicationauth "github.com/wecratfs/commerce/internal/application/auth"
	"github.com/wecratfs/commerce/internal/ports"
	"github.com/wecratfs/commerce/internal/web/viewmodels"
	"github.com/wecratfs/commerce/web/pages"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const maxAvatarBytes = 5 << 20

func (h *LiveStorefrontHandler) SetProfileStorage(storage ports.ObjectStorage) {
	h.profileStorage = storage
}

// SyncGoogleAvatar downloads the Google account photo into private object
// storage when the user does not already have an avatar in user_avatars.
// Network/image errors are non-fatal so Google sign-in always succeeds.
func (h *LiveStorefrontHandler) SyncGoogleAvatar(ctx context.Context, userID int64, photoURL string) {
	if h == nil || h.pool == nil || userID <= 0 {
		return
	}
	writer, ok := h.profileStorage.(ports.ObjectStorageWriter)
	if !ok {
		return
	}
	rawURL := strings.TrimSpace(photoURL)
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Scheme != "https" || parsed.User != nil || !isAllowedGooglePhotoHost(parsed.Hostname()) {
		return
	}
	var hasAvatar bool
	if err := h.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM user_avatars WHERE user_id=$1)`, userID).Scan(&hasAvatar); err != nil || hasAvatar {
		return
	}
	reqCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return
	}
	client := &http.Client{
		Timeout: 4 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAvatarBytes+1))
	if err != nil {
		return
	}
	normalized, err := normalizeAvatar(raw)
	if err != nil {
		return
	}
	tok := make([]byte, 16)
	if _, err := rand.Read(tok); err != nil {
		return
	}
	key := fmt.Sprintf("avatars/%d/%s", userID, hex.EncodeToString(tok))
	if _, err := h.pool.Exec(ctx, `INSERT INTO avatar_cleanup(object_key) VALUES($1)`, key); err != nil {
		return
	}
	if err := writer.PutObject(reqCtx, key, "image/jpeg", int64(len(normalized)), bytes.NewReader(normalized)); err != nil {
		return
	}
	_ = postgres.WithinTransaction(ctx, h.pool, func(txCtx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(txCtx, `INSERT INTO user_avatars(user_id,object_key) VALUES($1,$2) ON CONFLICT(user_id) DO NOTHING`, userID, key); err != nil {
			return err
		}
		_, err := tx.Exec(txCtx, `DELETE FROM avatar_cleanup WHERE object_key=$1`, key)
		return err
	})
}

func isAllowedGooglePhotoHost(host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	return host == "lh3.googleusercontent.com" ||
		strings.HasSuffix(host, ".googleusercontent.com") ||
		strings.HasSuffix(host, ".ggpht.com")
}

// Decode before storing; the output contains pixels only, never EXIF metadata,
// scripts, original filenames or the untrusted bytes supplied by the browser.
func normalizeAvatar(input []byte) ([]byte, error) {
	return normalizePhoto(input, 512, maxAvatarBytes)
}

func readAndNormalizeReviewPhoto(file io.Reader) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(file, maxAvatarBytes+1))
	if err != nil {
		return nil, errors.New("Could not read review photo.")
	}
	return normalizePhoto(raw, 1200, maxAvatarBytes)
}

func normalizePhoto(input []byte, maxDim, maxBytes int) ([]byte, error) {
	if len(input) == 0 || len(input) > maxBytes {
		return nil, errors.New("Choose an image up to 5 MiB.")
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(input))
	if err != nil || (format != "jpeg" && format != "png" && format != "webp") || config.Width < 1 || config.Height < 1 || config.Width > 8192 || config.Height > 8192 || int64(config.Width)*int64(config.Height) > 16000000 {
		return nil, errors.New("Choose a valid JPEG, PNG or WebP image up to 16 megapixels.")
	}
	source, _, err := image.Decode(bytes.NewReader(input))
	if err != nil {
		return nil, errors.New("This image could not be read. Choose another photo.")
	}
	width, height := config.Width, config.Height
	if width > maxDim || height > maxDim {
		if width >= height {
			height = max(1, height*maxDim/width)
			width = maxDim
		} else {
			width = max(1, width*maxDim/height)
			height = maxDim
		}
	}
	output := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(output, output.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	draw.CatmullRom.Scale(output, output.Bounds(), source, source.Bounds(), draw.Over, nil)
	var buffer bytes.Buffer
	if err := jpeg.Encode(&buffer, output, &jpeg.Options{Quality: 85}); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func storeReviewPhoto(ctx context.Context, writer ports.ObjectStorageWriter, userID int64, normalized []byte) (string, error) {
	tok := make([]byte, 12)
	if _, err := rand.Read(tok); err != nil {
		return "", err
	}
	key := fmt.Sprintf("reviews/%d/%s.jpg", userID, hex.EncodeToString(tok))
	if err := writer.PutObject(ctx, key, "image/jpeg", int64(len(normalized)), bytes.NewReader(normalized)); err != nil {
		return "", err
	}
	return key, nil
}

func validProfile(name, phone string) bool {
	n := len([]rune(strings.TrimSpace(name)))
	if n < 2 || n > 100 || len(phone) > 24 {
		return false
	}
	trimmedPhone := strings.TrimSpace(phone)
	if trimmedPhone == "" {
		return true
	}
	digits := 0
	for i, c := range trimmedPhone {
		if c >= '0' && c <= '9' {
			digits++
			continue
		}
		if c == '+' && i == 0 {
			continue
		}
		if !strings.ContainsRune(" ()-", c) {
			return false
		}
	}
	return digits >= 7 && digits <= 15
}

func (h *LiveStorefrontHandler) profileError(w http.ResponseWriter, r *http.Request, message string, status int) {
	returnTo := ""
	if r.Form != nil {
		returnTo = r.Form.Get("return_to")
	}
	if returnTo == "" {
		switch {
		case strings.HasPrefix(r.URL.Path, "/seller-admin"):
			returnTo = "/seller-admin/settings?tab=security"
		case strings.HasPrefix(r.URL.Path, "/super-admin"):
			returnTo = "/super-admin/profile"
		case strings.HasPrefix(r.URL.Path, "/admin"):
			returnTo = "/admin/profile"
		}
	}
	if returnTo != "" && strings.HasPrefix(returnTo, "/") && returnTo != "/account/profile" {
		sep := "?"
		if strings.Contains(returnTo, "?") {
			sep = "&"
		}
		http.Redirect(w, r, returnTo+sep+"error="+url.QueryEscape(message), http.StatusSeeOther)
		return
	}
	page, err := h.page(r)
	if err != nil {
		http.Error(w, message, status)
		return
	}
	page.ProfileError = message
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	h.render(w, r, pages.LiveAccountDetail(page))
}

func (h *LiveStorefrontHandler) saveCustomerProfile(w http.ResponseWriter, r *http.Request) {
	userID, csrf, ok := h.session(r)
	if !ok {
		http.Redirect(w, r, "/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxAvatarBytes+(64<<10))
	var err error
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		err = r.ParseMultipartForm(1 << 20)
		if r.MultipartForm != nil {
			defer r.MultipartForm.RemoveAll()
		}
	} else {
		err = r.ParseForm()
	}
	if err != nil {
		h.profileError(w, r, "Choose an image up to 5 MiB and try again.", http.StatusRequestEntityTooLarge)
		return
	}
	token := r.Header.Get("X-CSRF-Token")
	if token == "" {
		token = r.Form.Get("csrf_token")
	}
	if token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(csrf)) != 1 {
		http.Error(w, "Invalid CSRF token.", http.StatusForbidden)
		return
	}
	name, phone := strings.TrimSpace(r.Form.Get("name")), strings.TrimSpace(r.Form.Get("phone"))
	language := strings.TrimSpace(strings.ToLower(r.Form.Get("language")))
	if language == "" {
		language = "en"
	}
	if !validProfile(name, phone) || (language != "en" && language != "hi" && language != "te") {
		h.profileError(w, r, "Enter a name of 2 to 100 characters. Phone is optional (7 to 15 digits if provided).", 422)
		return
	}
	remove := r.Form.Get("remove_photo") == "1"
	var normalized []byte
	if r.MultipartForm != nil {
		file, _, fileErr := r.FormFile("photo")
		if fileErr == nil {
			defer file.Close()
			data, readErr := io.ReadAll(io.LimitReader(file, maxAvatarBytes+1))
			if readErr != nil {
				h.profileError(w, r, "The photo could not be read. Try again.", 422)
				return
			}
			normalized, err = normalizeAvatar(data)
			if err != nil {
				h.profileError(w, r, err.Error(), 422)
				return
			}
		} else if !errors.Is(fileErr, http.ErrMissingFile) {
			h.profileError(w, r, "The photo could not be read.", 422)
			return
		}
	}
	if remove && normalized != nil {
		h.profileError(w, r, "Choose either a new photo or Remove photo.", 422)
		return
	}
	key := ""
	if normalized != nil {
		writer, ok := h.profileStorage.(ports.ObjectStorageWriter)
		if !ok {
			h.profileError(w, r, "Photo storage is unavailable. Try again later.", 503)
			return
		}
		token := make([]byte, 16)
		if _, err = rand.Read(token); err != nil {
			h.profileError(w, r, "Photo could not be saved.", 503)
			return
		}
		key = fmt.Sprintf("avatars/%d/%s", userID, hex.EncodeToString(token))
		// Queue a failed transaction's file too. The cleanup worker waits until this
		// request has finished, then verifies that no avatar references the object.
		if _, err = h.pool.Exec(r.Context(), `INSERT INTO avatar_cleanup(object_key) VALUES($1)`, key); err != nil {
			h.profileError(w, r, "Photo could not be saved.", 503)
			return
		}
		if err = writer.PutObject(r.Context(), key, "image/jpeg", int64(len(normalized)), bytes.NewReader(normalized)); err != nil {
			h.profileError(w, r, "Photo upload failed. Your profile was not changed.", 503)
			return
		}
	}
	err = postgres.WithinTransaction(r.Context(), h.pool, func(ctx context.Context, tx pgx.Tx) error {
		// Serialize updates with deletion/suspension and recheck the role inside
		// the transaction; a stale form must never resurrect a deleted profile.
		var active bool
		if err := tx.QueryRow(ctx, `SELECT status='active' FROM users WHERE id=$1 FOR UPDATE`, userID).Scan(&active); err != nil {
			return err
		}
		if !active {
			return ports.ErrForbidden
		}
		if _, err := tx.Exec(ctx, `UPDATE users
			SET display_name=$1,phone=$2,preferred_language=$4,phone_verified_at=CASE WHEN phone IS DISTINCT FROM $2 THEN NULL ELSE phone_verified_at END,updated_at=NOW()
			WHERE id=$3`, name, phone, userID, language); err != nil {
			return err
		}
		if remove {
			_, err := tx.Exec(ctx, `DELETE FROM user_avatars WHERE user_id=$1`, userID)
			return err
		}
		if key != "" {
			if _, err := tx.Exec(ctx, `INSERT INTO user_avatars(user_id,object_key) VALUES($1,$2) ON CONFLICT(user_id) DO UPDATE SET object_key=EXCLUDED.object_key,updated_at=NOW()`, userID, key); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `DELETE FROM avatar_cleanup WHERE object_key=$1`, key)
			return err
		}
		return nil
	})
	if err != nil {
		h.profileError(w, r, "Profile could not be saved. Your previous details are unchanged.", 503)
		return
	}
	returnTo := r.Form.Get("return_to")
	if returnTo == "" || !strings.HasPrefix(returnTo, "/") {
		returnTo = "/account/profile"
	}
	sep := "?"
	if strings.Contains(returnTo, "?") {
		sep = "&"
	}
	http.Redirect(w, r, returnTo+sep+"notice=Profile+updated", http.StatusSeeOther)
}

func (h *LiveStorefrontHandler) profilePhoto(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Method != http.MethodGet {
		w.WriteHeader(405)
		return
	}
	userID, _, ok := h.session(r)
	if !ok {
		w.WriteHeader(403)
		return
	}
	var key string
	if err := h.pool.QueryRow(r.Context(), `SELECT object_key FROM user_avatars WHERE user_id=$1`, userID).Scan(&key); err != nil {
		w.WriteHeader(404)
		return
	}
	reader, ok := h.profileStorage.(ports.ObjectStorageContentReader)
	if !ok {
		w.WriteHeader(503)
		return
	}
	body, info, err := reader.OpenObject(r.Context(), key)
	if err != nil {
		w.WriteHeader(503)
		return
	}
	defer body.Close()
	if info.ByteSize <= 0 || info.ByteSize > maxAvatarBytes || info.ContentType != "image/jpeg" {
		w.WriteHeader(404)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	_, _ = io.Copy(w, io.LimitReader(body, maxAvatarBytes))
}

func (h *LiveStorefrontHandler) CleanupAvatars(ctx context.Context) error {
	reader, ok := h.profileStorage.(ports.ObjectStorageReader)
	if !ok {
		return nil
	}
	rows, err := h.pool.Query(ctx, `SELECT c.object_key FROM avatar_cleanup c WHERE c.created_at<NOW()-INTERVAL '5 minutes' AND NOT EXISTS(SELECT 1 FROM user_avatars a WHERE a.object_key=c.object_key) ORDER BY c.created_at LIMIT 20`)
	if err != nil {
		return err
	}
	var keys []string
	for rows.Next() {
		var key string
		if err = rows.Scan(&key); err != nil {
			rows.Close()
			return err
		}
		keys = append(keys, key)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, key := range keys {
		if err = reader.DeleteObject(ctx, key); err != nil {
			return err
		}
		if _, err = h.pool.Exec(ctx, `DELETE FROM avatar_cleanup WHERE object_key=$1`, key); err != nil {
			return err
		}
	}
	return nil
}

// A minimal identity summary is needed on every storefront page; loading all
// orders and addresses solely for the header would expose and query too much.
func (h *LiveStorefrontHandler) loadProfileSummary(ctx context.Context, userID int64, pageName, phone, language *string, hasPhoto *bool) error {
	return h.pool.QueryRow(ctx, `SELECT display_name,phone,COALESCE(preferred_language,'en'),EXISTS(SELECT 1 FROM user_avatars WHERE user_id=$1) FROM users WHERE id=$1 AND status='active'`, userID).Scan(pageName, phone, language, hasPhoto)
}

func (h *LiveStorefrontHandler) LoadUserProfile(ctx context.Context, userID int64) (email, phone, name string, hasPhoto bool, err error) {
	err = h.pool.QueryRow(ctx, `SELECT email, phone, display_name, EXISTS(SELECT 1 FROM user_avatars WHERE user_id=$1) FROM users WHERE id=$1 AND status='active'`, userID).Scan(&email, &phone, &name, &hasPhoto)
	return email, phone, name, hasPhoto, err
}

func (h *LiveStorefrontHandler) UserAddresses(ctx context.Context, userID int64) ([]viewmodels.Address, error) {
	rows, err := h.pool.Query(ctx, `SELECT id, recipient_name, phone, line1, line2, city, state, postal_code, country_code FROM addresses WHERE user_id = $1 ORDER BY id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]viewmodels.Address, 0)
	for rows.Next() {
		var address viewmodels.Address
		var addressID int64
		if err := rows.Scan(&addressID, &address.Name, &address.Phone, &address.Line1, &address.Line2, &address.City, &address.State, &address.PostalCode, &address.CountryCode); err != nil {
			return nil, err
		}
		address.ID = strconv.FormatInt(addressID, 10)
		address.Lines = strings.Join(nonEmptyAddressLines(address), ", ")
		result = append(result, address)
	}
	return result, rows.Err()
}

func (h *LiveStorefrontHandler) AccessUnavailable(w http.ResponseWriter, r *http.Request) {
	userID, csrf, ok := h.session(r)
	if !ok {
		http.Redirect(w, r, "/login", 303)
		return
	}
	if destination := applicationauth.LoginDestination(h.userRoles(r, userID)); destination != "/access-unavailable" {
		http.Redirect(w, r, destination, 303)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	h.render(w, r, pages.AccessUnavailable(viewmodels.CustomerPage{Route: r.URL.Path, Title: "Account access needs attention", Authenticated: true, CSRFToken: csrf}))
}
