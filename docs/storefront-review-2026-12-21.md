# Shopping experience and search review · 21 December 2026

Local changes on main based on 757bc4c. No production changes, migration, native build or release approval. Roll back the local changes as a unit including the generated CSS, templates and image variants. Existing image URLs remain valid. Local evidence is under .tmp/storefront-review.

## What changed locally

- Account cards let the action wrap below the title. The previous absolute positioning caused text collisions even when the document had no horizontal overflow. A regression assertion now checks the actual title and link rectangles.
- The default craft hero uses the existing seller header illustration on desktop and ceramic mugs on phones. The maker and studio images use Madhubani art and a wooden box. Old mock screenshots now use product or collection art. The mobile fallback description changed too. No seller uploads, accounts, CMS records, source history or production caches were edited. Rights for the existing photos were not independently verified. The published homepage used gifts and metalwork when checked, so the default slide is not necessarily the published slide.
- A full-page request for a single unrecognized category with no results returns 404 with listing controls when the category list is available. Empty category views request noindex,follow. Preview and interactive filter swaps retain their existing handling. The sitemap's shared cache lifetime falls from 24 hours to 15 minutes to limit stale listings. No evidence establishes caching as the original cause.

## Public observations

Read-only checks found 44 URLs in the current sitemap. All returned 200 with index,follow and matching canonicals. None linked to the two reported URLs in the checked HTML. The December 18 report describes an earlier crawl. The old product is absent from the sitemap and returns 404. No verified equivalent was found. Do not redirect a missing product to an unrelated page. Check the next crawl after release. The private Search Console URL samples were unavailable.

The home-living, home, textiles and offers filters all returned 200 with no product links. Review curated tiles against available stock and avoid recommending empty collections. Preserve the ability to discover replenished inventory.

## Next implementation order

1. Measure sign-in checks, product lookup, write, cart render, quote, payment handoff and user-visible feedback separately. Record durations, counts, error classes and coarse device groups only. Compare median and 95th percentile with slow connections, repeat visits, expired sessions and multiple makers. Keep addresses, PINs, tokens and payment details out of traces.
2. For a signed-in heart use the product ID already rendered or add it to the card. Reflect the intended state within 100 ms, reconcile errors, and keep the last tap authoritative across cards, detail and saved items. Confirm on the server with CSRF and permissions intact. Handle sign-in expiry explicitly. Replace the cart's sequential product lookups and unrelated wishlist loading with one authoritative cart update. Test a cart of 1 and 10 lines against wishlists of 0 and 50.
3. Preview a checkout with saved address first, manual entry on demand, delivery grouped by maker and a clearly visible payable amount. Put optional coupon and credit controls before the payment action. Keep the phone action visible above the safe area without obscuring form errors or the keyboard. On desktop keep a compact summary alongside the form. Separate order creation, payment pending, retry and confirmation consistently on web and mobile.
4. Remove redundant Buy Now lookups when the selected variant is known. Measure the shared storefront setup on checkout and load only required data. Coalesce identical pending estimates and ignore stale results. Revalidate stock, price, discounts, shipping, credit and policy at order creation. Preserve order idempotency and the ability to resume a pending payment.
5. Verify customer, seller, support and admin journeys with keyboard, touch, enlarged text and assistive technologies. Include slow, offline and recovery states. Check older clients against additive APIs. Run isolated Docker shopping, payment and provider simulations before release. Native verification remains deferred under the release plan.

## Evidence and limits

PASSED local page rendering and account layout checks on Chromium and WebKit at 320, 360, 390, 412, 720, 768, 1024 and 1440 pixels with normal, 150% and 200% title and link text. Keyboard traversal reached the preferences link. Synthetic page rendering used the current Go templates with locally served assets. The checkout layout inspection used sample values without a carrier quote. On a 390 × 844 viewport the manual address review button started at y=942 and the collapsed order summary at y=1132. Pay text changes after quoting.

PASSED CSS build, asset test, responsive image generation, 39 FFprobe checks, Go tests in pages, handlers, website, storefront domain and components, mobile type checking, lint with two existing studio warnings and 19 mobile tests. Database-dependent tests were not included in the evidence. BLOCKED isolated end-to-end checks with Docker offline and physical phones unavailable. NOT TESTED authenticated production actions, native rendering, real carrier latency, payment, deployment, Search Console validation or reindexing.
