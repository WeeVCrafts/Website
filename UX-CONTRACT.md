# Weevcrafts UX contract

## Seller fulfillment and guided checkout

Seller Fulfillment links Operations and Setup. The seller submits invoice details once and Super Admin verifies invoice and pickup once. Product options show parcel, tax, return and inventory exceptions. Reusable parcel profiles apply by explicit selection or confirmed seller default. Valid variant measurements take precedence. A preview lists affected options before assignment or a default change. Setup and public checkout eligibility have distinct statuses. Super Admin can approve matching submitted tax and return details within one seller after verifying all listed options.

Checkout progresses from Delivery address to Review and pay. A quote reflects the current PIN, cart lines, prices and credits. Back navigation preserves form values. Recovery identifies the protected field or offers a route back to the saved cart. Only provider-confirmed transit estimates are shown. Payment verification uses the saved order reference and server payment state.

Production seller Products, Fulfillment and customer purchase controls use the
same checkout eligibility. Seller actions link to the relevant setup or inventory
screen; marketplace checks belong to Super Admin. When checkout is unavailable,
Buy Now is disabled and shoppers can keep items in their cart. Authorized staff
see the action they can take, and shoppers see actionable delivery guidance
without provider configuration details.

Seller and Super Admin workspace guidance shares the portal task component. Catalog, inventory, orders, returns, support, publishing, finance and access workflows have contextual next actions. Read-only dashboards, reports and audit screens point to the relevant records. Existing record pages and forms retain their permission checks, confirmation and audit behavior.

## Fulfillment setup — 17 November 2026

Super Admin Fulfillment opens the approved guided Setup; `tab=operations` opens
orders and exceptions. Other roles retain their fulfillment workspace. The guided
content is scoped to Setup with one task form rendered per selected product.
The shared Super Admin sidebar, header and desktop collapse preference apply
throughout Operations and Setup. Guided styles belong to the workspace content. The
server chooses the first missing task and recomputes it after each successful
save. Progress labels derive from current database readiness. Invoice and pickup
profiles are shared by the selected seller; parcel, tax and classification belong
to the selected variant. The combined tax/classification save is transactional.

Native selects, shared errors, busy states, notifications and unsaved-change
confirmation remain canonical (`ui-standards.js`). Setup URLs allow only selected
IDs, filters, cursors and step; legal details and verification notes stay in private
POST bodies. Invalid saves retain entered fields and focus the first error.
Shiprocket pickup reads are explicit and reverified on save. The review separates
setup completion from stock, policy, application switches, launch selection and
PIN serviceability. Pilot, launch, policy publication and shipping pause each have
a dedicated task page and retain all backend prerequisites. Setup never enables
checkout automatically. Phone layouts retain the same native form and a compact,
expandable progress list; all task links work without JavaScript.

## Marketplace fulfillment — 15 November 2026

The existing customer, seller and company shells host the shared fulfillment
workspace. It reuses native labelled fields, the shared confirmation/validation
and busy-state owners, no-store authenticated routes and server-confirmed
mutation feedback. Order and exception lists use cursor pagination. Sellers
confirm actual package quantities, weight and dimensions before booking;
carrier labels remain distinct from packing slips and seller invoices.
Customer item cancellation/refund/exception-return controls follow server
eligibility. Company refund approval is explicit; pending provider work never
claims completed payment, delivery or refund. Forms retain rejected entries and
avoid blind retry. Existing support conversation boundaries remain intact.
Company users can start an eligible paid-item cancellation from the order's
Returns & refunds workspace. The guided item review creates a pending refund
request and clearly states that no provider money movement occurs until an
authorized finance approval.
Historical orders keep their recorded return policy. New handmade purchases
exclude standard returns; company staff review exceptions. See
`docs/marketplace-fulfillment.md` for the state, financial and launch contract.

## Seller reference workflows — 2 November 2026

Seller summaries use complete seller-owned datasets independently of search and
pagination. Database failures remain unavailable states rather than zero counts.
Product and inventory summaries exclude archived listings. Inventory counts
active variants and preserves the configured strict-below low-stock threshold.
Stock adjustments add or remove available units and preserve reservations. The
inventory view refreshes across tabs and preserves in-progress inputs. Orders
summarize paid order states. Returns count each request once despite multiple
seller items; closed means rejected or received.

Return filters are q, status=pending|approved|rejected|received and
range=all|week|month. Unsupported status/range values normalize to All statuses /
All time. Filters run before pagination and retain seller ownership. Sellers
continue to read return and settlement records through existing permissions.
There is no new seller settlement-creation or refund action.

For sellers, /notifications supports filter=all|unread|orders|support. Support
includes seller coordination updates. Cursor links preserve the filter. Counts
cover the recipient's entire inbox, and mark-all-read updates only that recipient.
Individual read actions retain existing CSRF, ownership and safe-link checks.
Other roles keep their existing notification presentation.

Profile preview reflects local edits without persistence. Save remains explicit;
existing audit reasons, uploads, recovery and unsaved-change guards remain.
The public storefront link appears only for an active seller with an approved
product, using the storefront's existing maker slug convention. Support counts
cover all seller confirmations, with open confirmations awaiting a response.
File dropping enhances the native picker; server attachment limits stay authoritative.

Desktop rail preference uses weevcrafts.seller.sidebar-collapsed. Storage failure
falls back to usable in-memory state. Mobile drawer state remains independent;
Escape dismisses a rail tooltip without moving focus into closed navigation.

## Super Admin workspaces — 2 November 2026

User Management replaces the four separate sidebar entries for Users, Roles,
Security and Settings. Internal tabs retain `/super-admin/users`, `/roles`,
`/security` and `/settings`; related audit and health pages highlight the group.
This supersedes earlier navigation descriptions requiring separate entries.
Settings displays supported runtime configuration and health links.

Desktop collapse preserves a 64px icon rail, accessible names and keyboard
tooltips. Mobile navigation retains focus containment, backdrop/Escape dismissal,
focus restoration and independently scrollable navigation. Desktop preference
does not force the mobile drawer open.

Charts use PostgreSQL aggregates with 7/30/90-day URL-backed ranges. Summaries
are independent of table pagination. Account, inventory, return and support
filters remain committed in URLs. Read-only CSV exports apply matching filters
and protect spreadsheet cells from formula interpretation. Database failures
display unavailable states; zero records display truthful empty states.

Existing mutation endpoints and authorization own all operational changes.
Account confirmations, audit reasons, session revocation, last-Super-Admin and
deletion safeguards remain required. Reserved inventory stays protected. Finance
only exposes existing ledger operations. No database migration is introduced.

## Seller responsive layout — 23 October 2026

Short seller action labels stay on one line; complete controls move to the next
toolbar row when space is insufficient. Tables retain semantic headers and named,
focusable overflow regions, switching to explicitly labelled records at 720px.
Long references and filenames remain available without truncation on phones.
Support creation and replies reuse shared inline validation, retained input/files
on a rejected enhanced submission, duplicate prevention and native file selection.
Closed support requests retain their history and omit the reply form. Filtering,
pagination, request limits and server authorization keep their existing contracts.

## Shopping reliability — 17 October 2026

This amendment supersedes earlier references to hero arrow controls. Hero slide
selectors and swipe remain functional, with existing rotation and reduced-motion
rules. Category scroll buttons appear only when needed, expose previous/next
names, disable at the respective boundary and recalculate after content/size
changes. Native scrolling and category links remain available without enhancement.

Wishlist writes commit their visible state only after server confirmation. Every
rendered control for the same product shares saved/pending state, blocks duplicate
activation, retains its visible heart and synchronizes after HTMX settlement.
Failed writes retain the prior state and allow retry; expired sessions use the
existing sign-in prompt. Removing a saved card focuses the next/previous saved
card or the empty-state browsing link. Existing wishlist APIs and CSRF checks own
persistence and authorization; no shopping state is stored in browser storage.

Background cart/wishlist counts refresh independently without product hydration.
Transient reads retry once; cancelled, unauthorized and obsolete reads do not.
Background failure preserves the last usable count, never shows an error toast
and never disables shopping. A count failure cannot turn a confirmed wishlist
write into a reported failure. Older refresh responses cannot overwrite newer
confirmed wishlist changes. Direct action failures still receive useful feedback.

## Customer workflow refinement — 17 October 2026

Customer order history uses server pagination at 20 records per page. Existing
All, Active, Delivered and Cancelled filters apply before pagination; their
counts describe the full owner-scoped history. Empty/out-of-range pages clamp
to a usable page. Detail links carry only validated order-list filter/page state,
and Back to orders restores that state. URL-backed order and return filters use
ordinary navigation semantics.

Legacy payment-state URLs cannot establish payment success. Without an order
reference they open payment activity; with an owned reference they open the
persisted order confirmation. Unknown or foreign references return not found.
Confirmation payment and delivery progress reflect saved financial and parcel
states, including packing, ready-to-deliver and partial deliveries.

Customer profile, address, preference, review, support and order-action forms
reuse shared validation, stable busy controls, duplicate submission prevention,
inline failure recovery and unsaved-change protection. Recoverable failures keep
entered values and selected files in the current document. A session redirect
shows an inline reauthentication instruction instead of silently discarding work.
Nothing saves private form drafts to browser storage. Address deletion and unpaid
order cancellation use the shared confirmation dialog with focus restoration.

Order help links carry an ownership-validated reference into the support form.
If support text saves but photo storage fails, open the saved conversation with
an explicit partial-save notice; do not invite the customer to recreate it.
Notification inbox and notification preferences have distinct navigation labels.
Customer order live-update controls stay inside the content column. Refreshed
forms regain shared validation and confirmation behavior. Privacy requests and
consent changes retain recoverable input; eligible data deletion requires explicit
shared confirmation before its existing server-authorized action.
Unavailable checkout payments explain that the cart is saved and offer a retry
later without exposing deployment configuration.

## Seller workflow amendment — 17 October 2026

Product entry exposes basic details, pricing, stock, tags and photos together.
Advanced details and variants use native disclosures. Keep entered values on
validation failure and focus the first invalid field. Without JavaScript, all
editable sections remain available in one native form. Save
product draft never submits for marketplace approval. Successful create and
edit return to the saved editor. Gallery media and variants remain attached to
that product. A cover failure after saving opens the saved product's editor
with retry instructions; it never asks the seller to create another draft.
Submission for review is a separate action and is disabled while edited product
fields have unsaved changes. Server validation retains values and identifies
money/upload corrections when available; session and permission errors remain
closed to unauthorized users.

Inventory filters (`q`, `stock=low|out`, `page`) are server applied before
pagination. Product stock summaries sum active variants; archived variants do
not appear as editable inventory. Adjustments use Add stock or Remove stock,
positive integer quantity and a required reason. The preview is labelled as an
estimate; only the server commits availability. Reserved units remain unchanged.
Legacy signed `delta` submissions remain supported. The selected variant's last
20 adjustments are seller scoped and show before, change, after and reason.
Adjustment success preserves list state and reloads committed quantities.

Orders use one bounded queue with URL-backed search and stage filtering. Page
counts are distinct from matching totals. Opening an order and returning retains
list state. Order details offer only the next permitted stage action, require
carrier/tracking before shipping and reveal custom carrier entry for Other.
Payment eligibility, seller ownership and revision checks remain authoritative.
Live refresh preserves focused controls and unfinished fulfilment input. Enhanced
form conflict responses retain entered details and offer an explicit reload.
Returns navigation remains available on seller order details.

The homepage crossfades outgoing and decoded incoming slides together over
450ms ease-out. The outgoing slide becomes inert immediately and is hidden when
the fade ends. Rapid navigation accumulates requested selections, cancels stale
image work and cleans up animations. Reduced motion switches immediately with
autoplay disabled. Existing four-second autoplay, visibility/focus/hover pauses,
swipe, arrows, selectors and deferred media remain. No Pause/Play button is added.

## Catalog amendment — 16 October 2026

The homepage uses one responsive five-slide hero with a four-second autoplay interval, arrows, selectors and swipe. Per the owner's follow-up, no Pause/Play buttons appear. Hover and keyboard focus pause rotation; leaving resumes a fresh interval. Manual selection/swipe restarts the interval unless paused. Hidden/offscreen pages stop timers; reduced motion disables autoplay. Image loading failures keep the current slide usable.

Admin/Super Admin own category creation, display names, stored photographs, navigation visibility, ordering and product cross-listing. Sellers choose existing primary categories. Category membership may be multiple, but a product always retains a primary category for existing reporting/commissions. Bulk operations apply only to selected products on the current bounded page and commit atomically; primary removal requires replacement. Category image failures preserve prior media and entered metadata. Changes retain server role checks, CSRF and audit reasons, and refresh category/product projections through the database revision; database-only and in-stock searches read fresh availability. The importer defaults to read-only validation and creates only drafts from actual supplied inventory; repeat runs preserve stock and unrelated records.

Customers browse, choose and track Indian craft purchases; sellers author listings and fulfil orders; operators work within their assigned role. English interface, INR currency and existing server date/time policy. Accessibility target: WCAG 2.2 AA; verification reports state coverage rather than claiming certification.

Authoritative behavior: `docs/role-workflows.md`, `docs/api/openapi.yaml`, `docs/secure-customer-update.md`, server authorization and domain lifecycle services. Visual intent: `DESIGN.md`. No payment, permission or retention rules are changed by visual work.

## Canonical UI Map

| Capability | Canonical owner | Source of truth | Allowed variants | Verification |
| --- | --- | --- | --- | --- |
| Select/Listbox | native labelled select in templ | server field contracts | OS popup accepted; boolean `selected?=` | rendered selection, keyboard and popup |
| Form | `ui-standards.js`, existing handlers | server validation | multipart editor, checkout steps, portal updates | invalid/failure/success with preserved input |
| Scrollbar | `ui-standards.css` | runtime CSS tokens | geometry-only table overflow | narrow viewport, focus, computed styles |
| Toast | existing `#ui-toast` and persistent portal notices | server result | success/error text and live region | existing UI checks |
| CRUD | existing HTTP handlers/application services | domain lifecycle, role permissions | existing redirect destinations | Go and portal workflow tests |
| Confirmation | shared native dialog in `ui-standards.js` | consequence on triggering form/button | reversible archive, media removal | Cancel, Escape, focus restoration |

## State and navigation

Actions use buttons; navigation uses links. Sold-out products cannot invoke purchase actions. A sole technical default variant is submitted invisibly, real choices retain labelled selection. Stock state updates all purchase controls. Empty cart offers shopping; checkout appears only with items. Saved address selection agrees with prefilled fields; changing fields indicates a custom address. Shipping remains an estimate until the server confirms a quote. Step transitions retain fields and focus the new heading.

Catalogue query, category, maker, availability, price, sort and page live in URL state. Removing one filter keeps all others and resets page. Facet search is local, has no submitted field name, and does not dispatch remote requests. HTMX requests replace superseded listing work. Dashboard previews are bounded and link to full queues. Table regions are labelled and focusable; cells retain explicit headers and mobile labels.

Support queues navigate to focused cases; status and internal notes belong to the case detail. Reply text remains distinct from internal notes. Only server-allowed status transitions are offered. Existing masking and CSRF remain intact.

Seller money fields show rupees with two decimals; conversion to integer paise occurs exactly on the server boundary. Invalid or over-precision values are rejected, never rounded silently. Legacy integer fields stay supported for existing clients. Create/edit success follows existing owning routes. Failed uploads keep an actionable saved-draft route rather than creating a duplicate on retry.

## Feedback and recovery

Shared form validation uses inline correction text and first-invalid focus, retaining constraint metadata and server validation. Duplicate submissions are blocked; failures keep typed values. Native selects and dates intentionally retain platform popup behavior. Destructive operations keep explicit confirmation and actual server eligibility. Search clear returns focus; no native alert/confirm product dialogs.

Modal navigation and confirmations contain focus, support Escape and restore the trigger. Native textareas retain sufficient height and shared auto-grow. Reduced-motion feedback is immediate. Titles retain the established `{page} - WeevCrafts` convention. Existing 403/access-unavailable and not-found routes remain role-safe; no resource or private data exposure is added.

The shared header's profile disclosure uses a button with an expanded state and ordinary navigation links. Opening moves focus to its first link; Escape closes it and restores the button. Outside clicks and focus leaving the disclosure close it without trapping focus. Opening the navigation drawer closes the disclosure. Wishlist and cart counters retain their existing IDs and live updates as direct header actions. Mobile account navigation collapses into an accessible native disclosure. Checkout includes Back and Edit actions that preserve fields, with focus on the destination heading. Existing private profile-photo access remains session scoped.

Customer password changes require the current password, the existing password-length policy and CSRF; their atomic commit invalidates previous sessions and recovery tokens. Emails distinguish received orders from captured-payment confirmation and include authenticated tracking links. Local payment simulations never appear in production; delivery progress reflects seller-recorded fulfilment rather than fabricated courier scans.

## Company support and account roles

Customer, Seller, Admin and Super Admin are the only assignable roles. Admin and Super Admin share the established operational shell; only Super Admin receives account, role, security, settings and audit controls. Seller navigation contains no Team workflow.

Private confirmations use the shared support shell, semantic statuses, explicit field labels, CSRF-backed forms and duplicate-safe submission keys. Customer replies, internal notes and seller confirmations are separate channels. Each seller sees only its own items and recorded fulfilment events. Closing coordination records never completes delivery or financial processing. See `docs/four-role-workflow.md` for the authoritative transition and rollout rules.


Account updates (2026-10-12): all four roles share a protected notification inbox and unread bell. Opening an update uses an ownership-scoped, CSRF-protected POST and then navigates to its case or order. Company replies notify the case owner; customer/seller replies notify active company operations accounts. Private seller coordination stays separate and never copies message text into notification summaries. Badges refresh every 30 seconds while visible; no browser push permission is required.

Checkout confirmation is an authenticated order-owner page, survives refresh, and uses persisted payment/fulfilment state. In the explicitly configured local payment mode, Place order completes the simulated payment automatically and discloses that no money was charged. Real payments still require verified provider results. Payment retries reuse the saved order; delivery steps are never inferred from order creation. SMTP QA stays isolated from the Resend production sender.

## UI-only implementation, 14 October 2026

The shared UI requirements cover all current role screens. Shopping-specific stories/controls stay in the customer journey; portal screens keep role-aware navigation and task-focused density. HTTP routes, form names, CSRF, permissions, paise arithmetic, stock reservation, payment verification and recorded fulfilment transitions are unchanged.

Search suggestions own their fragment selection (`hx-select="unset"`) rather than inheriting the submitted search form's full-page selector. The existing 300ms debounce, replace/cancellation contract, native submission and IME guards remain. Facet search is local only. Filter queries remain URL state; no authenticated HTMX page snapshots are written to local storage.

Cart rows and amounts are refreshed from existing server-rendered cart HTML after mutations. Client code may enhance the photo from the existing product response, but does not calculate the payable total or assume a variant. Multi-option and unknown-option cards navigate to the detail page. Wishlist removal/saving uses the confirmed response and synchronizes pressed state. Direct Move to cart/Undo and recents are omitted where they would add ambiguity or require unsupported behavior. Quick view is specified in the later customer reference implementation section.

Read-only startup/badge requests stop before navigation teardown and resume after a cancelled navigation or restored page. Financial and other POST requests are not cancelled by this mechanism. Notifications retain the existing visible-page 30-second polling contract and ownership-scoped POST; Read and Unread are textual states. Existing temporary checkout idempotency metadata remains part of the transaction contract, not a source for displayed prices or payment success.

Media upload feedback describes actual preparation, upload and verification phases, with bounded local previews and retained retry selection. A saved draft is not recreated after a later media failure. Unsupported ordering/cover-selection services are not invented. No new storage bucket, provider integration, analytics, email delivery or infrastructure change is part of this release.

Verification scope and outstanding physical-device, native-zoom, screen-reader, live-provider and storage integration checks are recorded in the implementation ledger. Plain server-owned HTTP error responses and download resources retain their existing transport behavior.

## Discovery and account access follow-up, 14 October 2026

The user's preview review explicitly approves browsing without sign-in. Existing public Home, catalogue, category, search, brand/maker and product-detail routes remain public; the frontend must not open an account dialog on arrival or intercept their links. Authentication, role checks, CSRF and protected server routes remain unchanged. Sign-in is requested only for a protected action/link, with Close, Keep browsing and native Escape returning focus without performing that action. Native modified links remain native.

Account screens offer a visible Continue browsing link, a compact policy/help footer, correctly associated fields, password-manager/paste support and the existing password requirements. Sign-in/sign-up links preserve only the existing validated internal `next` path. Shared inline validation runs before the intercepted auth submit; requests are duplicate-guarded, errors retain input and busy state always clears. Email and username sign-in stays available. Google sign-in supports existing customers and sellers. New Google users see the privacy and terms checkbox immediately above Create account. Existing accounts may require their current password before linking Google. No new identity provider, guest checkout, guest mutation capability or weaker authentication rule is introduced.

## Customer reference implementation — 15 October 2026

The customer-approved desktop reference establishes two header rows and a light footer; narrow screens keep visible search and existing protected account actions. Existing navigation, counters, profile disclosure, session rules, notification behavior and sign-out endpoints remain authoritative. Seller/Admin/Super Admin shells are outside this visual change.

Quick view uses a native dialog owned by `quick-view.js` and `storefront_reference.templ`. A GET to the existing `/products/{slug}` route with `HX-Request: true` and `HX-Target: product-quick-view-content` returns only its product fragment; ordinary GETs return the full page. Responses retain private/no-store caching. The dialog handles pending, unavailable, failed/retry, sold-out, and real variant-choice states; Close/Escape aborts pending reads and restores focus. Modified product links remain native. A real named variant requires explicit selection even if it is the only choice. Unknown choices never enable purchase. Successful cart addition closes Quick view before opening the existing cart drawer, with focus restoration to the original card. Failures retain the dialog and option and show an inline status. Protected actions keep the established sign-in prompt.

Homepage cards remain compact and listing cards retain Quick view/purchase actions after server-driven wishlist replacement through `card_actions`. The server reloads current variant data for the replacement. Catalog filter keys, price bands, sorting, paging, stale-request replacement and open-sheet preservation remain unchanged. Unsupported facets are omitted; editorial collection links use existing category or text-search queries. Footer marketing access goes to the existing notification-preferences workflow.

The homepage has five slides, automatically advancing every 4 seconds. Visible Pause/Play, previous/next and five selectors stay keyboard-accessible. Hover, focus, manual selection, tab hiding and reduced-motion changes pause playback. Reduced-motion users start paused and may explicitly play. Automatic advances do not announce through the live region. Only activated slides load their responsive photographs.

The normal local Docker preview uses existing real application services and persisted
records. Seed commands and simulated payment/delivery switches are not part of
startup. Missing provider configuration leaves its existing workflow unavailable;
it never produces invented payment or fulfilment success. Air rebuilds the real
Docker app before refreshing its local browser proxy. Internet production validation
still requires HTTPS, secure cookies and the established database/storage TLS rules.

## Storefront editor and publication

Business authority: the accepted Storefront Editor and Super Admin Publishing
plan, documented in `docs/storefront-editor.md`. Admin prepares drafts; only
Super Admin publishes or requests changes. Submitted drafts are locked.
Expected versions reject conflicting saves and publications; proposed form
values remain available and an explicit reload opens the latest saved draft.
Publication shows a comparison with the current storefront. Restoration creates
a new draft and preserves commerce history.

The editor reuses AdminDocument, native selects/dates, ui-standards validation,
confirmation, busy states, notices and unsaved-change protection. Workspace
navigation wraps into an accessible horizontal tab navigation on narrow screens;
settings retain natural document scrolling and preview has its own horizontal
scroll region. Section dragging has numbered order and Move up/down alternatives.
Category discovery uses numeric order then stable slug at every surface.

Previews use the customer renderer, require current Admin/Super Admin access,
are no-store/noindex and accept only GET. Preview scripts disable shopping and
account mutations and skip account/cart hydration. Cart/checkout previews may
show a clearly marked read-only example using an available catalog product.
No inventory, customer history or financial transactions are created for previews.

Category presentation, customer settings and promotion definitions use this
workflow. Legacy POST routes cannot publish changes. Catalog approval, product
assignment, seller fulfilment and historical customer data retain their existing
permissions. Disabled shopping actions are rejected on the server. Checkout
uses a pinned policy revision and stores the order-time policy snapshot.

## Guided editor and direct purchase amendment — 17 October 2026

This amendment supersedes earlier Add to cart success destinations. Every
confirmed product addition navigates to the cart page. Quick view closes before
navigation. The header cart trigger retains its existing drawer behavior.
Buy now checks out only the selected option and quantity through a customer-owned
24-hour context. Normal cart contents and counters remain separate. Starting a
context never reserves stock. Quotes and placement use existing policy, money,
coupon, locking and payment services. Uncertain placement retries reuse the
same context and request key; a completed context opens its saved owned order.
Sign-in retains product selection without automatically placing an order.

Storefront authoring opens an overview, groups tools and retains existing draft
URLs. The outline and preview select the same contextual inspector. Guided help
is dismissible. Live previews debounce 300 ms, ignore obsolete responses, and
never persist a draft. Save is explicit. Invalid proposals retain the last valid
preview, and save failures retain inputs. Unsaved navigation offers Save draft
and continue, Discard changes, or Keep editing through the shared confirmation.
Structural mutations require resolving pending content changes. Draft review,
publication, restoration, locking and conflict rules remain authoritative.

Image selection and upload happen within the editor; upload focus controls apply
to the new asset and do not alter retained release media. Link/content repeaters
use validated structured data with native legacy form fallback. Destination
suggestions come from actual published/draft pages, categories, approved products
and active makers. Presets remain draft presentation data. Empty merchandising
selections warn without creating inventory. Preview-frame communication checks
origin, source window and allowed targets. Customer mutations stay disabled in
previews. Native dialogs contain focus, support Escape and restore their trigger;
the admin navigation shell does not intercept Escape from an unrelated dialog.

## Guided administration - 2 November 2026

Users owns account creation/editing, Roles owns access assignments, and Security
shows audit activity and contextual links. Modal cancellation checks unsaved
changes, restores focus and clears password input. Rejected saves retain values;
successful account edits preserve validated user-list filters and page state.

Only Super Admin can permanently delete editable storefront drafts, using CSRF
and expected-version checks. Confirmation identifies the draft and initially
focuses Cancel. Submitted drafts require Request changes first; published
versions, immutable releases and media are retained. Deletion is transactional
and audited. Draft history remains paginated. Category images and presentation
are saved together in a private draft. Catalog assignments still require a
published category. Manual product rows retain selected-product order.

Seller Studio has one Account entry at /seller-admin/settings. Sections use URL
navigation and keep the current section visible on narrow screens. The Shop
profile describes the public studio. Personal & security holds private profile
details and personal addresses. Pickup addresses hold courier collection
locations. Legacy profile bookmarks open Personal & security, and legacy
account bookmarks open Account. The profile forms retain their existing
owner-authorized mutation routes.

The shared `TaskGuidance` component may surface one role-appropriate next
action on authenticated entry points. It must use an existing route and
permission boundary, remain dismiss-free and optional, and never replace the
canonical navigation. Responsive operational tables preserve labelled rows or
focusable overflow rather than introducing a second table implementation.

### Live role workflow audit — 2 November 2026

Customer account recommendations are drawn from the rendered owner-scoped
orders and address projection. View latest order opens that saved order;
Open support opens the existing request history. Tracking help carries the
selected owned order to the existing contact form. No guidance infers payment
or delivery progress beyond the saved order state.

Seller header search names its real scope. Inventory, orders and returns search
their existing queues; other seller screens search products. Order-stage and
stock filters remain submitted with their corresponding header search. Store
profile marks the current settings route. Escape on an unrelated seller form
or confirmation must not move focus into a closed navigation drawer.

Super Admin dashboard identity actions open Users, Roles and Security directly,
using the existing `CanSecurity` gate. Admin category presentation uses a
wrapping, bounded action at 320px. Server ownership, role checks, CSRF, audit
reasons, confirmations, money and lifecycle rules remain authoritative.

### Super Admin Storefront removal — 2 November 2026

The owner's subsequent decision supersedes the Super Admin editor workflows
above. Super Admin no longer sees or operates the current Storefront editor.
Authenticated legacy GET bookmarks return to the Super Admin dashboard with a
notice; editor mutations return 410 without changing drafts or published data.
The same restriction applies if Super Admin uses an `/admin/storefront` alias.
Admin's existing draft workspace and the published customer shop are retained.
The earlier screenshot audit documents the UI before this removal.

### Standalone category publication — 2 November 2026

This approved replacement supersedes the earlier category-authoring restriction
only. Active Super Admin may create or edit categories from Products. Save category
publishes immediately; the retired general Storefront editor remains unavailable.
Admin draft preparation and product-assignment permissions remain unchanged.

The category projection, immutable release, storefront head, media metadata and
audit event commit atomically under the head lock. Expected-release checks reject
stale saves. Other published content and historical image references are retained.
New categories require a photograph; editing may retain an existing or missing
legacy photograph. Slugs remain fixed after creation. Visibility governs customer
discovery, while existing category URLs and product editor choices remain valid.

Shared ui-standards owns validation, busy state, retained form values/files,
confirmation, native dialog focus and unsaved cancellation. Browser previews never
publish. Rejected saves retain proposals and offer explicit reload on conflicts;
uncertain network outcomes never trigger an automatic retry. Category forms submit
multipart data and use existing media normalization and delivery. New failed-upload
objects are cleaned up without deleting media referenced by prior releases.


### Homepage discovery and three-second slideshow — 3 November 2026

This approved homepage brief supersedes earlier four-second and arrow-removal
rules. The shared five-slide controller rotates every 3000ms, wraps, and resets its
interval after manual arrows, selectors or swipe. Hover, keyboard focus, hidden
tabs and offscreen viewing pause rotation. Reduced motion keeps manual navigation
without autoplay or crossfade. Inactive content remains inert. The next photograph
is prefetched only after the visible hero loads; slow or failed photographs retain
the current usable slide, with accessible failure feedback on manual selection.

Only Home receives the utility/header/hero/category/trust/Featured composition.
Header search on Home submits through native document navigation so its conditional
stylesheet and header cannot leak into a content-only search result. Other routes
retain their existing HTMX search, header and footer trust placement. Shared menu,
profile, wishlist, cart, search suggestions and authentication remain authoritative.
Shipping reflects saved policy; customer catalog records and published visibility
control category circles and cards. Empty sections remain truthful. No generated
review image becomes application content without a separate manual upload/save.


### Published category photograph recovery — 3 November 2026

Storefront media returns no-store for errors and private previews. Immutable
caching starts only after a successful published object read. A failed variant
may use its saved original; the browser also retries the original once before
its existing placeholder. Retries are bounded. Logs identify media and width,
never credentials or storage URLs. Category order remains the saved display
order with slug ties; spacing never changes ordering. Local review packs remain
excluded from publication and deployment.

### Customer media resilience — 3 November 2026

Authorize every uploaded-media request before consulting disposable derivatives.
Keep originals and catalog assignments unchanged. Bound derivative memory, decode
dimensions and concurrent resizing. Private previews and failed reads use
no-store. Native video byte ranges stream through the existing approved-media
boundary rather than buffering the full upload before responding.

Defer full gallery videos until selection. Load first-frame thumbnails only near
the viewport, respect reduced-data preference, and retain the saved product photo
if decoding fails or exceeds the preview deadline. Unsupported playback explains
the problem; loading failures keep retry and photo navigation available. Gallery
arrows, thumbnail keyboard navigation, enlargement dismissal and focus restoration
must continue to work at narrow widths and reflow.

### Preferred brand presentation — 3 November 2026

Use Weevcrafts consistently in customer, seller and company shells, browser titles,
Open Graph site names, organization/site metadata, and platform-authored copy.
The concise homepage introduction follows the hero in both published and fallback
renderers and appears once. Keep the existing hero typography, controls and timing.
Legacy editorial copy is normalized for display; URLs and historical records keep
their stored values. No external social profiles are configured or included in
this change, as confirmed by the owner.
# Checkout recovery contract

- Address validation and a policy-based PIN/quote check precede Review & pay.
  Recoverable failures retain entered fields. Save address for later uses the
  existing address workflow and suppresses identical saved-address duplicates.
- Payment attempts have independent provider identities. One failed attempt
  does not expire an otherwise payable order. Server totals and ownership remain
  authoritative; existing submit guards and checkout idempotency stay in force.
- Confirmation refreshes every 15 seconds while visible and pending, offers a
  manual check, retains saved content on failure, and continues the same order
  only while its reservation/payment state remains payable. Razorpay receives
  saved contact details; browser callbacks never establish capture themselves.
- Late/additional captures are recorded durably and hold fulfilment and payout.
  Active finance actors may revalidate stock or explicitly authorize the captured
  payment's refund with a reason. These refunds do not invent a merchandise return.
  Uncertain submissions are reconciled through provider reads, never retried by
  sending another refund POST. Normal customer refunds keep existing eligibility.
- Live payment activation requires separate authorization after sandbox checks.
  Production verification is read-only; checkout fixtures use isolated QA data.
- A provider-confirmed failed review refund can receive a new finance
  authorization. It uses a distinct receipt and binds the request to the failed
  provider refund ID. Replayed old forms cannot authorize another submission;
  prior refund identity and the new reason remain in the audit trail.

## Delivery checks and email history — 18 November 2026

The product-page PIN form uses the current option and quantity. Shared form
controls preserve focus, show inline validation and announce the result.
Changing the PIN, option or quantity cancels the earlier result. Carrier transit
estimates describe time after dispatch. Final delivery checks remain at checkout.

Super Admin can browse the paginated 30-day order-email history under Support.
Support sees delivery metadata only through an authorized case's linked order.
The existing Admin role owns Support access. History excludes message bodies,
recipient addresses and account action links. A delivered state means the
recipient mail server accepted the message. Human mailbox checks are separate.
The shared ui-table and ui-table-region own history layout and overflow.


## Order integration and seller verification — 19 November 2026

- `/orders/{number}`, `/seller-admin/orders/{number}` and company equivalents
  resolve the authorized order workspace. Old fulfillment order links redirect
  while authenticated document downloads retain their existing endpoints.
- Tab, filter and pagination state lives in the URL. Mutations retain existing
  handlers, role checks, CSRF, revision and idempotency guards. A successful POST
  records a request, not a provider-confirmed financial or delivery outcome.
- Return IDs are namespaced by record kind. Legacy records retain their original
  policy and actions. Seller summaries hide historical whole-order amounts.
- New order documents use official invoice PDFs and genuine AWB-specific labels.
  A missing carrier label remains unavailable. Historical printable summaries
  and address sheets remain explicitly labelled as such.
- Seller invoice and option tax submissions use typed payloads, revisions,
  audit history and owner notifications. Submitted versions are immutable;
  requesting changes keeps the hold, and approval never edits existing invoices.
- Mandatory authenticated CI exercises ordinary role handlers against disposable
  PostgreSQL/Redis. It has no provider credentials or live messages/bookings.
- The owner authorized checkout activation on 19 November after verification.
  Production price, legal facts, actual parcels and a genuine customer remain
  prerequisites; simulated CI delivery must never satisfy the live pilot gate.
