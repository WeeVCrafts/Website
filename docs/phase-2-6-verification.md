# Local verification for phases 2–6

**20 December 2026 · HOLD for release.** The owner pushed the WhatsApp change at `32c899d8379c859e95a8ea0ced4c8b01306bbb01`. This working tree includes additional local changes. The tested Docker app image is `sha256:6ddac8a4a55dacfb3782fa014096e32db322c7d35ba4805a186b0455d6ee40de`. No release approval, deployment or store submission is recorded.

## Results

- **Commerce.** Payment retries validate the saved order and permitted payment states. A pending response schedules a status read only. Push token rotation retries transient failures for the active account. The extended suite covers duplicate checkout, lost payment responses, late capture, cancellation, refunds, credit, stock contention, shipment retries, staff roles and notification recipient isolation. The first run exposed a test that treated a modern order as eligible for a legacy full refund. New assertions first require refusal without a gateway call, then use a synthetic pre-policy order to check exactly one provider call, one audit and one transition after replay. No live payment rule changed.
- **API.** OpenAPI lists 171 mobile paths. The generated TypeScript client matches the specification. Tests compare fixed dispatch paths to the contract and protect both stock routes. This is route coverage, not complete request and response validation. Further checks must cover older installed binaries and every dynamic mutation. The optional stock header keeps older clients working without stale-edit protection.
- **Accessibility.** Chromium and WebKit passed keyboard and layout checks at 320, 390, 768 and 1440 px for home, listing, product, guest cart, login and empty results. The first Chromium cart navigation timed out during compilation. Both reruns passed without increasing the timeout. The authenticated mobile API and website shared the same cart, variant quantity and total. Reviewed both 320 px product screenshots and the enlarged long-name case. The stock badge clears the wishlist and purchase bar. Native controls have larger targets, flexible labels and alert announcements. TalkBack, VoiceOver and physical-device layouts remain open.
- **Performance.** The session response uses one database query for phone, avatar and unread count. The category query counts an already grouped set. Two-way row differences were zero. Ten paired warm reads on the small fixture gave medians of 0.638 ms before and 0.610 ms after. This sample does not demonstrate a production speedup. The category validator recalculates inventory before returning 304. Account and checkout responses remain private. Compact bootstrap measured 4,580 bytes against 10,069 bytes. Five price bands matched the website under the same stock filter.
- **Operations.** Both web and mobile can submit the stock quantity shown to the editor. PostgreSQL checks it while holding the inventory lock. The mobile super-admin adjustment now uses the existing route and request format. A stale seller attempt returned 409 and left the quantity unchanged. Ordinary admins cannot adjust inventory. Courier search and exception age are available in the mobile delivery queue. Finance uses the India calendar, explicit date submission and refund age. Database failures no longer look like zero totals. The latest mobile source sends staff to existing review and return queues. The legacy full-refund endpoint checks customer ownership, so it must not be used as an unrestricted staff action.

## Evidence and repeatability

All paths below are local. Keep logs, synthetic fixture data, source maps and binaries outside version control.

- The full Go suite passed. Both PostgreSQL 17 and 18 passed 34 selected tests and restored matching data across 11 tables. The final dump, restore and comparison took 5 and 4 seconds respectively. These are fixture measurements only.
- 71 provider, payment, worker and webhook tests passed with local substitutes. Two additional storage integrations passed against the isolated Garage service. Product media downloads and deletion succeeded. Support and settlement objects stayed outside the public product URL flow. Three live Firebase tests were skipped.
- Mobile lint, typecheck, contract generation and 18 tests passed. The QA logging harness verified redaction, failure isolation, event retention and forwarding. Browser monitoring passed disabled, duplicate, sanitized event and rate-limit cases against local substitutes.
- The ignored directories `.tmp/phase0/run-1797735424199` and `.tmp/phase0/run-1797735464833` contain Chromium and WebKit evidence. Logs are under `.tmp/phase0/checks` including `web11`, `mobile16`, `refund17`, `refund18`, `provider`, `storage`, `steady` and `resources`.

```sh
bash scripts/phase0.sh up
bash scripts/phase0.sh verify
bash scripts/phase0.sh storage
bash scripts/check-mobile-contracts.sh
node --test scripts/android-qa/diagnostics.test.mjs
QA_EXTENDED=1 QA_PG_MAJOR=17 bash scripts/phase0-integration.sh
QA_EXTENDED=1 QA_PG_MAJOR=18 bash scripts/phase0-integration.sh
node scripts/check-local-discovery.mjs --steady
```

Use the existing isolated seed instructions only for a fresh empty QA project. Avoid resets. Sample counters during the diagnostic with `bash scripts/sample-local-resources.sh`.

## Local load results

The isolated read-only run completed 4,042 requests with zero failures. The 303-second warmup offered 479 requests. The two 900-second samples offered 1,764 and 1,799. The generator allows one request in flight and caps the rate at two requests per second. The first sample overlapped the Android build. These results do not establish peak capacity or a causal speed improvement. Across 30 resource samples, no database lock waits, deadlocks or Redis evictions were observed.

| Local request | Run 1 p50 / p95 / p99 in ms | Run 2 p50 / p95 / p99 in ms |
| --- | --- | --- |
| Home | 69 / 537 / 1352 | 37 / 60 / 94 |
| Product list | 33 / 279 / 650 | 21 / 31 / 37 |
| Compact mobile bootstrap | 12 / 131 / 388 | 9 / 15 / 20 |
| In-stock search | 18 / 156 / 517 | 13 / 21 / 28 |

## Android owner preview

[Phone checklist](android-qa-checklist.md) for build `r9xLRFdr`, ARM64, Android API 24 or newer, package `com.weevcrafts.mobile.qa`. The private handoff is in Downloads. APK SHA-256 is `1ff09275d298316b540d4881a035199a3362b7ac1696397b5152b5e76bf551bb`. Android v2 signature verification, archive integrity, live origin, package ID, diagnostics label and JavaScript map lookup passed. The release variant uses a development signing key. R8 emitted Google Play Services stack-map warnings. Device startup and native integrations have not been verified.

The preview uses the live website with account and shopping features. Only the public bootstrap was checked on production. The preview has a separate application ID without production Firebase registration. It predates the final staff refund navigation change. Skip manual refunds. JavaScript positions can be resolved privately with `node scripts/android-qa/decode.mjs r9xLRFdr /path/to/report.txt`. Retain private maps locally. There is no automatic remote error delivery in this APK.

## Remaining release requirements

The live provider and device checks, full staff workflows, older client compatibility, assistive technology, high-contention capacity tests, campaign review and combined final verification remain open. The preview cannot verify unreleased server changes. Require Android and iOS against the exact final Docker candidate, physical phones for native integrations, and separate Sentry delivery verification. Check repository drift, auto-deploy settings and owner approval before promotion.

Rollback locally by stopping only the isolated QA project, preserving its volumes and discarding the separate preview after saving any desired diagnostics. Review changes independently of the owner's WhatsApp commit. Do not roll back historical orders, payment attempts or inventory transactions. No new migration is required for these local changes.
