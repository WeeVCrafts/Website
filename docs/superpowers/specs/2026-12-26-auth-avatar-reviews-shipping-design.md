# WeevCrafts Unified Fixes & Parity Design Specification

**Date:** 2026-12-26  
**Branch:** `main` (local-only until all phases pass local verification; no intermediate push or deploy)  
**Scope:** Four coordinated tracks across Go backend, templ/JS web portals & storefront, PostgreSQL, and Expo mobile (`weevcrafts_mobile`):
1. Password Recovery & Initial Password Setup for Google Sign-In Users
2. Profile Photo Upload, Display & Optional Phone Number (All Roles, Web + Mobile)
3. Customer Ratings & Auto-Published Verified Reviews (Web + Mobile)
4. Delivery & Shipping Bug Fixes & Web↔Mobile Parity

---

## 1. Intent & Why

Customers and staff currently hit dead ends or broken flows across authentication, profile management, reviews, and mobile shipping:
- Users who signed up via **Continue with Google** receive no email when clicking **Forgot password**, and when signed in they are forced to enter a `current_password` they do not have. Mobile's reset screen asks to paste a raw token and does not handle `/reset-password` deep links or Firebase `oobCode`.
- Users across Web and Mobile struggle to upload and see profile photos: Web blocks photo saves when `phone` is empty (common for Google Sign-In customers and staff), fails on >5 MiB or HEIC phone photos, breaks Seller/Admin error redirects on oversized uploads, and hides Seller/Admin avatars outside the profile page; Mobile never renders uploaded avatars anywhere, rejects HEIC/>5 MiB camera photos, and hides profile/avatar controls completely for `admin`, `super_admin`, and `shipping_support`.
- Customer product reviews are split between Web (delivered-only, pending moderation, no photo input) and Mobile (missing delivery gate, broken S3 `reviews/` key validation, broken ops moderation statuses `'approved'`/`'hidden'`, and missing review button on order details).
- Mobile shipping & delivery has multiple critical bugs (stubbed PDP PIN check, hidden Seller Accept/Reject on Workflow v2 `'new'` orders, missing `PreferredDate` on NDR reattempt, invalid `submit_claim` kinds/missing `PackageID`, wrong `ReturnsScreen` `.Items` key, broken `quick_pack`/`confirm_packing_plan`, wrong Super Admin `pause_checkout` and `return_class` strings) plus missing Web parity controls.

---

## 2. Global Constraints & Non-Goals

### Constraints
- **Stack preservation:** Go + templ + Tailwind CSS + vanilla JS/Alpine/HTMX + PostgreSQL + Redis + S3-compatible storage (Garage locally) + Expo React Native (`weevcrafts_mobile`). No new runtime frameworks.
- **Single-branch local workflow:** Work locally on `main`. All testing and verification stay local (isolated Docker stack, Mailpit for local email verification, synthetic fixtures). Never mutate production data or commit secrets.
- **Additive schema & backward compatibility:** Database changes use additive migrations (`0116_*`). Existing installed mobile clients and existing web sessions remain compatible.
- **Security invariants:**
  - Keep anti-enumeration on `POST /forgot-password`, `/api/v1/auth/password-reset/request`, and `/api/v1/mobile/auth/password-reset/request` (unknown emails still return HTTP `202` with identical response).
  - Preserve CSRF checks on all browser POSTs and `Bearer` / CSRF validation on mobile mutations.
  - Sanitize/re-encode all uploaded images server-side (strip EXIF, enforce pixel & byte caps).
  - Preserve prepaid-only checkout and server-authoritative pricing, stock, and role checks.

### Non-Goals / Anti-Goals
- No production deployment, Coolify changes, or mobile store/OTA release as part of this design.
- No disabling of Google Sign-In or deletion of existing `firebase_identities` bindings when a user sets a password.
- No silent fallback to unauthenticated email/password changes or client-trusted prices/review eligibility.

---

## 3. Track-by-Track Approaches & Decisions

### Track 1 · Password Recovery & Initial Password Setup for Google Sign-In Users

#### Approaches Considered
1. **Option A — Hybrid Credentials + Actionable Google-User Email (Selected by Owner):**
   - Allow Google-bound users to hold an optional native PostgreSQL `credentials` row alongside `firebase_identities` (mirroring the existing Seller hybrid model in `firebase_repository.go`).
   - When signed in with `has_password == false`, show **Set a password** (New + Confirm, no `current_password`).
   - When a Google-only user requests **Forgot password**, send a branded email explaining they use Google Sign-In **and** including a one-time `"Set your WeevCrafts password"` link (`auth_action_tokens` purpose `'password_setup'`) to optionally add email+password login.
   - *Trade-off:* Slightly expands `auth_action_tokens` (`purpose IN ('email_verification', 'password_reset', 'password_setup')`) via additive migration `0116`, but avoids dead ends for users who forgot how they signed up and keeps Google + email/password sign-in working together seamlessly.
2. **Option B — Strict Google-Only Forgot Password + Signed-In Set Password Only:**
   - Send only an informational "Use Google Sign-In" email on Forgot Password without a setup link, allowing password creation only when signed in.
   - *Rejected:* Leaves users who cannot access Google on a device without a recovery path even after verifying email ownership.
3. **Option C — Mutate Firebase Auth Provider via Admin SDK (`UpdateUser` password):**
   - *Rejected:* Backend `Service.ChangePassword` and mobile `PasswordResetView` operate on PostgreSQL `credentials` / `auth_action_tokens`, and keeping native `credentials` avoids coupling self-service password resets to Firebase REST password APIs while preserving `Service.Login`.

#### Target Architecture (Track 1)
- **Migration `0116_password_setup_tokens.sql`:** Extend `auth_action_tokens.purpose` CHECK constraint to `('email_verification', 'password_reset', 'password_setup')`.
- **Backend Auth & Recovery:**
  - Expose `has_password` (`EXISTS(SELECT 1 FROM credentials WHERE user_id=$1)`) and `has_google` (`EXISTS(SELECT 1 FROM firebase_identities WHERE user_id=$1)`) on Web account viewmodels and Mobile `/auth/session` + `/customer/profile` + `/ops/profile`.
  - Add `Service.SetInitialPassword(ctx, userID, next, confirmation)` + `UserRepository.SetPassword(ctx, userID, hash)`: inside a transaction (`FOR UPDATE` on `users`), requires active user and `NOT EXISTS(SELECT 1 FROM credentials WHERE user_id=$1)` (returning `ErrPasswordAlreadySet` if raced), inserts `credentials`, revokes existing sessions (`sessions_revoked_at = NOW()`), consumes open `password_setup`/`password_reset` tokens, and writes `auth.password_set` audit log.
  - Update `RecoveryService.RequestPasswordReset`:
    1. If `FirebaseEmailRecipient` finds a Firebase-bound user without `credentials`: check `PasswordResetLink` first (for Firebase-email+password users). If `ErrCredentialsNotFound` (Google-only user, no Firebase password provider), issue a `password_setup` token in `auth_action_tokens` (30-min TTL) via `IssuePasswordSetup` and send a branded email (`Subject: "Set your WeevCrafts password"`, `Body: "Your WeevCrafts account currently signs in with Google. You can keep using Continue with Google, or use the secure link below to set a password for email sign-in as well."`, `ActionURL: <baseURL>/reset-password?token=<rawToken>`).
    2. Update `PasswordResetTokenActive` and `ResetPassword` in `AuthActionRepository` to accept `purpose IN ('password_reset', 'password_setup')`: for `'password_reset'`, require and `UPDATE credentials`; for `'password_setup'`, `INSERT INTO credentials ... ON CONFLICT (user_id) DO UPDATE`.
    3. Update `Resend.send` (`internal/adapters/email/resend.go`) label detection so `"set your weevcrafts password"` renders button label `"Set password"` instead of `"View account update"`.
  - Add `/api/v1/mobile/auth/firebase-password-reset/confirm` (or handle `oobCode` inside `/auth/password-reset/confirm` using Firebase Identity Toolkit REST `accounts:resetPassword` when `WECRATFS_FIREBASE_API_KEY` is configured) so Firebase-owned email+password users can also confirm resets from Mobile.
- **Web UI:**
  - `CustomerPasswordForm` (`web/pages/customer_workflow.templ`): when `!p.HasPassword`, omit `current_password`, title section `"Set a password"`, and submit to `/account/password` (`changePassword` calls `SetInitialPassword` when `current_password` is omitted and user has no `credentials`, or `ChangePassword` when `credentials` exist).
  - Add a Change/Set Password card to Seller (`web/selleradmin/profile.templ`) and Admin/Support (`web/admin/profile.templ`), backed by `/seller-admin/password` and `/admin/password` / `/super-admin/password` (reusing the same `SetInitialPassword` / `ChangePassword` service).
- **Mobile UI (`weevcrafts_mobile`):**
  - `ProfileAndSecurityScreen` (`auth.tsx`): inspect `account.hasPassword` / `profileQuery.data?.has_password`; when `false`, show `"Set a password"` without `Current password`, calling `/auth/password` with `{ new_password, confirm_password }` (backend handles `SetInitialPassword` when no credentials exist).
  - Deep-link routing (`src/app/_layout.tsx`): handle `/reset-password` (both `?token=...` and `?mode=resetPassword&oobCode=...`), navigating to sign-in/reset screen with `initialToken` / `oobCode`. Update `PasswordResetView` to clearly tell users to check their email (and support pasting either a token or full reset link URL, extracting `token` or `oobCode` automatically).

---

### Track 2 · Profile Photo Upload, Display & Optional Phone Number

#### Approaches Considered
1. **Option A — Decouple Phone Requirement + Client-Side Normalization + Unified Ops Endpoints (Selected):**
   - Make `phone` optional on profile updates across Web & Mobile (still validating format if a non-empty phone is entered; delivery addresses continue requiring a valid 7–15 digit phone).
   - Add client-side image normalization (HTML `<canvas>` on Web for >4 MiB / resize, `expo-image-manipulator` on Mobile to convert iOS HEIC/large photos to JPEG <= 1024px) before upload.
   - Add `/api/v1/mobile/ops/profile` + `/avatar` endpoints and render authenticated avatars across all Web portals and Mobile screens.
   - *Trade-off:* Adds `expo-image-manipulator` (pure Expo module already compatible with Expo SDK 52/54+) and small backend endpoint in `ops.go`, with zero schema changes required (`user_avatars` and `users.phone` already exist).
2. **Option B — Server-Side HEIC Decoder (libheif/CGO):**
   - *Rejected:* `Dockerfile` builds with `CGO_ENABLED=0` on Alpine; adding `libheif` CGO dependencies increases container complexity and still fails reverse-proxy body limits on 12–20 MB raw smartphone photos.

#### Target Architecture (Track 2)
- **Phone Validation Change:**
  - `internal/web/handlers/customer_profile.go`: update `validProfile(name, phone)`: `name` must be 2–100 runes; `phone` is valid when `strings.TrimSpace(phone) == ""` OR matches the 7–15 digit phone rules. Remove `required` attribute from `phone` inputs in `web/pages/customer_profile.templ`, `web/selleradmin/profile.templ`, and `web/admin/profile.templ`, updating help copy to `"Optional on your profile. Required on delivery addresses."`
  - Update `page.ProfileIncomplete` in `internal/web/handlers/live_storefront.go` so it only checks valid display name (2–100 runes), not phone.
- **Web Upload & Display Fixes:**
  - Fix `LiveStorefrontHandler.saveCustomerProfile` (`customer_profile.go`):
    - Reject `POST /account/profile` when caller is not a customer (enforce role isolation matching `GET /account/profile`), while allowing portal callers delegated from `LivePortalHandler`.
    - Fix `profileError` when `ParseMultipartForm` fails (`r.Form.Get("return_to")` empty): infer portal return URL from `r.URL.Path` (`/seller-admin/profile` → `/seller-admin/settings?tab=security`, `/super-admin/profile` → `/super-admin/profile`, `/admin/profile` → `/admin/profile`) so Seller/Admin never receive the Customer HTML fallback.
  - Fix `LivePortalHandler` (`live_portal.go`): populate `page.HasAvatar` in shared `adminPage(...)` and `sellerPage(...)` helpers so Admin, Super Admin, and Seller headers/sidebars display their avatar on every page.
  - Fix `web/assets/js/storefront.js` & add shared `[data-photo-input]` preview/compression behavior for Customer, Seller, and Admin profile forms:
    - Checking `remove_photo` clears `[data-photo-input]`.
    - Selecting an image > 3 MiB (or oversized dimensions) resizes/compresses client-side via `<canvas>` to JPEG <= 1024px before upload, avoiding 413 errors.
- **Mobile Upload & Display Fixes:**
  - Backend (`internal/transport/mobileapi/ops.go` & `customer.go`):
    - Add `GET/PATCH /api/v1/mobile/ops/profile` and `GET/POST/DELETE /api/v1/mobile/ops/profile/avatar` for `shipping_support`, `admin`, and `super_admin` (reusing `customerProfile` / `customerAvatar` logic).
    - Change `customerAvatar` `GET` `Cache-Control` from `private, max-age=300` to `private, no-store` and add `ByteSize` / `ContentType` validation matching Web `profilePhoto`.
    - Return error cleanly if `INSERT INTO avatar_cleanup` fails (stop ignoring error).
  - Mobile app (`weevcrafts_mobile`):
    - Install `expo-image-manipulator` and normalize picked images (`manipulateAsync(..., [{ resize: { width: 1024 } }], { compress: 0.85, format: SaveFormat.JPEG })`) in `uploadAvatar` inside `try/catch/finally` with `uploadingAvatar` busy state. Support Web `Blob` (`fetch(uri).then(r => r.blob())`) when `Platform.OS === 'web'`.
    - Invalidate `[ 'workspace', account?.generation, profilePath ]` and increment an `avatarVersion` in session/state after upload/delete so images refresh immediately.
    - Enable `ProfileAndSecurityScreen` profile details + avatar upload/delete for `shipping_support`, `admin`, and `super_admin` via `/ops/profile` & `/ops/profile/avatar`.
    - Render authenticated `<Image source={{ uri: `${catalogOrigin()}/api/v1/mobile${avatarEndpoint}?v=${avatarVersion}`, headers: { Authorization: `Bearer ${account.token}` } }} />` (falling back to initials/icon when `!account.hasAvatar` or on error) in `account.tsx`, `ProfileAndSecurityScreen`, `StudioPage`, and `OperationsShellPage`.

---

### Track 3 · Customer Ratings & Auto-Published Verified Reviews

#### Approaches Considered
1. **Option A — Delivered-Only Eligibility + Immediate Auto-Publish + Admin Takedown (Selected by Owner):**
   - Require a delivered order/fulfillment (`seller_fulfillments.status = 'delivered'` or `orders.status = 'delivered'`) on both Web and Mobile.
   - Insert submitted reviews directly with `status = 'published'`, and transactionally recompute `products.rating` (`ROUND(AVG(rating), 1)`) and `products.review_count` immediately.
   - Keep Admin/Super Admin moderation capability on Web & Mobile to reject/unpublish abusive reviews (recalculating product stats when changed).
   - *Trade-off:* Eliminates moderation bottleneck while preserving verified-purchase integrity and post-hoc moderation.
2. **Option B — Pre-Delivery Reviews (`paid`/`shipped`):**
   - *Rejected:* Allows reviewing items customers haven't received yet and conflicts with Web and WhatsApp delivery prompts.

#### Target Architecture (Track 3)
- **Storage & Submission (`s3.go`, `live_storefront.go`, `mobileapi/customer.go`):**
  - Add `reviewObjectKeyPattern = regexp.MustCompile("^reviews/[1-9][0-9]*/[a-f0-9]{24}\\.jpg$")` to `validStoredObjectKey` in `internal/adapters/storage/s3.go` so mobile review photo uploads succeed.
  - Add `<input type="file" name="photos" accept="image/jpeg,image/png,image/webp" multiple>` to Web `/account/reviews` (`web/pages/utility.templ`), parse multipart files in `submitProductReview`, normalize via `normalizeJPEGImage` (up to 4 photos, 1200px max), store in S3 under `reviews/{userID}/{hex}.jpg`, and insert into `review_photos`.
  - Align Mobile `GET /customer/reviews` (`eligible`) and `POST /customer/reviews` to require delivered purchases (`sf.status = 'delivered'` or `o.status = 'delivered'`) matching Web.
  - Set inserted `product_reviews.status = 'published'` on both Web (`submitProductReview`) and Mobile (`customerReviews`), wrap review insert + `products.rating`/`review_count` update in `postgres.WithinTransaction`, and return `status: "published"`.
- **Moderation Fixes (`live_portal.go`, `mobileapi/ops.go`, `operations-admin.tsx`):**
  - Update `live_portal.go:adminReviewStatus` so Admins can reject/unpublish an already-published review (remove `AND status='pending'`, recalculate `products.rating` & `review_count` on both publish and reject).
  - Fix `mobileapi/ops.go` (`opsReviewModerate`): accept `'published'` and `'rejected'` (remove invalid `'hidden'` which violates the DB `CHECK` constraint), and update `products.rating` using `ROUND(AVG(rating)::numeric, 1)` matching `NUMERIC(2,1)`.
  - Fix `weevcrafts_mobile/src/features/workspace/operations-admin.tsx` (`ReviewsModerationScreen`): replace `'approved'` with `'published'` and remove `'hidden'` filter/button.
- **Discovery, Order Detail & Seller Studio Wiring:**
  - Web `/orders` & `/orders/{number}` (`web/pages/pages.templ`): show `"Write a review"` link to `/account/reviews` on delivered orders.
  - Web & Mobile Product Detail Pages: if signed-in customer has an unreviewed delivered purchase of that product, show a direct `"Write a review"` button/link (`#write-review` / `/account/reviews` or Mobile `reviews` screen).
  - Mobile `CustomerOrderDetail` (`customer.tsx`): add `"Write a review"` button when `detail.status === 'delivered'` (matching `CustomerOrders` label `"View order & review"`).
  - Mobile `_layout.tsx`: handle `/account/reviews` in `routeIncomingURL` (routing to `/workspace/reviews`) so WhatsApp review prompt links open natively in the app.
  - Web Seller Studio `/seller-admin/reviews`: allow `"reviews"` in `portal_routes.go:sellerPortalAllowed` and replace static placeholder HTML in `web/selleradmin/seller_admin.templ` with live `product_reviews` for the seller's products.

---

### Track 4 · Delivery & Shipping Bug Fixes & Web↔Mobile Parity

#### Approaches Considered
1. **Option A — Two-Stage Parity: Critical Bug Fixes First, Then Full UI/Workflow Parity (Selected):**
   - Stage 4A immediately repairs every broken shipping/fulfillment call on Mobile (`public.go` PDP PIN endpoint, Seller `'new'` stage, NDR `PreferredDate`, `submit_claim` kinds/`PackageID`, `ReturnsScreen.Rows`, `quick_pack`/`confirm_packing_plan`, Super Admin `pause_shipping` and `return_class`).
   - Stage 4B/4C closes the remaining Customer, Seller, and Ops UI parity gaps against existing Web/Backend APIs (`mobileapi` + `weevcrafts_mobile`), reusing the authoritative Go quote/fulfillment logic without duplicating business rules in TypeScript.
   - *Trade-off:* Keeps changes modular and independently testable while delivering working end-to-end shipping immediately in Stage 4A.

#### Target Architecture (Track 4)
- **Stage 4A — Critical Bug Fixes:**
  - `mobileapi/public.go`: wire `h.deps.DeliveryChecker.ProductDelivery(...)` when `?pin=` (or new `/public/products/{slug}/delivery?postal_code=...&variant_id=...&quantity=...` mirroring `/api/v1/products/{slug}/delivery`), and include `preparation_days`, parcel dimensions/weight, and `returnable`/`return_window_days` in product/variant responses.
  - `weevcrafts_mobile/src/features/workspace/seller.tsx`: recognize `'new'` alongside `'placed'`/`'pending'` for `canAccept`/`canReject` (supporting `accept_with_pickup`); include `Parcel`/`WeightGrams`/`QCEvidence` inputs in `quick_pack` and `confirm_packing_plan`.
  - `weevcrafts_mobile/src/features/workspace/customer.tsx` & `operations.tsx`: add `PreferredDate` (`YYYY-MM-DD`, future non-Sunday IST quick-chips + input) to `customer_ndr_reattempt` and ops `ndr_reattempt`; display `NDRRequestPending` and `CustomerNDRReattempts`.
  - `weevcrafts_mobile/src/features/workspace/customer.tsx`: fix `submit_claim` `Kind` options to `'damage' | 'defect' | 'wrong_item' | 'change_of_mind'`, select delivered `PackageID` + `ItemID` + `Quantity`, and allow `Resolution` selection (`'refund' | 'replacement'`).
  - `weevcrafts_mobile/src/features/workspace/customer-extras.tsx`: read `claims_and_requests?.Rows` instead of `.Items` in `ReturnsScreen`.
  - `weevcrafts_mobile/src/features/workspace/operations-super.tsx`: send `action: 'pause_shipping'` instead of `'pause_checkout'`; send `return_class: 'textile_craft' | 'fragile_art'` to `/ops/setup/save-tax`.
- **Stage 4B — Customer & Checkout Parity (`weevcrafts_mobile`):**
  - PDP (`app/products/[slug].tsx`): add interactive 6-digit PIN delivery check widget showing dispatch prep days, transit ETA, shipping fee, and return policy summary.
  - Bag & Checkout (`customer.tsx`, `api/customer.ts`): add `delivery_options`, `ready_to_ship_by`, `delivery_state` to TypeScript `Quote`; gate `Faster delivery` on `delivery_options.length >= 2 && !expedited.length`; group items by maker; render distinct `WeevCrafts shipping support` row, `manual_fallback` notice, `This Saturday` / date selector for `delivery_by`, and cart/product recovery links on `PACKING_LIMIT`/`ITEMS_UNAVAILABLE`/`PARCEL_UNAVAILABLE`.
  - Order Detail (`customer.tsx`): add paid item-level cancellation before pickup (`cancel`), `confirm_opening_ok` unboxing video upload (`ImagePicker` video + confirmation), full package scan timeline + ETA + delivered date + reverse-pickup tracking (`ReturnCourier`/`ReturnAWB`).
- **Stage 4C — Seller & Ops Parity (`mobileapi` + `weevcrafts_mobile`):**
  - Seller (`seller.go`, `seller.tsx`, `packing-editor.tsx`): expose Parcel Profiles + `archive_carton`, Packing Plan measurement edits/reset/mismatch report, multi-package split packing, Shiprocket `LabelURL`/`ManifestURL` PDF download/share, `refresh_package`, `reschedule_pickup`, `PickupCleared` status, and full Seller Setup (GST/invoice/pickup).
  - Ops (`ops.go`, `operations.tsx`, `operations-admin.tsx`, `operations-super.tsx`): expose `PickupChecker` verified-pickup selector, `/ops/setup/save-invoice` form, Pilot & Live-Catalog rollout actions, tap-to-fix readiness navigation, CSV file picker (`expo-document-picker`) for freight reconciliation, `inspect_rto` pass/fail + restock toggle, and full Ops Order Detail package controls (`LabelURL`/`ManifestURL`, `refresh_package`, `reschedule_pickup`, freight variance, and all 13 queue filters).

---

## 4. Local Verification Strategy

1. **Local Environment:** Start Docker stack including Mailpit (`docker compose --profile tools up -d` with test SMTP config pointing to `mailpit:1025`), PostgreSQL 17, Redis 7, Garage S3, and app. Confirm `WECRATFS_ENV=development` and isolated test data.
2. **Backend Automated Tests:**
   - Unit + PostgreSQL integration tests for `SetInitialPassword`, `IssuePasswordSetup` / `ResetPassword`, Google-only recovery email generation, optional-phone profile update & `profileError` routing, `reviews/` S3 key validation, auto-published review transaction + rating recalculation, and `mobileapi` shipping/ops endpoints (`go test ./...`).
   - OpenAPI / mobile schema type generation & check.
3. **Web Browser Verification (Playwright / Chromium):**
   - Google-bound test customer sets initial password without `current_password`; requests Forgot Password and receives Mailpit email; completes reset; signs in with both email+password and Google.
   - Customer, Seller, and Admin upload, replace, and remove profile photos with empty phone numbers and large (>4 MiB) images; verify avatars render in headers/sidebars across pages.
   - Delivered order item reviewed on `/account/reviews` with photo; immediately appears as `published` on `/products/{slug}` and updates rating/count; Admin rejection unpublishes and recalculates rating.
4. **Mobile Static, Unit & Expo Checks:**
   - `npm test`, `npm run typecheck`, `npm run lint` in `weevcrafts_mobile/`.
   - Verify mobile flows against the local Docker API (noting physical Android/iOS device runs remain blocked per `AGENTS.md` until phones are available, while local simulator/emulator/web checks can verify UI rendering where available).
