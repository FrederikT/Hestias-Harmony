# Backup & Restore Runbook — Hestia's Harmony

This runbook satisfies **NFR-008** (multi-year data preservation, backup, and restore) and **NFR-013** (maintainable self-hosted operation).

## 1. PostgreSQL 18 Backup (Compressed Custom Format)

Run on the central database host (never commit backup dumps into version control):

```bash
docker compose -f deploy/docker-compose.split-core.yml exec -T postgres \
  pg_dump -U "${POSTGRES_USER:-hestia}" -d "${POSTGRES_DB:-hestia}" -Fc --no-owner \
  > "hestia-backup-$(date -u +%Y%m%dT%H%M%SZ).dump"
```

### Automated Cron Example (Daily at 03:15 UTC, keeping 30 days)

```cron
15 3 * * * cd /opt/hestias-harmony && docker compose -f deploy/docker-compose.split-core.yml exec -T postgres pg_dump -U hestia -d hestia -Fc --no-owner > /var/backups/hestia/hestia-$(date -u +\%Y\%m\%d).dump && find /var/backups/hestia -name 'hestia-*.dump' -mtime +30 -delete
```

## 2. Verified Restore Procedure

Test restores regularly against a fresh temporary PostgreSQL 18 instance before relying on backups:

```bash
# 1. Stop hestia-core to avoid concurrent writes during restore
docker compose -f deploy/docker-compose.split-core.yml stop hestia-core

# 2. Restore into target database
cat hestia-backup-YYYYMMDDTHHMMSSZ.dump | docker compose -f deploy/docker-compose.split-core.yml exec -T postgres \
  pg_restore -U "${POSTGRES_USER:-hestia}" -d "${POSTGRES_DB:-hestia}" --clean --if-exists --no-owner

# 3. Start hestia-core and verify health + row counts
docker compose -f deploy/docker-compose.split-core.yml start hestia-core
curl -fsS http://127.0.0.1:8080/api/v1/healthz
```

## 3. Configuration & Collector Spool Notes

- **Secrets & `.env`:** Store `.env` separately in an encrypted password manager or host backup outside Git.
- **Collector SQLite WAL Spool (`hestia-collector`):** The local SQLite WAL database is a transient delivery buffer; once flushed to `hestia-core`, no backup of `collector-spool.db` is required.
- **Retention Policies:** Raw observations default to `730` days (2 years) and hourly rollups (`observation_rollups_hourly`) default to `3650` days (10 years), configurable via `PUT /api/v1/retention`.
