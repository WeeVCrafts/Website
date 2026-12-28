#!/usr/bin/env bash
# Keep the client inside the private QA network to isolate Docker Desktop port forwarding.
set -euo pipefail
cd "$(dirname "$0")/.."
[[ $(docker port weevqa-gateway-1 8080/tcp) == 127.0.0.1:19080 ]]
[[ $(docker exec weevqa-app-1 printenv WECRATFS_PAYMENT_MODE) == local ]]
[[ $(docker network inspect weevqa_default -f '{{.Internal}}') == true ]]
# Use the configured QA image reference rather than the container's platform
# image ID. Buildx may attach an OCI index ID to the container, which is not a
# runnable name for `docker run` on every Docker Desktop architecture.
image() { docker inspect -f '{{.Config.Image}}' weevqa-app-1; }
candidate=$(image)
echo "$candidate"
mkdir -p .tmp/web-review
GOOS=linux GOARCH=$(docker version --format '{{.Server.Arch}}') CGO_ENABLED=0 go build -o .tmp/web-review/web-burst ./scripts/web-burst
if (( $# == 0 )); then set -- 500; fi
docker run --rm --network weevqa_default --read-only --cap-drop=ALL -e QA_LOCAL_BURST=1 \
  -v "$PWD/.tmp/web-review/web-burst:/qa:ro" --entrypoint /qa "$candidate" "$@"
[[ $(image) == "$candidate" ]]
