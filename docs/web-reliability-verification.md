# Web reliability and commerce verification

24 December 2026 · **HOLD for release**. Local work on main at base 79703b8e174410a75777273a2d673e5f63e8ef24 with uncommitted changes. The tested application image is `sha256:76c5c29bb59e0db595bbadb9e837258cdacea76826bd3c56ca99d9c1cc622fce`. No production writes, GitHub push, remote build, deployment or mobile distribution. No migration or changes to provider settings. The web application and generated assets should be rolled back together with their contract and generated client types if necessary.

## Changes and operating boundaries

- The storefront client gives reads a 20-second deadline and writes 45 seconds. A failed network read or 502, 503 or 504 can retry once within the same deadline. The client never queues writes. Existing idempotency and verification remain authoritative for checkout and payments. After losing a session, sign-in returns to the same checkout URL. An unsubmitted address can require re-entry after navigation.
- The shared customer, seller and staff interface warns about loss of connectivity and prevents offline POST form submissions. Edits stay in the current document. No new browser storage of form data. A valid checkout can refresh its quote after reconnecting unless an order is pending.
- Wishlist rendering uses summary data on ordinary pages and loads details for the six visible cards on the wishlist. The browser batches detail reads four at a time. Public directory queries share overlapping requests within the handler, and per-shopper follow state is applied to separate copies. Server-rendered recommendations skip unused facets and product details omit the redundant catalogue list. The stock check groups eligible variants by product and category. Related products and homepage recommendations require stock. Category links with no eligible items use the in-stock catalogue or are suppressed. Category pages and editorial records remain intact.
- The Super Admin homepage draft warns about unstocked category links. Publishing remains under editorial control. The warning applies to category destinations. Free-text search and external destinations do not have a category count.
- OpenAPI includes web sessions, OTP, Firebase, notification subscriptions, product delivery, seller listings and media, cart, wishlist, checkout, signed payment verification and order response details. The corresponding generated TypeScript is the only native project change. Production HTTP behavior and role permissions are unchanged by the documentation.
- Settlements remain manual and require independent approval. The local tests use simulated provider outcomes. No money is sent.

## Evidence

The QA project is `weevqa` with a loopback gateway on port 19080. The application uses local payment mode, disabled live bookings, Mailpit and private storage. Database integrations start a separate disposable PostgreSQL 17 instance with a dedicated finance database. Commands run from the project root. Browser and Go runners execute on the host against Docker services. The standalone finance keyboard suite uses its own local Go fixture. Native builds, phones, external provider delivery, actual bank transfers and real installed clients are outside this web verification.

| Check | Local observation |
| --- | --- |
| Build and baseline | `npm run css:build`, `bash scripts/phase0.sh up` and `bash scripts/phase0.sh verify` passed. Chromium, WebKit, PostgreSQL, Redis, mail, search, storage restore, cart parity, role boundaries and sanitized monitoring passed. |
| Go | `go test -p 3 ./...` passed with database environment variables unset. The separate database suite covers the selected integrations. |
| Checkout | `node scripts/verify-adaptive-checkout.cjs` passed in both engines with cleared cookies, sign-in back to Buy Now, saved and new addresses, invalid PIN and coupon recovery, duplicate clicks and a balanced seller sale after simulated capture. WebKit also interrupted and resumed payment on the original order. |
| Older browser scripts | `QA_LEGACY_WEB=1 node scripts/verify-adaptive-checkout.cjs` served both historical JavaScript files from 6fa0cef against the current application and passed in both engines. This tests the previous browser code with current templates. |
| Connectivity | `node scripts/verify-web-recovery.cjs` passed in both engines, including one interrupted read, one failed write with no replay, seller edits, keyboard dismissal, finance, homepage administration and support at 360 pixels. |
| Contracts | `node scripts/check-web-contracts.cjs` checked 42 browser registrations, excluding local-only helpers and mobile routes. It also checks selected request fields, response fields and authentication declarations. `bash scripts/check-mobile-contracts.sh` passed type generation comparison, 19 tests, typecheck and lint. |
| Campaigns | `node scripts/verify-web-campaigns.cjs` inspected 55 links and verified two warnings on a synthetic draft. The QA categories gifts and brass-metalwork had no stock. No editorial changes were published. The stock recovery unit test covers depletion and restock. |
| Commerce and finance | `bash scripts/web-finance-qa.sh` passed 37 top-level tests without skips. These include 100 buyers competing for 10 units, 10 successful reservations, 90 stock rejections, payment recovery, mixed-seller partial refunds, commission and discount rounding, holds, stale approvals, private transfer proof, duplicate confirmations and daily reconciliation. |
| Portals | Four responsive role journeys passed at 360–1440 px. The three keyboard and reconciliation checks in the standalone finance fixture passed at 390 and 1440 px. Support used the synthetic support administrator in the 360 px recovery tests. |
| Query plans | `node scripts/web-query-plans.mjs` measured 0.758 ms for category availability, 0.705 ms for the wishlist and 0.180 ms for a grouped seller ledger query. All 32 sale entries balanced after deductions and commission. No disk blocks were read in these warm plans. The small tables used sequential scans for categories, sellers and the ledger. These measurements do not justify additional indexes on their own. |

Local screenshots and logs are under `.tmp/web-review` and `.tmp/adaptive-implementation`. The browser skill was unavailable, so the repository's Playwright installation drove the tests. Keep fixture details and screenshots local.

## Load measurements

The catalogue fixture has twelve approved products. The user count represents concurrent simulated shoppers with 1–1.5 seconds of think time. These runs use anonymous homepage, in-stock list, product detail, search and product API reads through the loopback gateway. They do not measure 500 concurrent payments. Checkout reservation races run separately against PostgreSQL.

The final Docker image passed the separate stability run with `node scripts/check-local-discovery.mjs --steady`. A 301-second warm-up completed 600 requests. The two measurement windows completed 1,798 and 1,797 requests over 900 and 901 seconds respectively. No request failed. This workload issues at most two reads per second. Homepage p95 was 49 ms and 129 ms respectively. All five price bands matched the stocked catalogue.

The mixed traffic runner uses `node scripts/web-load.mjs seconds users rampSeconds`. Passing requires no errors, p95 below 500 ms and p99 below 1,000 ms on each endpoint. Times include failed requests.

| Users | Duration | Ramp | Requests | HTTP 503 | Homepage p95 | Result |
| ---: | ---: | ---: | ---: | ---: | ---: | --- |
| 50 | 180 s | 0 s | 7,130 | 0 | 53 ms | PASSED |
| 100 | 30 s | 0 s | 2,389 | 0 | 134 ms | PASSED |
| 250 | 30 s | 0 s | 4,702 | 28 | 2,026 ms | FAILED |
| 250 | 60 s | 20 s | 9,493 | 0 | 521 ms | FAILED |
| 500 | 60 s | 30 s | 13,324 | 100 | 1,607 ms | FAILED |

The 503 responses included a one-second Retry-After header consistent with the existing request concurrency guard. Its limits remain unchanged. PostgreSQL reported no deadlocks and readiness passed after stress. The results do not establish production capacity. Before promotion, profile request queue time, database pool waits and rendering under sustained peak traffic. Repeat the failed stages on the same machine and candidate. Keep release on hold until reviewed.

## 25 December 2026 · Local performance and network follow-up

Base 79703b8e174410a75777273a2d673e5f63e8ef24 plus local changes. Docker application image `sha256:f5995c5b9f26f9ec2b58e19b52b33c40a7b2838bd3a4aa8c4b34a888444d1225`. No release approval, deployment or push. Roll back the Go handlers and matching JavaScript sources and minified assets together. No schema change.

The storefront shares an anonymous render for up to 750 ms across matching catalogue and storefront revisions. It retains at most 32 fragment sets of up to 1 MiB each. A random placeholder separates fragments before any browser token is inserted. Only canonical tokens qualify for substitution. Responses stay private and uncached by browsers. Requests with session or cart cookies, previews, HTMX, arbitrary query parameters and transactional pages bypass reuse. The product list API combines overlapping reads without persisting results. The concurrency guard and error and latency thresholds are unchanged. Experimental request-time gzip was removed after inconsistent results, including 218 busy responses during a 500-user ramp.

Read retries now include interrupted bodies and cancellation during backoff. Cart hydration, delivery estimates, checkout quotes and order updates use the shared read path. Confirmation polling cancels stale reads when a shopper continues payment, navigates away or goes offline. A WebKit error on payment resumption was reproduced before the fix. Both browsers passed after the change.

- Passed 48 Go test packages, web contracts and Docker phase verification. The extra Go load client is built separately.
- Chromium and WebKit passed `node scripts/verify-web-recovery.cjs` and `QA_PRODUCT=ceramic-mugs node scripts/verify-adaptive-checkout.cjs`. The latter uses a separate stocked fixture and includes a temporary quote 503, session loss, duplicate clicks, interrupted payment and a balanced simulated sale. No external payment. The recovery script checks per-browser token isolation on three pages, interrupted JSON bodies, cancelled backoff, a long Retry-After, no write replay and unsaved seller edits. Local narrow-screen evidence is in `.tmp/web-review/webkit-offline.jpg` and `.tmp/adaptive-implementation/`.
- Load tests use the same five anonymous paths and 1–1.5 seconds between requests. Host tests use `node scripts/web-load.mjs seconds users rampSeconds`. The independent client uses `bash scripts/web-burst.sh 250` or `bash scripts/web-burst.sh 500` on the internal Docker network, with separate connections, a synchronized start and 30 seconds of traffic. Both use the QA gateway. The internal test avoids macOS port forwarding. The Go client additionally reports the first wave separately. The table shows the largest endpoint p95 and p99 in milliseconds. All requests including failures count. These results cover a twelve-product fixture and do not establish production capacity or simultaneous payment throughput.

| Path | Users | Duration / ramp in seconds | Requests | Errors | Worst p95 | Worst p99 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Private Docker | 250 | 30 / 0 | 5,772 | 0 | 428 | 1,307 |
| Private Docker | 500 | 30 / 0 | 11,662 | 0 | 508 | 1,044 |
| Host | 250 | 30 / 0 | 4,124 | 0 | 4,250 | 5,643 |
| Host | 500 | 30 / 0 | 8,232 | 0 | 1,544 | 2,853 |
| Host | 250 | 60 / 20 | 8,222 | 0 | 1,808 | 3,746 |
| Host | 500 | 60 / 30 | 10,288 | 0 | 2,286 | 2,852 |
| Private Docker repeat | 250 | 30 / 0 | 4,928 | 5 | 2,141 | 2,847 |
| Private Docker repeat | 500 | 30 / 0 | 9,183 | 27 | 3,145 | 5,365 |
| Host repeat | 250 | 30 / 0 | 5,484 | 0 | 767 | 1,542 |

**Performance failed.** The Mac reported CPU speed limits between 52% and 86% during later checks. Other builds were running. The health endpoint alone previously reached 1,100 ms p99 through the host port for 500 simultaneous connections. These observations suggest contention but cannot explain every slow request. On the repeated 500-user host burst the Docker engine returned HTTP 500 during the final image identity check. That run is invalid and repeat ramps did not start. No other project's containers were deliberately stopped. Keep release on hold pending a clean rerun on a stable host, including cold bursts and sustained ramps. The original tests and thresholds still apply.

## 25 December 2026 · Docker restart and peak traffic retest

Docker Desktop restarted with owner approval. All five unrelated containers returned. Before the changes below, the original image completed both host bursts and both ramps without HTTP errors but missed latency thresholds. The following tests use local image `sha256:bd3d26f009fee2562c07391626defaed0b569304f119d19848403a0cae9b9246` on the same main base. No push, migration, deployment or visual redesign.

The final build compresses anonymous fragments once per cache entry. Each browser receives a separate response with its own fixed-length token outside the shared compression dictionary. Identity encoding remains available. The homepage transferred 73,857 bytes with gzip, down from 264,128 uncompressed. Concurrent requests now share a published storefront refresh per data source and generation. Transactions bypass that cache. Invalidation protects a new release from a late read. Revert the fragment compression and published storefront cache changes together to return to the preceding local build.

All 48 Go packages, five storefront PostgreSQL integration tests in a disposable database, 42 browser contract registrations, Docker phase verification, Chromium and WebKit recovery and adaptive checkout passed. The browser checks include interrupted responses, offline edits, cancellation, session expiration, payment interruption and duplicate submission. The synthetic checkout used ceramic mugs. No live payment or native device testing.

### Measurements after restart

Each burst starts all clients together for 30 seconds. Host Node ramps run 60 seconds with a 20-second ramp at 250 shoppers or 30 seconds at 500. The independent Go client runs inside Docker through the gateway. The host Go diagnostic used the published port and the same paths and pacing. The table shows maximum endpoint percentiles across the five paths in milliseconds. The acceptance limits remain p95 below 500 ms, p99 below 1,000 ms and zero failures.

| Client | Users | Shape | Requests | Worst p95 | Worst p99 |
| --- | ---: | --- | ---: | ---: | ---: |
| Docker | 250 | burst | 6,039 | 221 | 398 |
| Docker | 500 | burst | 11,919 | 358 | 473 |
| Host | 250 | burst | 5,863 | 691 | 801 |
| Host | 500 | burst | 9,629 | 2134 | 2256 |
| Host | 250 | ramp | 9,938 | 146 | 284 |
| Host | 500 | ramp | 16,358 | 767 | 1177 |
| Host after cooldown | 250 | burst | 5,957 | 374 | 639 |
| Host after cooldown | 500 | burst | 10,640 | 1257 | 1633 |
| Host after cooldown | 250 | ramp | 9,907 | 164 | 261 |
| Host after cooldown | 500 | ramp | 14,934 | 1786 | 2253 |
| Host Go | 500 | burst | 11,727 | 283 | 990 |
| Docker repeat | 500 | burst | 11,893 | 189 | 739 |
| Docker | 500 | 90 s including 30 s ramp | 29,986 | 60 | 112 |

Across these 154,790 mixed reads there were zero request failures. The first synchronized Docker waves passed at 250 and 500 users with p95 of 398 and 474 ms respectively. The 500-user Docker repeat met each endpoint target but its initial 500 requests separately reached p95 of 753 ms and p99 of 770 ms. The host Go first wave reached 988 and 1,003 ms respectively. The sustained Docker run used `bash scripts/web-burst.sh 500 ramp` with 60 seconds at full load after ramping. Logs remain under `.tmp/web-review/` with prefixes internal8, run8, cooled8, check8, go8 and ramp8.

**Hold for peak latency.** The 250-user host repeat passed. The 500-user Node host tests remained above target, including after cooldown. CPU speed limits varied and the clients differ in implementation. These comparisons cannot attribute all variation to Docker forwarding or the load generator. The synchronized cold start is not consistently below target. These are browsing tests with a small catalogue, not concurrent checkout or production capacity measurements.

## 27 December 2026 · Current candidate isolated burst retest

The current dirty checkout was rebuilt as `weevqa-app:a2716f7` and exercised
inside the private `weevqa_default` network with the independent burst client.
The runner was corrected to launch the configured QA image tag instead of the
container's platform-specific OCI image ID; the application image and runtime
were unchanged by that harness fix.

| Shape | Users | Duration | Requests | Errors | Worst p95 | Worst p99 | Result |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | --- |
| Cold burst | 500 | 30 s | 12,025 | 0 | 69 ms | 466 ms | PASSED |
| 30 s ramp + 60 s steady | 500 | 90 s | 30,102 | 0 | 40 ms | 73 ms | PASSED |

Both runs covered the homepage, in-stock catalogue, product detail, search and
product API paths. This is strong local evidence for the current candidate's
anonymous browsing path, but it is not a production-capacity result and does
not cover simultaneous payment or seller operations. Final rollback rehearsal
and provider/device gates remain separate.
