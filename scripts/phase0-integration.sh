#!/usr/bin/env bash
# Fresh independent PostgreSQL container per pass. No business volumes or env files.
set -euo pipefail
cd "$(dirname "$0")/.."
[[ -z ${DOCKER_HOST:-} && $(docker context inspect --format '{{.Endpoints.docker.Host}}') == unix://* ]]
unset REDIS_URL PROJECTION_DATABASE_URL FINANCE_DATABASE_URL
version=${QA_PG_MAJOR:-17}
case "$version" in 17|18) ;; *) echo "Supported PostgreSQL versions are 17 and 18" >&2; exit 2 ;; esac
pw=$(openssl rand -hex 20)
cid=$(docker run --rm -d -p 127.0.0.1::5432 -e POSTGRES_PASSWORD="$pw" "postgres:$version-alpine")
trap 'docker stop "$cid" >/dev/null' EXIT
port=$(docker port "$cid" 5432/tcp | cut -d: -f2)
[[ $port =~ ^[0-9]+$ ]]
for n in {1..90}; do
  if docker exec "$cid" pg_isready -h 127.0.0.1 -U postgres >/dev/null; then break; fi
  sleep 1
done
export DATABASE_URL="postgres://postgres:$pw@127.0.0.1:$port/postgres?sslmode=disable"
cases='WebAndMobile|RoleIsolation|CookieMutation|CheckoutQuote|USCheckoutPersistsDDPComponents|USCheckoutRejectsUnapprovedProductListing|InternationalListingReviewAndHandover|InternationalFulfillmentTracksCarrierAndStrictTransitions|InternationalCommerceSettings|MergeGuestCart|VerifiedPaymentWebhook|SuspendedSellerProducts|ProductSearchOptions|PaymentCreationRecovers|PaymentRecoveryAttempts|PaymentReconciliationRecovers|RazorpayXPayoutWebhookSettlesLedgerExactlyOnce'
if [[ ${QA_EXTENDED:-0} == 1 ]]; then
  cases+='|WhatsApp|MarketplaceCancellationPickupEvidenceAndBuyerUpdates|CheckoutIdenticalRetries|CommerceReadScopes|CommerceMixedBasket|CommerceHistoricalOrder|InventoryReservationConcurrency|ExpiredReservationReleases|MarketplaceLostBooking|MarketplaceCancellationPartial|CheckoutRecoveryRequires|PaymentCreationClaim|PaymentCreationMismatch|PrepaidFulfillment|RefundAfterReceived|SellerEarningsDiscount|ReturnabilityHold|StoreCreditFullyFunds|CreditFundedCancellation|ExpiredUnspentCredit|SupportNotificationsRecipients'
fi
go test -count=1 -v -p 1 ./internal/transport/mobileapi ./internal/adapters/postgres ./internal/application/payment \
  -run "Test($cases)"
restore_start=$SECONDS
docker exec "$cid" createdb -U postgres restored
docker exec "$cid" pg_dump -U postgres -Fc postgres | docker exec -i "$cid" pg_restore -U postgres -d restored --exit-on-error
# Compare ordered, complete rows as a stream. Do not print customer or payment fields.
fixture_digest() {
  local db=$1
  docker exec -i "$cid" psql -X -v ON_ERROR_STOP=1 -U postgres -d "$db" -At <<'SQL' | shasum -a 256 | cut -d " " -f 1
SET TIME ZONE 'UTC';
SELECT format('SELECT %L; SELECT %L, row_to_json(t)::text FROM %I AS t ORDER BY row_to_json(t)::text COLLATE "C"', name, name, name)
FROM unnest(ARRAY['users','products','product_variants','inventory_stock','orders','order_items','payment_attempts','payment_review_cases','seller_settlements','marketplace_jobs','schema_migrations']) AS name
ORDER BY name
\gexec
SQL
}
original=$(fixture_digest postgres)
restored=$(fixture_digest restored)
[[ -n "$original" && "$original" == "$restored" ]] || { echo "Restored rows differ" >&2; exit 1; }
echo "PostgreSQL $version restore matched 11 tables in $((SECONDS-restore_start)) seconds including dump and comparison"
