#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
umask 077
QA_COMMIT=$(git rev-parse HEAD)
QA_REV=$(git rev-parse --short HEAD)
context=$(docker context show)
if [[ $(docker context inspect --format '{{.Endpoints.docker.Host}}') != unix://* || -n ${DOCKER_HOST:-} ]]; then
  echo "Use a local Docker socket with DOCKER_HOST unset" >&2
  exit 1
fi
compose_qa() {
  env -i PATH="$PATH" HOME="$HOME" DOCKER_CONTEXT="$context" QA_REV="$QA_REV" QA_COMMIT="$QA_COMMIT" \
    docker compose --env-file /dev/null -p weevqa -f compose.yaml -f compose.qa.yaml "$@"
}
compose_qa config --format json | python3 -I -c '
import json,sys
c=json.load(sys.stdin)
assert c["name"]=="weevqa" and c["networks"]["default"]["internal"]
assert all(not v.get("external") and v["name"].startswith("weevqa_") for v in c["volumes"].values())
for name,s in c["services"].items():
    if s.get("profiles"): continue
    assert set(s["networks"])==({"default","ingress"} if name=="gateway" else {"default"})
    for port in s.get("ports",[]):
        assert name=="gateway" and port["host_ip"]=="127.0.0.1" and str(port["published"])=="19080"
a=c["services"]["app"]
e=a["environment"]
assert e["WECRATFS_PAYMENT_MODE"]=="local" and e["WECRATFS_LOCAL_MODE"]=="true"
assert e["WECRATFS_SHIPROCKET_MODE"]=="disabled" and e["WECRATFS_SHIPROCKET_BOOKINGS_ENABLED"]=="false"
assert e["WECRATFS_SMTP_ADDR"]=="mailpit:1025" and e["S3_ADDR"]=="garage:3900"
assert e["DATABASE_URL"].split("@")[-1]=="postgres:5432/wecratfs?sslmode=disable"
assert a["pull_policy"]=="never"
assert a["image"].startswith("weevqa-app:") and len(a["volumes"])==1 and a["volumes"][0]["source"]=="product_uploads"
print("QA isolation checked")
'
check_running_app() {
  local container image running expected platform
  container=$(compose_qa ps -q app)
  image="weevqa-app:$QA_REV"
  running=$(docker inspect -f '{{.Image}}' "$container")
  expected=$(docker image inspect -f '{{.Id}}' "$image")
  # With Docker's containerd store the tag can name an OCI index. Compare
  # its platform manifest with the one actually selected for the container.
  if [[ "$running" != "$expected" ]]; then
    platform=$(docker inspect -f '{{with .ImageManifestDescriptor.Platform}}{{.OS}}/{{.Architecture}}{{end}}' "$container")
    running=$(docker inspect -f '{{.ImageManifestDescriptor.Digest}}' "$container")
    expected=$(docker image inspect --platform "$platform" -f '{{.Id}}' "$image")
  fi
  if [[ -z "$container" || -z "$running" || "$running" != "$expected" ]] ||
    [[ $(compose_qa exec -T app printenv SOURCE_COMMIT) != "$QA_COMMIT" ]]; then
    echo "QA app does not match HEAD. Run bash scripts/phase0.sh up first." >&2
    exit 1
  fi
  curl --noproxy '*' -fsS --max-time 20 http://127.0.0.1:19080/health/ready
}
case "${1:-}" in
  check) compose_qa config --services ;;
  deps) compose_qa up -d --build postgres redis garage garage-init meilisearch mailpit ;;
  up) compose_qa up -d --build --wait --wait-timeout 180 gateway mailpit ;;
  storage)
    check_running_app
    mkdir -p .tmp/phase0/tools
    GOOS=linux GOARCH=$(docker version --format '{{.Server.Arch}}') CGO_ENABLED=0 go test -c -p 2 -o .tmp/phase0/tools/storage.test ./internal/adapters/storage
    compose_qa run --rm --no-deps -T -v "$PWD/.tmp/phase0/tools:/qa:ro" \
      -e S3_INTEGRATION=1 -e S3_TEST_REGION=garage -e S3_BUCKET=wecratfs-media \
      --entrypoint /qa/storage.test app -test.v -test.run 'AgainstS3CompatibleStorage$' ;;
  verify)
    check_running_app
    mkdir -p .tmp/phase0/tools
    compose_qa exec -T redis redis-cli ping | grep -qx PONG
    GOOS=linux GOARCH=$(docker version --format '{{.Server.Arch}}') CGO_ENABLED=0 go build -p 2 -o .tmp/phase0/tools/ ./scripts/phase0-probe
    compose_qa run --rm --no-deps -T -v "$PWD/.tmp/phase0/tools:/qa:ro" --entrypoint /qa/phase0-probe app
    node scripts/phase0-browser.mjs
    node scripts/phase0-browser.mjs --webkit
    node scripts/check-local-parity.mjs
    node scripts/check-browser-errors.mjs ;;
  status) compose_qa ps -a ;;
  stop) compose_qa stop ;;
  seed)
    check_running_app
    mkdir -p .tmp/phase0/tools
    GOOS=linux GOARCH=$(docker version --format '{{.Server.Arch}}') CGO_ENABLED=0 go build -p 2 -o .tmp/phase0/tools/ ./cmd/seed-demo ./cmd/rebuild-search
    for tool in seed-demo rebuild-search; do
      compose_qa run --rm --no-deps -T -v "$PWD/.tmp/phase0/tools:/qa:ro" --entrypoint "/qa/$tool" app | sed '/password:/d'
    done ;;
  *) echo "Usage: bash scripts/phase0.sh check|deps|up|status|seed|storage|verify|stop"; exit 2 ;;
esac
