#!/usr/bin/env bash
# Wipes the demo's data every night and starts it fresh: AI systems and
# keys, the audit log, held approvals, the vault, rate-limit counters.
# Cron runs it once a night (see crontab.txt).
#
# Caddy and its certificate are left alone: a new certificate every night
# would soon hit Let's Encrypt's limits.
set -euo pipefail
cd "$(dirname "$0")/.."
compose="docker compose -f docker-compose.yml -f docker-compose.server.yml"

$compose stop api gateway
$compose rm -f -s -v postgres redis # -v: their data goes too
$compose up -d                      # the API registers the AI systems again
echo "$(date -u +%FT%TZ) nightly reset done"
