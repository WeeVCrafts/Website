package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5/pgxpool"
	redisclient "github.com/redis/go-redis/v9"
	applicationauth "github.com/wecratfs/commerce/internal/application/auth"
	"github.com/wecratfs/commerce/internal/ports"
	"github.com/wecratfs/commerce/web/assets"
	"net/http"
	"os"
	"strings"
	"time"
)

func validateFirebaseEnvironment(environment string) error {
	if strings.EqualFold(environment, "production") && (os.Getenv("FIREBASE_AUTH_EMULATOR_HOST") != "" || os.Getenv("FIREBASE_EMULATOR_HOST") != "") {
		return errors.New("Firebase emulators cannot be enabled in production")
	}
	if os.Getenv("WECRATFS_FIREBASE_PROJECT_ID") != "" {
		for _, key := range []string{"WECRATFS_FIREBASE_API_KEY", "WECRATFS_FIREBASE_APP_ID", "WECRATFS_FIREBASE_AUTH_DOMAIN", "WECRATFS_FIREBASE_SENDER_ID"} {
			if os.Getenv(key) == "" {
				return errors.New("Firebase public configuration is incomplete")
			}
		}
	}
	return nil
}

func firebaseConfiguration(enabled bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		// These are public browser identifiers. Never expose server credentials.
		writeLocalJSON(w, 200, map[string]any{"enabled": enabled, "config": map[string]string{
			"projectId": os.Getenv("WECRATFS_FIREBASE_PROJECT_ID"), "apiKey": os.Getenv("WECRATFS_FIREBASE_API_KEY"),
			"appId": os.Getenv("WECRATFS_FIREBASE_APP_ID"), "authDomain": os.Getenv("WECRATFS_FIREBASE_AUTH_DOMAIN"),
			"messagingSenderId": os.Getenv("WECRATFS_FIREBASE_SENDER_ID"), "measurementId": os.Getenv("WECRATFS_FIREBASE_MEASUREMENT_ID"),
		}, "vapidKey": os.Getenv("WECRATFS_FIREBASE_VAPID_KEY"), "recoveryReturnURL": "https://weevcrafts.com/"})
	}
}

type customerPush struct {
	pool     *pgxpool.Pool
	redis    *redisclient.Client
	sessions *applicationauth.SessionService
	provider ports.FirebaseProvider
}

func pushHash(raw string) string {
	hash := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(hash[:])
}
func (p *customerPush) Handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	cookie, err := r.Cookie("wecratfs_session")
	if err != nil {
		writeLocalJSON(w, 401, map[string]string{"error": "Sign in to manage notifications."})
		return
	}
	s, err := p.sessions.Get(r.Context(), cookie.Value)
	if err != nil || len(s.RoleSlugs) != 1 || s.RoleSlugs[0] != "customer" {
		writeLocalJSON(w, 403, map[string]string{"error": "Customer authentication required."})
		return
	}
	if r.Method != http.MethodGet && (s.CSRFToken == "" || subtle.ConstantTimeCompare([]byte(s.CSRFToken), []byte(r.Header.Get("X-CSRF-Token"))) != 1) {
		writeLocalJSON(w, 403, map[string]string{"error": "CSRF validation required."})
		return
	}
	hash := pushHash(s.ID)
	if r.URL.Path == "/api/v1/customer/push/test" {
		if r.Method != http.MethodPost {
			w.WriteHeader(405)
			return
		}
		var token string
		if err = p.pool.QueryRow(r.Context(), `SELECT token FROM customer_push_subscriptions WHERE user_id=$1 AND session_hash=$2 AND expires_at>NOW() LIMIT 1`, s.UserID, hash).Scan(&token); err != nil {
			writeLocalJSON(w, 404, map[string]string{"error": "Enable notifications first."})
			return
		}
		if err = p.provider.SendPush(r.Context(), token); err != nil {
			writeLocalJSON(w, 503, map[string]string{"error": "Notification delivery is unavailable."})
			return
		}
		writeLocalJSON(w, 200, map[string]string{"status": "sent"})
		return
	}
	switch r.Method {
	case http.MethodGet:
		var enabled bool
		err = p.pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM customer_push_subscriptions WHERE user_id=$1 AND session_hash=$2 AND expires_at>NOW())`, s.UserID, hash).Scan(&enabled)
		if err != nil {
			w.WriteHeader(503)
			return
		}
		writeLocalJSON(w, 200, map[string]bool{"enabled": enabled})
	case http.MethodPost:
		var in struct {
			Token string `json:"token"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if json.NewDecoder(r.Body).Decode(&in) != nil || len(in.Token) < 20 || len(in.Token) > 2048 {
			writeLocalJSON(w, 422, map[string]string{"error": "Invalid browser registration."})
			return
		}
		for _, c := range in.Token {
			if c <= 32 || c > 126 {
				w.WriteHeader(422)
				return
			}
		}
		result, err := p.pool.Exec(r.Context(), `INSERT INTO customer_push_subscriptions(token_hash,token,user_id,session_hash,expires_at,last_notification_id) VALUES($1,$2,$3,$4,$5,COALESCE((SELECT max(id) FROM notifications WHERE user_id=$3),0)) ON CONFLICT(token_hash) DO UPDATE SET session_hash=EXCLUDED.session_hash,expires_at=EXCLUDED.expires_at WHERE customer_push_subscriptions.user_id=EXCLUDED.user_id`, pushHash(in.Token), in.Token, s.UserID, hash, s.ExpiresAt)
		if err != nil {
			w.WriteHeader(503)
			return
		}
		if result.RowsAffected() == 0 {
			writeLocalJSON(w, 409, map[string]string{"error": "Disable the previous account's browser notifications before switching accounts."})
			return
		}
		writeLocalJSON(w, 200, map[string]string{"status": "enabled"})
	case http.MethodDelete:
		if _, err = p.pool.Exec(r.Context(), `DELETE FROM customer_push_subscriptions WHERE user_id=$1 AND session_hash=$2`, s.UserID, hash); err != nil {
			w.WriteHeader(503)
			return
		}
		writeLocalJSON(w, 200, map[string]string{"status": "disabled"})
	default:
		w.WriteHeader(405)
	}
}
func (p *customerPush) Process(ctx context.Context) error {
	// External deletion is retried independently of local privacy deletion.
	rows, err := p.pool.Query(ctx, `SELECT firebase_uid FROM firebase_deletion_queue ORDER BY created_at LIMIT 20`)
	if err != nil {
		return err
	}
	var deleted []string
	for rows.Next() {
		var uid string
		if err = rows.Scan(&uid); err != nil {
			rows.Close()
			return err
		}
		deleted = append(deleted, uid)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, uid := range deleted {
		if err = p.provider.DeleteIdentity(ctx, uid); err == nil {
			_, err = p.pool.Exec(ctx, `DELETE FROM firebase_deletion_queue WHERE firebase_uid=$1`, uid)
		}
		if err != nil {
			return err
		}
	}
	_, err = p.pool.Exec(ctx, `DELETE FROM customer_push_subscriptions s USING users u WHERE s.user_id=u.id AND (s.expires_at<=NOW() OR u.status<>'active' OR u.sessions_revoked_at>=s.created_at OR NOT EXISTS(SELECT 1 FROM user_roles ur WHERE ur.user_id=u.id AND ur.role_slug='customer') OR (SELECT count(*) FROM user_roles ur WHERE ur.user_id=u.id)<>1)`)
	if err != nil {
		return err
	}
	rows, err = p.pool.Query(ctx, `SELECT s.token_hash,s.token,s.session_hash,s.user_id,COALESCE(latest.id,0),COALESCE(latest.title,''),COALESCE(latest.link_url,'') FROM customer_push_subscriptions s LEFT JOIN notification_preferences p ON p.user_id=s.user_id LEFT JOIN LATERAL (SELECT n.id,n.title,n.link_url FROM notifications n WHERE n.user_id=s.user_id AND n.kind='order' AND n.id>s.last_notification_id AND n.created_at>NOW()-INTERVAL '1 day' ORDER BY n.id DESC LIMIT 1) latest ON TRUE WHERE s.expires_at>NOW() AND COALESCE(p.order_updates,TRUE) AND latest.id IS NOT NULL ORDER BY s.last_notification_id,s.created_at LIMIT 100`)
	if err != nil {
		return err
	}
	type job struct {
		hash, token, sessionHash, title, linkURL string
		userID, notificationID                   int64
	}
	var jobs []job
	for rows.Next() {
		var j job
		if err = rows.Scan(&j.hash, &j.token, &j.sessionHash, &j.userID, &j.notificationID, &j.title, &j.linkURL); err != nil {
			rows.Close()
			return err
		}
		jobs = append(jobs, j)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, j := range jobs {
		// Redis stores hashed session keys. Check the original session server-side,
		// including Firebase revocation, immediately before sending any message.
		raw, err := p.redis.Get(ctx, "wecratfs:session:"+j.sessionHash).Bytes()
		if errors.Is(err, redisclient.Nil) {
			_, err = p.pool.Exec(ctx, `DELETE FROM customer_push_subscriptions WHERE token_hash=$1`, j.hash)
			if err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		if j.notificationID == 0 {
			continue
		}
		var s ports.SessionRecord
		if json.Unmarshal(raw, &s) != nil || s.UserID != j.userID {
			continue
		}
		if _, err = p.sessions.Get(ctx, s.ID); err != nil {
			continue
		}
		if updater, ok := p.provider.(interface {
			SendPushUpdate(context.Context, string, string, string) error
		}); ok {
			err = updater.SendPushUpdate(ctx, j.token, j.title, j.linkURL)
		} else {
			err = p.provider.SendPush(ctx, j.token)
		}
		if errors.Is(err, ports.ErrCredentialsNotFound) {
			_, err = p.pool.Exec(ctx, `DELETE FROM customer_push_subscriptions WHERE token_hash=$1`, j.hash)
		} else if err == nil {
			_, err = p.pool.Exec(ctx, `UPDATE customer_push_subscriptions SET last_notification_id=$2 WHERE token_hash=$1`, j.hash, j.notificationID)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
func firebaseWorker(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(405)
		return
	}
	data, err := assets.FS.ReadFile("js/firebase-messaging-sw.js")
	if err != nil {
		w.WriteHeader(404)
		return
	}
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Service-Worker-Allowed", "/")
	publicConfig, _ := json.Marshal(map[string]string{"projectId": os.Getenv("WECRATFS_FIREBASE_PROJECT_ID"), "apiKey": os.Getenv("WECRATFS_FIREBASE_API_KEY"), "appId": os.Getenv("WECRATFS_FIREBASE_APP_ID"), "messagingSenderId": os.Getenv("WECRATFS_FIREBASE_SENDER_ID")})
	_, _ = w.Write([]byte("const WEEVCRAFTS_FIREBASE_CONFIG=" + string(publicConfig) + ";\n"))
	_, _ = w.Write(data)
}

// A timeout bounds retries and prevents a stalled provider from blocking shutdown.
func runFirebaseProcessing(ctx context.Context, p *customerPush) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return p.Process(ctx)
}

type mobilePush struct {
	pool     *pgxpool.Pool
	redis    *redisclient.Client
	sessions *applicationauth.SessionService
	provider ports.FirebaseProvider
}

func mobileBearerToken(r *http.Request) string {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(auth) > 7 && strings.EqualFold(auth[:7], "Bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	return ""
}

func allowedMobileRole(role string) bool {
	switch role {
	case "customer", "seller", "admin", "shipping_support", "super_admin":
		return true
	default:
		return false
	}
}

func (p *mobilePush) authenticate(r *http.Request) (ports.SessionRecord, string, bool, int) {
	if p.sessions == nil {
		return ports.SessionRecord{}, "", false, http.StatusServiceUnavailable
	}
	var token string
	usedBearer := false
	if cookie, err := r.Cookie("wecratfs_session"); err == nil && cookie.Value != "" {
		token = cookie.Value
	} else if bearer := mobileBearerToken(r); bearer != "" {
		token = bearer
		usedBearer = true
	}
	if token == "" {
		return ports.SessionRecord{}, "", false, http.StatusUnauthorized
	}
	s, err := p.sessions.Get(r.Context(), token)
	if err != nil {
		return ports.SessionRecord{}, "", false, http.StatusUnauthorized
	}
	if len(s.RoleSlugs) != 1 || !allowedMobileRole(s.RoleSlugs[0]) {
		return ports.SessionRecord{}, "", false, http.StatusForbidden
	}
	if !usedBearer && r.Method != http.MethodGet && (s.CSRFToken == "" || subtle.ConstantTimeCompare([]byte(s.CSRFToken), []byte(r.Header.Get("X-CSRF-Token"))) != 1) {
		return ports.SessionRecord{}, "", false, http.StatusForbidden
	}
	return s, s.RoleSlugs[0], true, http.StatusOK
}

func (p *mobilePush) Handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	s, roleSlug, ok, status := p.authenticate(r)
	if !ok {
		if status == http.StatusUnauthorized {
			writeLocalJSON(w, status, map[string]string{"error": "Sign in to manage mobile notifications."})
		} else if status == http.StatusForbidden {
			writeLocalJSON(w, status, map[string]string{"error": "Active account role authentication required."})
		} else {
			writeLocalJSON(w, status, map[string]string{"error": "Notification service unavailable."})
		}
		return
	}
	if p.pool == nil {
		writeLocalJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Notification storage unavailable."})
		return
	}
	hash := pushHash(s.ID)
	if r.URL.Path == "/api/v1/mobile/push/test" {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var token string
		if err := p.pool.QueryRow(r.Context(), `SELECT token FROM mobile_push_subscriptions WHERE user_id=$1 AND session_hash=$2 AND expires_at>NOW() ORDER BY updated_at DESC LIMIT 1`, s.UserID, hash).Scan(&token); err != nil {
			writeLocalJSON(w, http.StatusNotFound, map[string]string{"error": "Register mobile push notifications first."})
			return
		}
		var err error
		if sender, hasMobile := p.provider.(interface {
			SendMobilePush(context.Context, string, string, string, string, string) error
		}); hasMobile {
			err = sender.SendMobilePush(r.Context(), token, "WeevCrafts test notification", "Push notifications are active for your account.", "/notifications", "test")
		} else if p.provider != nil {
			err = p.provider.SendPush(r.Context(), token)
		} else {
			err = errors.New("push provider unavailable")
		}
		if errors.Is(err, ports.ErrCredentialsNotFound) {
			_, _ = p.pool.Exec(r.Context(), `DELETE FROM mobile_push_subscriptions WHERE user_id=$1 AND session_hash=$2 AND token=$3`, s.UserID, hash, token)
			writeLocalJSON(w, http.StatusNotFound, map[string]string{"error": "Device token expired; please re-enable notifications."})
			return
		}
		if err != nil {
			writeLocalJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Notification delivery is unavailable."})
			return
		}
		writeLocalJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "sent"}})
		return
	}
	switch r.Method {
	case http.MethodGet:
		var enabled bool
		var count int
		if err := p.pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM mobile_push_subscriptions WHERE user_id=$1 AND session_hash=$2 AND expires_at>NOW()), COUNT(*) FROM mobile_push_subscriptions WHERE user_id=$1 AND expires_at>NOW()`, s.UserID, hash).Scan(&enabled, &count); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		writeLocalJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"enabled": enabled, "device_count": count, "role": roleSlug}})
	case http.MethodPost, http.MethodPatch:
		var in struct {
			Token    string `json:"token"`
			Platform string `json:"platform"`
			DeviceID string `json:"device_id"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if json.NewDecoder(r.Body).Decode(&in) != nil || len(in.Token) < 20 || len(in.Token) > 2048 {
			writeLocalJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "Invalid device push token."})
			return
		}
		in.Platform = strings.ToLower(strings.TrimSpace(in.Platform))
		if in.Platform != "android" && in.Platform != "ios" {
			writeLocalJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "Platform must be android or ios."})
			return
		}
		in.DeviceID = strings.TrimSpace(in.DeviceID)
		if len(in.DeviceID) > 128 {
			in.DeviceID = in.DeviceID[:128]
		}
		for _, c := range in.Token {
			if c <= 32 || c > 126 {
				w.WriteHeader(http.StatusUnprocessableEntity)
				return
			}
		}
		var active bool
		if err := p.pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM users u JOIN user_roles ur ON ur.user_id=u.id WHERE u.id=$1 AND u.status='active' AND ur.role_slug=$2 AND (SELECT count(*) FROM user_roles ur2 WHERE ur2.user_id=u.id)=1)`, s.UserID, roleSlug).Scan(&active); err != nil || !active {
			writeLocalJSON(w, http.StatusForbidden, map[string]string{"error": "Account is not eligible for mobile notifications."})
			return
		}
		// Token refresh never grants permission. Replace an existing registration
		// for this authenticated session only, keeping its delivery cursor.
		if r.Method == http.MethodPatch {
			tag, err := p.pool.Exec(r.Context(), `WITH prior AS (
 SELECT token_hash FROM mobile_push_subscriptions WHERE user_id=$1 AND session_hash=$2 AND platform=$3 AND role_slug=$4 AND expires_at>now()
 ORDER BY updated_at DESC,token_hash LIMIT 1 FOR UPDATE
 )
 UPDATE mobile_push_subscriptions SET token_hash=$5,token=$6,updated_at=now()
 WHERE token_hash=(SELECT token_hash FROM prior) AND user_id=$1 AND session_hash=$2`,
				s.UserID, hash, in.Platform, roleSlug, pushHash(in.Token), in.Token)
			if err != nil {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			writeLocalJSON(w, http.StatusOK, map[string]any{"data": map[string]bool{"enabled": tag.RowsAffected() == 1}})
			return
		}
		_, err := p.pool.Exec(r.Context(), `INSERT INTO mobile_push_subscriptions(token_hash,token,platform,device_id,user_id,role_slug,session_hash,expires_at,last_notification_id,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,COALESCE((SELECT max(id) FROM notifications WHERE user_id=$5),0),NOW()) ON CONFLICT(token_hash) DO UPDATE SET platform=EXCLUDED.platform,device_id=EXCLUDED.device_id,user_id=EXCLUDED.user_id,role_slug=EXCLUDED.role_slug,session_hash=EXCLUDED.session_hash,expires_at=EXCLUDED.expires_at,last_notification_id=CASE WHEN mobile_push_subscriptions.user_id=EXCLUDED.user_id THEN mobile_push_subscriptions.last_notification_id ELSE EXCLUDED.last_notification_id END,updated_at=NOW()`, pushHash(in.Token), in.Token, in.Platform, in.DeviceID, s.UserID, roleSlug, hash, s.ExpiresAt)
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		writeLocalJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "enabled", "platform": in.Platform, "role": roleSlug}})
	case http.MethodDelete:
		if _, err := p.pool.Exec(r.Context(), `DELETE FROM mobile_push_subscriptions WHERE user_id=$1 AND session_hash=$2`, s.UserID, hash); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		writeLocalJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "disabled"}})
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (p *mobilePush) Process(ctx context.Context) error {
	if p.pool == nil || p.redis == nil || p.sessions == nil || p.provider == nil {
		return nil
	}
	_, err := p.pool.Exec(ctx, `DELETE FROM mobile_push_subscriptions s USING users u WHERE s.user_id=u.id AND (s.expires_at<=NOW() OR u.status<>'active' OR u.sessions_revoked_at>=s.created_at OR NOT EXISTS(SELECT 1 FROM user_roles ur WHERE ur.user_id=u.id AND ur.role_slug=s.role_slug) OR (SELECT count(*) FROM user_roles ur WHERE ur.user_id=u.id)<>1)`)
	if err != nil {
		return err
	}
	rows, err := p.pool.Query(ctx, `SELECT s.token_hash,s.token,s.session_hash,s.user_id,COALESCE(latest.id,0),COALESCE(latest.title,''),COALESCE(latest.body,''),COALESCE(latest.link_url,'/notifications'),COALESCE(latest.kind,'order') FROM mobile_push_subscriptions s LEFT JOIN notification_preferences p ON p.user_id=s.user_id LEFT JOIN LATERAL (SELECT n.id,n.title,n.body,n.link_url,n.kind FROM notifications n WHERE n.user_id=s.user_id AND n.id>s.last_notification_id AND n.created_at>NOW()-INTERVAL '1 day' AND (s.role_slug<>'customer' OR n.kind<>'order' OR COALESCE(p.order_updates,TRUE)) ORDER BY n.id DESC LIMIT 1) latest ON TRUE WHERE s.expires_at>NOW() AND latest.id IS NOT NULL ORDER BY s.last_notification_id,s.created_at LIMIT 100`)
	if err != nil {
		return err
	}
	type job struct {
		hash, token, sessionHash, title, body, linkURL, kind string
		userID, notificationID                               int64
	}
	var jobs []job
	for rows.Next() {
		var j job
		if err = rows.Scan(&j.hash, &j.token, &j.sessionHash, &j.userID, &j.notificationID, &j.title, &j.body, &j.linkURL, &j.kind); err != nil {
			rows.Close()
			return err
		}
		jobs = append(jobs, j)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, j := range jobs {
		raw, err := p.redis.Get(ctx, "wecratfs:session:"+j.sessionHash).Bytes()
		if errors.Is(err, redisclient.Nil) {
			if _, err = p.pool.Exec(ctx, `DELETE FROM mobile_push_subscriptions WHERE token_hash=$1`, j.hash); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		if j.notificationID == 0 {
			continue
		}
		var s ports.SessionRecord
		if json.Unmarshal(raw, &s) != nil || s.UserID != j.userID {
			continue
		}
		if _, err = p.sessions.Get(ctx, s.ID); err != nil {
			continue
		}
		if sender, ok := p.provider.(interface {
			SendMobilePush(context.Context, string, string, string, string, string) error
		}); ok {
			err = sender.SendMobilePush(ctx, j.token, j.title, j.body, j.linkURL, j.kind)
		} else {
			err = p.provider.SendPush(ctx, j.token)
		}
		if errors.Is(err, ports.ErrCredentialsNotFound) {
			_, err = p.pool.Exec(ctx, `DELETE FROM mobile_push_subscriptions WHERE token_hash=$1`, j.hash)
		} else if err == nil {
			_, err = p.pool.Exec(ctx, `UPDATE mobile_push_subscriptions SET last_notification_id=$2, updated_at=NOW() WHERE token_hash=$1`, j.hash, j.notificationID)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func runMobileFirebaseProcessing(ctx context.Context, m *mobilePush) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return m.Process(ctx)
}
