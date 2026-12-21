# WeevCrafts phased implementation and release plan

Prepared 18 December 2026 against main at `5b2d814b387f772c761211b2b2f513a592465c95`. This is a proposed sequence. Phase 0 has started. See the [local baseline record](phase-0-local-baseline.md) and [current progress](local-phase-progress.md). Confirm environment and decision details before the relevant work. The live site may be on another revision.

## Release policy

**19 December owner update.** The owner requested one early, isolated Android QA APK for hands-on testing. Keep it separate from the installed app and log locally. The owner wants standalone access to the production site with account and shopping features enabled for personal use. Agent checks on production remain read-only. Use Docker for test writes. This exception does not release the candidate or replace final verification on both platforms. Otherwise, defer Android and iOS builds, platform exports, and native runtime checks to the end of all phases. Continue independent local work with Docker, browser checks and mobile static and unit tests. The combined final gate still requires both native clients against the same Docker stack, including physical devices for native integrations. This overrides earlier per-phase build instructions below. No GitHub push.

Preserve the existing Go, templ, Tailwind, JavaScript, PostgreSQL, Redis and Expo applications. Keep one authoritative marketplace. Reuse the existing seller, customer and operations workflows. Every local phase has a defined user outcome, a local proof, a rollback and a named approver. A phase can contain multiple independently verified local changes. Never bundle unrelated features merely to close a phase.

Use [AGENTS.md](../AGENTS.md), [release and recovery checklist](release-checklist.md), [mobile parity matrix](../weevcrafts_mobile/Website-Parity-Matrix.md), [UX contract](../UX-CONTRACT.md) and [operations handbook](operations-handbook.md). Resolve historical paths against this checkout. Use [one evidence record](phase-verification-template.md) per candidate and keep secrets and private screenshots outside Git.

### Owner decisions and local checkpoints

**One final push after all nine phases.** Each phase ends with local verification only. Keep local commits on main and a local backup of unreleased work. No intermediate pushes, remote builds, staging deploys, production deploys, OTA updates or store submissions. Use local Xcode and Android builds against Docker, including a physical iPhone and Android phone for native integrations. Sentry uses the existing organization with three projects for backend, browser and mobile.

**Phase 0 clarification.** Preserve current branding and design. The owner has no separate test Firebase project or staging API and approves the existing production services for direct checks. Use the live origin for read-only inspection and existing Firebase configuration where required. Keep synthetic data, write paths, failures and test deliveries on local substitutes. The production preview profile is a live client. Never use it for the mutation suite. Android and iOS hardware tests remain required and blocked until phones are available. These decisions supersede the initial staging assumptions below.

### Repeat locally for every phase

1. Identify the exact baseline. Save the current web image digest and commit, schema, storefront revision, active flags, API fixtures and supported mobile builds. Capture equivalent before screenshots and user journeys. Confirm backup restoration in isolation before data changes.
2. Define affected roles, acceptance tests, compatibility impact, non-goals and rollback. Work in the existing main checkout. Preserve unrelated changes. Introduce additive interfaces and flags defaulting to current behavior. Never double-write financial actions to compare implementations.
3. Run local tests and the full local Docker journey below. Review before/after visuals on desktop, mobile web, Android and iOS. Verify the rollback locally. Any missing required evidence stops promotion. Fix and repeat against the changed candidate.
4. Record local evidence and review the visual differences. Keep the candidate local and proceed to the next phase only when its required checks pass. A phase pass never authorizes a push.

### Combined release only after Phase 8

1. Confirm every phase is implemented and locally verified. Resolve blocked items and any conditional scope explicitly with the owner. Fetch origin/main and compare history without rewriting published work. Reconcile any drift, freeze the final candidate and run the entire local Docker, web, Android and iOS suite again from a clean build. Include upgrades from the prior schema, physical-device integrations, rollback rehearsal and a final side-by-side visual review.
2. Present a consolidated record with all phase results and exact candidate SHA. Only then make one authorized push to origin/main. Check actual GitHub and Coolify triggers before an authorized push. When possible promote an immutable tested image. If Coolify rebuilds, pin inputs, record both digests and verify the rebuilt artifact against the approved revision before directing traffic to it. Never assume two builds are identical.
3. After that final push and separate deployment approval, verify deployment controls before promoting directly to the approved production origin. Recheck HTTPS, native signing and release attribution. Use local substitutes for provider callbacks. No public customer or live payment tests.
4. Release compatible server changes first, keep new features off, then validate web and signed native clients. Roll out to internal accounts before broader availability. Enable shared changes only when both clients can handle them. Keep old binaries functional during store review. No forced upgrades as a substitute for compatibility.
5. Verify live SHA, digest, migration, readiness, page/asset version, API and read-only smoke results. Record Android and iOS builds, distribution and store approval separately. Watch errors, checkout outcomes, queues and latency at launch, after 30 minutes and next day. Immediately pause on inconsistent totals, duplicate effects, incorrect access or exposed data. Compare other metrics with the agreed baseline. Disable the feature first, restore prior content or compatible image if needed, then recheck. Preserve financial history and reconcile provider state before retrying. Close the release only after recording results and outstanding risks.

## Phase 0 · Release controls and reproducible local baseline

**Owner roles** — engineering, QA and the person controlling Coolify. **Dependency** — none. **Output** — a repeatable release rehearsal without product changes.

- [ ] **0A · Inventory and deployment lock.** Record production and staging identities, scheduled jobs, DNS routes, current backups, restoration procedure, web/mobile versions and provider modes. Confirm which Coolify resources build main, GitHub App triggers, webhooks, external automation, branch protection and any EAS submission/update triggers. Check whether Coolify can pin the tested commit. If it only deploys latest main, freeze promotion when main moves and reverify.
- [ ] **0B · CI policy.** At review, `.github/workflows/launch-checks.yml` triggers on push to main and pull requests. GitHub reported deletion and non-fast-forward protection and no required status checks. Hook listing lacked permission. Recheck before changing anything. Proposed change after approval is manual [workflow_dispatch](https://docs.github.com/en/actions/how-tos/manage-workflow-runs/manually-run-a-workflow) with a main-only guard. Preserve the jobs and local equivalents. Keep `production-readiness.yml` scheduled every five minutes and manually runnable. Keep manual Coolify promotion independent. Validate YAML and trigger behavior locally. Only after the single final push verify that no launch run or deployment was triggered. Prove manual dispatch then. Do not push the workflow change until auto-deploy is controlled.
- [ ] **0C · Local stack.** Create a QA Compose override and one repeatable runner with explicit project name, unique image tags and ports, disposable project-scoped volumes, sanitized environment and outbound restrictions. The base [Compose file](../compose.yaml) fixes loopback ports, references an external Firebase credentials volume and uses a shared local app image tag. Override all three. Inspect resolved settings without printing secret values. Build the root Dockerfile with source revision. Start PostgreSQL 17, Redis 7, Meilisearch, Garage/init, app and Mailpit. Verify dependencies individually, readiness, media reads/writes, index freshness and background work. Use deterministic test-only accounts and data. Never reset the user's normal stack, seed production or use a broad volume cleanup.
- [ ] **0D · Mobile isolation.** Preview and production currently share the public API origin in [eas.json](../weevcrafts_mobile/eas.json). Keep local tests pinned to the Docker origin. Treat preview as live and exclude it from automated QA. Android emulator uses a host bridge, iOS simulator can use host loopback, physical phones need a controlled reachable development endpoint. Keep production HTTPS policy strict. Never expose database or admin ports to the LAN.
- [ ] **0E · Baseline.** Execute the local matrix below twice with a clean fixture. Compare browser and device screenshots against accepted designs. Seed a known empty campaign, stale quote, suspended seller and interrupted payment. Document existing defects as reproducible tests. A known failure remains visible and blocks the affected release. Phase 0 is an internal baseline and does not require a production push.

**Exit** — isolated runner proven, previous data intact, visual evidence captured, rollback rehearsed, target and trigger policy confirmed. If blocked, continue independent documentation and local repairs without promotion.

## Phase 1 · Sentry and operational visibility

**Dependency** — 0C and 0D. **Verify locally in sequence** — Go service, browser, then Expo. Local mock collection is possible before external access.

- [ ] **1A · Data and cost policy.** Use the existing Sentry organization. Confirm region, quota and slugs for three separate backend, browser and mobile projects with environment and platform tags. Separate test and production routing. Default to disabled without configuration. Start with errors only. No session replay, profiling, user tracking or performance tracing by default. Limit noisy repeats and alert on quota use. Keep a per-surface off switch.
- [ ] **1B · Go.** Integrate [sentry-go](https://docs.sentry.io/platforms/go/) with existing recovery middleware, request IDs, provider adapters and workers. Capture unexpected panics, actionable server errors, exhausted retries and failed reconciliation once. Preserve existing HTTP responses and transaction behavior. Tag normalized route, service, release SHA, environment and coarse failure class. Keep sends asynchronous and shutdown flushing bounded. Avoid reporting expected validation, user cancellations or normal permission denials as crashes.
- [ ] **1C · Browser.** Add a pinned browser SDK through the existing asset pipeline. Cover uncaught exceptions, rejected promises and selected checkout failures across storefront and role portals. Preserve CSP, allow only approved ingestion destinations and avoid duplicate initialization during partial page updates. Keep source maps private and associate them with the exact minified assets.
- [ ] **1D · Expo.** Follow [Expo Sentry guidance](https://docs.expo.dev/guides/using-sentry/). Verify SDK compatibility with the locked Expo version and native plugins. Initialize once at the root, add error boundaries and sanitized navigation labels. Associate app version, build, platform and any update ID with matching JS maps, iOS symbols and Android mapping files. Restrict upload tokens to build secrets. Rebuild native clients when native dependencies change.
- [ ] **1E · Privacy and proof.** Apply an allowlist before transmission and server-side scrubbing. Strip headers, cookies, bearer tokens, URLs with IDs or queries, emails, addresses, phone numbers, OTPs, payment signatures, provider bodies, form data, attachments and raw SQL parameters. Inspect exception messages and breadcrumbs too. See [Sentry data scrubbing](https://docs.sentry.io/platforms/react-native/data-management/sensitive-data/). Use synthetic canaries in the local receiver. Test offline, timeout, quota and disabled monitoring during checkout. From local builds verify one readable stack per surface using approved synthetic events in the test environment of the existing organization, release/environment attribution, grouping, alert routing and absence of canary data. No real customer event is needed.
- [ ] **1F · Operations.** Extend `internal/adapters/metrics/http.go` with bounded mobile route groups. Monitor checkout failures, webhook delay, refund backlog, worker age and provider availability alongside Sentry. Keep independent uptime monitoring. Agree alert recipients and escalation rules before enabling notifications.

**Exit** — local proof for all surfaces including symbolication before the final push. Recheck release attribution after deployment. Rollback disables collection independently, preserving application behavior.

## Phase 2 · Commerce correctness and trust

**Dependency** — Phase 0. Prepare fixtures locally if Sentry onboarding is pending. Keep Phase 1 open until verified. Track each fix separately.

- [ ] **2A · Campaigns.** Recheck the live audit findings in local fixtures. Gifts and metalwork previously returned zero results. Use the existing [Homepage draft and preview](storefront-editor.md) to pair accurate copy with stocked destinations. Add counts using actual catalog eligibility, publishing warnings, periodic checks after inventory and seller changes, and useful alternatives on empty pages. Cover stale caches, unpublished products and app links. Publish real content only after the final push and deployment approval. Restore the previous homepage release if needed.
- [ ] **2B · Payments.** Add a failing contract test for mobile My Orders resume in `src/features/workspace/customer.tsx` against `internal/transport/api/handler.go` and `PaymentIntent`. Reuse the existing saved order, return the proper public Razorpay key ID additively and describe intent creation pending/review states explicitly. Preserve server-owned amounts, signatures, authorization versus capture, replay protection and reconciliation. Simulate app termination, a lost response, out-of-order capture, cancellation, repeated callbacks, simultaneous retries and partial refunds. Require exactly one financial effect, inventory effect and consistent status across clients.
- [ ] **2C · Cart and identity.** Distinguish guest empty, unavailable and expired sessions. Verify the previous anonymous cart 401 against expected behavior. Restore sessions after reconnect, clear account-scoped data on logout and revalidate permissions on resume. Test cart merge and cross-client changes. Keep an expired account's private data hidden.
- [ ] **2D · Notifications.** Separate APNs and FCM tokens, retry registration safely, refresh tokens, revoke old sessions and validate deep-link destinations. Verify denied permissions, multiple devices, wrong-account taps and Android/iOS wording. Check email, SMS and WhatsApp template mappings, delivery deduplication, opt-outs and recipient isolation.

**Exit** — customer journeys and payment/stock ledger assertions pass. Roll back individual controls while retaining valid pending orders and reconciliation.

## Phase 3 · Shared contracts and release compatibility

**Dependency** — baseline and payment fixtures. **Owners** — API, web and mobile.

- [ ] Correct the mobile generator path to `../docs/api/openapi.yaml` relative to the mobile directory and pin tooling. Inventory actual routes including shared endpoints outside the mobile prefix. The audit found only quote and place documented under the mobile prefix. Cover bootstrap, auth, role capabilities, cart, quotes, order placement, payment resume, refunds, seller actions, operations and failures in priority order. Generate types and validate runtime data where responses are currently cast.
- [ ] Move duplicated eligibility and pricing reads from transport handlers into shared services incrementally. Compare old/new results on fixtures for seller suspensions, variants, media, campaign visibility and hidden categories. Preserve existing URLs, error codes, session and CSRF rules, idempotency and server-side authority. Test one read path before generalizing.
- [ ] Publish a versioned capabilities and storefront revision contract. Refresh on foreground or explicit refresh and after relevant mutations. Test old installed app with new backend, new app with missing optional fields and a rollback to the previous compatible server. Apply expand, backfill, verify and later cleanup for schema changes.
- [ ] Add mobile dependency install, typecheck, lint, tests, schema drift and both platform exports to the local runner and manual verification workflow. Validate Android package, signing, Firebase binding, verified links, iOS entitlements, push and build profiles. Update stale mobile README and parity links.

**Exit** — contract fixtures, old-client smoke and role-denial tests pass. Revert read paths via flags and keep additive schema until adoption is proven.

## Phase 4 · UI, accessibility and shared storefront

**Dependency** — stable content contract. **Choice** — preserve the existing premium craft identity. Approve each intentional visual change before release.

- [ ] **4A · Design system.** Inventory colors, fonts, spacing, radii, focus, iconography, loading and empty states. Generate existing CSS and TypeScript token values from a shared source with explicit platform overrides. Establish an unchanged baseline before harmonizing background and text colors. Keep native navigation and gestures.
- [ ] **4B · Discovery.** Align ordered navigation, category eligibility, campaign image variants, both hero actions, maker directory and deep-link routing. Distinguish unpublished content, loading and failure. Avoid stale default slides. Support native maker browsing, profiles, collections, location, craft techniques, follows and new arrivals.
- [ ] **4C · Shopping.** Test shorter phone hero and compact controls, earlier product visibility, sticky filters, active chips, saved scroll position, availability, wishlist feedback and helpful alternatives. Improve gallery clearance, variant affordances, dimensions, materials, maker origin, delivery and return clarity. Preserve checkout address and review state after errors.
- [ ] **4D · Accessibility.** Remove duplicate skip links, check keyboard focus after drawer and partial-page updates, error announcements, text contrast, zoom, dynamic type, reduced motion, touch spacing, safe areas, sticky bars and software keyboards. Include dense seller/admin queues, dialogs, file upload and long Indian names, addresses and rupee amounts.

**Exit** — side-by-side screenshots and same-data journeys accepted. Track product opens, search exits and checkout completion. Restore prior templates, tokens or published revision per change.

## Phase 5 · Performance and reliability

**Dependency** — Phase 1 measurements and Phase 3 correctness tests. Establish the baseline in Phase 0. Each optimization is a separate experiment.

| Work item | Implementation and verification | Rollback |
| --- | --- | --- |
| 5A · Startup | Add optional compact bootstrap. In the audit, featured products used 9,649 of 11,685 uncompressed bytes and the screen separately queried search. Avoid unnecessary DB work, request eight maker previews and page larger lists. Measure actual encoded bytes, calls and first usable grid. | Keep original response and switch clients back. |
| 5B · Checkout | Trace DB pool acquisition and courier wait in checkout_quote.go. If warranted, release the connection before external calls and revalidate cart, stock, plan, price, credit, coupon, PIN and policy in a short transaction. Simulate stale quotes and carrier delays. | Switch to original quotation path. |
| 5C · SQL and discovery | Rank cumulative query costs, inspect representative read plans in isolation, compare count/page/facet work, index overhead, keyset pagination and stable ordering. Verify Redis revision invalidation, Meilisearch lag, rebuild and PostgreSQL fallback. Never cache private sessions publicly. | Revert query selection, retain compatible indexes until safe cleanup. |
| 5D · Jobs | Measure dispatch duplication, claim lock wait, retries and oldest job. If justified, separate dispatch with recoverable ownership. Simulate worker loss, stream loss and provider delays. Maintain PostgreSQL as source of truth. | Restore original dispatcher and reconcile outstanding IDs before retry. |
| 5E · Delivery and UI | Inspect fonts, blocking CSS/JS, image sizes, derivative fallback and immutable asset caching. Verify Cloudflare excludes private HTML, API, checkout and authenticated media. Test purge and previous asset compatibility. | Restore cache rules and asset manifest. |
| 5F · Capacity | Measure CPU, heap, GC, disk, pool waits, saturation and Redis memory under mix of checkout and operations. Budget connections for workers and deployment overlap. Change one limit at a time. | Restore recorded defaults and replica count. |

Use synthetic typical and peak catalogs with concentrated sellers and multi-seller orders. Compare identical hardware and datasets, cold and warm caches, five-minute warmup and repeated 15-minute steady runs. Start at a safe local rate and ramp against observed demand only in isolation. Record requests offered/completed, drops, p50/p95/p99, errors, resource cost and monetary invariants. No production load tests. Proposed web p75 targets are LCP ≤ 2.5 s, INP ≤ 200 ms and CLS ≤ 0.1 per [Web Vitals](https://web.dev/articles/vitals). Record native startup, frozen frames and crash-free sessions separately. Accept measurable improvement with no functional or material tail-latency regression. Do not extrapolate capacity from historical local tests.

## Phase 6 · Role workspaces and provider operations

**Dependency** — contracts, role verification and baseline telemetry. Deliver independent slices across web and native.

- [ ] **Seller.** Extend readiness with direct remediation for invoice, pickup, variants, parcel and product eligibility. Add listing quality checks, bulk stock preview, low-stock indicators, packaging guidance, performance and return insights, settlement breakdowns and onboarding progress. Test partial failures, stale edits and access to another seller's records. Measure time to first purchasable listing.
- [ ] **Shipping Support.** Group delayed, pickup, NDR and RTO events by shipment, prioritize by age and next action, expose authorized communication history, escalation deadlines and courier comparisons. Simulate duplicate tracking, rescheduling and multi-package returns. Measure overdue cases and resolution time.
- [ ] **Admin and Super Admin.** Extend existing workspaces with campaign health, seller exceptions, refund age, reconciliation, settlement discrepancies, integration/queue health, client release visibility and audited feature controls. Preserve role separation, stale revision rejection and independent settlement approval. Test denied direct API access and same actor on two devices.
- [ ] **Provider operations.** Compare application records with sandbox responses, validate recipient allowlists, failure classification, idempotent retries, provider outage states, storage privacy and notification delivery. Include Resend bounces, MSG91 and WhatsApp template handling. Avoid accidental live SMS, charges, shipments or refunds.

**Exit** — each local action passes allowed and denied paths, audited outcomes and mobile comparisons. Disable new views individually and retain operational history.

## Phase 7 · Growth experiments

**Dependency** — reliable discovery and sufficient approved stock. Prioritize by measured opportunity. Confirm product scope before each experiment.

1. Curated gift finder by occasion, budget and serviceable date. Verify all filters, empty fallback and server-confirmed delivery. Measure product opens and add-to-cart.
2. Recently viewed products, useful alternatives, product comparison and opt-in stock/maker alerts. Respect privacy settings, history deletion, account change, duplicate sends and unsubscribe. Measure repeat visits and opt-outs.
3. Introduce regional language support based on demand and reviewed translations. Test search, truncation, currency, screen readers and policy consistency in each language.
4. Evaluate personalization and inventory forecasting only when enough representative history exists. Compare against curated recommendations and simple stock thresholds. Keep a fallback and remove experiments with no demonstrated benefit.

## Phase 8 · Resilience and scaling

Backups and initial restore checks start in Phase 0. Later rehearse full recovery for PostgreSQL, media, secrets, Redis session loss and index rebuild on a separate host. Agree maximum tolerable data loss and recovery time with the owner. Validate restored balances, order counts, object hashes and permissions. Test interrupted migrations and old/new application overlap. Add replicas or dedicated workers only after measured saturation and a verified capacity budget. Demonstrate loss of one instance without duplicate side effects, then rehearse returning to the previous topology.

## Local proof required for every candidate

| Layer | Checks and evidence |
| --- | --- |
| Identity and build | Record clean SHA or exact working diff and file hashes. Revalidate committed candidate. Use pinned toolchain and lockfiles, root Dockerfile, asset build, generated templ/sqlc drift, architecture boundary, Go vet and tests. Verify mandatory database tests actually ran. |
| Harness | Use the existing [launch workflow](../.github/workflows/launch-checks.yml) for commands and fixture prerequisites. Prepare separate finance and projection databases, Redis and provider fakes. Some Playwright configs use special fixture servers or fixed ports. Confirm the target before running them and repeat the critical flows against the actual Docker app. |
| Browser | Run relevant package UI/UX scripts, Chromium and WebKit Playwright suites covering storefront, account recovery, delivery, checkout, Razorpay recovery, seller, finance, fulfillment and cross-role cases. Exercise a blank database and populated synthetic data separately. |
| Native | From weevcrafts_mobile run clean install, npm run check, npm test and both exports. Run actual Android and iOS test builds against the same Docker services. Verify app background, cold launch, offline recovery, notifications and payment interruption. Use physical devices for provider-dependent capabilities. No production endpoint fallback. |
| Visual | Save before/after at 320, 390, 768 and 1440 CSS px plus small and large native screens. Review empty, loading, populated, long text, failure, keyboard and permission states. Inspect real screenshots, visible focus, touch, scroll, overlap, contrast and motion. Record reviewer and exceptions. Never blindly regenerate accepted baselines. |
| Cross-client | Start as guest, merge cart on login, change quantity on opposite client, resume, quote, change last-item stock, reject stale placement, pay once, pack, track, return, refund and settle with proper roles. Repeat key transitions in reverse. Assert matching server records, totals, permissions and timestamps after refresh. Test revoked access and session isolation. |
| Failure and recovery | Simulate timeouts, duplicate webhooks, provider rejection, cache loss, worker restart, stale index and telemetry outage. Confirm recovery and rollback, no financial duplicates or leaked data. Keep sensitive traces local and redact shared evidence. |

## Access and decisions by phase

Provide identifiers or private access through the approved secret manager, Coolify settings or build secrets. Never paste tokens, passwords, private keys, service-account files or payment secrets into chat. Read access suffices for the initial inventory.

| When | Details to confirm | Why |
| --- | --- | --- |
| 0 | VPS provider, host alias, CPU/RAM/disk, backup location, restore owner, Coolify app/environment names, build mode, branch, auto-deploy and rollback mechanism | Confirm actual deployment path and resource headroom. |
| 0 | GitHub workflow preference, Coolify GitHub App/webhook configuration, staging hostname and Cloudflare zone, DNS/proxy, SSL, cache and WAF rules | Separate pushing, checking, deployment and readiness. |
| 0–1 | Android/iOS release scope, device availability, EAS project and distribution profiles, signing owner, Firebase test project, Google sign-in, APNs and verified links | Prove isolated native testing and distribution. |
| 1 | Sentry hosting, organization, projects, region, quota, alert recipients, private DSN and build-token configuration locations | Control telemetry, symbol uploads, privacy and costs. |
| 2 | Razorpay test account and webhook setup, Shiprocket test options or approved fixtures, Resend test domain and recipients, MSG91 and Meta template status | Verify provider states without commercial side effects. |
| 0 and 5–8 | PostgreSQL, Redis, Meilisearch, storage provider and bucket aliases, current metrics, expected peaks, recovery objectives and escalation contacts | Validate performance and restoration safely. |

If a provider has no safe sandbox, use contract fixtures locally and report live verification separately. Mark required unavailable checks BLOCKED. Avoid paid upgrades or new infrastructure without a separate decision.
