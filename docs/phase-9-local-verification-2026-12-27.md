# Combined local implementation · verification record

Date: 27 December 2026
Candidate: dirty `main` working tree at `a2716f71da4542adfebc02aa88d0f26e94cd2afe`; latest disposable image manifest `sha256:2a5937c169824174a99a5de1de9076840eea676347cf8b6358a85e3bfaacf33e`
Release decision: **HOLD — local only; no GitHub push or deployment authorized**

This record covers the owner-approved nine-phase implementation pass. The
existing branding and Go/server-rendered + Expo stack were preserved.

## Implemented scope

- Financial correctness: settlement creation now uses the shared batch creator,
  transfer evidence records the actor and timestamp, and commission snapshots
  resolve product → seller → category → standard 15% with immutable source data.
- Payout automation: provider-neutral bank/UPI requests, verified recipient
  gating, Wednesday–Tuesday cap enforcement, idempotent local simulation,
  provider lookup-before-retry, delivery-hold rechecks and an audited paid
  transition are implemented. The RazorpayX HTTP adapter is contract-tested
  with separate payout credentials, signed lifecycle callbacks and
  deduplicated settlement reconciliation, but live dispatch remains disabled
  by default.
- Super Admin controls: typed product/seller exceptions (9–15% only), payout
  controls, emergency pause and configurable ₹10,000 weekly default cap.
- Customer trust: mobile order items now carry real IDs, package items expose
  item IDs, claim quantity/item/package selection is explicit, and opening OK
  cannot close a line until all remaining units are delivered.
- Customer/seller/admin parity: corrected mobile operations response handling
  and private download routes; added mobile payout-control and commission-
  exception screens without changing approved visual tokens.
- Languages: persisted EN/HI/TE preference for web and mobile profiles, secure
  guest fallback on mobile, public language catalogue, reviewed policy/FAQ copy
  for the mobile API and server-rendered shipping, size-guide, terms, privacy
  and FAQ pages, Telugu SEO language metadata, and reviewed Hindi/Telugu
  craft-term search aliases before both search backends. Server-rendered pages
  now emit the persisted `en-IN`, `hi-IN` or `te-IN` document locale. Seller
  operations dashboards and seller-authored content remain source-language
  content until terminology is approved.
- Delivery/deep links: lowest-cost shipping behavior remains intact; Android
  intent filters and the asset-links endpoint are present, with certificate
  fingerprint configuration still required for verified production links.
- Contracts: OpenAPI updated and generated mobile schema refreshed.

## Verification matrix

## Phase acceptance summary

| Phase | Local state | Current evidence or hold |
| --- | --- | --- |
| 0 · Reproducible baseline | PASSED locally | Disposable Compose stack, seeded fixtures, readiness, browser, storage and role checks |
| 1 · Operational visibility | PASSED locally / external hold | Sanitized disabled/duplicate/quota browser checks and Go recovery tests; live Sentry delivery remains unverified |
| 2 · Commerce correctness | PASSED locally | Payment recovery, checkout idempotency, returns, refunds, ledger and payout-hold integration suites |
| 3 · Shared contracts | PASSED locally | OpenAPI generation, mobile contract drift and web/mobile parity checks |
| 4 · UI/accessibility | PASSED locally / native partial | Responsive Chromium/WebKit journeys, locale document tests, iOS simulator render and authorized Android wireless-device render passed; iOS physical and native screen-reader review remain open |
| 5 · Performance/reliability | PASSED for isolated local browsing | Current 500-user cold/ramped Docker runs and restart recovery passed; production capacity is not inferred |
| 6 · Role/provider operations | PASSED locally / provider hold | Customer, Seller, Admin, Shipping Support and Super Admin checks pass; live payout/SMS/WhatsApp provider delivery remains gated |
| 7 · Growth/localization | PARTIAL | EN/HI/TE preference, starter copy, regional search aliases and INR formatting are implemented; reviewed long-form translation remains |
| 8 · Resilience/scaling | PASSED for local restore | PostgreSQL 17/18 restore digests, storage recovery and app restart passed; independent-host failover and rollback approval remain open |

| Check | Result | Evidence |
| --- | --- | --- |
| Go formatting, compile and unit/package tests | PASSED | `go test ./...`; `go vet ./...`; payout and commission tests included |
| Race-enabled payout callback/config tests | PASSED | `go test -race ./internal/adapters/razorpayx ./internal/transport/webhook ./internal/config` |
| Mobile typecheck and lint | PASSED | `npm run typecheck`; `npm run lint` via the contract check |
| Mobile tests | PASSED | 23/23 tests, including EN/HI/TE and INR fallback coverage |
| Mobile API contract/schema | PASSED | `scripts/check-mobile-contracts.sh`; generated schema matches OpenAPI |
| Templ generation/check | PASSED | `make templ-generate`, `make templ-check` |
| CSS check | PASSED | `make css-check` |
| Diff hygiene | PASSED | `git diff --check` |
| Isolated Docker migrations/readiness/storage/search/mail | PASSED | `bash scripts/phase0.sh up`, `seed`, `verify` on the current dirty checkout |
| Browser journeys and rendered visual review | PASSED | Chromium and WebKit home/catalog/detail/cart/login/empty, populated crafts/wellness filter discovery, direct 390px axe scans for home/Seller dashboard and `/privacy`, `/terms`, `/shipping`, `/faq`, plus web↔mobile cart parity on the current rebuilt checkout; latest evidence under `.tmp/phase0/run-1798393405828` and `.tmp/phase0/run-1798393413999` |
| PostgreSQL integration, payout path and restore | PASSED | `QA_EXTENDED=1` on PostgreSQL 17 and 18; all selected tests passed and both 11-table restore digests matched |
| Regional search discovery | PASSED | Hindi/Telugu alias unit test plus live QA API smoke for `చేనేత`, `साड़ी` and `साबुन` |
| Regional policy content | PASSED locally | Mobile policies accept `lang=en|hi|te` (live QA verified EN/HI/TE plus unsupported fallback); web policy/FAQ helpers render reviewed EN/HI/TE copy with English fallback; Go and mobile tests cover completeness |
| Application restart recovery | PASSED | Restarted only `weevqa-app-1` with seeded data; the complete Phase 0 verifier passed afterward |
| Isolated 500-user browsing load | PASSED | Cold burst and 90-second ramp both had zero errors and stayed below local percentile thresholds |
| Android native journey | PASSED locally | Debug APK built with Gradle, installed as isolated `com.weevcrafts.mobile.local` on the authorized wireless Android device, loaded Metro through an ADB reverse tunnel, rendered the home/catalog screen, and passed Explore navigation with no fatal/JS errors; production Play package was not overwritten |
| iOS native journey | PASSED on simulator / physical hold | Xcode Debug build installed on iPhone 17 simulator, bundled from Metro, connected to Docker at `127.0.0.1:19080`, and rendered the branded home/catalog screen; physical iPhone, APNs and camera/picker checks remain open |
| Provider-backed bank/UPI transfer | BLOCKED | RazorpayX create/lookup/webhook adapter and local settlement reconciliation tests pass, but no authorized credentials, recipient onboarding, IP allowlist or sandbox transfer were supplied; live dispatch remains gated |

## Outstanding approval/questions

1. Supply the authorized bank/UPI payout provider, recipient onboarding model,
   webhook secret, IP allowlist and sandbox credentials before enabling real
   automatic dispatch. The local adapter never moves money.
2. Supply the Android release SHA-256 signing fingerprint, then re-run
   asset-links verification and both physical-device deep-link journeys.
3. Complete the remaining release-gated checks: physical Android/iPhone
   journeys, the authorized provider sandbox and the rollback rehearsal. The
   current isolated 500-user cold burst and 90-second ramp both passed with no
   errors; this remains local browsing evidence, not production capacity proof.
4. Finish reviewed long-form Hindi/Telugu policy copy and expand the reviewed
   search glossary as catalog terminology grows. The current candidate now
   expands common Hindi/Telugu craft and category terms before both search
   backends, alongside persisted preferences, starter UI copy, navigation and
   regional INR formatting.

The candidate remains local and unpushed.

## Native simulator and wireless-device evidence · 27 December 2026

- iOS: `npx expo run:ios --device 'iPhone 17'` completed with Xcode build
  success (0 errors), installed the app, and rendered the branded home/catalog
  screen after Metro was started. The rendered screen showed the WeevCrafts
  header, search, hero, category rail, maker cards, product imagery and bottom
  navigation against the disposable Docker backend.
- Android: `./gradlew assembleDebug --no-daemon` completed successfully (530
  actionable tasks). A temporary debug-only application-id suffix and matching
  local Firebase client were used only to avoid overwriting the Play-installed
  `com.weevcrafts.mobile`; both temporary source-tree edits were reverted after
  the test. The isolated APK installed successfully on the authorized wireless
  `moto g85 5G`, loaded Metro through `adb reverse tcp:8081 tcp:8083`, rendered
  the home/catalog screen, and opened Explore with search, relevance/newest,
  filters, product cards, INR prices and ratings. The focused logcat scan found
  no fatal exception, AndroidRuntime crash or JavaScript error.
- The offline Pixel_4/Fast_Phone AVD processes were shut down at the owner's
  request. The wireless-device result is a local QA result, not a production
  release or store-signing validation. Android release SHA-256 asset-links
  verification, signed release build, push notifications and deep-link
  verification remain separate checks.

The temporary LAN proxy used for this check was local-only and was not committed
or deployed. The candidate remains local and unpushed.
