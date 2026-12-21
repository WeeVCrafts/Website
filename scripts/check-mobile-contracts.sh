#!/usr/bin/env bash
# Static verification only. Never compile, sign or publish native binaries here.
set -euo pipefail
cd "$(dirname "$0")/../weevcrafts_mobile"
export EXPO_NO_TELEMETRY=1 EXPO_OFFLINE=1
export EXPO_PUBLIC_API_URL=http://127.0.0.1:19080
generated=$(mktemp)
trap 'rm -f "$generated"' EXIT
npm exec --yes --package=typescript@5.9.3 --package=openapi-typescript@7.13.0 -- openapi-typescript ../docs/api/openapi.yaml -o "$generated"
if ! cmp -s "$generated" src/api/schema.ts; then
  echo "Mobile API types differ from OpenAPI. Review npm run api:generate output." >&2
  exit 1
fi
npm test
npm run check
