# WeevCrafts Direct Meta Cloud API WhatsApp Integration (No BSP)

WeevCrafts integrates directly with Meta's **WhatsApp Cloud API** (`graph.facebook.com/v22.0`) at **₹0/month platform fee** — paying Meta's direct Utility rate (`₹0.1150 + 18% GST` per delivered message in India, plus a free monthly tier of customer-initiated 24-hour service replies). Phone OTP is disabled/excluded by owner choice.

---

## 1. Architecture & Privacy Guarantees

- **Durable outbox (`transactional_whatsapp`)**: PostgreSQL trigger `queue_transactional_whatsapp` queues rows transactionally inside order, shipment, return/claim, settlement payout, seller approval, and support commits ([0108_whatsapp_delivery_status.sql](file:///c:/Users/Vinay/Downloads/Website/internal/adapters/postgres/migrations/0108_whatsapp_delivery_status.sql)).
- **Cost & noise filters baked into PostgreSQL**:
  - Unpaid `'Order received'` checkout intents never queue WhatsApp.
  - Duplicate Shiprocket `'Package in transit'` scans are suppressed (while **Manual delivery** `'Package dispatched'` stays enabled).
  - Single-parcel duplicate `'Order delivered'` is suppressed so delivery fires once per parcel with the opening-confirmation prompt.
- **Role-and-case dynamic resolution**:
  - `ClaimWhatsApp` enriches parcel events with live `courier`, `awb`, and `pickup_reference` from `marketplace_packages`.
  - Refund & weekly settlement notices carry safe formatted `₹` amounts without leaking private messages, return complaint reasons, or bank account details.
  - `metacloud.Client` first checks `META_WA_TEMPLATES[job.EventType]` (so any event can use a dedicated template later) and automatically falls back to one of the 4 base templates (`customer_order`, `seller_order`, `customer_support`, `seller_support`).
- **Meta URL button compliance (`/go/{{1}}`)**:
  - Because Meta's dynamic CTA button only permits a clean single-segment token at the end of a URL (no `/`, `?`, or `#`), WeevCrafts generates safe alphanumeric slugs like `op-WC-1042` or `s-payouts`, and `GET /go/{slug}` redirects (`303`) to the authenticated WeevCrafts route/tab.
- **Signed status webhook (`POST /webhooks/whatsapp/meta`)**:
  - Verifies `X-Hub-Signature-256` HMAC-SHA256 using `META_WA_APP_SECRET` and monotonically updates `delivery_status` (`sent` → `delivered` → `read` / `failed`).
  - Failed/timed-out outbound sends stay `'uncertain'` so workers never double-send.

---

## 2. Exact Meta Utility Templates to Create (4 Core Templates)

Create these **4 Utility templates** in **Meta Business Manager → WhatsApp Manager → Message Templates**.
Each template already satisfies Meta's approval rules (no leading/trailing `{{N}}` variables, no newlines inside parameters, valid `https://weevcrafts.com/go/{{1}}` dynamic URL button).

### 1) `weevcrafts_customer_order` (`customer_order`)
- **Category:** `UTILITY` · **Language:** `English (en)`
- **Body:**
  ```text
  WeevCrafts update for order {{1}}: {{2}}. {{3}} Track verified status anytime on WeevCrafts.
  ```
- **Sample values for Meta review:**
  - `{{1}}`: `WC-20261214-101`
  - `{{2}}`: `Package delivered`
  - `{{3}}`: `Parcel delivered! Record an unboxing video and confirm opening status (or report issues within 48h).`
- **Button (Website URL — Dynamic):**
  - **Button text:** `View Order`
  - **URL:** `https://weevcrafts.com/go/{{1}}` (Sample value: `ot-WC-20261214-101`)

### 2) `weevcrafts_seller_order` (`seller_order`)
- **Category:** `UTILITY` · **Language:** `English (en)`
- **Body:**
  ```text
  WeevCrafts Studio alert for {{1}}: {{2}}. {{3}} Open Seller Studio for full action details.
  ```
- **Sample values for Meta review:**
  - `{{1}}`: `WC-20261214-101`
  - `{{2}}`: `Courier pickup booked`
  - `{{3}}`: `Pickup PK-881 · Courier: Delhivery · AWB: 1234567890. Print the shipping label and record your packing video before handover.`
- **Button (Website URL — Dynamic):**
  - **Button text:** `Open Seller Studio`
  - **URL:** `https://weevcrafts.com/go/{{1}}` (Sample value: `sp-WC-20261214-101`)

### 3) `weevcrafts_customer_support` (`customer_support`)
- **Category:** `UTILITY` · **Language:** `English (en)`
- **Body:**
  ```text
  WeevCrafts Support update ({{1}}): {{2}}. {{3}} Please sign in to WeevCrafts to view and reply securely.
  ```
- **Sample values for Meta review:**
  - `{{1}}`: `Ticket #42`
  - `{{2}}`: `New support reply`
  - `{{3}}`: `WeevCrafts Support replied to your conversation. Sign in to your Support inbox to read securely.`
- **Button (Website URL — Dynamic):**
  - **Button text:** `Open Support`
  - **URL:** `https://weevcrafts.com/go/{{1}}` (Sample value: `cs-42`)

### 4) `weevcrafts_seller_support` (`seller_support`)
- **Category:** `UTILITY` · **Language:** `English (en)`
- **Body:**
  ```text
  WeevCrafts Seller Desk ({{1}}): {{2}}. {{3}} Please sign in to Seller Studio to respond or continue.
  ```
- **Sample values for Meta review:**
  - `{{1}}`: `Setup #5`
  - `{{2}}`: `Seller details changes requested`
  - `{{3}}`: `Super Admin requested updates on your seller setup submission. Review the notes in Seller Studio.`
- **Button (Website URL — Dynamic):**
  - **Button text:** `Open Seller Desk`
  - **URL:** `https://weevcrafts.com/go/{{1}}` (Sample value: `ssetup-5`)

---

## 3. Complete Case Coverage Matrix (Customer & Seller)

Every listed case automatically maps its `template_key`, `event_type`, `reference`, `update_label`, enriched `detail_text`, and CTA `/go/{slug}` redirect destination:

### Customer (`customer`) Cases

| Case / Event | `event_type` | Base Template | Rendered Details Example | CTA Button Target |
| :--- | :--- | :--- | :--- | :--- |
| Payment Confirmed | `order.paid` | `customer_order` | Payment verified; maker confirming & preparing craft | `/orders/<num>` |
| Package Packed | `package.packed` | `customer_order` | Courier + AWB + packed awaiting pickup | `/orders/<num>?tab=packages` |
| Courier Picked Up | `package.shipped` | `customer_order` | Courier + AWB + live tracking active | `/orders/<num>?tab=packages` |
| Manual Seller Dispatched | `package.dispatched` | `customer_order` | Courier + tracking ref dispatched | `/orders/<num>?tab=packages` |
| Out for Delivery Today | `package.out_for_delivery` | `customer_order` | Courier + AWB out for delivery today | `/orders/<num>?tab=packages` |
| Package Delivered (+ Opening CTA) | `package.delivered` | `customer_order` | Unboxing video & 48h opening confirmation prompt | `/orders/<num>?tab=returns&task=new` |
| Delivery Exception (NDR) | `package.ndr` | `customer_order` | Pick a new delivery date or add instructions | `/orders/<num>?tab=packages` |
| Returning to Maker (RTO) | `package.rto` | `customer_order` | Parcel returning to maker; open order for updates | `/orders/<num>?tab=packages` |
| Cancellation Requested / Completed / Rejected | `cancellation.*` | `customer_order` | Confirmation / courier handover rejection notice | `/orders/<num>?tab=returns` |
| Refund Pending / Processed | `refund.*` | `customer_order` | Includes safe `₹` refund amount & bank credit ETA | `/orders/<num>?tab=returns` |
| Return / Policy Claim Lifecycle | `claim.*` / `return.*` | `customer_order` | Requested, approved, pickup scheduled, received, completed/rejected | `/orders/<num>?tab=returns` |
| Support Team Reply | `support.reply` | `customer_support` | Prompt to view private reply inside ticket | `/account/support?ticket_id=<id>#ticket-<id>` |

### Seller (`seller`) Cases

| Case / Event | `event_type` | Base Template | Rendered Details Example | CTA Button Target |
| :--- | :--- | :--- | :--- | :--- |
| New Paid Order | `order.paid_seller` | `seller_order` | Accept order & verify pickup address in Studio | `/seller-admin/orders/<num>?tab=overview` |
| 24h Acceptance Overdue | `seller.acceptance_overdue` | `seller_order` | Urgent 24h+ acceptance action prompt | `/seller-admin/orders/<num>?tab=overview` |
| Courier Pickup Booked | `package.booked_seller` | `seller_order` | Pickup ref + Courier + AWB + print label & packing video reminder | `/seller-admin/orders/<num>?tab=packages` |
| Item Cancelled | `cancellation.*` | `seller_order` | Hold affected parcel; verify in Packages | `/seller-admin/orders/<num>?tab=packages` |
| Delivery Exception (NDR / RTO) | `package.ndr`, `package.rto` | `seller_order` | Courier exception alert on AWB | `/seller-admin/orders/<num>?tab=packages` |
| Parcel Delivered (Hold Started) | `package.delivered_seller` | `seller_order` | Buyer delivered; 7-day settlement hold started | `/seller-admin/orders/<num>?tab=packages` |
| Buyer Refund Processed | `refund.processed` | `seller_order` | Formatted `₹` refund confirmed & ledger note | `/seller-admin/orders/<num>?tab=returns` |
| Return / Policy Claim Updates | `claim.*_seller` / `return.*` | `seller_order` | New claim, approved, return received, inspected (prepare replacement), closed | `/seller-admin/orders/<num>?tab=returns` |
| Weekly Settlement Paid | `settlement.paid` | `seller_order` | Formatted `₹` payout batch marked paid (no bank PII) | `/seller-admin/earnings?tab=payouts` |
| Application Approved | `seller.application_approved` | `seller_support` | Studio approved! Sign in to list crafts | `/seller-admin` |
| Setup Approved / Changes Requested | `seller.setup_*` | `seller_support` | Setup review decision + link to submission | `/seller-admin/setup?submission_id=<id>` |
| Ops Coordination / Support Reply | `seller.coordination`, `support.reply` | `seller_support` | Prompt to reply privately in Seller Support | `/seller-admin/support?ticket_id=<id>` |

*(Optional customization: add any specific `event_type` key such as `"settlement.paid"` or `"package.delivered"` inside `META_WA_TEMPLATES` JSON to route that single case to its own dedicated Meta template without editing Go code.)*

---

## 4. Meta Onboarding & Cutover Checklist

1. **Phone number note (`+91 891 908 4232`)**: Attaching a number directly to standalone Meta Cloud API logs it out of the mobile WhatsApp Business app (unless bridged through Meta Coexistence). Either dedicate a clean API SIM or handle customer replies via Meta/WeevCrafts Inbox.
2. **Meta Developer App Setup**:
   - Create an App in Meta Developers → Add **WhatsApp** product → Link your verified Business Portfolio.
   - Generate a **Permanent System User Token** (`whatsapp_business_messaging`) in Meta Business Settings.
   - Add a billing card / UPI in Meta Business Manager → WhatsApp Account → Payment Settings.
3. **Verify Webhook First** (can stay `WECRATFS_WHATSAPP_ENABLED=false` while verifying!):
   - Configure in Coolify:
     - `META_WA_WEBHOOK_VERIFY_TOKEN=<random >=16 chars>`
     - `META_WA_APP_SECRET=<Meta App Secret>`
   - Set Meta Callback URL to `https://weevcrafts.com/webhooks/whatsapp/meta` with matching verify token, click **Verify and Save**, and subscribe to the `messages` field.
4. **Configure Coolify Env Vars & Enable**:
   ```text
   WECRATFS_WHATSAPP_ENABLED=true
   WECRATFS_WHATSAPP_MODE=metacloud
   META_WA_KYC_VERIFIED=true
   META_WA_API_VERSION=v22.0
   META_WA_PHONE_NUMBER_ID=<from Meta WhatsApp API Setup>
   META_WA_WABA_ID=<from Meta WhatsApp API Setup>
   META_WA_ACCESS_TOKEN=<Permanent System User Token>
   META_WA_APP_SECRET=<Meta App Secret>
   META_WA_WEBHOOK_VERIFY_TOKEN=<same verify token>
   META_WA_TEMPLATES=<compact JSON from docs/whatsapp-metacloud-templates.json>
   ```
5. **Preflight & Database Diagnostics**:
   ```bash
   website check-whatsapp
   ```
   ```sql
   SELECT event_type, status, delivery_status, count(*)
   FROM transactional_whatsapp
   GROUP BY event_type, status, delivery_status
   ORDER BY event_type, status;
   ```
