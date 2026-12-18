# WeevCrafts mobile app

Plan a professional Android and iOS app for the WeevCrafts marketplace. Both apps will use the same Go backend as the website so customers and marketplace staff can work with the same accounts, products and orders where their roles permit.

The owner accepted the plan and authorized implementation on 4 December 2026.

## In scope

- Design native mobile screens and interactions that carry over WeevCrafts’ visual identity. Plan for accessible navigation, clear checkout and order status, and reliable behavior on weak connections.
- Reuse the marketplace’s existing Go services and add mobile API contracts where a workflow needs them. Keep PostgreSQL and Redis behind the backend. The current website and role portals continue to use the same service.
- Deliver a detailed plan for screens, backend integration, implementation phases, testing on both platforms, and store release. The first release has full website parity for Customer, Seller, Admin, Shipping Support, and Super Admin.

## First release role coverage

The Go backend assigns one role to each account and enforces current role and record ownership. Sign-in opens that account’s workspace on mobile. Every supported website workflow must be completable on Android and iOS within the same role, ownership, and business rules. The [parity matrix](./Website-Parity-Matrix.md) defines how the team will enumerate and verify those actions.

| Role | Representative native workflows |
| --- | --- |
| Customer | Browse and search, wishlist, cart, Razorpay checkout, orders and package tracking, invoices, returns, reviews, support, and privacy. |
| Seller | Listing, media and inventory work, accept and pack orders, allocate parcels, handle labels and pickups, view returns and earnings, and reply to support. |
| Admin | Seller, product and review queues, customer support, delivery exceptions, returns, refunds, and the existing finance controls. |
| Shipping Support | Work assigned support and delivery queues, coordinate couriers, and record follow-up within the narrower server permissions. |
| Super Admin | Company operations plus accounts and roles, audit, settings, and verified seller, tax, pickup and checkout readiness setup. |

All five roles use the same public WeevCrafts app, with one App Store listing and one Google Play listing. A common sign-in opens the workspace assigned by Go. Public registration creates Customer accounts. Authorized company workflows create or assign staff roles. Go checks current role, record access and session revocation on protected requests. Provider credentials, payment confirmation, booking state and ledger decisions stay on the backend. [Role operations](../../Downloads/Website/docs/four-role-workflow.md) · [Fulfillment](../../Downloads/Website/docs/marketplace-fulfillment.md) · [Manual settlements](../../Downloads/Website/docs/api/manual-settlements.md)

## Chosen stack

Use Expo, React Native and TypeScript for one Android and iOS codebase. Use Expo Router for navigation, an OpenAPI-typed client for Go API requests, and Expo Build for signed builds on both platforms. This fits a Windows-based workflow with local Android testing and cloud iOS builds. Use the physical-device performance gate to validate catalog and queue scrolling, startup, memory, and Razorpay recovery on both platforms. Keep the same Go checkout and payment confirmation flow. [Expo Build](https://docs.expo.dev/build/introduction/) · [Razorpay SDKs](https://razorpay.com/integrations/)

The existing JSON contract covers catalog, search, cart, wishlist, checkout and orders. Seller product media and draft utilities also have JSON routes. Many operational surfaces use HTML form handlers, so map them to authenticated JSON endpoints that call the same Go business rules. Plan a native session and identity contract that preserves current role and session revocation. Verify web checkout, orders, provider reconciliation, and staff permissions alongside the new API. [WeevCrafts README](../../Downloads/Website/README.md) · [OpenAPI contract](../../Downloads/Website/docs/api/openapi.yaml) · [Role operations](../../Downloads/Website/docs/four-role-workflow.md)

## Framework comparison

[Expo React Native vs. Flutter](./Expo-React-Native-vs-Flutter.md) compares performance, SDKs, native UI, accessibility, maintainability, and release operations. Expo React Native with a performance gate is the chosen approach. Flutter remains a candidate for an equivalent benchmark if a critical target remains unmet due to a demonstrated framework constraint.

## Implementation plan

The [detailed implementation plan](./Mobile-Implementation-Plan.md) covers the five role workspaces, Go API work, performance gate, build and release sequence, verification and recovery. The first release includes native treatment of bulk tools, financial approvals, user and role administration, and supported platform settings. The plan carries over current account and cart behavior and records launch prerequisites for verification.

## Implementation kickoff

The [Phase 0 baseline](./Phase-0-Implementation-Baseline.md) records the shared brand and native navigation, cross-client behavior, isolated staging sequence, and remaining prerequisite checks. The existing production website stays on its established release process.


The [first implementation slice](./README.md) includes the Expo project, native catalog screens and the Go catalog API contract. TypeScript, lint, API tests, browser preview and bundle export provide the initial evidence. Signed phone testing and the full five-role implementation remain in progress.

## Launch prerequisites

- Verify the Website revision, device/OS floor, the measured performance budget, usable staging accounts and stores, current app-review requirements, live provider readiness and owner-approved policies. Scope requires native parity on both platforms. The action inventory, estimates and release evidence will establish the remaining implementation effort and rollout date.
- Carry over current staff authentication policy and approval rules. Treat changes to those rules as separate owner decisions. Verify guest cart merge and signed-in cart continuity against the existing Go implementation.
