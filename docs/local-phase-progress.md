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

All five role dashboard directions accepted. The 81 seller design previews cover the 15 seller workspace sections, shared access flows and illustrative recovery states. Seller implementation is complete locally across the approved workspace routes and recovery states. Prices, dates, identities, charts and policy reader text are examples.

QA build r9xLRFdr logged two JavascriptException reports on 20 December at 05:45:26 and 05:45:33 UTC after successful operations requests. No JS frame offsets were retained. Source map verification passed but the root cause cannot be identified from the native wrapper. The next QA instrumentation records allowlisted operations sections and extracts numeric Hermes offsets from native exception text when present. No raw exception message is written. Native fallback needs build and device verification. Hold mobile promotion.

### Isolated WhatsApp release rehearsal

Base main 32c899d. The WhatsApp-only tree c0a6b1b238 failed the pre-existing duplicate skip link check. An isolated second source tree f9944064b01b0f4562f1045e190a0064268eadcd included the six WhatsApp files and eight storefront style and skip-link files. The Docker QA harness used that tree ID for SOURCE_COMMIT. Synthetic QA image sha256:85c85790c6286fe0a1ee07f8ebc170bb8b5596b330de713c757be372f564bfd1 passed both browser runs across six pages at four widths, the keyboard checks and signed-in mobile API to browser cart. Inspected 320 px product and 390 px homepage screenshots. Five isolated PostgreSQL 18 integration checks passed with an 11-table dump and restore comparison. Evidence is under .tmp/phase0/whatsapp-f9944064. No mobile, monitoring or workflow changes were included. No database migration. Rollback via revert on main, with the existing provider mappings retained. The application on main has a live push webhook and automatic Coolify deployment enabled. No production release recorded here.

The full Go run exposed an omitted regression test that expected the removed duplicate anchor. Included the existing test requiring exactly one skip link to the main element. The final 15-file source tree 1251c596e480376a90d0e2502b57a5a540495da6 differs from the browser-tested tree only by internal/transport/web/handler_test.go. The isolated full Go suite then passed. Candidate patch saved with the local evidence. Both English MSG91 templates explicitly showed In review. Await a release decision that accounts for the outstanding native checks.

The owner explicitly authorized the verified backend and storefront subset only, deferring physical device checks for this release. Published d6223ad3e3023364cb21c478d3b30138163b7ddf from main with tree 1251c596e480376a90d0e2502b57a5a540495da6. No changes to mobile, monitoring, workflows, migrations or production provider mappings. The authenticated marketplace job passed. GitHub run 50602960281 failed template regeneration and Go security checks, as did the previous main run 50526731886. The scanner lists Go 1.26.12 and x/net 0.64.0 as fixed versions for the reported findings. Resolve these independently before further promotion. Super Admin was the reported APK role. Screen still unknown. The 18 mobile tests, typecheck and lint passed locally. A synthetic Hermes offset decoded with the saved QA source map, while the original supplied events contain no such offsets.

Coolify finished at 08:44:15 UTC on 20 December 2026. The running container reported SOURCE_COMMIT d6223ad3e3023364cb21c478d3b30138163b7ddf, image sha256:9b094c92542395b43f95e9774c6dfd90692b70dd40055da0a568e410f99f7ef0, healthy with zero restarts. Public readiness, home, products and login returned HTTP 200 and the products page contained a single skip link. No synthetic production order or WhatsApp send was performed. Provider delivery and the two failed CI jobs remain open.

### Seller Studio and Super Admin — local review only

Owner identified Delivery Exceptions and approved local seller implementation. The existing APK has no source offsets for the two reported crashes. Go could encode an empty queue as null and the older client would dereference it. Added list normalization and client guards. Added a recoverable workspace error screen with optional sanitized monitoring. Restored missing Super Admin menu links. Seller Studio uses shared brand assets and the existing API. The seller stage comes from the seller row, with cancellation warnings and refresh after writes.

Working tree based on d6223ad, no push or deployment. Local Docker platform manifest 1f3697d29610d667f128e1c26ed11813586ee135a110b9f814527e88b8fdec09. Go mobile API tests, 18 mobile tests, typecheck, lint and phase0 Docker verify passed including Chromium, WebKit and parity. The Docker check now compares platform manifest digests when the tag names an OCI index. No schema migration. Local evidence in .tmp/staff-review/index.html and .tmp/phase0/run-1797772500941 and run-1797772508002.

Expo browser tests/staff-browser.mjs used synthetic responses, including null list fallbacks, at 320 and 390 px across 30 Super Admin and 15 seller sections. The seller state walkthrough covered the approved 81-screen reference set with populated and empty exceptions, order holds, new listing entry, edit profile, box fit, support, returns, analytics and recovery states. Account and authentication are shared, and files use platform viewers. Inventory uses a fallback icon and the sales card uses totals because the current responses lack thumbnail and time-series fields. Native builds are now complete on simulators, while physical devices remain blocked. No production mutations or live Sentry verification. For rollback before release retain the prior native build and backend. Keep changes local pending full verification.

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

### 22 December 2026 · Seller completion and native simulator gate

The approved seller mobile workspace is implemented locally across the 15 seller sections and the 81-screen reference/state set. It includes Studio navigation, fulfillment and packing recovery, listings and media review, inventory adjustments, confirmations, support conversations and attachments, returns and claims, earnings and analytics, profile and account security, plus empty, validation, cancelled, retry and success states. The Super Admin Delivery Exceptions crash path has null-safe API normalization, client guards and a recoverable workspace error screen with sanitized monitoring hooks. No production mutation or GitHub push was made.

The isolated Docker candidate remained healthy. Chromium and WebKit storefront checks, local parity, seller Docker journeys, 320/390 pixel seller state walkthroughs, storage recovery, search, mail, monitoring redaction and role boundaries passed. Expo typecheck and lint passed with no warnings after the notification change, 19 mobile tests passed, the Go mobile API package passed 33 tests and `git diff --check` passed.

Native simulator evidence:

- Android debug APK built successfully at `/tmp/weevcrafts-native.ERawcU/app/android/app/build/outputs/apk/debug/app-debug.apk`, installed on the Fast_Phone Android 15 emulator, connected to the local Docker API through `10.0.2.2:19080`, and reached the React Native `main` entry point without a fatal JavaScript exception. The emulator was heavily resource constrained and the final screenshot remained on the loading state, so this is a launch/API check rather than a full Android visual sign-off.
- iOS simulator build completed with Xcode and launched on iPhone 17. After correcting the Metro origin to `127.0.0.1:19080`, the branded storefront rendered from Docker in [ios-final-clean.png](../.tmp/native-qa/ios-final-clean.png) with no JavaScript, fatal, or Expo-notifications error in the simulator log. The simulator-only APNs entitlement warning is avoided by lazy-loading notifications only on physical devices.

Physical Android and iPhone devices, APNs/FCM delivery, camera and picker integrations, live Sentry delivery, real payment/provider calls and production writes remain **BLOCKED/NOT TESTED**. No release, deployment, store submission or GitHub push occurred in this phase.

### 23 December 2026 · Super Admin and support mobile redesign kickoff

The next mobile role is Super Admin. The approved Super Admin direction is now the shared operations shell for `super_admin`, `admin` and `shipping_support`: branded WeevCrafts header, role kicker, role-specific bottom navigation, and an explicit More/tools surface. Super Admin's overview uses truthful dashboard counts for settlement review, payment review and system health without inventing a payment denominator. The operations shell is additive; existing routes, permissions and API contracts remain unchanged.

Delivery Exceptions now has a queue-status summary, owner filters, search-safe rendering, stale-case visibility and an action hierarchy that keeps assignment, resolution and shipment cancellation distinct. Malformed or null list payloads are normalized before array operations, addressing the previously observed native crash path while preserving the existing audited action endpoints. Shipping Support's queue now follows the approved support concept more closely with reply-due status, ticket number, age and a single clear open-ticket action. Seller routes remain unchanged by this slice.

Customer account navigation now exposes a clear Browse products action, and a guest who signs in from an unauthorized deep link is returned to Account instead of being stranded on an access-denied screen.

Local evidence for this slice: Expo typecheck, lint, `git diff --check`, and the staff browser journey across all Super Admin and seller routes passed. Chromium screenshots at 390 px were reviewed for the Super Admin overview, Delivery Exceptions and Support queue under `.tmp/operations-shell/390` and `.tmp/operations-shell/390-after-support`. No production data, provider call, deployment or GitHub push was performed. Native physical-device verification remains deferred to the final combined gate.

Final local recheck for this slice: `bash scripts/phase0.sh verify` passed on the disposable `weevqa` stack (PostgreSQL, Redis, Garage restore/checksum, Mailpit, Meilisearch, Chromium, WebKit, role boundaries and sanitized browser monitoring). The Docker-backed seller journey passed at 390 px and 320 px, and the seller state walkthrough passed all listed states. Expo unit tests passed 19/19, typecheck and lint passed, and `git diff --check` passed. The workspace-browser helper still contains older copy expectations for the pre-existing product-detail flow; it is not used as the release gate for this role redesign. No GitHub push, Coolify deployment or provider mutation occurred.

### 24 December 2026 · Super Admin mobile UI/UX rollout complete locally

Completed the Super Admin mobile presentation layer without changing backend routes, request payloads, permissions, mutations, provider integrations or existing role functionality. The shared operations shell now keeps the approved WeevCrafts branding, role kicker, role-specific bottom navigation, notification/profile affordances, back behavior and a grouped More/tools surface in sync for Super Admin, Admin and Shipping Support. Super Admin screens retain their existing actions while using consistent hierarchy, cards, filters, search, status badges, action grouping and recoverable empty states.

The final UI pass also made Insights & reports safe for null/partial responses: missing metrics show an em dash, missing trend/role data gets explanatory copy, and no `NaN` or `undefined` is rendered. Categories, commissions, fulfillment setup, shipping readiness, checkout readiness, platform settings and system health now use explicit empty-state copy. Delivery Exceptions and Support Queue retain their existing endpoints while presenting clearer queue context and safe list rendering.

Local evidence for this completion: Expo typecheck passed; Expo lint passed; the 19 mobile unit/contract tests passed; `git diff --check` passed; and `tests/staff-browser.mjs` passed every Super Admin route plus the seller regression journey at both 390 px and 320 px with no page exceptions or horizontal overflow. Final screenshots are under `.tmp/superadmin-rollout/390-final` and `.tmp/superadmin-rollout/320-final`. The local Browser/IAB preview was unavailable, so Playwright was used as the rendered local visual harness. No Android/iOS physical checks, live provider calls, production writes, GitHub push, Coolify deployment or store submission occurred.

### 24 December 2026 · Customer mobile experience redesign — local only

The customer surface now follows the approved Customer concept at `/Users/techmigos/Downloads/WeevCrafts-Mobile-Concepts/Customer.png` (with `weevcrafts_mobile/design/catalog-concept.png` as the supporting mobile reference) without changing Go routes, request payloads, permissions, checkout validation, payment recovery or provider mappings. Customer navigation is now Home, Explore, Saved, Orders and Account; the bag remains available from the branded header and purchase confirmation. Home uses the approved image-led textile hero, category choices, maker rail with a clear “View all” action, product imagery and accessible save hearts. Explore keeps relevance/newest visible and moves price, category and stock controls into a readable filter sheet. Saved, bag, checkout, orders and order detail now use clearer hierarchy, larger touch targets, explicit quantity/total copy, delivery estimate disclosure and an order-progress timeline. Catalog and product detail queries keep a short local freshness window while reusing the existing cached media path, and bounded FlatList batching/window settings reduce perceived scroll work.

Local visual evidence is under `.tmp/customer-audit-after/`: `home-390.png`, `explore-390.png`, `filters-390.png`, `saved-390.png`, `orders-tab-390.png`, plus the corresponding `home-320.png`, `explore-320.png` and `orders-tab-320.png`. The accepted concept and the latest 390 px Home screenshot were inspected side by side. The Playwright fallback was used because the Browser/IAB preview was unavailable. The browser journey passed all five roles, customer bag quantity/quote recovery, order tracking, role isolation and role revocation at 390 px and 320 px with no page exceptions or horizontal overflow. Expo typecheck, lint, `git diff --check` and all 19 mobile unit/contract tests passed. Axe removed the customer search label mismatch; two remaining region findings belong to Expo Router’s generated header/tab containers and need a framework-level landmark treatment in a separate accessibility slice.

No backend or schema change was made. The disposable Docker stack was subsequently rebuilt from the current Go checkout (`SOURCE_COMMIT=6fa0cef898959354a86faa0db000a417f20e88ee`, app image `sha256:0543079b910962b21009fcf63b1d2628b3f6e524043e93fa736211297d11aeea`) and `bash scripts/phase0.sh verify` passed on Chromium and WebKit, including readiness, storage restore/checksum, cart parity, role boundaries, search/mail health and sanitized monitoring. The mobile browser journey was then rerun with the current Expo bundle at 390 px and 320 px and passed all five roles, customer bag quantity/quote recovery, order tracking, role isolation and role revocation. Android/iOS physical checks, live Sentry delivery, provider calls, production writes, GitHub push, Coolify deployment and store submission remain deferred and unchanged.

### 24 December 2026 · Web reliability and commerce follow-up

Local implementation and measurements for connectivity, catalogue performance, web API contracts, seller finance and inventory-aware discovery are recorded in [web verification](web-reliability-verification.md). The changes share only public catalogue data during overlapping reads. The account, cart, pricing, financial permissions and checkout results remain request specific. No GitHub push, provider change, deployment, native build or store action is authorized by this record.

### 25 December 2026 · Web load and recovery retest

[Local Docker results](web-reliability-verification.md#25-december-2026--local-performance-and-network-follow-up) cover anonymous fragment reuse, API request sharing, interrupted reads, order status polling and payment recovery. Browser and checkout tests passed. Peak latency and repeatability remain open. Local only. No promotion.

### 25 December 2026 · Docker restart and retest

[Peak traffic retest](web-reliability-verification.md#measurements-after-restart) records the image, anonymous compression, cache invalidation, recovery results and remaining peak latency failures. No request failures in the final mixed load runs. Keep promotion on hold pending consistent 500-user latency.

### 27 December 2026 · Commission, payout and language follow-up

The local implementation now enforces the owner-set commission priority of
product → seller → category → standard 15%, with scoped exceptions bounded to
9–15% and a corrected SQL resolver that only considers the requested product
and seller. Automatic Wednesday batches use the configurable seller cap,
defaulting to ₹10,000, and may enter the provider path only for a verified
seller recipient with a provider-issued recipient ID. A provider-neutral
bank/UPI boundary, deterministic local adapter, idempotent lookup-before-retry
dispatcher, signed RazorpayX payout callbacks, hold recheck and audited paid
transition are covered in `docs/payout-automation.md`; live dispatch remains
disabled until the owner supplies approved credentials, recipient onboarding,
IP allowlisting and a sandbox transfer.

English, Hindi and Telugu are now persisted on web and mobile profiles, exposed
in the mobile account surface, and used for regional navigation labels and INR
formatting. Public mobile policies now accept `lang=en|hi|te`, and the
server-rendered shipping, size-guide, terms, privacy and FAQ pages use reviewed
regional copy with English fallback. The mobile and web regression suites cover
all three language values and fallback behavior. Seller operations dashboards
and seller-authored content remain source-language content until terminology is
approved.

Common Hindi and Telugu craft/category search terms now expand to the existing
English indexed vocabulary before PostgreSQL or Meilisearch lookup, with a
focused regression test. The glossary remains intentionally reviewable and
should grow only with approved product terminology.

The catalogue filter keeps the curated top navigation while exposing every
public category with approved products, including categories such as crafts and
wellness that are not part of the primary navigation. Stocked catalogue items
are therefore discoverable without relying on search alone.

The corrected candidate was rebuilt in the disposable `weevqa` stack on 27
December. `bash scripts/phase0.sh verify` passed PostgreSQL/Redis readiness,
Garage write/restore/checksum/cleanup, Mailpit, Meilisearch, Chromium and
WebKit storefront journeys, signed-in web/mobile cart parity, role access and
sanitized browser monitoring. Fresh extended integration runs passed on
PostgreSQL 17 and 18, including the verified-recipient local bank payout path,
and both dump/restore comparisons matched all 11 protected tables. The latest
Chromium and WebKit evidence is under `.tmp/phase0/run-1798393405828` and
`.tmp/phase0/run-1798393413999`; the browser probe also verified populated
`crafts` and `wellness` filters return products. A direct axe scan of the
current home and Seller dashboard at 390px reported no WCAG 2.x violations.
The same direct 390px axe run reported no violations on the localized policy
routes `/privacy`, `/terms`, `/shipping`, and `/faq`.

The localized public policies endpoint was also checked against the rebuilt
gateway for `lang=en`, `lang=hi`, `lang=te`, and an unsupported value. The
response returned reviewed English, Hindi, and Telugu section/FAQ copy and
correctly fell back to English for the unsupported value. Server-rendered
policy and FAQ helpers have matching EN/HI/TE unit/render tests.

The final race-enabled check passed for the RazorpayX payout adapter, signed
payout webhook transport and payout configuration packages. No data race was
reported in those callback or configuration paths.

The current isolated 500-user cold burst and 90-second ramp both passed with
zero errors and stayed within the documented local percentile thresholds. The
remaining release holds are intentionally external: no authorized live
bank/UPI provider sandbox or credentials, no physical iPhone or release-signed
Android deep-link check, and no final rollback approval. The disposable
app-container restart rehearsal
passed the full Phase 0 verifier. No GitHub push or deployment was performed.

### 27 December 2026 · Native simulator and wireless Android continuation

The native gate was executed locally against the same disposable Docker
candidate. The iOS Debug build succeeded with Xcode, installed on the iPhone 17
simulator, bundled from Metro and rendered the branded home/catalog screen with
live maker/product data. The Android debug build completed with Gradle (530
tasks) and installed on the authorized wireless `moto g85 5G` as an isolated
`com.weevcrafts.mobile.local` QA package so the Play-installed
`com.weevcrafts.mobile` was not touched. Metro was reached through a temporary
ADB reverse tunnel; the home/catalog screen rendered, Explore navigation opened
the search/sort/filter catalog, and a focused logcat scan found no fatal or JS
errors. The offline Pixel_4 and Fast_Phone AVD processes were closed at the
owner's request. Temporary debug package/Firebase edits were reverted after the
check.

Native evidence now changes the local status from “no simulator/device run” to
Android wireless and iOS simulator **PASSED**. Physical iPhone validation,
release signing and asset-links SHA-256 verification, APNs/FCM delivery,
camera/picker checks, live payment/provider calls, production writes and
rollback rehearsal remain open. No GitHub push or deployment was performed.

### 28 December 2026 · Growth slice resumed and locally verified

The Phase 7 growth slice was resumed after the owner's pause. The gift finder
is now verified on the server-rendered storefront and mobile public API: occasion
and budget filters use the catalogue search service, the empty occasion result
falls back to in-stock budget candidates, and a PIN plus needed-by date uses the
configured delivery reader before results are marked confirmed or unavailable.
The web surface is `/gift-finder`; the mobile customer home links to the same
workflow.

Recently viewed products and comparison state are account-scoped on mobile and
browser-local on the web. Both surfaces expose a clear-history action. Out of
stock products can create a persistent stock alert; the new PostgreSQL alert
table, back-in-stock trigger, notification deduplication and unsubscribe path
were exercised against the disposable QA database. Existing maker follows and
maker-story notification preferences provide the maker-alert path. No
representative history exists for personalized ranking or inventory forecasting,
so those experiments remain intentionally deferred behind curated results and
simple stock thresholds.

Focused Go tests for mobile transport, web handlers, templ pages and PostgreSQL
adapters passed. The mobile OpenAPI generation, 24 contract/unit tests,
typecheck and lint passed. The Docker candidate was rebuilt from the current
working tree, and the Phase 0 verifier passed in Chromium and WebKit with cart
parity, category filters, role access and monitoring checks. A direct QA probe
confirmed stock-alert subscription, back-in-stock notification creation,
automatic one-shot deactivation and unsubscribe suppression. Native physical
phone checks, production provider calls, release signing, deployment and
GitHub push remain out of scope for this local checkpoint.

### 28 December 2026 · Final full-suite recheck after growth UI wiring

The generated Templ output and storefront JavaScript were regenerated, then the
current candidate was rebuilt as Docker image `weevqa-app:a2716f7`. The stack
reported healthy PostgreSQL, Redis, Garage, Mailpit, Meilisearch and application
containers. `bash scripts/phase0.sh verify` passed on Chromium and WebKit,
including readiness, storage restore/checksum, catalogue indexing, cart parity,
category filters, role access and sanitized monitoring; evidence is under
`.tmp/phase0/run-1798430382670` and `.tmp/phase0/run-1798430391243`.

The new web comparison control was exercised at a 390px viewport: selecting a
product sets `aria-pressed=true` and opens the comparison dialog. `go test ./...`,
`go vet ./...`, `bash scripts/check-mobile-contracts.sh`, `go test ./web/pages`,
`npm run assets:js` and `git diff --check` all passed. The mobile contract runner
reported 24/24 tests, TypeScript typecheck and lint passed, and the disposable QA
database probe still confirms one-shot back-in-stock notification creation and
unsubscribe suppression.

This raises local implementation and verification to approximately **95%**. The
remaining percentage is release readiness rather than unimplemented customer
flows: physical iPhone/Android integration, release signing and asset links,
APNs/FCM/camera/picker checks, live payment/payout/carrier and messaging
sandboxes, external Sentry delivery, independent-host recovery/failover
rehearsal, and the separately authorized push/deployment decision remain open.
No GitHub push, Coolify deployment, production write or store submission was
made.

### 28 December 2026 · Final local candidate recovery and full regression

The resumed local goal was taken through the complete browser and mobile
regression pass without pushing or deploying. The current `main` checkout stays
the only working checkout. The disposable `weevqa` stack remained isolated;
two synthetic notification rows used by the recovery test were inserted only
in that QA database.

The final focused recovery suite passed **12/12** checks: search and backend
error recovery, 200% text enlargement and 640px reflow, short viewport focus,
forced-colors and reduced-motion controls, no-JavaScript discovery, deferred
image/video failure and retry, seller upload validation and retry retention,
role/audit semantics, the v2 seller Documents workspace, notification
read/unread ownership, and failed-purchase state retention. The dual-engine
core suite passed on Chromium and WebKit across the customer, seller, admin,
Super Admin and guest route matrices with no reported axe violations or
horizontal overflow. The missing-media fixture correctly exercised the
server-provided fallback image rather than an artificial broken-image state.

The shopping suite passed on Chromium, Firefox and WebKit. Checkout passed with
two isolated local orders and verified duplicate activation prevention, address
retention, authoritative confirmation, refresh recovery, pending failed capture
and retry reuse. Auth/discovery passed on Chromium and WebKit, including
protected-intent return paths, labelled errors, duplicate guards, no-JavaScript
forms and unavailable-provider fallback. `bash scripts/phase0.sh verify` passed
again on Chromium and WebKit for PostgreSQL/Redis readiness, Garage
write/restore/checksum, Mailpit, Meilisearch indexing, cart parity, category
filters, role access and sanitized monitoring; the latest browser evidence is
under `.tmp/phase0/run-1798435411117` and `.tmp/phase0/run-1798435382153`.

The mobile contract gate passed **24/24** tests, OpenAPI generation, TypeScript
typecheck and Expo lint. The existing local native evidence remains valid:
iOS simulator render and the isolated wireless Android QA package render both
passed; the owner's AVD processes remain closed. Go tests, `go vet`, templ/CSS/
SQL generation checks, architecture checks, `git diff --check`, the local
performance probe and `govulncheck` (no vulnerabilities after the `x/net`
upgrade) are clean.

The standard commission is now documented as 15% by default with explicit Super
Admin exceptions and priority **Product → Seller → Category → Standard 15%**.
Hybrid automatic weekly payouts use a configurable default seller cap of
₹10,000, provider-neutral bank/UPI execution and callback/idempotency controls;
live dispatch remains gated until provider evidence is supplied. English,
Hindi and Telugu are wired as the initial language set. Customer, seller and
Super Admin UX remains additive to the approved branding and shared workflows.

This brings local implementation and verification to approximately **98%**.
The remaining gap is external release readiness: physical iPhone/Android
checks, release signing and asset links, APNs/FCM/camera/picker checks, live
payment/payout/carrier/messaging provider sandboxes and credentials, external
Sentry delivery, independent-host failover/rollback rehearsal and the owner's
separate push/deployment decision. No GitHub push, Coolify deployment,
production write or store submission was made.
