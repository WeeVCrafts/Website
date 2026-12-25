#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
[[ -z ${DOCKER_HOST:-} && $(docker context inspect --format '{{.Endpoints.docker.Host}}') == unix://* ]]

pw=$(openssl rand -hex 20)
cid=$(docker run --rm -d -p 127.0.0.1::5432 -e POSTGRES_PASSWORD="$pw" postgres:17-alpine)
trap 'docker stop "$cid" >/dev/null' EXIT
port=$(docker port "$cid" 5432/tcp | cut -d: -f2)
[[ "$port" =~ ^[0-9]+$ ]]
for attempt in {1..90}; do
  if docker exec "$cid" pg_isready -h 127.0.0.1 -U postgres >/dev/null; then break; fi
  sleep 1
done
docker exec "$cid" createdb -U postgres weevcrafts_finance_20261104
export DATABASE_URL="postgres://postgres:$pw@127.0.0.1:$port/postgres?sslmode=disable"
export FINANCE_DATABASE_URL="postgres://postgres:$pw@127.0.0.1:$port/weevcrafts_finance_20261104?sslmode=disable"
# Include independent approvals, partial refunds, retry races and legacy clients.
cases=(
  ManualSettlement
  DailyReconciliation
  PendingRefundUses
  InventoryReservationConcurrency
  CheckoutIdenticalRetries
  RefundAfterReceived
  SellerEarningsDiscount
  ReturnabilityHold
  PaymentCreationClaim
  ManagementCRUDSearchAuthorizationAuditAndCommissionLedger
  ShiprocketClaimsAndReconciliation
  BuyNowConcurrent
  CouponQuoteMatches
  CheckoutQuoteRejects
  CreditFundedCancellation
  StoreCreditFullyFunds
  WebAndMobileUseTheSameQuoteContract
  CookieMutationStillRequiresCSRF
  RoleIsolationAndCSVSafety
  CommerceReadScopesAndPartialRefunds
  CommerceMixedBasketReadScopeAndRefundIntegrity
  MarketplaceCancellationPartialRefundAndPolicy
  ExpiredUnspentCreditIsNotRevivedByRefund
  PaymentCreationRecovers
  PaymentReconciliationRecovers
  PaymentRecoveryAttempts
  VerifiedPaymentWebhook
  ShippingSellerRefund
  QueryCancellationAndPoolTimeout
)
pattern=$(IFS='|'; echo "${cases[*]}")
go test -p 1 -v -count=1 ./internal/web/handlers ./internal/adapters/postgres \
  ./internal/application/payment ./internal/transport/mobileapi -run "^Test($pattern)" \
  | sed "s/$pw/REDACTED/g" | awk '/^--- SKIP/{skipped=1} {print} END{exit skipped}'
