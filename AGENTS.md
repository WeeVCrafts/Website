# WeevCrafts agent guidance

## Project context

Read README.md and the relevant docs before changing behavior. WeevCrafts is a Go marketplace with server-rendered templ pages, JavaScript, Tailwind CSS, PostgreSQL, and Redis. Preserve this stack and existing shared UI conventions. Inspect the working tree first and preserve unrelated in-progress changes.

Preserve the approved branding and design across web and native clients.
The owner has approved the existing production Firebase project and direct
production origin when needed. Keep local fixtures, purchase simulations,
mutations and delivery tests isolated from production. Use the production
origin for read-only checks. Both physical phones are currently unavailable.
Record device checks as blocked until they can be performed.

## Single-branch development

The owner requires `main` as the only development and deployment branch. Work in
the existing `main` checkout; do not create feature branches or branch-based
worktrees unless the owner explicitly changes this instruction. Synchronize with
`git pull --ff-only origin main` before starting when the working tree is clean.
Preserve concurrent/uncommitted work, run the relevant checks, and push reviewed
commits to `origin/main` when authorized. Never force-push or rewrite published
history; use revert commits for corrections. Coolify and any other integration
for this repository must use `main`; verify the exact deployed revision and
readiness before reporting a deployment as complete. Keep recovery tags and
backups; they are not development branches.

## Required skill selection

The user requested a global skill library for this project and future projects. Whenever a requirement benefits from an installed skill, select and read it before planning or implementation. Use `C:/Users/Vinay/.codex/skills/requested-skill-library/SKILL.md` to find the appropriate entry. The inventory and dependency status are in `C:/Users/Vinay/.codex/skill-library/README.md` and `inventory.json`.

- New UI surfaces or substantial requested redesigns: frontend-app-builder.
- Product/admin UX: frontend-design-premium plus its prerequisite frontend-design.
- Website structure: website-ui-design; general UI review/polish: impeccable.
- Design-system research: ui-ux-pro-max; animation: Emil's skills or transitions-dev.
- Accessibility/layout/typography review: the focused better-* skills.
- UX research, interaction specifications, and handoff: the designer-* skills.
- Marketing/customer research or video creation: the relevant installed specialist skill only when requested.

Use one primary workflow and only the supporting references needed for the task. Preserve accepted designs and existing shared tokens/components. A generic skill default does not authorize introducing React/Vite into this Go application. Check actual MCP/connector availability before following tool-dependent instructions. Use optional agent definitions only when delegation is authorized.

## Verification

Run checks appropriate to the changed surface. For UI work, inspect the rendered browser result, keyboard operation, and a narrow viewport; use the existing Playwright suite when relevant. For CSS changes, use the existing package scripts. Report what actually ran and any unresolved dependencies.

## Phased releases and web/mobile parity

The owner requires phased releases. Follow [the implementation plan](docs/phased-release-plan.md)
and [release checklist](docs/release-checklist.md). Maintain this guidance and
the phase record when the owner changes release rules or accepts a phase.
Planning does not authorize implementation, a push or a deployment.
**All implementation phases stay local. No intermediate GitHub push, remote
build, staging or production deployment, OTA update or store submission.**
Local commits on main can checkpoint work. Each phase must pass local review.
The owner requested one early, isolated Android QA APK for hands-on testing. Keep it separate from the installed app and log locally. The owner wants standalone access to the production site with account and shopping features enabled for personal use. Agent checks on production remain read-only. Use Docker for test writes. This exception does not release the candidate or replace final verification on both platforms. Otherwise, the owner defers all Android and iOS builds, exports and device runs until
the very end, after all implementation phases. During implementation, run
web Docker checks, inspect web changes, and run mobile type, lint, contract
and unit tests. Keep deferred checks open without blocking independent local
work. At the end build and verify both native apps against the same local
Docker candidate before any release decision.
Only after ALL phases are implemented and the combined final candidate passes
the full local suite may one authorized push to origin/main occur. Recheck
remote drift first. If anything changes, reconcile safely and reverify the
combined candidate. Deployment is a separate decision after that push.

- Before changing behavior, map the phase to Go services, browser pages, Expo
  Android/iOS, all affected roles, shared data, providers and older installed
  clients. Preserve existing appearance and workflows outside the agreed scope.
  Keep prices, permissions, stock, policies, content and order outcomes in sync.
  Prefer additive contracts, reversible migrations and independently switchable changes.
- **Before any deployment, including staging, verify the exact candidate locally
  with Docker end to end and personally inspect the rendered UI/UX.** Use
  isolated synthetic data, private test volumes and safe provider substitutes.
  Never reset existing databases or mount production credentials for QA.
  Point actual native test builds at the same local Go stack. Verify both Android and iOS and require a
  physical Android phone and iPhone for native integrations. Run relevant
  Playwright, integration and regression checks, compare web and native screens
  across sizes and states, and verify keyboard, touch and cross-client workflows.
  A bundle export or responsive browser screenshot cannot establish native behavior.
- Record candidate identity, results, redacted visual evidence, exceptions,
  rollback and approval in a [phase record](docs/phase-verification-template.md).
  Required FAILED, BLOCKED or NOT TESTED checks stop promotion. Repair and
  rerun before proceeding. Recheck changed candidates. Never advance solely
  because GitHub is green or a readiness probe responds.
- Prefer manual launch checks over checks on every push. Verify actual Actions
  triggers, repository rules and Coolify auto-deploy settings before pushing.
  A push may deploy independently. Keep scheduled production monitoring separate.
  Promote only a verified, authorized candidate. Verify SHA, image, migration,
  readiness, smoke results and mobile build status separately after promotion.
- Use the existing Sentry organization with separate backend, browser and
  mobile projects, environment-specific configuration and off switches. Redact private fields before
  transmission. Never include credentials, customer data or payment payloads
  in telemetry, repository files or QA artifacts. Monitoring failures must
  leave checkout, webhooks and background work operational.

## Seller design review and WhatsApp

The owner accepted the five dashboard concepts. The owner approved implementation of the seller screen set locally alongside Super Admin crash fixes. Do not push. The two MSG91 order v2 records were submitted for provider review only. Keep existing production template mappings until provider approval and an authorized activation. Preserve separate booking, fulfillment and refund outcomes per recipient.

The owner authorized a one-time release of the verified WhatsApp backend and storefront subset d6223ad before device tests. This exception excludes mobile, monitoring and other local changes. Keep the normal verification requirements for subsequent releases.

## Shipping release exception

The owner authorized one push of the combined shipping and outstanding workspace
changes to main with automatic deployment after available local checks pass.
Physical Android and iPhone testing remains blocked. This exception applies
only to this release. It does not authorize mobile distribution or change the
device requirements for later releases. See docs/shipping-local-verification.md.

## Shipping operations follow-up exception

The owner approved one additional main push and automatic deployment of the
shipping operations changes following 7d6a532, with physical phone testing
waived for this release. This does not authorize mobile distribution or
waive checks for later releases.

## India and US storefront release exception

The owner authorized one push to main with Coolify automatic deployment of
the reviewed website and backend changes based on 7f38b17. Physical Android
and iPhone checks are deferred for this web release only. No native build,
distribution or waiver for subsequent releases is included.
