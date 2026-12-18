# Native website parity matrix

## Release requirement

The first public WeevCrafts app supports the currently available website workflows for Customer, Seller, Admin, Shipping Support and Super Admin on Android and iOS. Guests can use the marketplace’s public flows and start a guest basket. Each account lands in the workspace assigned by Go. Parity means users can complete each supported task in the app under the same role, data, validation and approval rules, with the same durable business outcome. Native screens may group the steps to fit phones.

The matrix below seeds the release checklist. It groups workflows and cites the governing sources. Phase 0 resolves each group to the current supported interface, handler and policy at a recorded Website revision. The current five-role contract takes precedence when older manuals describe retired seller staff, separate finance roles, or former workspace routes. Treat redirects and alternate URLs as entries into their canonical workflow. Use historical orders to verify the paths that still apply to those orders. [Role contract](../../Downloads/Website/docs/four-role-workflow.md) · [Operations handbook](../../Downloads/Website/docs/operations-handbook.md) · [Existing manual test inventory](../../Downloads/Website/docs/manual-test-cases.md)

## Public and Customer

| Workflow | Native completion and evidence |
| --- | --- |
| Discovery | Open storefront, categories, maker and seller stores, active brands/deals, catalog and product media, available filters/sorts and search results. Reuse current discovery, availability and pagination rules. Verify one public link, one empty state, and one product unpublished after cache warmup. |
| Public information | Open published policies, Help/About/contact and other supported information surfaces from appropriate app destinations. Preserve canonical links and publication hold behavior. |
| Identity and recovery | Register a Customer, verify its configured email or phone flow, sign in, reset or change a password, sign out and use device/session actions under current policy. Exercise recovery from mail or app links, expiry and session revocation. |
| Account and preferences | Manage supported profile, saved addresses, wishlist, seller follows, notifications, privacy consent and privacy requests. Complete the authenticated deletion flow and document retained business records and web entry. |
| Cart and checkout | Preserve current guest basket behavior and merge eligible lines into the signed-in cart under the same server rules. Verify cart update/removal, stock and quote changes, any active promotions or coupons, address review, pending order creation and eligible payment resume. Compare signed-in state across app and web. |
| Orders and after-sales | View current and historical orders, maker packages and tracking, receipts, applicable invoices and credit notes, eligible cancellations/returns, refund state and verified purchase reviews. Open support, attach permitted evidence, and read customer-facing replies. |

[Storefront UX](../../Downloads/Website/UX-CONTRACT.md) · [OpenAPI](../../Downloads/Website/docs/api/openapi.yaml) · [Cart repository](../../Downloads/Website/internal/adapters/postgres/commerce_repository.go) · [Privacy contract](../../Downloads/Website/docs/privacy-retention.md) · [Fulfillment](../../Downloads/Website/docs/marketplace-fulfillment.md)

## Seller

| Workflow | Native completion and evidence |
| --- | --- |
| Shop setup and profile | Edit supported seller profile information and work through onboarding, approval/suspension and remediation. Carry over invoice/parcel setup submissions, current pickup selection and any seller-visible readiness steps. |
| Listing and media | Create, edit, archive and restore eligible listings and variants. Choose from permitted taxonomy, upload and reorder photos, recover interrupted uploads, and submit or resubmit for review. Verify seller ownership and draft/public visibility. |
| Inventory | Read variants, reservations, and low-stock alerts. Submit supported adjustments or bulk actions with current stock guards. Check stock after timeout or conflict. |
| Sales and fulfillment | Accept or reject eligible orders, allocate quantities, confirm measured parcels, find packing slips, track provider jobs and manage allowed pickup, label or manifest actions. Verify package-specific state for multi-seller and historical orders. |
| Returns and support | See authorized returns and policy state. Open and reply to seller cases and private company confirmations. Verify that customer case attachments and staff notes stay within their approved audiences. |
| Earnings and reports | Read current balances, commissions, analytics, settlement references and supported exports. Verify former and current settlement states and access boundaries for private bank proof. |

[Operations handbook](../../Downloads/Website/docs/operations-handbook.md) · [Fulfillment](../../Downloads/Website/docs/marketplace-fulfillment.md) · [Catalog management](../../Downloads/Website/docs/catalog-management.md)

## Admin and Shipping Support

| Workflow | Role coverage and native evidence |
| --- | --- |
| Marketplace operations | Admin uses supported seller, product, review, brand, category assignment and inventory actions within current capabilities. Map live directories, dashboards, analytics, filters and exports by actual permissions. Confirm role-specific publish/approve differences before adding each action. |
| Support and coordination | Admin and Shipping Support can use the support functions granted to their role. Include filters, authorized order context, replies, private seller confirmations and courier follow-up. Verify conversation audience, evidence scope, routing and audit. |
| Delivery and exception queues | Admin uses the allowed delivery, NDR/RTO, cancellation, returns, failed-job and provider follow-up actions. Shipping Support uses its authorized coordination actions and hands off when an Admin decision is required. Verify per-action permission and carrier evidence. |
| Payment and finance | Admin can work applicable payment reviews, refunds, reconciliations, documents and settlements. Confirm exact audit, order proof, provider and ledger states. Verify that Shipping Support receives no finance records through deep links or public app screens. |
| Bulk and conditional tools | In the current Administrator scope, include every supported bulk command/export and feature-gated control. Verify limits, valid records, confirmation and partial failures against the corresponding website behavior. |

[Current role permissions](../../Downloads/Website/docs/four-role-workflow.md) · [Shipping and returns](../../Downloads/Website/docs/marketplace-fulfillment.md) · [Finance control contract](../../Downloads/Website/docs/api/manual-settlements.md) · [Catalog management](../../Downloads/Website/docs/catalog-management.md)

## Super Admin

| Workflow | Native completion and evidence |
| --- | --- |
| Marketplace and finance | Complete the company actions available to Super Admin. Recheck actor capabilities for each action. For settlements, use independent preparer/approver accounts, verify private evidence, compare the current revision, and record or confirm an external transfer as appropriate. |
| Identity and role administration | Use the current user directory and supported account creation, edits, suspension, deletion, role repair/assignment and session controls. Exercise reason/confirmation, protected-order references, role revocation and the last-active-Super-Admin guard. |
| Catalog, publishing and bulk | Complete available categories, taxonomy placement, cross-listing, review and publication controls. Show consequences before public changes. In bulk flows show selected records, eligibility and the exact operation, then reconcile the result. |
| Fulfillment and seller readiness | Verify seller pickup and invoice settings, taxes/return classification, parcel setup, provider readiness, checkout controls and guided remediation in the current application. Demonstrate manual shipping and exception controls only as permitted by the actual availability and evidence. |
| Audit and platform settings | Read authorized audit, security, operations and reporting screens, filtering and export. Change settings exposed by the website using their recorded validation and audit controls. Verify feature availability and consequences from reported backend state. |

[Role contract](../../Downloads/Website/docs/four-role-workflow.md) · [Category controls](../../Downloads/Website/docs/catalog-management.md) · [Operations handbook](../../Downloads/Website/docs/operations-handbook.md) · [Fulfillment and readiness](../../Downloads/Website/docs/marketplace-fulfillment.md)

## Evidence for the first release

1. Record one row for every current action in the baseline inventory. Include workflow ID, guest/role, allowed state, record ownership, web route and handler, mobile screen, API, expected result, failure states, required fixtures, Android status and iOS status. Include approval stages and exports as separate actions when they have different permissions or effects.
2. Cross-check navigation, visible page actions, registered web and JSON routes, server authorization and the current manuals. Check feature/provider switches against both enabled and unavailable configurations. Where sources disagree, verify the current runtime and record whether the route is active, gated, an alias, or retired. Tie each decision to the baseline revision and keep the inventory updated as Website main changes.
3. Test that each native action produces the same backend state or refusal as the corresponding web action. Cover history, stale updates, permissions, sibling tenant data, interrupted requests, and audit/ledger events where applicable. Test role denial for direct requests as well as UI navigation. Use a disposable data set for money, identity, payments and delivery.
4. Run the signed Android and iOS candidates through every role and attach evidence by build number and Go revision. A launch required action with no verified native flow blocks both-platform parity until it is complete or the owner explicitly changes scope. Store review access, sample roles and data, provider credentials and external configuration are launch prerequisites tracked alongside parity.

Example test row:

| Action | Who | Success | Rejection and recovery |
| --- | --- | --- | --- |
| Confirm settlement transfer paid | Recorded independent approver with current company access | Approved revision and recipient match the private proof. A real transfer already exists in the operator workflow. Go atomically updates the batch and payable ledger and records the approval. | Reject a stale revision, preparer-as-approver, held batch or changed recipient. After connection loss read current batch state before presenting retry. |

[Settlement protocol](../../Downloads/Website/docs/api/manual-settlements.md) · [Release evidence checklist](../../Downloads/Website/docs/release-checklist.md)
