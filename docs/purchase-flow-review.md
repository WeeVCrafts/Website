# Purchase flow design and performance review

The approved reference images are in [purchase-flow-mockups](design/purchase-flow-mockups/). The website confirms a successful add on the cart page. The app keeps the shopper on the product page, shows a confirmation, and offers the shopping bag. The app bag shows image thumbnails and a fixed subtotal and checkout action. Buy Now keeps the regular bag and shows only the direct purchase in checkout. Web delivery prices and options come from the quote, and the previously selected method stays authoritative until a new quote succeeds.

## Performance

| Flow | Working-tree approach | Remaining verification |
| --- | --- | --- |
| Wishlist | Immediate state, one write per product, rollback and recheck on an error. | Measure latency on typical phones and slower connections. |
| Cart | Direct mutation and one rendered web cart refresh. Mobile shares the query cache. Thumbnails use the existing cart query. | Measure large carts and concurrency under representative traffic. |
| Buy Now | Uses the selected variant and keeps an idempotency key. Product details in the app come from the intent's quote. | Measure checkout readiness on Android and iPhone. |
| Delivery quote | Share identical in-flight requests within the current checkout document. Changed options still require a new quote. Checkout revalidates money, stock and delivery before placing an order. | Measure warm and cold carrier requests and per-maker delay. |

## Additional improvements

| Area | Status |
| --- | --- |
| Inventory-aware discovery | Empty promoted category links fall back to browsing. Search cancellation and mobile query caching exist. Filter state and scroll restoration still need device and navigation testing. |
| Product details | Variant and availability updates are in place. Buy Now uses the current variant. |
| Login resumption | Web target restoration and app checkout after sign-in are in place. Full restoration of the originating product action remains open. |
| Checkout and payment recovery | Adaptive address paths, delivery selection, coupon recovery, payment retry and idempotency are in place. |
| Responsive and accessible interactions | Account card wrapping, checkout actions, delivery cards and narrow Admin actions are covered. Native screen-reader testing remains open. |
| Orders, connectivity, seller and admin | Order status, package tracking and checkout recovery exist. Broader order timeline improvements, interrupted-network coverage, and seller/admin workflow refinements remain separate tasks. |
| SEO | Retired URLs return a real 404. Empty categories are handled locally. Search Console needs a crawl after rollout. |

## Technology plan

1. Use existing optimistic UI, TanStack Query, AbortController, Redis delivery caching, modern CSS and Playwright. Checkout timing measurements in the browser currently stay local and use fixed action names.
2. Add privacy-safe real-user measurements through the existing browser monitoring path. Collect LCP, INP and CLS at a controlled sample rate. Record allowlisted route groups and actions. Use separate backend, browser and app projects and omit URLs with query strings, postal codes and payment payloads.
3. Trial View Transitions on public product and catalogue navigation. Feature-detect support and honour reduced motion. Verify keyboard focus, browser back, and interruption before enabling wider use.
4. Trial Speculation Rules with conservative prefetching of anonymous, public product URLs. Keep account, cart, checkout, payment, private or mutation URLs out of the rules. Measure request volume and hit rate before increasing scope.
5. Use Docker tests and trace timing to determine whether carrier caching, database work or bundle cost warrants further changes. Use a verified preview candidate and the same stack for native checks.

References include [Core Web Vitals](https://web.dev/articles/vitals), [View Transition API](https://developer.mozilla.org/en-US/docs/Web/API/View_Transition_API) and [Speculation Rules API](https://developer.mozilla.org/en-US/docs/Web/API/Speculation_Rules_API).
