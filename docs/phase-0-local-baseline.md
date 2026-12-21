# Phase 0 · WeevCrafts local release rehearsal

18–19 December 2026 · **HOLD** · local implementation on main, initially based on `5b2d814b387f772c761211b2b2f513a592465c95`. Uncommitted changes are separate from the deployed revision. Preserve the approved brand, layout and interactions. No intermediate GitHub push, staging release, remote build, OTA or store submission. Only one authorized push after every phase and a clean combined rerun. See [plan](phased-release-plan.md) and [verification record](phase-verification-template.md).

On 19 December local main, remote main (read with git ls-remote) and the running storefront had advanced to `c377e4ca1fc50678589185a4fa75cda874685ba6`. The change touched only the MSG91 WhatsApp adapter and its tests. Read-only inspection confirmed image `sha256:b838eda9ceff904b0db94c2926a8763ea4324e513362d060a6cef90753edc5f9` was running and ready. The cause of that deployment was not verified. No Phase 0 work was pushed or deployed. Evidence below is revision-specific.

## Access inventory

| Scope | Evidence and limitations |
| --- | --- |
| Hostinger and SSH | Signed-in VPS dashboard and successful pinned-host SSH inspection. Ubuntu 24.04, KVM 2, two CPUs, 7.8 GiB usable RAM, 96 GiB root disk with about 80 GiB available. No server writes requested. |
| Coolify | Internal read-only inspection over SSH, no separate browser login needed for inventory. Coolify 4.7.12. Storefront configured for Dockerfile, main, HEAD and **automatic deployment enabled**. On 18 December the live container reported the SHA above, healthy and ready. Image ID `sha256:7b0d4d1b5b9037049ec0fa1f18f4eb32c6ad3210d25b0ec388b9d48297982b7b`. No guarantee of immutable artifact promotion from HEAD. Control auto-deploy before any final push. |
| Backups | Daily Coolify PostgreSQL schedule and two successful execution records. VPS encrypted database and media service reported successful completion on 17 December. A successful job is not proof of production restoration. No live backup contents retrieved. |
| Production dependencies | PostgreSQL 18 and Redis services observed alongside Coolify's own dependencies. RustFS and Meilisearch present. A staging storage resource exists. No separate staging storefront identified. Local PostgreSQL 17 and Garage match repository defaults. Include PostgreSQL 18 and RustFS compatibility tests before final approval. |
| GitHub | Active CLI identity reported repository read access, no push or admin rights. Git transport can use another identity. Verify authorized write identity before final release. No write test. Local launch workflow changed to manual main-only jobs. Existing readiness schedule unchanged. Hosted workflow behavior cannot be verified until the final push. |
| Cloudflare | Account dashboard contains weevcrafts.com. DNS records, cache behavior, TLS and WAF rule audit remain to be verified. |
| Sentry | Signed-in organization weevcrafts. Project filter listed weevcrafts-server and weevcrafts-frontend. No visible mobile project. Confirm project administration, quota, alert recipients, build token and mobile project in Phase 1. |
| Firebase | Browser and CLI access confirmed. Existing project includes Android, Apple and web registrations. Owner permits shared production Firebase. Local Docker app receives no production Firebase credentials. Native configuration references the existing project. No live user creation or push delivery tests. |
| Resend | Both weevcrafts.com and mail.weevcrafts.com shown as verified. No live mail sent. |
| Commerce and messages | Production configuration names present for Razorpay, Shiprocket and MSG91. Shiprocket mode live. WhatsApp mode MSG91, enable flag false. No provider console login or sandbox payment, booking or delivery verified. No keys copied. |
| Mobile | Android SDK and emulator, Xcode 26.5, iOS simulator runtimes, CocoaPods, Java 17 and one local signing identity observed. Signing authority and store account rights unverified. Neither physical device is currently available. |

## Reproduction

Use the repository root, a local Docker Desktop context with Compose supporting !override and !reset, Go, Node 24, installed root dependencies and Playwright browsers. Start with a fresh isolated project. Only the Caddy gateway publishes a port, on loopback 19080. The app and data services stay on the internal network. Dependencies are internal only. No normal project reset or global cleanup is needed.

```sh
bash scripts/phase0.sh check
bash scripts/phase0.sh up
bash scripts/phase0.sh seed
bash scripts/phase0.sh verify
bash scripts/phase0-integration.sh
bash scripts/phase0-integration.sh
node --test weevcrafts_mobile/tests/*.test.mjs
bash scripts/phase0.sh status
bash scripts/phase0.sh stop
```

The runner ignores the normal environment file and uses project-specific volumes. Seed only the synthetic QA stack. The seed uses a disposable demo password that must never be logged or reused. Never run the seed command directly with shared database settings. The integration script creates its own random loopback PostgreSQL container, applies migrations, exercises targeted cross-role, cart, checkout, payment and search scenarios, restores a dump into a separate database and compares counts. Each invocation starts fresh. Rerun it twice.

Browser results are stored under ignored `.tmp/phase0/run-*/`. The mobile API test uses the actual TypeScript client from Node and a separate browser session. This does not verify the native UI. Inspect screenshots manually. Load samples are diagnostic only. Keep temporary build and QA data out of release artifacts.

For local native builds, use a clean copy of weevcrafts_mobile, Node 24, the committed lockfile and Expo prebuild. Set EXPO_PUBLIC_API_URL explicitly for the local packager and app. Use http://127.0.0.1:19080 on iOS simulator and on Android with an emulator-specific adb reverse mapping for tcp:19080. Never expose the database. The EAS development profile is loopback only. **Preview and production both point to live services by owner decision**. Do not run automated mutations through those profiles. Avoid installing over an existing user build. Only synthetic local identities are allowed in these tests.

## Current local run on c377e4c

The local root Dockerfile build produced image `sha256:c4a955c59139251930bde360de428f969db602cb7a13c2beb74f727482807f0c`. The QA image and production image differ. The running QA app reported the expected revision. The new guard rejected the previous revision before browser interactions. The runner also checks the running image against the local tag. A matching HEAD cannot establish the identity of uncommitted files, so rebuild after edits and rerun on the final clean commit.

- **PASSED**. The MSG91 adapter tests ran locally. TypeScript checks and Expo lint passed in the temporary mobile copy. No SMS or WhatsApp delivery attempted.
- **PASSED**. The refreshed QA stack reused the existing synthetic fixture. PostgreSQL, Redis, Garage write/read/delete, Mailpit HTTP and the Meilisearch product index (12 documents) passed. The existing Playwright test for the mobile homepage loading only its own banner passed.
- **PASSED**. Chromium and WebKit each checked home, catalog, product detail, empty cart, sign in and empty results at 320, 390, 768 and 1440 px. All 48 samples had zero document overflow. Tab moved focus away from the body on each route at desktop width. The first WebKit launch timed out after 90 seconds. The retry passed with a 180 second launch allowance.
- **PASSED**. For each engine, the actual mobile TypeScript client authenticated independently of the browser, added a unit, matched cart ID, subtotal and line quantity against the web session, confirmed the product rendered and restored the previous quantity. Native runtime and full checkout are separate open checks.
- **Visual exception**. I inspected the signed desktop Chromium cart and the WebKit home and empty cart at 320 px and product detail at 390 px. At 390 × 844 the fixed purchase bar partly covered the stock label on the first screen of Indigo Everyday Tote. The center of the label was obscured at scroll position 0 and visible at 260 px. Recheck on actual phones before changing spacing. No design change was made.
- **Evidence**. Local folders `.tmp/phase0/run-1797655936340` (Chromium) and `.tmp/phase0/run-1797655958091` (WebKit) hold results.json, viewport screenshots and signed-cart.jpg. Compare WebKit detail-390.jpg and stock-scroll.jpg. These ignored artifacts stay on this Mac. The QA services were stopped after testing, preserving the isolated volumes. Use the runner to bring them up again.

## Earlier evidence and exceptions

- **PASSED on 5b2d814**. Docker Desktop could not publish directly from an internal network. Adding a fixed upstream gateway restored local access while keeping the app isolated. Readiness reported PostgreSQL and Redis ready. The fixture contained 23 users, 12 products and 8 orders. Meilisearch indexed 12 products. The storage probe wrote, fetched, compared and deleted a test object. Mailpit returned HTTP 200. The database recorded 105 migrations and 34 completed jobs.
- **PASSED on 5b2d814**. Two runs against fresh PostgreSQL 17 containers each passed 15 targeted Go tests without skips. Coverage included role isolation, CSRF, guest cart merge, shared quotes, changed prices, suspended sellers, search, payment retries, webhook idempotency and reconciliation. Each restore matched four table counts. This is a partial rehearsal. It does not establish recovery of production data or media.
- **Chromium on 5b2d814**. Local evidence in `.tmp/phase0/run-1797615713487` contains 24 captures with zero document overflow plus a signed cart capture. I reviewed the homepage at 390 and 1440 px, detail and login at 320 px, and populated and empty listings at 390 px. The existing green and cream theme, photography, header and primary controls remained legible in these samples. The category strip shows a partial next tile on narrow screens. Check swipe and keyboard reachability in the full review. No brand or layout changes.
- **Mobile 1.0.0, iOS build 4**. Eight Node tests passed. Android and iOS prebuild succeeded in a temporary copy. Android now specifies the package matching the checked-in Firebase registration. The first Android build lost its Gradle daemon. The first iOS build stopped without a completion result. Real-device verification is **BLOCKED** for both platforms.
- **NOT TESTED**. Full role and provider flows, all browser states, full keyboard and touch coverage, simulator and device acceptance, production-equivalent storage and database recovery, and final candidate verification remain open. Repeat both complete runs with clean fixtures before sign-off.

## Release hold

Record physical-device results later. Confirm authorized promotion controls, repeat visual acceptance and run the full integrated matrix before the final release. A local gate never authorizes a push.
