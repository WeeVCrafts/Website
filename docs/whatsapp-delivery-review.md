# WhatsApp delivery review and template submissions

## Evidence and scope

On 20 December 2026, 11 visible outbound records in MSG91 showed distinct message content. One order generated three customer messages within one second (request, cancellation, refund pending) and two seller messages in the same second (request and cancellation). A later refund confirmation was a separate event. A second order had a seller confirmation and review prompt one second apart. The records do not establish duplicate delivery of a single provider request. No customer identifiers, contents of private conversations or provider receipts are retained here.

## Local changes

- Ignore queued cancellation requests once resolved. Combine the customer's unsent completion and pending refund only when the refund request key matches that cancellation, order, item and recipient. Keep the seller's action separate. Keep processed refund notices and the complete in-app history.
- Keep the first eligible WhatsApp review reminder per buyer and order. Wait 12 hours from enqueue, within the existing 24-hour expiry. Skip buyers who already reviewed the order. The interval is a proposed default. Existing in-app reminders remain immediate. Check the separate review template approval and routing before release.
- Ambiguous MSG91 success without a receipt now requires operator review. Never resend automatically. Compare MSG91 records before any manual retry. A message already submitted cannot be recalled.
- The worker reports a fixed WhatsApp failure to backend Sentry at most once per five minutes when enabled. It does not track duplicate deliveries or prove receipt. No recipient, payload, error string or order identifier is sent.
- No schema or API change. Roll back by restoring the previous worker binary. Do not replay skipped rows. Previous clients retain their existing notification history and routes.

## Submitted for provider review

The owner approved both drafts. MSG91 listed both new records as Utility on 20 December 2026. The English status tooltip on each record read **In review** on the last refresh. Final approval remains unconfirmed. Existing records and production configuration were left unchanged. Proposed English utility messages for order events only. Keep review requests, support, payouts and onboarding on their own appropriate routes. Verify provider category and approval before switching any event mapping.

After approval, the optional entries below can be merged into the existing MSG91_WHATSAPP_TEMPLATES configuration during a separately approved deployment. Retain all current base keys. Include the existing namespace where required. Event-specific overrides take precedence. Remove the optional keys to revert formatting.

```json
{
  "customer_order_v2": {"name":"weevcrafts_customer_order_v2","language":"en","body_params":3,"include_url_button":true,"url_button_mode":"slug"},
  "seller_order_v2": {"name":"weevcrafts_seller_order_v2","language":"en","body_params":3,"include_url_button":true,"url_button_mode":"slug"}
}
```

Seller booking retries use the existing unique notification key per seller account and order. Six concurrent calls produced one notification and one outbox record in PostgreSQL 18. Customer booking uses the paid event identifier. Separate statuses, separate recipients and messages already handed to a provider remain independent. No end-to-end provider guarantee is implied.

### weevcrafts_customer_order_v2

```text
*WeevCrafts · Order update*
Order {{1}}
*{{2}}*

{{3}}

View your order for the latest details.
```

Button **View order** opens `https://weevcrafts.com/go/{{1}}` with the authenticated order route slug, independent of the body parameters.

Example using synthetic data

> **WeevCrafts · Order update**\
> Order WC-1042\
> **Items cancelled**
>
> Refund pending approval: ₹850.00. Check Returns & refunds for progress.
>
> View your order for the latest details.

### weevcrafts_seller_order_v2

```text
*WeevCrafts · Seller Studio*
Order {{1}}
*{{2}}*

{{3}}

Manage this order in Seller Studio.
```

Button **Open Seller Studio** opens `https://weevcrafts.com/go/{{1}}` with the seller route slug.

Example using synthetic data

> **WeevCrafts · Seller Studio**\
> Order WC-1042\
> **Items cancelled**
>
> Hold the affected parcel and check the remaining items in Packages.
>
> Manage this order in Seller Studio.

## Monitoring and verification

The Sentry 14-day Errors usage view showed one accepted event each for frontend and server, with no unresolved issues in the filtered feed. Source and production coverage are unverified. The owner authorized creation of the React Native project weevcrafts-mobile in the existing organization. No test event was sent. Mobile reporting requires explicit build-time configuration and verification on both devices. Existing mobile JS error filtering stays in place. Native crash capture remains off pending device privacy checks.

Local base 32c899d plus working changes. Extended Docker suites passed on PostgreSQL 17 and 18. After adding the multi-seller suppression, four targeted integration tests passed again on each version, with 11-table restore comparisons. The MSG91 adapter and Sentry failure tests use local substitutes. Production delivery, live provider formatting, large-queue performance, full release Docker UI flows and physical-device checks remain unverified for this candidate. No release approval.

## Local order communication check, December 25, 2026

Base `79703b8` plus local changes. Migrations 0112–0114 add display data, retry scheduling, fallback jobs and first transit handling. The seller comes from the purchase line. A missing or variant-only title falls back to the current product from that seller. The title and image may reflect later catalog edits. Package and cancellation notices use the affected quantities.

| Event | Customer | Seller |
| --- | --- | --- |
| Payment captured | Yes | Own lines only |
| Seller accepts | Yes | No |
| Shipped or first transit | Yes | No |
| Delivered | Yes | Own package |
| Pre-shipment cancellation completed | Yes | Affected seller |

The local QA compose overlay enables `MSG91_WHATSAPP_ORDER_V2=true` with outbound messaging disabled. Tests use synthetic orders and provider responses. When separately authorized, confirm both English Utility templates, retain the base mappings and review any per-event overrides first. Explicit event mappings take precedence. The switch fills in the two V2 mappings shown above. The current text templates use a public product photo link when available and an authenticated order button. For inline images, separately approve and map `customer_order_v2_image` and `seller_order_v2_image` to their corresponding `weevcrafts_` names, using the same fields plus an approved image header. Never add a header to the text versions.

For delivery tracking, set a unique secret of at least 32 characters in `MSG91_WHATSAPP_WEBHOOK_SECRET`. Configure [MSG91 outbound reports](https://msg91.com/help/webhook-new/how-to-receive-whatsapp-delivery-reports-via-webhook-new) to POST JSON with requestId, eventName and reason to `/webhooks/whatsapp/msg91`, using an Authorization bearer header. Verify request ID matching with an authorized test recipient before live activation. Super Admin → System health distinguishes API acceptance from delivery. Only an explicit rate limit without a receipt can schedule a single retry. Check uncertain outcomes and Meta failures before taking any manual action. Existing email job keys prevent duplicate fallback jobs.

No live activation, customer resends, GitHub push or deployment. For rollback restore the previous mappings and switch, remove the callback configuration and restore the previous app image. Keep the additive schema and audit records. Physical devices unavailable. Native delivery and live provider behavior remain unverified.

Local results for QA image `sha256:7eda9bc01a39bc0bdbd419de0d5735c9571d2e0476bd266d0236d9e45e748463` on the working tree

- Passed the Go suite (48 packages with tests), six WhatsApp integration cases against isolated Docker PostgreSQL 17, and mock MSG91 request and callback tests. The lifecycle case exercises database events with synthetic fixtures, including two sellers, a partial cancellation, duplicate failure reports and one fallback email job. A separate case covers courier transit with and without a pickup scan.
- Passed `scripts/phase0.sh verify` and eight Chromium order checks via `node scripts/verify-order-updates.cjs` at 360 and 1280 pixels, including keyboard navigation. Local synthetic screenshots in `.tmp/wa/{seller,detail,history,delivery}{360,1280}.png` are excluded from Git.
- Passed Chromium and WebKit adaptive checkout with ceramic mugs, including a local assertion for a loaded order confirmation photo and product name, duplicate prevention and balanced earnings. No real provider delivery tested.
