# WeevCrafts mobile

Android and iOS client for the WeevCrafts Go marketplace. It uses the website catalog and account credentials, with native workspaces for customers, sellers, shipping support, admins and super admins.

The Go backend lives in `C:/Users/Vinay/Downloads/Website`. Set the app to the same Go backend origin as the website. Both clients use the same account, cart, packing and order services.

## Run the app

1. Install Node 24 and run `npm ci` in this folder.
2. Copy `.env.example` to `.env.local` and set `EXPO_PUBLIC_API_URL` to the WeevCrafts Go origin, such as the approved HTTPS staging host. For read-only catalog verification, `https://weevcrafts.com` serves the public catalog.
3. Run `npm start` and open Expo Go or a compatible development build on an Android device or iPhone. Press `a` to launch a configured Android emulator. For a local backend use its reachable origin. An Android emulator reaches the Windows host as `10.0.2.2`.
4. Use a development build with native SDKs for the later Razorpay, native push and verified-link milestones. Use macOS or Expo Build for iOS binary compilation and signing.

The Expo web target helps inspect layout. Its browser must be able to reach the configured API origin with applicable cross-origin policy. The deployed Go API and app use native HTTPS on Android and iOS. Browser QA can use a local fixture and native QA can use the real configured backend.

## Checks

- `npm run check` runs TypeScript and Expo ESLint.
- `npm test` tests catalog parsing, pagination, role permissions, session validation and authenticated API requests with isolated HTTP fixtures.
- `npm run api:generate` regenerates client types from the Website checkout’s `docs/api/openapi.yaml`. This command uses the workspace layout agreed in the plan. Commit contract and generated types in sync when source control for the mobile project is configured.
- `npx expo export --platform all` creates client bundles for compatibility checks. Signed device builds are a separate milestone.

## Catalog preview verification

The [catalog concept](./design/catalog-concept.png) informed the catalog, search and product detail layouts. The built-in browser preview used a local read-only replay of the public catalog. Direct read-only requests separately verified matching catalog and product-detail records in the current Go API.

At 390 pixels, the preview showed two equal-width product tiles, no horizontal overflow, the cream/forest/clay palette, Playfair headings and DM Sans text, and a 48-pixel search control. Browser keyboard checks covered search, an empty result, clear, price sort, opening a product and returning to the results. Product names, photography, long descriptions and availability come from the catalog, and the detail screen displays metadata provided by the current API. Android and iOS Hermes bundle export is separate from installing a signed build and running it on-device.


## Implementation scope

The accepted [implementation plan](./Mobile-Implementation-Plan.md) and [parity matrix](./Website-Parity-Matrix.md) track the complete five-role release. Open Account in the app and sign in with a website username or email. The mobile API returns the assigned role. Guests can browse. Customers can manage their signed-in bag, check delivery and savings, and see their orders. Sellers can view fulfillment and test carton fit. Company roles can view the queues and records their role permits.

The app session is held in memory. Reopening the app after its process closes requires signing in again. Website links open the configured origin in the browser, where checkout, payment and the full operational workflows use their own web session. On a physical phone, a local backend must be reachable at the computer’s LAN address.

The [Phase 0 baseline](./Phase-0-Implementation-Baseline.md) records staging isolation and cross-client cases.
