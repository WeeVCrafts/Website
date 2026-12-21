#!/bin/bash
# Aggregate counters only. No order, user, query text or provider payloads.
set -euo pipefail
cd "$(dirname "$0")/.."
[[ -z ${DOCKER_HOST:-} && $(docker context inspect --format '{{.Endpoints.docker.Host}}') == unix://* ]]
[[ "$(docker port weevqa-gateway-1 8080/tcp)" == '127.0.0.1:19080' ]]
for name in app postgres redis; do
  [[ "$(docker inspect --format '{{ index .Config.Labels "com.docker.compose.project" }}' "weevqa-$name-1")" == weevqa ]]
done
date -u +%FT%TZ
docker stats --no-stream --format '{{.Name}} {{.CPUPerc}} {{.MemUsage}}' weevqa-app-1 weevqa-postgres-1 weevqa-redis-1
docker exec weevqa-postgres-1 psql -U wecratfs -Atc "
 SELECT 'db sessions',count(*),count(*) FILTER (WHERE state='active'),count(*) FILTER (WHERE wait_event_type='Lock')
 FROM pg_stat_activity WHERE datname=current_database() AND pid<>pg_backend_pid();
 SELECT 'db counters',blks_hit,blks_read,deadlocks,temp_bytes FROM pg_stat_database WHERE datname=current_database();"
docker exec weevqa-redis-1 redis-cli info stats | grep -E '^(keyspace_hits|keyspace_misses|evicted_keys):'
