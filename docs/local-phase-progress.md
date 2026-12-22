# Local implementation progress

See [the 20 December results](phase-2-6-verification.md) for the latest status and Android preview.

19 December 2026 · **HOLD** · main based on `c377e4ca1fc50678589185a4fa75cda874685ba6` with local edits. The [release plan](phased-release-plan.md) defines the remaining work. This record covers intermediate local testing only. No release, external telemetry, native build, export or upload is authorized by these results.

## Coverage at the initial checkpoint

| Phase | Changes and evidence | Open checks |
| --- | --- | --- |
| 0 | Dedicated Docker project, loopback gateway and synthetic fixtures. Manual launch workflow includes client contract verification. GitHub and Coolify settings unchanged. | Confirm deployment controls, write identity and final clean revision. |
| 1 | Go reports bounded error groups. Browser monitoring loads conditionally in storefront and role pages. Mobile JS initialization is optional. Browser collector test intercepts every request and exercises duplicate events, canary removal and quota refusal. | Live projects, private source maps, worker and provider coverage, alert routing, native symbolication and device tests. |
| 2 | Reproduced missing public key ID on saved payment. Added authenticated response and repeat-attempt test. Existing server controls amounts and verification. Invalid mobile payment data fails closed. Mobile clears account caches and avoids sending APNs tokens to FCM. | Token renewal, offline recovery, payment interruption and real-device provider tests. No provider calls required for local QA. |
| 3 | OpenAPI now covers payment resume, bootstrap and maker listing. Fixed generator path. Added contract version and published storefront revision. Type generation checked separately from builds. | Remaining role and mutation schemas, compatibility checks with installed clients. |
| 4 | Single skip link and phone stock badge aligned to the gallery. Added maker directory, secondary hero action and empty-filter escape on mobile. Shared branding preserved. | Long text, assistive technology and full role flows. Native appearance is unverified. |
| 5 | Compact home avoids the redundant featured query. Maker preview requests eight entries. Local response body fell from 10,069 to 4,580 bytes with matching other fields. This measures fixture bytes only. | Sustained load, checkout pool timing, slow-query plans, worker saturation and cache policy. |
| 6 | Fixed invalid dashboard SQL for shipping submissions, readiness checks and published policy. Batched count reads. Readiness uses existing marketplace service. Local access tests cover customer, seller, admin and super admin. | Deeper fulfillment, seller and finance workflows, real sandbox reconciliation and permission review. |
| 7 | Added local campaign stock review. Gifts and brass metalwork have no stocked items in the demo fixture. No live campaign edited. | Confirm experiment scope and stocking before exposing gift recommendations. No translations or personalized ranking enabled. |
| 8 | Restore runner now compares full ordered row digests across 11 tables in disposable databases. | Independent host recovery, storage hashes, index rebuild, failover, recovery targets and interrupted migrations. |

## Run locally

Use the [Phase 0 instructions](phase-0-local-baseline.md) for Docker setup and fixtures. Run these from the root after rebuilding the current candidate.

```sh
bash scripts/check-mobile-contracts.sh
bash scripts/phase0.sh verify
QA_EXTENDED=1 QA_PG_MAJOR=17 bash scripts/phase0-integration.sh
QA_EXTENDED=1 QA_PG_MAJOR=18 bash scripts/phase0-integration.sh
```

Use `node scripts/check-local-parity.mjs --require-stock` to make empty category campaigns a hard failure on a release fixture. Keep the default inventory report for the intentionally incomplete demo. The browser suite covers six routes at 320, 390, 768 and 1440 px. The two engines test mobile API and browser cart consistency, then restore the prior quantity. Review the ignored screenshots manually. The browser plugin skill was unavailable, so the repository Playwright installation was used.

## Monitoring and rollback

Leave `WEEVCRAFTS_SENTRY_BACKEND_DSN`, `WEEVCRAFTS_SENTRY_BROWSER_DSN` and `EXPO_PUBLIC_SENTRY_MOBILE_DSN` unset to keep reporting off. Use separate projects. Mobile also requires `EXPO_PUBLIC_SENTRY_ENVIRONMENT`. Browser maps are produced under ignored `.tmp/maps` and must stay private. Test builds must never reuse production routing. Keep native crash reporting disabled until native privacy filtering is verified. No token goes in the repository.

Rollback locally by stopping only the QA project. Retain its fixtures and recorded hashes. The changes introduce no schema migration. Older clients retain full bootstrap by omitting the compact query parameter. Older servers can omit the payment key and use the existing status refresh path. Rebuild and verify a previous reviewed image before any operational rollback. No hosted change has been made by this implementation.

## Earlier local verification

The 19 December Docker run used local image `sha256:9518d425e87c740183c370ca874dae31252bd322d0d2110613b5032129ffd35b`. The ignored evidence directories are `.tmp/phase0/run-1797702065813` for Chromium and `.tmp/phase0/run-1797702092530` for WebKit. Both completed 24 viewport checks with zero document overflow. Both passed single skip link, initial Tab focus, stock badge clearance, shared cart and quantity restoration checks. Visual review of earlier captures on the same CSS confirmed the badge is readable on the gallery, opposite the wishlist control. Full keyboard and screen reader reviews remain open.

The TypeScript client passed 11 unit tests, lint, typecheck and OpenAPI regeneration comparison. No Android or iOS build was started during this verification. An earlier native build queue was stopped when the owner changed the schedule. Physical tests remain blocked. Local role checks passed for anonymous, expired, customer, seller, admin and super admin cases. A separate integration suite covers shipping support. Backend tests confirm panic recovery retains the original panic while the monitoring event omits its private contents. Browser events were intercepted locally. Hosted alerting and native reporting remain unverified.

The PostgreSQL 17 disposable run passed 15 targeted tests and the 11-table digest comparison. The local dump, restore and comparison took 25 seconds. This does not establish a production recovery time.

PostgreSQL 18 also passed 15 targeted tests and matched the same 11 tables after restore. The dump, restore and comparison took 12 seconds on this run. The fixture sizes and host load do not support a database version performance comparison.

## Owner Android preview and follow-up verification

The [Android phone checklist](android-qa-checklist.md) covers the owner-requested early APK. This isolated preview does not count as the final Android or iOS check. Release remains on hold.

The local app image `sha256:8abf9bc8d351ee254b989cb69e9f01da54cec15d6128209cf2af218645887975` passed Docker verification including the object restore probe. Web and mobile search returned matching item sets across all five in-stock price bands. The sequential smoke sample had 0 failures in 80 requests over 41 seconds. This is not a sustained load or capacity result. The Go checks and mobile contract, lint, type and 13 unit tests passed. These changes cover payment and refund worker monitoring, push token refresh for opted-in sessions, price and availability filters, stock validation and support age.

The Android-only overlay and exception handler live under `scripts/android-qa` and are applied in a disposable prebuild. The JS diagnostic harness checks redaction, persistence, bounded history, aborts, offline failures, HTTP errors, error forwarding and storage failure. No live Sentry delivery or physical phone result is established. Remove the separate QA app to discard its private data.

### 20 December 2026 · WhatsApp and monitoring follow-up

See [delivery evidence, template drafts, rollback and test results](whatsapp-delivery-review.md). The Sentry mobile project was created with owner approval. MSG91 lists both owner-approved v2 templates. Provider approval remains unverified. Five mobile role previews are design concepts only. No release or native build.

### Seller review and QA crash evidence

All five role dashboard directions accepted. The 81 seller design previews cover the 15 seller workspace sections, shared access flows and illustrative recovery states. Seller implementation awaits separate owner confirmation. Prices, dates, identities, charts and policy reader text are examples.

QA build r9xLRFdr logged two JavascriptException reports on 20 December at 05:45:26 and 05:45:33 UTC after successful operations requests. No JS frame offsets were retained. Source map verification passed but the root cause cannot be identified from the native wrapper. The next QA instrumentation records allowlisted operations sections and extracts numeric Hermes offsets from native exception text when present. No raw exception message is written. Native fallback needs build and device verification. Hold mobile promotion.

### Isolated WhatsApp release rehearsal

Base main 32c899d. The WhatsApp-only tree c0a6b1b238 failed the pre-existing duplicate skip link check. An isolated second source tree f9944064b01b0f4562f1045e190a0064268eadcd included the six WhatsApp files and eight storefront style and skip-link files. The Docker QA harness used that tree ID for SOURCE_COMMIT. Synthetic QA image sha256:85c85790c6286fe0a1ee07f8ebc170bb8b5596b330de713c757be372f564bfd1 passed both browser runs across six pages at four widths, the keyboard checks and signed-in mobile API to browser cart. Inspected 320 px product and 390 px homepage screenshots. Five isolated PostgreSQL 18 integration checks passed with an 11-table dump and restore comparison. Evidence is under .tmp/phase0/whatsapp-f9944064. No mobile, monitoring or workflow changes were included. No database migration. Rollback via revert on main, with the existing provider mappings retained. The application on main has a live push webhook and automatic Coolify deployment enabled. No production release recorded here.

The full Go run exposed an omitted regression test that expected the removed duplicate anchor. Included the existing test requiring exactly one skip link to the main element. The final 15-file source tree 1251c596e480376a90d0e2502b57a5a540495da6 differs from the browser-tested tree only by internal/transport/web/handler_test.go. The isolated full Go suite then passed. Candidate patch saved with the local evidence. Both English MSG91 templates explicitly showed In review. Await a release decision that accounts for the outstanding native checks.

The owner explicitly authorized the verified backend and storefront subset only, deferring physical device checks for this release. Published d6223ad3e3023364cb21c478d3b30138163b7ddf from main with tree 1251c596e480376a90d0e2502b57a5a540495da6. No changes to mobile, monitoring, workflows, migrations or production provider mappings. The authenticated marketplace job passed. GitHub run 50602960281 failed template regeneration and Go security checks, as did the previous main run 50526731886. The scanner lists Go 1.26.12 and x/net 0.64.0 as fixed versions for the reported findings. Resolve these independently before further promotion. Super Admin was the reported APK role. Screen still unknown. The 18 mobile tests, typecheck and lint passed locally. A synthetic Hermes offset decoded with the saved QA source map, while the original supplied events contain no such offsets.

Coolify finished at 08:44:15 UTC on 20 December 2026. The running container reported SOURCE_COMMIT d6223ad3e3023364cb21c478d3b30138163b7ddf, image sha256:9b094c92542395b43f95e9774c6dfd90692b70dd40055da0a568e410f99f7ef0, healthy with zero restarts. Public readiness, home, products and login returned HTTP 200 and the products page contained a single skip link. No synthetic production order or WhatsApp send was performed. Provider delivery and the two failed CI jobs remain open.

### Seller Studio and Super Admin — local review only

Owner identified Delivery Exceptions and approved local seller implementation. The existing APK has no source offsets for the two reported crashes. Go could encode an empty queue as null and the older client would dereference it. Added list normalization and client guards. Added a recoverable workspace error screen with optional sanitized monitoring. Restored missing Super Admin menu links. Seller Studio uses shared brand assets and the existing API. The seller stage comes from the seller row, with cancellation warnings and refresh after writes.

Working tree based on d6223ad, no push or deployment. Local Docker platform manifest 1f3697d29610d667f128e1c26ed11813586ee135a110b9f814527e88b8fdec09. Go mobile API tests, 18 mobile tests, typecheck, lint and phase0 Docker verify passed including Chromium, WebKit and parity. The Docker check now compares platform manifest digests when the tag names an OCI index. No schema migration. Local evidence in .tmp/staff-review/index.html and .tmp/phase0/run-1797772500941 and run-1797772508002.

Expo browser tests/staff-browser.mjs used synthetic responses, including null list fallbacks, at 320 and 390 px across 30 Super Admin and 15 seller sections. Included populated and empty exceptions, order hold, new listing entry, edit profile and box fit. A route visit does not certify every mutation or state in the design set. Account and authentication are shared, and files use platform viewers. Inventory uses a fallback icon and the sales card uses totals because the current responses lack thumbnail and time-series fields. Native builds deferred, physical devices blocked. No production mutations or live Sentry verification. For rollback before release retain the prior native build and backend. Keep changes local pending full verification.

### Shopping performance and adaptive checkout review

Local candidate based on 757bc4c with the prior account, imagery and search updates. The existing checkout runs unchanged while the owner reviews the [web and app preview](design/adaptive-checkout/index.html). The prototype uses sample addresses and prices. Its payment button demonstrates the handoff without contacting a provider.

- Web hearts reuse the rendered product ID and update immediately. Per-product locking prevents overlapping writes. Failures restore the previous heart and count, followed by reconciliation. Signed-in native product screens use immediate feedback with rollback and refresh the shared wishlist query.
- Cart updates reuse the server-rendered totals and item controls. The browser no longer requests product details per item or reloads the wishlist as part of a quantity change. Buy Now uses the selected variant and retains the idempotency key for uncertain responses. Existing API permissions and checkout validation still apply.
- The locally tested happy path covers a selected product, cart edit, Buy Now intent and simulated order confirmation. The failed wishlist write test delays a 503 response to verify the pending state and rollback while the live local backend verifies successful persistence.
- Search and account changes from the prior review are included in the local candidate. The retired category and product both returned real 404 responses from isolated Docker.
- Continue with inventory-aware discovery, login resumption, order tracking clarity, unstable-network recovery and seller/admin workflows in their own checks. Native navigation, screen readers and touch behavior require native verification at the release stage. Production timing and Google recrawl remain unmeasured.
- PASSED isolated Docker readiness, storage restore and checksum, mail service health, catalogue indexing, Chromium and WebKit browser workflows, and the mobile API-to-web cart contract. The initial combined run timed out waiting for the cart load event. Both browser checks passed on rerun using DOM readiness and explicit cart content assertions.
- PASSED five affected Go packages, mobile type checks and 19 mobile tests. Mobile lint retained two existing Studio warnings. Chromium accessibility scans of both prototype address paths reported no violations from the selected axe WCAG rules. BLOCKED physical Android and iPhone checks. No push, deployment, or native distribution.

### Approved adaptive checkout

The website and Expo application now offer a faster review path for a valid saved delivery address. First-time shoppers and customers changing addresses can enter the address before reviewing the quote. The current address list is newest first and exposes no separate default marker. Review uses the latest saved address in that list. Both clients show amounts from the existing quote contract and keep order creation and payment recovery idempotent. The app uses the API's credit_cents field for the applied credit and rejects the pay action until edited quote inputs have been reviewed.

The web checkout places the action beside the summary on desktop and anchors it at the bottom of the viewport on narrow layouts. The Expo action sits below the scrolling form inside the safe-area layout. The purchase path stays open through app sign-in. Promoted collection links with no published catalogue entries fall back to browsing and empty web collection tiles are skipped. The Admin product header actions wrap at narrow widths.

Verification uses synthetic accounts and the loopback weevqa Compose project. The Expo web renderer ran the real connected app UI with a local request proxy for its separate development port. The flow covered sign-in, address entry, saved address on reload, quote, order placement, simulated capture and recorded payment status. Six Go packages passed, along with mobile type checks and 19 tests. Mobile lint retained two existing Seller Studio warnings. Physical phone and real-provider verification are still outstanding.

The new `node scripts/verify-adaptive-checkout.cjs` regression targets only the isolated Docker gateway. Evidence is stored under `.tmp/adaptive-implementation`. No schema migration. The rollback is to restore the previous templates, JavaScript, CSS and application checkout screen together. No remote operations were performed.

The four portal browser checks passed at widths from 360 to 1440 pixels after updating the customer landing expectation and the Super Admin User Management link expectation. The Admin test served the exact regenerated stylesheet from the working tree against the isolated portal. The earlier suite exposed the Add product action extending 18 pixels outside the 360-pixel viewport.

Final checkout recheck passed Chromium and WebKit on isolated application image `sha256:ce26816851470f4ec5b0103dbe1f8784c7e19f2dc9b8125cc96ab1a84110b434`. Both verified the new-address and saved-address paths, PIN and coupon error recovery, layout at 320–1440 pixels, and a single order write after repeated taps. WebKit simulated interrupted capture and verified retry confirmed the same order. The browser also confirmed both retired URLs returned 404 and were absent from the sitemap. The image embeds the final storefront stylesheet. The newer admin stylesheet was verified separately in the portal browser test and still needs to be included in the next combined image.

Combined follow-up passed on isolated image `sha256:eed640abe2787b9c48def660d15999dfcb407c6e4b6aa491c56e4229287aa54c`. This local image was built from the working tree using the already regenerated CSS, JS, image variants and templates. Served Admin and storefront stylesheet bytes matched the working tree. Both checkout browsers and all four role portal tests passed again without a browser stylesheet override.

The combined image also passed the full local baseline runner, including Chromium and WebKit storefront checks, the mobile API-to-web cart contract, storage recovery, search and mail health, role boundaries, and sanitized monitoring. Two configured campaigns still target empty categories. The storefront falls back to browsing and campaign copy remains available for editorial review.

### Approved cart, bag and direct purchase screens

Implemented the web cart confirmation and continue link, keyboard-operable delivery cards, an app confirmation with a fixed bag action, a subtotal footer, and thumbnail rows. Buy Now uses the cart attached to the intent. The mobile API includes its display rows only when requested and when the rows match the quote's cart key. Existing clients continue to receive the original quote. No database migration.

The current checkout coalesces identical pending browser quote reads and records local timing for allowlisted shopping actions. Production telemetry, browser transitions, and speculative prefetching remain recommendations. The [purchase flow review](purchase-flow-review.md) records what is implemented, remaining UX work, and the technology rollout plan.

The targeted performance test passed Chromium and WebKit. It verified immediate wishlist state before the response, rollback on failure and persistence on success, one cart refresh without unrelated reads, and one Buy Now write without product or session lookups. The Expo web app verified the new bag confirmation and footer, single-item checkout, the preserved regular bag and simulated capture. The opt-in mobile quote contract and broader Go and Expo checks passed. The isolated baseline verified storefront, cart and role boundaries. Two existing Studio lint warnings remain.

The owner authorized a push after verification. No online Android device or available iPhone was detected. The combined release still requires the physical native-device checks in AGENTS.md. GitHub main was checked read-only and remained at 757bc4c. No push or deployment was performed.

Final isolated image `sha256:ae4fc7db1eaa5dd1d931ed6a4b49adf41acc7ed0f434376a9a3614962113db12` passed both browser checkout runs after the delivery-card alignment and keyboard focus fix. Screenshots are in `.tmp/adaptive-implementation`. Delivery choices used simulated carrier options in the browser check.

### 22 December 2026 · Final local release gate

The owner waived physical Android and iPhone testing for this release only because both phones are unavailable. The current working tree was rebuilt into the isolated `weevqa` Docker stack and passed `bash scripts/phase0.sh verify` on Chromium and WebKit, including readiness, storage restore/checksum, mail and search health, role boundaries, monitoring redaction and mobile-to-web cart parity. `node scripts/verify-adaptive-checkout.cjs` passed on both engines for first-entry and saved-address checkout, PIN/coupon recovery, 320–1440 px layouts and duplicate-payment prevention. The affected Go packages passed, Expo typecheck passed, Expo lint reported only the two existing Studio warnings, and all 19 mobile tests passed. `git diff --check` passed. No production data, payment provider or carrier was used.

Coolify was checked read-only before promotion. The phase-0 inventory records the production application as Dockerfile-based on `main` with automatic deployment enabled. This push therefore may queue the existing Coolify deployment; after the push, verify the remote SHA, deployment revision/image and `/health/ready` independently. The tested local candidate is the combined working tree immediately before the release commit.
