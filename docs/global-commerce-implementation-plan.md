# WeevCrafts India and US commerce implementation plan

Status: local implementation in progress on `main`. This document records the
owner decisions from the implementation discussion, the fourteen delivery
phases, current evidence, and the dependencies that still require provider or
legal decisions. It does not authorize a GitHub push, deployment, store
submission, or production write.

## Settled product decisions

- Seller subscriptions remain free.
- Platform commission is hidden from seller-facing flows for new orders. The
  commission schema, rules, reports, and historical ledger fields remain for
  administration and future commercial models. New-order resolution must return
  zero when the platform policy is disabled.
- Customers pay the quoted delivery amount by default. Super Admin may create
  promotional shipping exceptions. The earlier “WeevCrafts pays the first
  ₹100” model is not active.
- India remains the seller and fulfilment origin for the first international
  launch. The initial foreign customer market is the United States.
- Country defaults from the request context, with an explicit customer country
  selector and saved preference taking priority. Currency display and payment
  currency will be selectable, with the country currency as the default.
- US checkout is DDP. Delivery, import duties, and taxes must be collected at
  checkout and shown as separate, auditable line items before payment.
- US fulfilment is hybrid. WeevCrafts may consolidate or hand off a shipment,
  while the seller remains responsible for an approved export purchase price.
- Sellers become eligible for the Indian handover payment after WeevCrafts
  verifies the product handover in India.
- US change-of-mind returns are disabled initially. Damage or defect claims
  require photographs, with video preferred. Super Admin approves the customer
  choice of refund, replacement, or other resolution and decides whether a
  physical return is economically justified.
- US customers may cancel until `Ready to ship`, except for customised products.
- US retail prices receive an automatic recommendation and require Super Admin
  approval. The recommendation must include exchange rate, payment fee, DDP
  cost, fulfilment cost, risk reserve, and seller export purchase price.
- A financially verified seller mistake recovers only the affected product's
  approved purchase price.
- The US catalogue is open to all sellers, with individual product approval for
  US listing.

## Fourteen implementation phases

| Phase | Scope and acceptance | Current state |
| --- | --- | --- |
| 1. Baseline and release controls | Freeze the local `main` checkout, map Go, web, Expo, database, provider, role, and shared-data impacts. Use disposable Docker volumes and synthetic fixtures. | **Passed locally**. Docker, browser, role, storage, search, mail, Redis, and monitoring checks pass. |
| 2. Commission policy | Add an explicit disabled policy that overrides product, seller, category, and fallback rules. Keep historical snapshots and admin controls. Hide seller-facing rate language while preserving audit fields. | **Implemented and tested**. Migration `0123_commission_policy.sql`, zero-fee quote/ledger tests, and seller copy changes are present. |
| 3. Delivery funding and promotions | Make the customer-paid delivery quote authoritative. Keep shipping-support fields for compatibility and allow Super Admin promotions through existing coupon/promotion controls. | **Implemented and tested**. Shipping support contributes zero by default and customer totals retain the quoted delivery amount. |
| 4. Country and address contract | Add country-aware addresses, India PIN validation, US ZIP validation, supported-country errors, country-aware quote APIs, and web/mobile parity. | **Implemented and tested**. `IN` and `US` are supported and other countries fail closed. |
| 5. US DDP checkout | Add a US delivery quote, confirmed DDP state, duty/tax/shipping line-item model, cancellation rules, and customer-facing explanation. | **Implemented locally and fail-closed for live use**. Approved USD listing prices, locked local FX conversion, configured DDP components, immutable order pricing components, web/mobile DDP presentation, and unapproved-listing rejection are covered by integration tests. Non-local US checkout remains blocked until reviewed duty/tax, importer-of-record, FX and carrier inputs are enabled. |
| 6. Payment provider routing | Keep Razorpay for India where approved. Add a provider-neutral router and a PayPal or equivalent US adapter with order creation, approval, capture, refund, webhook, idempotency, and recovery tests. | **Local provider contract implemented and production-gated**. PayPal now has local order/capture/refund, signed-fixture webhook translation, read-only capture reconciliation, dedicated `/webhooks/paypal` routing, and provider-neutral tests. Live PayPal's official webhook-signature API, credentials, browser SDK approval flow, and production reconciliation remain external gates. |
| 7. Currency and FX | Add quote currency, payment currency, exchange-rate source, rate lock, minor-unit handling, refund currency, seller settlement currency, and a visible conversion disclosure. | **Implemented with approved defaults and production gates**. The default FX source is Open Exchange Rates, rates are reviewed and locked per quote/order, USD is the customer payment/display currency for US checkout, and seller settlement remains INR. Live API credentials, refresh scheduling, refund reconciliation and production rate monitoring remain external gates. |
| 8. US catalogue and pricing | Add per-product US approval, export purchase price, HS code, origin, dimensions, materials, restricted-item flags, delivery promise, and approved USD retail price. Keep products hidden from the US catalogue until approved. | **Implemented local foundation and workflow**. Per-product schema, seller save form, required dimensions/customs/restriction/delivery metadata, dedicated `customization_required` flag, Super Admin approval/rejection queue, country-aware web/mobile search, approved USD price projection, and an audited server-side retail recommendation endpoint/workflow are present. Live USD publication and external restriction validation remain open. |
| 9. Hybrid fulfilment and seller settlement | Model seller handover, verification, consolidation or direct dispatch, tracking, exception ownership, purchase-price payment, returns reserve, and seller mistake recovery. | **Implemented local foundation and workflow**. US checkout requires approved export metadata, creates a seller handover record, and the Super Admin web/mobile controls verify handover, update carrier/tracking status with strict transitions, record exceptions, and keep seller-payout eligibility separate. Carrier execution, payout dispatch and exception automation remain open. |
| 10. US returns and cancellation | Enforce no change-of-mind returns, evidence requirements, Super Admin decisioning, recovery-value return decisions, custom-product cancellation exceptions, and customer status messages. | **Implemented locally and tested**. US change-of-mind claims are rejected server-side, custom-product cancellation is blocked, photo/video evidence is supported, and mobile US order detail explains DDP and claim requirements. Super Admin now persists recovery value, estimated return shipping cost, physical-return-required decision, and decision reason; approved no-return refund/credit paths are covered by PostgreSQL integration tests. |
| 11. Super Admin controls | Provide easy controls for commission enablement, domestic and US delivery fees, DDP components, country enablement, FX source, provider routing, US product approval, price approval, return decisions, and emergency kill switches. | **Implemented locally for international launch controls**. The web and Expo Super Admin international-commerce surfaces now read/save audited US enablement, emergency stop, PayPal routing, Open Exchange Rates source, Zonos guaranteed DDP, INR seller settlement, and DDP component controls through a role-scoped API and PostgreSQL table. Return decision controls remain in the existing marketplace workflow; live provider/tax values still require external integration approval. |
| 12. Customer, seller, and mobile UX | Preserve the approved brand and shared workflows. Make country, currency, duties, delivery dates, seller earnings, evidence upload, and approval states clear and accessible across server-rendered web and Expo clients. | **Locally implemented for available contracts**. Web and mobile country contracts, localized copy, checkout feedback, seller fee copy, role-scoped international listing/handover APIs, seller export-listing screens, Super Admin approval/handover screens, and US DDP/claim guidance are updated. Full US payment, trusted FX, live DDP components, and carrier-backed status await external/provider work. |
| 13. SEO, acquisition, performance, and security | Add country-aware canonical URLs and metadata, US catalogue sitemap rules, analytics consent boundaries, Cloudflare country hints with explicit override, rate limiting, fraud controls, observability, capacity budgets, and cost controls. | **Implemented locally and production-gated**. India/US canonical and `hreflang` alternates, approved-US sitemap entries, Cloudflare low-trust detection with explicit overrides, analytics preview suppression, bounded rate limiting, payment-review holds, fixed-cardinality HTTP/payment/search/DB/shipping metrics, and Docker capacity/monitoring checks are covered. External fraud scoring, live Sentry/provider dashboards, and production SEO crawl/Search Console verification remain operational gates. |
| 14. Full local release gate | Run generated-code checks, Go tests, mobile tests, Docker browser matrices, PG17 and PG18 integration, mixed baskets, historical orders, payment recovery, refunds, returns, settlement, accessibility, rollback, and native checks against the same local stack. | **Core gate passed locally**. The current candidate passed `go test ./...`, `go vet ./...`, templ/CSS/asset checks, mobile typecheck/lint and 28 tests, plus Docker PG17/PG18 integration and 11-table restore comparisons covering the new US DDP/USD checkout paths. Physical device checks and real provider sandboxes remain blocked. |

## Technical work sequence after the current checkpoint

1. Connect a trusted FX source and make the approved display/payment currency
   choice explicit in web, mobile, quote, payment, refund and seller settlement
   screens. Store the locked rate and provider minor-unit amounts immutably.
2. Connect a DDP tax/duty source and importer-of-record workflow. Replace the
   current zero duty/tax/brokerage placeholders with reviewed components while
   keeping the customer total immutable after payment intent creation.
3. Complete a provider capability registry. Route India and US payment creation,
   approval, capture, refund, webhook verification, and reconciliation by
   country and currency. Keep a local deterministic fake for Docker and never
   call a live provider from QA.
4. Finish the US listing review UI and seller export form over the implemented
   listing API. The server now calculates and audits a recommendation from the
   approved export purchase price, FX, payment fee, DDP, fulfilment and risk
   components; Super Admin approval remains required before publication.
5. Connect carrier execution and payout dispatch to the implemented
   international fulfilment state machine. Keep customer delivery status and
   seller payout status separate so a carrier delay cannot release the wrong
   funds.
6. Extend US returns, cancellation, evidence, and support screens across web and
   mobile as live support requirements evolve. The local claim workflow now
   records the Super Admin's recovery-value versus return-cost decision; live
   carrier/refund notifications remain provider-dependent.
7. Keep Cloudflare country hints as a low-trust default only. Explicit customer
   choice, saved address, and checkout address override the hint, and the
   server validates country and currency against the order address. Public
   catalogue pages now expose India/US alternates and the sitemap only exposes
   approved US listings.
8. Run the complete local gate again from a clean Docker build, inspect rendered
   web and mobile states at narrow and wide sizes, then prepare a release record
   for owner review. Keep push and deployment as separate later approvals.

## Verification matrix

- Go: `go test ./...`, `go vet ./...`, templ generation check, API contract
  generation, migration checks, payment router tests, quote tests, and SQL
  integration tests.
- Docker: `bash scripts/phase0.sh up`, `seed`, and `verify` with isolated
  PostgreSQL, Redis, Garage, Mailpit, Meilisearch, Chromium, and WebKit.
- PostgreSQL compatibility: core and extended integration suites on PostgreSQL
  17 and 18, including mixed baskets, historical orders, cancellation, booking
  recovery, WhatsApp isolation, payment recovery, refunds, seller earnings,
  settlement holds, support notifications, and restore hashing.
- Mobile: `npm run typecheck` and `npm run test` in `weevcrafts_mobile`, plus
  generated schema drift and web/mobile contract checks.
- UX: keyboard, narrow viewport, accessibility, empty, loading, failure,
  evidence upload, long-address, currency, DDP, and role-denial states.
- External checks: live PayPal/Razorpay, carrier, tax, Sentry, APNs/FCM, and
  physical-device checks remain separate and are marked blocked until approved
  credentials, safe sandboxes, and devices are available.

## Settled provider and commerce defaults

The approved local defaults are Razorpay for India, PayPal for US payments,
Open Exchange Rates for reviewed FX, Zonos Guaranteed Landed Cost for DDP, and
INR seller settlement. US customers may display and pay in USD while seller
earnings remain recorded in INR. The product model now has a dedicated
`customization_required` field; the legacy product-type check remains as a
backward-compatible fallback.

The remaining decisions are operational rather than architectural: provision
and verify provider credentials, configure the FX refresh/monitoring job,
complete the Zonos importer-of-record and legal review, and approve the live
carrier/payout dispatch policy. These are intentionally not enabled by local
QA or by this implementation.
