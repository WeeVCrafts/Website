# WeevCrafts shipping verification

**Initial local checkpoint** · Local main working tree based on `d6223ad` · 21 December 2026 IST. No release approval. Existing unrelated local work included in the build. Docker app image `sha256:b490975981ece7147c2c4a07aafe08407e5a9d1b047d2fc8f6d333b11cc8e81a`. Schema through additive migration 0110. No native build IDs.

## Shipping decisions and remaining dependencies

1. Group quantities by seller and verified pickup. Never combine different pickup locations into one physical parcel.
2. Compare safe consolidated and split plans using wrapped dimensions, gross weight, support, orientation constraints and available cartons. The bounded search cannot guarantee an optimal fit.
3. Sellers can maintain packaging on web and mobile. Real carton dimensions, tare, stock, material cost and wrapped measurements still require seller verification. No invented production defaults.
4. Basic parcel estimates remain available for legacy listings. Partially measured baskets keep unprofiled items separate from advanced packing. Missing required measurements and excessive advanced packing quantities return errors.
5. Rate plans before payment, show parcel contents, prices and estimates where known. Material costs are internal. No new customer fee.
6. Customers can request faster delivery by maker. A date-based request and a whole-order speed remain distinct choices. Existing clients can omit the maker selection.
7. Recheck the reviewed price and plan on placement. Reserve scarce cartons transactionally.
8. Revalidate paid bookings. Prefer the original eligible courier. A substitute must be provider-recommended, strictly cheaper and within the promised transit time. Otherwise stop for review. Reserve against the seller's total before air waybill assignment.
9. Retain per-parcel tracking, failed delivery and return-to-origin handling. Live multi-piece shipment support and Shiprocket Weight Freeze remain unverified and inactive in this work.
10. Allocate paid shipping after discounts across seller quotes. Refund only eligible cancelled shipping, constrained by prior refunds and dispatch state. Legacy incomplete allocations retain the order-level fallback.
11. Super Admin can record invoice, weight, return and credit lines by air waybill and unique statement reference. This is manual reconciliation. No provider statement feed, payout change or automatic collection.
12. Super Admin can review packaging coverage, missing costs, outstanding invoices, discrepancies and matched seller shipping results. Incomplete bills cannot establish a final margin.
13. Historical on-time performance breaks equal-price, equal-transit ties when both couriers have at least 30 tracked observations. This is courier-wide. It does not establish lane-specific performance or predict future delivery.

The 15% commission and ₹100 subsidy were outside this initial checkpoint. Before adoption, simulate net discounts, cancellations, courier adjustments and returns against representative orders. Apply any approved allowance once to combined standard freight and keep optional upgrades explicit.

## Local evidence

Synthetic PostgreSQL and Redis instances, local browser fixtures and the isolated weevqa stack. No real bookings, customer payments, production changes or external messages.

| Area | Checks |
| --- | --- |
| Quantities | Single unit, five identical units, five distinct products, three sellers, one seller with two pickups |
| Packing | Fragile item on sturdy base, unsupported stacking, separate items, unavailable stock, concurrent last carton, oversized or missing measurements, 33-unit advanced request |
| Quotes | Changed PIN, stale delivery selection, one maker expedited, unavailable provider, identical quote contract for web and mobile |
| Booking | Courier disappears, price rises, promise missed, cheaper eligible substitute, concurrent split budget, duplicate wake-up |
| Accounting | Seller cancellation, invoice replay and conflict, weight surcharge, RTO charge, credit and unauthorized seller access |
| Concurrency | 50 simultaneous local quotes for the same route and parcel shared one simulated courier call. This does not measure production capacity. |

Relevant tests live in shipping_controls_test.go, checkout_delivery_test.go, checkout_packing_test.go, plan_test.go, marketplace_worker_test.go, mobileapi/handler_test.go and tests/e2e/shipping-controls.spec.js.

- PASSED isolated Docker build and verification via `bash scripts/phase0.sh up` and `bash scripts/phase0.sh verify`. Readiness, Chromium and WebKit shopping pages, mobile-to-web cart and four-role checks passed.
- PASSED Go tests for packaging, Shiprocket adapter, commerce, API, mobile API and web handlers. PostgreSQL shipping, checkout, carton, packing, parcel, Shiprocket and freight selection passed against a fresh test database. Initial courier regression fixed and retested.
- PASSED mobile check and 19 Node tests. Two existing lint warnings in studio.tsx. No native rendering inferred.
- PASSED browser keyboard and width checks at 390 and 1440 pixels for seller and Super Admin. Locally inspected .tmp/shipping-{seller,super_admin}-{390,1440}.png. Customer keyboard test uses storefront scripts with simulated quotes.
- BLOCKED physical Android and iPhone verification. NOT TESTED native builds, live carrier statements, real seller measurements, live provider entitlements, restore rehearsal and production performance.

## Rollback and approval

Remain local. Before any promotion, verify the exact combined candidate, older clients, provider configuration and backup restoration. For rollback, pause assignments, reconcile outstanding reservations and external booking states, restore the preceding compatible application and retain migration 0110 and all statement entries. Never replay uncertain assignments blindly. Release owner approval is outstanding.

### Regression follow-up

The broader run found two failures. A courier at the same price was substituted when the original disappeared. The stricter rule now requires a lower price and the commerce suite passed on rerun. The refund fixture assumed that a return policy had already been published. It now explicitly models a versioned order before testing the legacy path. The refund, return policy and seller shipping refund selection passed on rerun. The complete PostgreSQL package was not repeated after this fixture-only correction. No production policy was modified.


## Combined release candidate after owner approval

The owner authorized this combined main push and its automatic deployment once available checks pass, with a one-time exception for the two unavailable phones. No app store, APK or OTA release is included. The candidate is the commit containing this record. The earlier image above is the pre-pricing checkpoint.

Migration 0111 sets the default marketplace commission to 15% of merchandise after item discounts. Existing category rules retain priority. Pending payments retain their prior rates. Future orders record the applicable rule and rate at checkout. The handling portion is a pricing allowance, with no separate customer fee.

For live Shiprocket checkout, apply the least of standard freight, ₹100 and 6% of discounted merchandise once across all sellers, rounded down to paise. The buyer pays any faster-service difference. A free-shipping coupon supersedes this allowance. The gross quote remains available for booking. The allowance is included in the total discount and excluded from the merchandise discount used for seller settlement. The refund ceiling uses the shipping actually collected. For ₹2,800 merchandise and ₹250 standard freight, the buyer pays ₹2,950.

The release checks cover Docker readiness and browser journeys, PostgreSQL, quote and placement agreement, seller fee snapshots, refunds, mobile contract generation, type checking, lint and unit tests. Compare the remote main SHA, Coolify queue and container revision, migrations, default rate and public health after push. Physical Android and iPhone checks remain blocked.

For rollback, pause new checkout and bookings, reconcile in-flight orders and revert the application with a reviewed follow-up migration for the default commission. Preserve order snapshots, freight records and shipping support allocations. Reverting the binary alone leaves the changed default in the database.

### Local verification of the combined application

The application at feb5f9f passed the Docker journeys in Chromium and WebKit, object storage checks, four shipping checks, 14 authenticated marketplace checks, 19 customer layout checks, 18 storefront checks, two fulfillment navigation checks and three finance checks. The delivery suite initially failed because ArrowDown and Enter left a native macOS select on its first option. This was reproduced on a plain select. Using the native keyboard shortcut F for Faster delivery passed all eight tests including placement, price and plan assertions. Only the test changed. Mobile schema compatibility, type checking and 19 unit tests passed. Lint has two existing warnings in studio.tsx.
