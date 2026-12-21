# WeevCrafts mobile

Android and iOS client for the WeevCrafts Go marketplace. It uses the website catalog and account credentials, with native workspaces for customers, sellers, shipping support, admins and super admins.

The Go website and API live in the parent directory. Read [the release plan](../docs/phased-release-plan.md) before testing. Web and native clients share one backend.

## Run the app

1. Install Node 24 and run `npm ci` in this folder.
2. For local QA, use the [isolated Docker stack](../docs/phase-0-local-baseline.md). Set `EXPO_PUBLIC_API_URL=http://127.0.0.1:19080` in a private .env.local. Preview and production both use live services. Keep synthetic data and mutations local.
3. Run `npm run check` and `npm test` during implementation. Defer native builds and platform exports until all phases are implemented.
4. At final verification, run both development clients against the local stack. Use adb reverse for Android. Verify native integrations on physical devices before release.

The Expo web target helps inspect layout. Its browser must be able to reach the configured API origin with applicable cross-origin policy. The deployed Go API and app use native HTTPS on Android and iOS. Browser QA can use a local fixture and native QA can use the real configured backend.

## Checks

- `npm run check` runs TypeScript and Expo ESLint.
- `npm test` tests catalog parsing, pagination, role permissions, session validation and authenticated API requests with isolated HTTP fixtures.
- `npm run api:generate` regenerates client types from the Website checkout’s `docs/api/openapi.yaml`. Run it from this folder and keep the generated types in sync with the contract.
- `npx expo export --platform all` creates client bundles for compatibility checks. Signed device builds are a separate milestone.

## Catalog preview verification

The [catalog concept](./design/catalog-concept.png) informed the catalog, search and product detail layouts. The built-in browser preview used a local read-only replay of the public catalog. Direct read-only requests separately verified matching catalog and product-detail records in the current Go API.

At 390 pixels, the preview showed two equal-width product tiles, no horizontal overflow, the cream/forest/clay palette, Playfair headings and DM Sans text, and a 48-pixel search control. Browser keyboard checks covered search, an empty result, clear, price sort, opening a product and returning to the results. Product names, photography, long descriptions and availability come from the catalog, and the detail screen displays metadata provided by the current API. Android and iOS Hermes bundle export is separate from installing a signed build and running it on-device.


## Implementation scope

The accepted [implementation plan](./Mobile-Implementation-Plan.md) and [parity matrix](./Website-Parity-Matrix.md) track the complete five-role release. Open Account in the app and sign in with a website username or email. The mobile API returns the assigned role. Guests can browse. Customers can manage their signed-in bag, check delivery and savings, and see their orders. Sellers can view fulfillment and test carton fit. Company roles can view the queues and records their role permits.

The app session is held in memory. Reopening the app after its process closes requires signing in again. Website links open the configured origin in the browser, where checkout, payment and the full operational workflows use their own web session. On a physical phone, a local backend must be reachable at the computer’s LAN address.

The [Phase 0 baseline](./Phase-0-Implementation-Baseline.md) records staging isolation and cross-client cases.
