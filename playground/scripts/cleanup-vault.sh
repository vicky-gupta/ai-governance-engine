#!/usr/bin/env bash
# Deletes the originals of redacted personal data ("Anna", the IBAN...)
# from the gateway's encrypted vault once they are an hour old.
# Cron runs it every 15 minutes (see crontab.txt).
set -euo pipefail
cd "$(dirname "$0")/.."

deleted=$(docker compose exec -T postgres psql -U aigov -d aigov -qtAc \
  "WITH gone AS (DELETE FROM pii_vault WHERE created_at < now() - interval '1 hour' RETURNING 1)
   SELECT count(*) FROM gone")
echo "$(date -u +%FT%TZ) vault cleanup: deleted ${deleted} value(s)"
