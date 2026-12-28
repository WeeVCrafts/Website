# Seller payout automation

WeevCrafts uses a provider-neutral payout boundary so seller disbursements can
use either a bank account or UPI without leaking a provider SDK into the Go
application. The current implementation is deliberately safe by default:

- The settled default commission is 15%. The resolution order is product →
  seller → category → standard 15%, and Super Admin exceptions are bounded to
  the approved 9–15% range.
- Automatic Wednesday batches use the Asia/Kolkata Wednesday–Tuesday window and
  the configurable seller cap, defaulting to ₹10,000.
- A batch is marked for provider execution only when the seller bank record is
  verified, has a provider-issued recipient ID, and has a valid bank or UPI
  destination. Masked account data alone can never trigger a transfer.
- The dispatcher uses the settlement reference as the idempotency key, looks up
  an existing provider transfer before retrying, rechecks delivery/return holds,
  and settles the ledger only after an amount- and currency-matched processed
  result.
- `WECRATFS_PAYOUT_MODE=disabled` is the default. `local` enables the
  deterministic local adapter for isolated QA only. `provider` with
  `WECRATFS_PAYOUT_PROVIDER=razorpayx` uses the RazorpayX adapter only when
  `RAZORPAYX_KEY_ID`, `RAZORPAYX_KEY_SECRET`, `RAZORPAYX_ACCOUNT_NUMBER`, and
  `RAZORPAYX_PAYOUT_WEBHOOK_SECRET` are present; these are intentionally
  separate from checkout credentials.
  `WECRATFS_PAYOUT_BANK_MODE` defaults to `NEFT` and accepts `NEFT`,
  `IMPS`, or `RTGS`; UPI uses `UPI`. Production rejects missing credentials and
  local payout mode.

## RazorpayX onboarding gate

The adapter sends the settlement reference in both the provider idempotency
header and `reference_id`, and uses the reference filter to recover after a
timeout. Each seller must first complete provider KYC and recipient/fund
account onboarding; `seller_bank_accounts.provider_recipient_id` stores only
the provider-issued fund account ID. The adapter does not create recipients or
accept raw account numbers at payout time. RazorpayX IP allowlisting, approval
workflow, balance/fee policy, webhook processing, sandbox transfer, and a
provider-approved test recipient remain required before enabling live money
movement.

Signed payout callbacks are accepted at `/webhooks/razorpayx/payouts`. Events
are deduplicated by provider event ID, verified against the immutable settlement
amount, and only a `processed` event settles the seller ledger. Failed,
reversed, queued, and pending events remain visible as payout status/error
state for controlled remediation; they never mark a seller paid.

The local adapter never contacts a bank or UPI switch. It is suitable for
contract, idempotency, retry, hold and UI tests, but it is not evidence of a
real transfer, provider KYC, recipient verification, webhook delivery or bank
credit.
