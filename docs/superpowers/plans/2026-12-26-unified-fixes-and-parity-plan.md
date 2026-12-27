# WeevCrafts Unified Fixes & Mobile Parity Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Resolve Google Sign-In password recovery/setup, cross-platform profile photo uploads with optional profile phone numbers, auto-published verified reviews, and Web↔Mobile shipping/delivery parity, verified completely locally on `main` without pushing to GitHub.

**Architecture:** Additive PostgreSQL migration (`0116_password_setup_tokens.sql`) + shared Go application/repository services (`internal/application/auth`, `internal/adapters/postgres`, `internal/adapters/storage`) consumed uniformly by Web handlers/templ (`internal/web/handlers`, `internal/transport/web`, `web/`) and Mobile JSON API (`internal/transport/mobileapi`) + Expo UI (`weevcrafts_mobile/`). All visual changes preserve WeevCrafts branding (`#123f32` forest, `#9d4031`/`#9e4030` clay, `#fffdf8` paper, Playfair Display + DM Sans) and responsive desktop/mobile layouts.

**Tech Stack:** Go 1.26+, templ, Tailwind CSS, vanilla JS/Alpine/HTMX, PostgreSQL 17, Redis 7, S3 (Garage locally), Mailpit (local SMTP capture), Expo React Native (`weevcrafts_mobile`), Playwright.

**Spec:** [2026-12-26-auth-avatar-reviews-shipping-design.md](file:///Users/techmigos/Documents/current%20working%20directory/Website/docs/superpowers/specs/2026-12-26-auth-avatar-reviews-shipping-design.md)

## Global Constraints

- Work strictly on local `main`. **Never push to GitHub, deploy remotely, or trigger OTA/store submissions.**
- Keep local tests and fixtures isolated from production (`scripts/phase0.sh` / `compose.qa.yaml` + Mailpit + Garage). Never print or commit secrets.
- Minimum password length is `12` characters (max `1024`). Anti-enumeration: `/forgot-password`, `/api/v1/auth/password-reset/request`, and `/api/v1/mobile/auth/password-reset/request` always return HTTP `202` for unknown emails or delivery errors.
- Profile phone number is optional (`""` allowed; if non-empty, 7–15 digits format validated). Delivery address phone remains mandatory (7–15 digits).
- Product reviews require delivered purchase eligibility (`seller_fulfillments.status = 'delivered'` or `orders.status = 'delivered'`), auto-publish immediately (`status = 'published'`), and transactionally recalculate `products.rating` (`NUMERIC(2,1)`) and `products.review_count`.
- After `.templ` edits run `~/go/bin/templ generate -path . -w 2`; after CSS/JS edits run `npm run css:build` and `npm run assets:js`; update `docs/api/openapi.yaml` and `weevcrafts_mobile/src/api/schema.ts` when API schemas change.

## Review Focus

1. **Race condition on concurrent initial password setup:** Two parallel `SetInitialPassword` or `ResetPassword` calls for a Google-only user must not fail with unique-key errors or create inconsistent state (`FOR UPDATE` user lock + `ON CONFLICT` / `ErrPasswordAlreadySet` guard).
2. **Existing Google Sign-In continuity after setting password:** Setting a native `credentials` row on a Google-bound customer must NOT break subsequent Google Sign-In (`ResolveFirebase`) or erase `credentials` on later Google logins.
3. **Oversized (>5 MiB) or HEIC profile photo upload by Seller/Admin/Customer:** Server-side `ParseMultipartForm` failure (`r.Form` unpopulated) must redirect/render the right Seller/Admin error instead of Customer HTML; client-side compression/normalization prevents rejections.
4. **Auto-published review rating consistency on submit & reject:** Submitting a review and Admin rejecting a published review must both leave `products.rating` and `products.review_count` exact (including when the last published review is rejected -> `0`, `0`).
5. **Mobile shipping payload contracts:** Seller `'new'` stage, NDR future non-Sunday `PreferredDate`, `submit_claim` exact `Kind` + `PackageID`, `ReturnsScreen.Rows`, `pause_shipping`, and `return_class` (`textile_craft`/`fragile_art`) must match backend validation with tests.

---

## Phase 1: Auth, Password Recovery & Initial Password Setup

### Task 1.1: Migration & Repository Support for `password_setup` Tokens & `SetPassword`
**Files:**
- Create: `internal/adapters/postgres/migrations/0116_password_setup_tokens.sql`
- Modify: `internal/adapters/postgres/auth_action_repository.go`
- Modify: `internal/adapters/postgres/change_password.go`
- Modify: `internal/ports/identity.go`
- Test: `internal/adapters/postgres/auth_action_integration_test.go`, `internal/adapters/postgres/customer_password_integration_test.go`

**Interfaces:**
- Produces:
  - Migration `0116_password_setup_tokens.sql`: expands `auth_action_tokens_purpose_check` to `('email_verification', 'password_reset', 'password_setup')`.
  - `(r *AuthActionRepository) IssuePasswordSetup(ctx context.Context, userID int64, tokenHash string, expiresAt time.Time) (ports.EmailRecipient, error)`
  - `(r *UserRepository) HasPassword(ctx context.Context, userID int64) (bool, error)`
  - `(r *UserRepository) SetPassword(ctx context.Context, userID int64, nextHash string) error`

- [ ] **Step 1: Write failing PostgreSQL tests** for `IssuePasswordSetup`, `ResetPassword` consuming `'password_setup'` to insert `credentials`, and `SetPassword` (plus rejecting second `SetPassword` call when `credentials` already exists).
- [ ] **Step 2: Run targeted tests** (`go test ./internal/adapters/postgres -run 'Test.*Password'`) to verify failure.
- [ ] **Step 3: Implement migration `0116_password_setup_tokens.sql`, `IssuePasswordSetup`, updated `PasswordResetTokenActive` & `ResetPassword` (handling `'password_reset'` update vs `'password_setup'` upsert), `HasPassword`, and `SetPassword`.**
- [ ] **Step 4: Re-run PostgreSQL password tests** (once Docker/Postgres is up in verification or with test DB) and verify `go test ./internal/adapters/postgres/...` compiles cleanly.

### Task 1.2: Application Service (`SetInitialPassword`, `ChangePasswordOrSet`, Google-Only `RequestPasswordReset`, Email CTA)
**Files:**
- Modify: `internal/application/auth/change_password.go`
- Modify: `internal/application/auth/recovery.go`
- Modify: `internal/adapters/email/resend.go`
- Test: `internal/application/auth/recovery_test.go`, `internal/application/auth/firebase_recovery_test.go`, `internal/application/auth/change_password_test.go`

**Interfaces:**
- Consumes: `IssuePasswordSetup`, `SetPassword`, `HasPassword`
- Produces:
  - `ErrPasswordAlreadySet`
  - `(s *Service) SetInitialPassword(ctx context.Context, userID int64, next, confirmation string) error`
  - `(s *Service) HasPassword(ctx context.Context, userID int64) (bool, error)`
  - `RecoveryService.RequestPasswordReset`: on `sendFirebaseReset` when `PasswordResetLink` returns `ports.ErrCredentialsNotFound`, issues a `password_setup` token and sends `"Set your WeevCrafts password"` email explaining Google Sign-In + one-time setup link; adds `PasswordSetupSubject = "Set your WeevCrafts password"`.

- [ ] **Step 1: Write unit tests** in `recovery_test.go`, `firebase_recovery_test.go`, and `change_password_test.go` covering: (a) Google-only user `RequestPasswordReset` sends setup email with `/reset-password?token=...`, (b) unknown email sends nothing and returns `nil`, (c) `SetInitialPassword` succeeds when no `credentials` exist and returns `ErrPasswordAlreadySet` if present, (d) Resend template renders `"Set password"` CTA label.
- [ ] **Step 2: Run `go test ./internal/application/auth/... ./internal/adapters/email/...`** to confirm failing tests before edit.
- [ ] **Step 3: Implement `SetInitialPassword`, `HasPassword`, Google-only `password_setup` branch in `RecoveryService`, and Resend `"Set password"` button label.**
- [ ] **Step 4: Run `go test ./internal/application/auth/... ./internal/adapters/email/...`** and verify all PASS.

### Task 1.3: Web & Mobile API Password Endpoints, Firebase `oobCode` Mobile Confirm & `has_password` Exposure
**Files:**
- Modify: `internal/transport/web/change_password.go`
- Modify: `internal/web/handlers/live_portal.go` (add `/seller-admin/password`, `/admin/password`, `/super-admin/password` reusing `SetInitialPassword`/`ChangePassword`)
- Modify: `internal/web/viewmodels/customer.go`, `internal/web/viewmodels/admin.go` (add `HasPassword bool` to `CustomerPage`, `AdminPage`, `SellerAdminPage`)
- Modify: `internal/web/handlers/live_storefront.go` (populate `HasPassword` for customer)
- Modify: `internal/transport/mobileapi/auth.go` (expose `has_password` in `sessionPayload`, support `SetInitialPassword` in `authChangePassword` when `current_password == ""` and user has no password, support Firebase `oobCode` in `authPasswordResetConfirm` via `Firebase` adapter)
- Modify: `internal/transport/mobileapi/customer.go` (expose `has_password` in `customerProfile`)
- Modify: `internal/adapters/firebase/password_signin.go` (add `ConfirmPasswordReset(ctx, oobCode, newPassword)` via Firebase `accounts:resetPassword` when `webAPIKey != ""`)
- Test: `internal/transport/web/handler_test.go`, `internal/transport/mobileapi/handler_test.go`

- [ ] **Step 1: Write handler tests** for: (a) passwordless customer `POST /account/password` setting initial password without `current_password`, (b) passworded customer rejected without valid `current_password`, (c) mobile `POST /api/v1/mobile/auth/password` setting initial password when `has_password=false`, (d) Seller/Admin password update routes.
- [ ] **Step 2: Run `go test ./internal/transport/web/... ./internal/transport/mobileapi/...`** to observe failures.
- [ ] **Step 3: Implement backend transport updates and Firebase `ConfirmPasswordReset`.**
- [ ] **Step 4: Run `go test ./internal/transport/web/... ./internal/transport/mobileapi/...`** and verify PASS.

### Task 1.4: Web & Mobile Password UI + Deep Links
**Files:**
- Modify: `web/pages/customer_workflow.templ` (`CustomerPasswordForm` conditional `current_password` when `p.HasPassword`)
- Modify: `web/selleradmin/profile.templ` (add Set/Change Password form)
- Modify: `web/admin/profile.templ` (add Set/Change Password form)
- Modify: `weevcrafts_mobile/src/api/workspace.ts` (`AccountSession.hasPassword`)
- Modify: `weevcrafts_mobile/src/api/customer.ts` (`CustomerProfile.has_password`)
- Modify: `weevcrafts_mobile/src/app/_layout.tsx` (handle `/reset-password` & `/account/reviews` deep links)
- Modify: `weevcrafts_mobile/src/app/(shop)/account.tsx` (pass deep-linked `resetToken` / `resetMode` to `SignInView` -> `PasswordResetView`)
- Modify: `weevcrafts_mobile/src/features/workspace/auth.tsx` (`PasswordResetView` URL/token/oobCode extraction + honest messaging; `ProfileAndSecurityScreen` hides `Current password` when `!hasPassword` and allows Admin/Ops password changes too)

- [ ] **Step 1: Update templ templates & run `~/go/bin/templ generate -path . -w 2`.**
- [ ] **Step 2: Update Mobile `auth.tsx`, `_layout.tsx`, `account.tsx`, `workspace.ts`, `customer.ts`.**
- [ ] **Step 3: Run `go test ./web/... ./internal/web/...` and `cd weevcrafts_mobile && npm run check && npm test`.**

---

## Phase 2: Profile Photo Upload, Display & Optional Phone

### Task 2.1: Backend Optional Phone + Web `profileError` & Portal `HasAvatar` Fixes
**Files:**
- Modify: `internal/web/handlers/customer_profile.go` (`validProfile` allows empty `phone`; `profileError` maps Seller/Admin paths cleanly even when `ParseMultipartForm` fails; `saveCustomerProfile` checks customer role for `/account/profile`)
- Modify: `internal/web/handlers/live_storefront.go` (`ProfileIncomplete` checks name only)
- Modify: `internal/web/handlers/live_portal.go` (`adminPage` and `sellerPage` populate `HasAvatar` across all portal pages; support `/admin/password`, `/super-admin/password`, `/seller-admin/password`)
- Modify: `internal/transport/mobileapi/customer.go` (`customerAvatar` uses `Cache-Control: private, no-store`, validates `ByteSize`/`ContentType`, checks `avatar_cleanup` insert error)
- Modify: `internal/transport/mobileapi/ops.go` (add `/ops/profile` and `/ops/profile/avatar` for `shipping_support`, `admin`, `super_admin`)
- Test: `internal/web/handlers/customer_profile_test.go`, `internal/web/handlers/customer_profile_integration_test.go`, `internal/transport/mobileapi/handler_test.go`

- [ ] **Step 1: Write tests** verifying: (a) photo upload with empty `phone` succeeds for customer, seller, and admin, (b) invalid non-empty `phone` still returns 422, (c) oversized upload on `/seller-admin/profile` redirects to `/seller-admin/settings?tab=security&error=...` (not Customer HTML), (d) `/api/v1/mobile/ops/profile` & `/ops/profile/avatar` work for `admin`/`shipping_support`/`super_admin`.
- [ ] **Step 2: Run tests to verify failure.**
- [ ] **Step 3: Implement backend fixes.**
- [ ] **Step 4: Run `go test ./internal/web/... ./internal/transport/mobileapi/...` and verify PASS.**

### Task 2.2: Web & Mobile Avatar Client Normalization, Preview & Display
**Files:**
- Modify: `web/pages/customer_profile.templ`, `web/selleradmin/profile.templ`, `web/admin/profile.templ` (phone optional attribute + copy; add `data-photo-input` + `data-photo-preview` to Seller & Admin)
- Modify: `web/assets/js/storefront.js` & `web/assets/js/ui-standards.js` (clear `photo` when `remove_photo` checked; client-side `<canvas>` compress/resize images >3 MiB or oversized dimensions across all `[data-photo-input]` forms)
- Modify: `weevcrafts_mobile/package.json` (add `expo-image-manipulator` matching Expo SDK ~58 or install via `npx expo install expo-image-manipulator`)
- Modify: `weevcrafts_mobile/src/features/workspace/auth.tsx` (resize/convert picked photo to JPEG via `expo-image-manipulator`, Web `Blob` support, `uploadingAvatar` busy state, invalidate profile query + increment `avatarVersion`, render authenticated avatar `<Image>`, enable profile & photo editor for `shipping_support`/`admin`/`super_admin`)
- Modify: `weevcrafts_mobile/src/features/workspace/session.tsx` (track `avatarVersion` / `bumpAvatarVersion` for immediate UI refresh)
- Modify: `weevcrafts_mobile/src/app/(shop)/account.tsx`, `weevcrafts_mobile/src/features/workspace/studio.tsx`, `weevcrafts_mobile/src/features/workspace/operations-shell.tsx` (render authenticated avatar `<Image>` when `hasAvatar` is true)

- [ ] **Step 1: Regenerate templ & build minified JS/CSS (`~/go/bin/templ generate -path . -w 2 && npm run css:build && npm run assets:js`).**
- [ ] **Step 2: Install `expo-image-manipulator` (check compatibility with Expo ~58 in `weevcrafts_mobile`) and implement mobile avatar normalization + display.**
- [ ] **Step 3: Run `cd weevcrafts_mobile && npm run check && npm test` and `go test ./web/... ./internal/web/...`.**

---

## Phase 3: Auto-Published Customer Ratings & Reviews

### Task 3.1: Backend Storage Key, Auto-Publish, Delivered Eligibility & Moderation Fixes
**Files:**
- Modify: `internal/adapters/storage/s3.go` (add `reviewObjectKeyPattern` to `validStoredObjectKey`)
- Modify: `internal/web/handlers/live_storefront.go` (`submitProductReview`: auto-publish `'published'`, support multipart `photos` upload to S3, transactionally recalculate `products.rating` & `products.review_count`; `loadCustomerReviews` & `publicProductDetail` expose `CanReview` / `PendingOrderID`)
- Modify: `internal/web/handlers/live_portal.go` (`adminReviewStatus` allows moderating `'published'` -> `'rejected'` and recalculates `products.rating` & `review_count` for both publish and reject; wire live seller reviews data for `/seller-admin/reviews`)
- Modify: `internal/web/handlers/portal_routes.go` (allow `"reviews"` in `sellerPortalAllowed`)
- Modify: `internal/transport/mobileapi/customer.go` (`customerReviews`: require delivered order/fulfillment, auto-publish `'published'`, transactionally update `products.rating` & `review_count`)
- Modify: `internal/transport/mobileapi/ops.go` (`opsReviewModerate`: accept `'published'` / `'rejected'` only, use `ROUND(AVG(rating)::numeric, 1)`)
- Test: `internal/adapters/storage/s3_test.go`, `internal/transport/mobileapi/handler_test.go`, `internal/web/handlers/live_storefront_test.go`

- [ ] **Step 1: Write unit & handler tests** for `reviews/` S3 key validation, auto-publish review & rating recalculation, delivered-only eligibility on Mobile & Web, and `opsReviewModerate` rejecting `'hidden'`/`'approved'` while accepting `'published'`/`'rejected'`.
- [ ] **Step 2: Run tests to verify failure.**
- [ ] **Step 3: Implement backend fixes.**
- [ ] **Step 4: Run `go test ./internal/adapters/storage/... ./internal/transport/mobileapi/... ./internal/web/...` and verify PASS.**

### Task 3.2: Web & Mobile Review Forms, Photo Upload, CTAs & Seller Reviews Tab
**Files:**
- Modify: `web/pages/utility.templ` (`/account/reviews`: add `enctype="multipart/form-data"` and `<input type="file" name="photos" accept="image/jpeg,image/png,image/webp" multiple>`)
- Modify: `web/pages/pages.templ` (add `"Write a review"` link on delivered orders in `/orders` & `/orders/{number}`, and on PDP `Reviews` tab when customer has an unreviewed delivered purchase)
- Modify: `web/selleradmin/seller_admin.templ` & `internal/web/viewmodels/admin.go` (render live seller `product_reviews` on `/seller-admin/reviews` instead of static placeholder copy)
- Modify: `weevcrafts_mobile/src/features/workspace/customer.tsx` (`CustomerOrderDetail`: add `"Write a review"` button when `detail.status === 'delivered'`)
- Modify: `weevcrafts_mobile/src/app/products/[slug].tsx` (add `"Write a review"` button when signed-in customer has eligible unreviewed delivered order for this product, or quick-jump to `ReviewsScreen`)
- Modify: `weevcrafts_mobile/src/features/workspace/operations-admin.tsx` (`ReviewsModerationScreen`: replace `'approved'` with `'published'`, remove invalid `'hidden'` state)

- [ ] **Step 1: Update templ & mobile files, run `~/go/bin/templ generate -path . -w 2 && npm run css:build`.**
- [ ] **Step 2: Run `go test ./web/... ./internal/web/...` and `cd weevcrafts_mobile && npm run check && npm test`.**

---

## Phase 4: Delivery & Shipping Bug Fixes & Web↔Mobile Parity

### Task 4.1: Stage 4A — Fix Critical Mobile Shipping & Fulfillment Bugs
**Files:**
- Modify: `internal/transport/mobileapi/public.go` (implement real PDP delivery check using `h.deps.DeliveryChecker.ProductDelivery` on `?pin=` or `/public/products/{slug}/delivery`, and return `preparation_days`, dimensions/weight, `returnable`, `return_window_days`)
- Modify: `weevcrafts_mobile/src/api/catalog.ts`, `weevcrafts_mobile/src/api/customer.ts`, `weevcrafts_mobile/src/api/seller.ts` (align types: `DeliveryOption`, `ready_to_ship_by`, `delivery_state`, `preparation_days`, `returnable`, `Scans`, `LabelURL`, `ManifestURL`, `PickupCleared`, `CancellationNeedsReview`)
- Modify: `weevcrafts_mobile/src/features/workspace/seller.tsx` (fix `canAccept`/`canReject` to include `'new'`, support `accept_with_pickup`, fix `quick_pack` & `confirm_packing_plan` payloads with `Parcel`/`WeightGrams`/`QCEvidence`)
- Modify: `weevcrafts_mobile/src/features/workspace/customer.tsx` (add `PreferredDate` picker to `customer_ndr_reattempt`, fix `submit_claim` kinds to `'damage'|'defect'|'wrong_item'|'change_of_mind'` + `PackageID` selection)
- Modify: `weevcrafts_mobile/src/features/workspace/customer-extras.tsx` (`ReturnsScreen` reads `.Rows` instead of `.Items`)
- Modify: `weevcrafts_mobile/src/features/workspace/operations.tsx` (add `PreferredDate` picker to ops `ndr_reattempt`)
- Modify: `weevcrafts_mobile/src/features/workspace/operations-super.tsx` (fix `pause_shipping` instead of `pause_checkout`; fix `return_class` to `'textile_craft' | 'fragile_art'`)
- Test: `internal/transport/mobileapi/handler_test.go`, `weevcrafts_mobile/tests/`

- [ ] **Step 1: Write failing tests** for `publicProductDetail` / `/public/products/{slug}/delivery`, mobile `seller` `'new'` stage, `customer-extras` `Rows` mapping, and `pause_shipping`/`return_class`.
- [ ] **Step 2: Implement Stage 4A backend & mobile fixes.**
- [ ] **Step 3: Run `go test ./internal/transport/mobileapi/...` and `cd weevcrafts_mobile && npm run check && npm test`.**

### Task 4.2: Stage 4B — Customer & Checkout Mobile Parity
**Files:**
- Modify: `weevcrafts_mobile/src/app/products/[slug].tsx` (add live 6-digit PIN delivery check card showing prep days, transit ETA, shipping fee, dimensions, and return summary)
- Modify: `weevcrafts_mobile/src/features/workspace/customer.tsx` (Bag & Checkout: gate `Faster delivery` on `delivery_options.length >= 2 && !expedited.length`, group items by maker, add `This Saturday` / date selector for `delivery_by`, render `WeevCrafts shipping support`, `ready_to_ship_by`, `manual_fallback` notice, and recovery links; Order Detail: add paid item cancellation before pickup, `confirm_opening_ok` unboxing video upload, full package scan history, ETA, delivered timestamp, and reverse-pickup return tracking)

- [ ] **Step 1: Implement PDP PIN check, Bag/Checkout parity, and Order Detail parity in `weevcrafts_mobile`.**
- [ ] **Step 2: Add unit tests in `weevcrafts_mobile/tests/` for quote option gating and delivery helpers.**
- [ ] **Step 3: Run `cd weevcrafts_mobile && npm run check && npm test`.**

### Task 4.3: Stage 4C — Seller & Ops Shipping Parity
**Files:**
- Modify: `internal/transport/mobileapi/seller.go` (add Parcel Profiles CRUD + `archive_carton`, packing plan edits/reset/mismatch, label/manifest PDF download/proxy, `refresh_package`, `reschedule_pickup`, full setup submission/status)
- Modify: `internal/transport/mobileapi/ops.go` (add `PickupChecker` verified pickup choices endpoint, `inspect_rto` pass/fail + restock, `refresh_package`/`reschedule_pickup`, label/manifest PDF, all queue filters, Pilot/Live-Catalog actions)
- Modify: `weevcrafts_mobile/src/features/workspace/packing-editor.tsx` & `seller.tsx` (Parcel Profiles selector/editor, `archive_carton`, multi-package split packing, `LabelURL`/`ManifestURL` download, `refresh_package`, `reschedule_pickup`, `PickupCleared`, Seller Setup GST/invoice/pickup form)
- Modify: `weevcrafts_mobile/src/features/workspace/operations.tsx`, `operations-admin.tsx`, `operations-super.tsx` (PickupChecker selector, `/ops/setup/save-invoice` UI, Pilot/Live-Catalog rollout controls, tap-to-fix readiness links, CSV file picker for freight import, `inspect_rto` pass/fail + restock toggle, full Ops Order Detail controls and queue filters)
- Modify: `docs/api/openapi.yaml` & `weevcrafts_mobile/src/api/schema.ts` (update OpenAPI spec and regenerate mobile TypeScript schema)

- [ ] **Step 1: Add backend endpoints & tests in `mobileapi/seller.go`, `mobileapi/ops.go`, and `handler_test.go`.**
- [ ] **Step 2: Implement mobile Seller & Ops UI components.**
- [ ] **Step 3: Update `docs/api/openapi.yaml` and run `cd weevcrafts_mobile && npm run api:generate && npm run check && npm test`.**

---

## Phase 5: Comprehensive Local Verification (No GitHub Push)

- [ ] **Step 1:** Run full Go unit & handler tests: `go vet ./... && go test ./...`
- [ ] **Step 2:** Regenerate templ & web assets and verify clean check: `~/go/bin/templ generate -path . -w 2 && make templ-check && npm run css:build && make css-check && npm run test:assets`
- [ ] **Step 3:** Run Mobile checks: `cd weevcrafts_mobile && npm run check && npm test`
- [ ] **Step 4:** Bring up isolated Docker QA stack (`bash scripts/phase0.sh up`), run PostgreSQL integration tests against the QA DB, run `bash scripts/phase0.sh verify`, and run end-to-end Playwright tests + Mailpit password-reset email flow verification + Garage S3 avatar/review photo verification + visual desktop/mobile viewport inspection.
- [ ] **Step 5:** Review `git status` and `git diff` to ensure no secrets, no production mutations, and no GitHub push occurred.
