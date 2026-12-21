# Phase verification record

Copy for each candidate. Start with HOLD. Record results as PASSED, FAILED, BLOCKED or NOT TESTED. A required check passes only with evidence. Document why a check is outside scope and who accepted that decision. Never include credentials or personal data.

## Identity and scope

- Phase, change, date, owner, approver and previous release
- Tested main SHA, dirty diff or file identity, Docker image digest, schema and content revision
- Web assets, API contract, Android and iOS build IDs, supported older clients
- Roles and workflows affected, expected visual differences, flags and non-goals
- Local QA project, database aliases, provider modes and proof of recipient isolation
- Backup, restore evidence, migration compatibility and rollback owner

## Local verification before any deployment

| Check | Result | Command or steps, observed outcome, evidence and reviewer |
| --- | --- | --- |
| Candidate identity, build, generated assets and imports | NOT TESTED | |
| Isolated Docker dependencies, migrations, readiness, workers and storage | NOT TESTED | |
| Go tests, database cases, skipped test review and permissions | NOT TESTED | |
| Mobile types, lint, fixtures, exports and API compatibility | NOT TESTED | |
| Browser journey through Docker, Chromium and WebKit | NOT TESTED | |
| Android native journey through Docker | NOT TESTED | |
| iOS native journey through Docker | NOT TESTED | |
| Guest and customer parity in both directions | NOT TESTED | |
| Seller, shipping support, admin and Super Admin parity and denied actions | NOT TESTED | |
| Payment interruption, stock, shipping, refund and settlement invariants | NOT TESTED | |
| Error handling, Sentry redaction, disabled/offline telemetry | NOT TESTED | |
| Baseline performance, regression comparison and local rollback | NOT TESTED | |

## Visual acceptance

| Journey and state | Desktop and tablet | 320 and 390 px web | Android and iOS | Differences, usability decision and reviewer |
| --- | --- | --- | --- | --- |
| Home, listing, product, maker and search | NOT TESTED | NOT TESTED | NOT TESTED | |
| Login, cart, checkout, payment and order recovery | NOT TESTED | NOT TESTED | NOT TESTED | |
| Seller and operational queues, forms and dialogs | NOT TESTED | NOT TESTED | NOT TESTED | |
| Loading, empty, long text, errors, keyboard, touch and assistive controls | NOT TESTED | NOT TESTED | NOT TESTED | |

## Local phase decision

- Local evidence reviewed, outstanding defects and retest links
- Local gate **HOLD**. Record explicit release decision, identity, reviewer and time.
- This local phase result never authorizes an intermediate push or deployment.

## Combined release record only after Phase 8

- All nine phases implemented and locally verified, evidence links and final integrated regression results
- Physical Android and iPhone results, web visual review and exact final SHA after remote drift check
- Final GitHub push **HOLD** until all local gates pass and authorization is recorded
- Before the single push verify Coolify auto-deploy settings. After it verify remote SHA and actual GitHub checks
- Separate deployment approval
- Staging identity, smoke tests, signed-device/provider checks and observed telemetry
- Production gate **HOLD**. Record authorization and rollback triggers separately.
- Live image and SHA, schema, readiness, content revision and read-only smoke evidence
- Mobile distribution, store status, adoption and rollback compatibility by platform
- Observations at release, 30 minutes and next day, incident log and final disposition
- Next phase, unresolved risks, responsible owner and changes to AGENTS.md
