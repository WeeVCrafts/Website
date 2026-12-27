# Phase Verification Record — Account Recovery, Profile Photos, Product Reviews & Mobile Parity

## Identity and scope

- **Change:** Phases 1–4 + Google Sign-In profile photo sync (passwordless setup & forgot-password email links for Google Sign-In and email accounts; EXIF-stripped avatar upload + optional phone + Google CDN avatar sync across all roles; auto-published delivered-order product reviews with photo uploads and seller/ops moderation; mobile shipping/delivery parity including PDP PIN check, checkout Saturday delivery window & claims/returns, seller pickup & quick-pack workflow, and ops NDR/RTO controls).
- **Previous origin/main baseline:** `a21cbc6` (`Improve storefront resilience, order visibility and WhatsApp Utility V2 delivery`).
- **Authorized release instruction:** Owner explicitly authorized committing to `main`, pushing to `origin/main`, and verifying Coolify auto-deployment on 2026-12-27.
- **Expected web asset hashes after embed:**
  - `assets/js/storefront.min.js?v=193ebed3c719166e`
  - `assets/js/ui-standards.min.js?v=b3ddb4d438b049bc`
- **Database migration:** `internal/adapters/postgres/migrations/0116_password_setup_tokens.sql`.
- **Non-goals / exclusions:** No native APK/IPA store release in this push; physical Android and iOS device checks remain **BLOCKED** (both physical phones unavailable per `AGENTS.md`).

## Local verification before push

| Check | Result | Command / observed outcome |
| --- | --- | --- |
| Generated templates, CSS, and asset tests | PASSED | `templ generate -path . --check -w 2`, `make css-check`, `npm run test:assets` |
| Production binary builds | PASSED | `go build -o /dev/null ./cmd/website ./cmd/sync-designated-accounts` |
| Go unit & integration packages | PASSED | `go test -count=1 ./internal/adapters/email/... ./internal/adapters/firebase/... ./internal/adapters/storage/... ./internal/application/auth/... ./internal/transport/... ./internal/web/...` and `go test ./...` |
| Postgres/Redis Docker QA integration (`weevqa`) | PASSED | `TestAuthActionTokensAreSingleUseAndResetPasswordAtomically`, `TestPasswordChangeGuardsHashAndInvalidatesSessionsAndRecovery`, `TestSetPasswordInsertsCredentialsOnlyWhenMissing`, `TestAvatarStorageFailurePreservesProfileAndCleanupRetries` |
| Isolated Docker stack & smoke (`phase0.sh`) | PASSED | `bash scripts/phase0.sh storage` and `bash scripts/phase0.sh verify` (Garage S3, Mailpit, Meilisearch, Chromium/WebKit Playwright, mobile parity) |
| Finance controls E2E (Playwright) | PASSED | `npx playwright test -c tests/e2e/finance-controls.config.js` (3/3 passed) |
| Full cross-role Web + Mailpit + Mobile API E2E | PASSED | Playwright + Mailpit + Mobile API script verified Google Sign-In passwordless setup, forgot-password email delivery, avatar upload & Google photo sync, delivered-order review auto-publishing & rating updates, and shipping/delivery flows (`ALL_E2E_VERIFICATIONS_PASSED`) |
| Architecture & mobile contract checks | PASSED | `bash scripts/check-architecture.sh` and `bash scripts/check-mobile-contracts.sh` |
| Mobile TypeScript check & Jest suite | PASSED | `cd weevcrafts_mobile && npm run check && npm test` (22/22 passed) |
| `sqlc` codegen check (`check-sqlc-generated.sh`) | BLOCKED (tool absent) | `sqlc` CLI not installed locally; no `.sql` query definitions modified |
| Physical Android & iPhone verification | BLOCKED | Physical phones unavailable; deferred until hardware is available |

## Customer layout E2E note

- `tests/e2e/customer-layout.spec.js` checkout test (`openCheckoutSummary`) failed on `#checkout-coupon-code` visibility because `openCheckoutSummary` toggles `.checkout-summary-disclosure` while `#checkout-coupon-code` resides in `.adaptive-coupon` (`web/pages/pages.templ`); all cart controls and tests 7–19 in that spec passed.
