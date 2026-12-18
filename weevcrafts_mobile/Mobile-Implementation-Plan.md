# WeevCrafts mobile implementation plan

## Release outcome

Deliver a production Android and iOS app for Customer, Seller, Admin, Shipping Support, and Super Admin on the existing WeevCrafts Go backend. The chosen client stack is Expo React Native, TypeScript and Hermes, with an early physical-device performance gate. All five roles are part of the first release. This draft proposes workflows, API boundaries, release order and acceptance evidence. The chosen distribution is one public WeevCrafts app for all five roles, with one store listing for each platform. First release requires full parity with every supported website workflow for all five roles, using native mobile workspaces and the current Go business rules. The [parity matrix](./Website-Parity-Matrix.md) sets the inventory and acceptance method.

## Architecture

```mermaid
flowchart LR
    M[Android and iOS apps] -->|HTTPS JSON| T[Go mobile API contracts]
    W[Storefront and web portals] --> WT[Go web and existing API transports]
    T --> S[Shared Go application services]
    WT --> S
    S --> DB[(PostgreSQL business data)]
    S --> R[(Redis sessions and job transport)]
    S --> P[Private media and provider adapters]
    P --> G[Razorpay and Shiprocket]
    G -->|Verified provider events| S
    S --> N[Native notification delivery]
    N --> M
```

The Go server owns identity, permissions, cart and checkout decisions, stock, order state, payment capture, package events, refunds, ledgers and audits. The mobile client opens the official Razorpay payment UI with server-issued order details, then reads order status from Go. The production app continues to deploy from the Website repository’s `main` checkout through Coolify. Deploy compatible API changes before app builds that rely on them, and use isolated staging data, credentials, push, storage and provider settings. [Backend architecture](../../Downloads/Website/docs/architecture.md) · [Deployment setup](../../Downloads/Website/README.md)

### Proposed mobile code structure

| Boundary | Responsibility |
| --- | --- |
| `app/` | Expo Router entry points, public shopping stack and role workspaces. Signed-out entry, recovery, deep-link dispatch, navigation state. |
| `src/features/` | Shopping, account, orders, seller, staff support, fulfillment, finance and security screens. Each feature owns its screen state and actions. |
| `src/api/` and `src/session/` | Generated OpenAPI types, one request client, stable error handling, auth and cache partitions. Explicit request deadlines, cancellation, and idempotency. |
| `src/ui/` and `src/theme/` | Tokens adapted from the web brand, UI primitives, accessible forms, data and status displays, loading and error states. |
| `src/platform/` | Payment, push, link, upload and secure storage adaptations with minimal platform-specific code. |
| `tests/` | Role-based journeys, UI and contract tests, performance fixtures and smoke scripts. |

Use TypeScript strict mode, Expo Router and TypeScript OpenAPI generation, with a small query cache such as TanStack Query for remote state. Use platform credential storage through Expo SecureStore, Expo Image for catalog images and Expo Notifications for native push handling. Use React state for screen inputs. Add local persistence only where a specific flow needs it. Pin Expo SDK, React Native, Node, package manager and native modules after the Razorpay, notifications and links checks. Use the package lockfile and release profiles for reproducible builds. [Expo Hermes](https://docs.expo.dev/guides/using-hermes/) · [Expo SecureStore](https://docs.expo.dev/versions/latest/sdk/securestore/) · [Expo development builds](https://docs.expo.dev/develop/development-builds/faq/)

## Mobile experience

Keep product photography and maker information prominent. Adapt the current forest, cream and muted clay palette and Playfair Display/DM Sans type to native tokens. Use native navigation, system back gestures, keyboard insets and safe areas on both OSes. For checkout, retain Delivery address → Review and pay with a collapsible seller-grouped summary and form values preserved on Back. For guided fulfillment, show the server’s next required task, readiness and action effects. Review screen structure, field labels and important states before building out the full inventory. [Brand standards](../../Downloads/Website/DESIGN.md) · [UX contract](../../Downloads/Website/UX-CONTRACT.md)

- **Customer navigation.** Proposed Browse, Search, Saved, Cart and Account destinations. Product detail shows variants, availability, seller information, price, delivery estimate and returns policy near the buying action. Orders show payment status separately from each seller package, along with next actions, receipts, invoices and support.
- **Seller navigation.** Proposed Overview, Orders, Catalog, Support and Account. Surface tasks that are due today, draft and moderation status, stock warnings and shipment exceptions. Order detail can open seller-owned parcels, labels, slips, pickup status and earnings references.
- **Company navigation.** Open on the assigned role’s queue or overview. Show counters and filters that match user decisions. Use list and detail screens instead of squeezing desktop tables into a phone. For audit, finance and account actions, show the record, exact effect, identity, confirmation and audit reason before submission where the existing flow requires them.
- **Every screen state.** Design loading, empty, stale, denied, offline, retryable failure, conflict, success and session-expired states as applicable. Preserve form progress where local storage is appropriate. Announce validation failures and focus the relevant control. Test large system type, screen readers, contrast, reduced motion, touch size, narrow screens, tablet widths and long labels. Avoid loading high-resolution images until the product gallery needs them. [React Native accessibility](https://reactnative.dev/docs/accessibility) · [Expo Image](https://docs.expo.dev/versions/latest/sdk/image/)

### Representative workflows and release evidence

| Role | Screens and actions to cover | Minimum acceptance journey |
| --- | --- | --- |
| Customer | Browse and search, filters, categories, catalog and variants, wishlist, cart edits, saved addresses, verification and recovery, quotes, payment, order history, tracking, invoices, cancellation/returns where eligible, reviews, account privacy and support. | Browse as a guest, sign in, edit a basket, buy across two eligible sellers, reopen a pending or paid order, inspect separate packages, request support or an eligible return, and find account deletion. |
| Seller | Overview and approvals, product drafts and publication workflow, media upload and reordering, variants and inventory, fulfillment, accept/reject, packing, package allocations, carrier labels, manifests and pickup changes, support confirmations, returns status and earnings. | Update stock, edit a listing with a photo, accept and pack an owned order into parcels, retrieve carrier evidence and reply to an owned request. A second seller’s order is denied. |
| Admin | Review sellers/products/reviews, support cases, private seller confirmations, delivery exceptions, returns inspection and refund review, existing payment reviews and settlement workflow. | Work an order exception through verified evidence, separate customer and seller conversations, and use the existing approval controls from two authorized accounts where needed. |
| Shipping Support | Support queue, private coordination if permitted, tracking evidence, courier follow-up, issue handoff and delivery coordination within its current role. | Find the relevant order, record carrier follow-up, hand the case off to Admin and receive server denial for finance, account and catalog actions. |
| Super Admin | Company operations plus directory, account assignment, revocation, audit, configured settings, invoice and product tax setup, pickup mapping and checkout readiness. | Apply an approved role change with the existing guardrails, verify session revocation, inspect audit evidence, and complete guided readiness checks with valid staging data. |

Full parity includes supported high-impact writes, bulk tools, exports and settings in their existing role boundaries. For mobile bulk actions, use a selection mode, a preview with limits and eligibility, and a result screen that can recover from an interrupted request. Per-role acceptance includes older orders and current records. Use the [parity matrix](./Website-Parity-Matrix.md) to expand these representative cases. The existing procedures define who may act, the evidence required and the permitted next state. [Role operations](../../Downloads/Website/docs/four-role-workflow.md) · [Operations handbook](../../Downloads/Website/docs/operations-handbook.md) · [Fulfillment contract](../../Downloads/Website/docs/marketplace-fulfillment.md)

## Go API integration

Create a feature-to-route inventory against the actual Go mux, handlers, service calls and OpenAPI contract. For each operation record actor, data ownership, request/response, stable error, current web behavior, rollout order and per-platform evidence. Each verified, currently supported workflow is part of the first release. Update OpenAPI before generating the app client. Reuse working JSON endpoints after staging contract tests. Pull business checks shared by HTML and JSON behind the same Go service when they are currently close to the web handler.

| Area | Source evidence | Planned work |
| --- | --- | --- |
| Catalog and search | Product listing/detail and search routes are registered. | Verify variant, media, availability, filter, cursor and delivery fields. Add a mobile read model only where the current API is missing fields or brings too much data. |
| Account | Registration, login, logout, verification, password reset and a current-session route exist. Current session returns an authenticated flag. | Design native session start/renew/revoke and identity/capability reads. Verify recovery via links and public role assignment. Add profile and address APIs as needed. |
| Cart and order | Catalog, cart read/add, wishlist, checkout intents/quote/submit and order/payment operations exist. | Reuse current account-scoped cart and guest merge rules. Provide native changes, removal and move-to-wishlist where available. Verify sign-in and cross-device continuity. Normalize status and conflicts, and extend order responses for packages, invoices, returns, review eligibility and support as needed. |
| Seller | Existing JSON routes cover media and product draft helpers. Operational pages and actions use web flows. | Verify reuse for photo upload and drafts. Add seller-scoped product/inventory and operation queries or commands as needed. Add resumable user-facing upload recovery without bypassing backend finalization. |
| Company | Existing role portals, operational queues and form commands. | Add role-scoped JSON lists, details and actions for all supported web workflows. Preserve ownership, scope, evidence, locking, idempotency, concurrency and audit rules. |
| Privacy and push | Privacy APIs exist. Browser push registration is tied to browser tokens. | Verify the full deletion workflow including request control and retained data. Add native installation registration, revocation and delivery for selected events. |

Source evidence: [Current router](../../Downloads/Website/cmd/website/main.go) · [Existing OpenAPI](../../Downloads/Website/docs/api/openapi.yaml) · [Backend architecture](../../Downloads/Website/docs/architecture.md) · [Current API handlers](../../Downloads/Website/internal/transport/api/handler.go)

### Request behavior

- Use resource-specific DTOs with only authorized fields. Use stable IDs, cursor pagination, limits, integer minor currency units and timestamp formats. Localize formatting at display time. For sensitive transitions, supply the current revision where the workflow uses one. Return a stable machine code, human-safe message, field errors or a request identifier as appropriate. Keep browser response compatibility during rollout.
- Distinguish unauthenticated, unauthorized, stale/rejected, rate-limited, provider-pending and feature-unavailable outcomes. Keep status transitions, price quotes, capacity, carrier facts and employee privileges authoritative on the server.
- Make repeatable writes use operation keys tied to the actor, action and request data where provider safety or duplicates matter. Retry safe reads within deadlines with jitter or Retry-After. After a lost write response, restore status by existing order, action or operation ID before the user retries. Serialize token refresh on the client and handle revocation throughout.
- Adopt additive changes while app versions coexist. Publish a contract compatibility matrix by app version and backend revision. Feature flags control when a screen is offered, alongside API authorization. Introduce advanced changes under a new version only when a compatible contract cannot express them.

### Example from checkout through fulfillment

1. The customer starts from the current cart. Go validates items and saved address, quotes serviceability, applies tax and shipping, and returns the authoritative total and quote or intent details. A changed quote reopens review before payment.
2. The app submits the checkout intent once with its request key. Go applies the existing publication and checkout gates, reserves stock and returns the pending marketplace order and provider order information.
3. Razorpay UI collects payment. On return, cancellation, connection loss or app restart, the app opens the known marketplace order and reads its state. A client success is shown as pending while Go awaits verified capture. The verified server flow is what marks the paid order.
4. Go exposes each seller’s authorized order and each package’s current state. The seller can accept, pack, and trigger the existing authorized carrier workflow. The customer sees available tracking, invoices and permitted next actions. Shipping Support sees the case context its role may access.
5. A return or refund follows the same provider, policy, evidence and settlement controls as the website. A failed or uncertain provider submission is investigated or reconciled through the existing workflow. [Razorpay integration](../../Downloads/Website/docs/razorpay-integration.md) · [Marketplace fulfillment](../../Downloads/Website/docs/marketplace-fulfillment.md)

## Identity, data protection and device behavior

- **Native sign-in proposal.** Prefer a revocable native session with short-lived access credentials and a renewable device-scoped credential behind the existing identity and session checks. Store the renewable credential in OS secure storage and access credentials in memory when feasible. Verify logout, device revocation, account suspension and role change against the backend’s current revocation epoch. Preserving current web cookie/CSRF behavior is a requirement. Verify the native contract on physical devices before committing to token details.
- **Role and ownership.** Go resolves current role and owner on each protected request. Link routing and the visible workspace use server-provided identity/capabilities for display. Recheck sensitive actions in the same transaction as their state change where required. Protect the last active Super Admin and the existing seller approval and role guards. Carry over the current staff authentication policy, including the documented Admin and Super Admin MFA exception, and retain all existing confirmation and approval steps. Any new step-up requirement needs a separate owner decision. Include account recovery, session revocation and lost-device support in launch testing.
- **Sensitive evidence.** Use private, explicitly authorized upload/download flows for bank evidence, support attachments, invoices and labels where appropriate. Validate file semantics and size. Avoid logging identity payloads, credentials, proofs, raw push tokens, addresses or provider payment fields. Keep sensitive files out of persistent caches and prevent cross-account data on shared devices. Company finance keeps independent prep and approval, current revisions, unique bank reference, protected proof and audited transitions.
- **Offline.** Allow light caching for public browsing with timestamps and graceful fallback. Partition any private transient cache by user, role, build environment and current session. Clear it on sign-out/revocation. Keep payments, shipping bookings, refund decisions, role changes and payout writes online. Explain how to check the last recorded state after reconnect.
- **Push and links.** Register native installations to the authorized account, channel and environment. Use a generic notification body with a route reference. Resolve each detail with fresh server permission checks. Remove invalid or revoked registrations and respect preferences. Use iOS Universal Links and Android App Links for product and verified order/account routes. Open public links on the website where the app is unavailable. [Expo linking](https://docs.expo.dev/linking/overview/) · [Manual settlements](../../Downloads/Website/docs/api/manual-settlements.md) · [Privacy and retention](../../Downloads/Website/docs/privacy-retention.md) · [Role operations](../../Downloads/Website/docs/four-role-workflow.md)

## Delivery sequence

| Phase | Implementation work | Evidence to exit |
| --- | --- | --- |
| 0. Confirm scope and access | Freeze the Website baseline and enumerate all supported role actions for full native parity. Confirm existing staff policy, one-app reviewer setup, organization-owned store accounts, test phones, staging and provider credentials. Review brand assets and device targets. | Role/action inventory with sources and owners, accessible staging plan, assigned owners and time to test every role. |
| 1. Prove the stack | Pin Expo stack, provision development builds and implement a narrow signed device journey with catalog/queue scrolling, native sign-in and Razorpay sandbox return. | Android and iPhone can sign in, render correct scope, support a successful/failed payment return, and restore an order after app restart. Capture the performance baseline. |
| 2. Shared foundations | Set up app shell and tokens, API generation, session refresh and logout, role routing, build configs, validation/error handling, telemetry, image/cache limits, push and linking contracts. | Staging mock and real endpoints agree. Deep-link denial, token expiry, revocation, accessibility and shared cache isolation pass. |
| 3. Customer commerce | Ship catalog, saved items, cart/address, quotes and checkout, orders, receipts, tracking, account privacy, support, policy-eligible returns and reviews in staging. | Full signed sandbox purchase and failure recovery on both OSes. Historical order and price-change cases pass. |
| 4. Seller and operations | Build seller catalog and fulfillment actions, company and Shipping Support queues, case links, pending and historical states, and the finance/audit read views used by privileged actions. Parallel work follows stable contracts from phase 2. | Seller ownership isolation and approved Admin/Shipping Support/Super Admin read boundaries pass. Example order runs from customer purchase to seller parcel and company follow-up. |
| 5. Privileged actions | Complete refund, settlement, finance, bulk moderation, publication, role administration, settings and remaining supported writes. Integrate evidence, concurrency and audit tests. | Denied-role tests, duplicate and stale-request tests, current role changes, redacted logs, separate settlement actors and audited transitions pass. |
| 6. Harden and release | Run device and store testing, privacy disclosures/reviewer flows, signed staging candidate, rollout and recovery drills. Enable roles via approved gates with web continuity. | Release evidence lists exact Android/iOS artifacts and deployed Go SHA, all five role journeys, every supported action verified on both platforms, performance pass, approved store accounts and operational sign-off. |

Schedule from the screen/action and API inventory. Break down each workflow by mobile screens, Go API needs, provider behavior and evidence cost. Estimate expected and higher-risk effort separately, then use actual staffing to calculate calendar time. Budget for engineering and QA, cloud build usage, the device lab, store accounts, staging and observability. Assign owners for mobile and Go development, design, QA, provider accounts and store submissions. Account for the device spike and contract work on the critical path, then run role work in parallel where dependencies allow. Start developer enrollment and test-device access early. The action count, staffing, duration and costs are pending the phase 0 estimate.

## Performance gate

The stack choice stands if the app satisfies the agreed performance budget and reliability tests on physical devices. Record the results for a lower-end Android, a midrange Android, the oldest supported iPhone and a current iPhone. Instrument process start, first interactive UI, first catalog data, queue scrolling, memory growth and checkout return. Run cached/uncached and weak-network tests. Keep target and network/provider time separate.

Use the comparison’s initial targets to design the test harness: p95 cold start to responsive UI within 2.5 seconds using cached or fixture-backed data, at least 95% of frames meeting their refresh deadline in the catalog and queue scripts, and zero crashes or OS kills on those journeys. Calibrate device/asset choices, memory and download budgets on the first signed build. Tune thumbnails, eager SDK loading, initial route work, list windowing, query payloads and image cache before blaming the framework. If a critical flow still misses due to a demonstrated framework constraint, test that flow in an equivalent Flutter slice. [Detailed test protocol](./Expo-React-Native-vs-Flutter.md)

## QA, builds and release

### Quality gates

- **Go checks.** Contract tests for actual routes and generated clients, application and integration tests for permissions and lifecycle, database migration checks, duplicate/out-of-order webhook and settlement action tests, existing Go tests and relevant browser regressions. Verify private evidence and cross-seller/five-role access in an isolated database. Keep previous mobile release compatibility during backend deployment.
- **Mobile checks.** Run lint, typecheck, unit/component tests, role navigation tests and native end-to-end checks on signed builds. Cover font scaling, screen readers, no-data/loading, keyboard and motion, low storage or memory, loss of service, session revocation, old app build, low bandwidth and relaunch. Validate payment app switching and notification reception on actual phones.
- **Operational rehearsal.** Rehearse delayed capture, priced item changes, one seller’s decline, shipping booking uncertainty, package status updates, partial refund, settlement evidence privacy and payout confirmation with fixtures. Compare order and audit records across the app and website. Verify no duplicate commerce changes and preserve availability of historical records. [Existing release checklist](../../Downloads/Website/docs/release-checklist.md)

### Distribution and store review

Ship one public app from one source codebase, with one production Android application ID and one production iOS bundle ID. Use one listing on each store. Standard sign-in directs all five existing roles to their own workspace. Public registration creates Customer accounts. Existing account administration controls role assignment.

1. **Guest and signed-in starts.** A guest opens Browse and can sign in from Account or a purchase step. After authentication, the app reads the account’s role and permitted workspace from Go. Restore an incoming route or prior screen only after that identity check succeeds. Unauthorized links route to an access message and a permitted destination.
2. **Role changes and shared devices.** On logout, expiry, suspension or role change, drop the prior navigation stack, revoke or remove that session’s push registration, and clear local account-scoped state. A fresh sign-in establishes the workspace again. Validate exits for a seller or operator using the same phone as a Customer.
3. **Review access.** Describe role-based features explicitly in App Store Connect and Play Console. Provide reusable review credentials and a short walkthrough for each of the five roles. Give Admin and Super Admin reviewers separate seeded identities where a financial flow needs two actors. Use an isolated review environment or approved equivalent that runs identical authorization against sample records. Keep review accounts away from live records, credentials, and payment, shipping and banking actions. Confirm the method with the store and test it end to end in the submission build. [Apple review guidelines](https://developer.apple.com/app-store/review/guidelines/) · [Google Play reviewer access](https://support.google.com/googleplay/android-developer/answer/15748846)
4. **Protected requests.** Test direct API denial from a signed-out or customer session, seller horizontal isolation, and Shipping Support’s narrower access. Build metadata, link routing and cached capabilities can shape navigation. User credentials, current roles, ownership and transaction-level checks govern data access and actions.

### Production sequence

1. Use separate development, preview and production profiles with organization-owned signing keys, service accounts, version counters, build IDs and approved native configuration. Keep live credentials in the responsible backend or signing store. Record source SHA, app build number, backend contract revision and staged provider configuration.
2. Prepare store metadata, icons, screenshots, privacy and support links, rating and disclosures. Exercise the documented review access for all five roles in the exact signed build before submission.
3. Verify that the physical-goods checkout meets store payment policy. Implement in-app account deletion initiation and the Play web link for account creation flows. Validate actual data behavior and vendor disclosures before submission. Check platform target requirements and signing expectations at release time. [Apple review rules](https://developer.apple.com/app-store/review/guidelines/) · [Google Play payment rules](https://support.google.com/googleplay/android-developer/answer/9858738) · [Apple account deletion](https://developer.apple.com/help/app-review/guideline-reference/5-1-1-account-deletion/) · [Google account deletion](https://support.google.com/googleplay/android-developer/answer/13327111)
4. Roll out compatible Go APIs from Website `main` and verify the exact running revision, migrations and `/health/ready`. Validate the existing publication and checkout controls. Test signed builds via TestFlight and Play testing before controlled role rollout and public listing availability.
5. Watch crash and ANR rate, API latency, denied/expired sessions, payment pending recovery, duplicate-action rejection, provider and shipping job queues, and push delivery failures. Use redacted request IDs and role/build aggregates so support can investigate without exposing account or order details.
6. If an app release fails, pause the store rollout, disable the affected capability on the server if necessary and retain compatible reads. Use a reviewed compatible JS update only where approved and appropriate for the native runtime. Ship a signed replacement for native changes. Revert compatible backend code if needed, preserve data and reconciliation workers, and verify the running SHA again. [Expo runtime compatibility](https://docs.expo.dev/eas-update/runtime-versions/) · [Website release checklist](../../Downloads/Website/docs/release-checklist.md)

## Launch prerequisites

- Confirm supported Android/iOS and baseline devices, stage/test accounts and provider access, exact reviewer isolation, privacy copy, store owners and measurement thresholds.
- Confirm supported paths against the recorded Website revision and agree the implementation estimate from the action/API inventory. Verify current business release gates in the deployed Go revision.
- Capture signed Android/iOS performance, each parity result, and Go readiness evidence before releasing.
