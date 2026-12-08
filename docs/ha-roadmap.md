# HA Roadmap (ADR-002)

## Current (v1)

- Single API container
- Single PostgreSQL
- Shared Docker volumes for updates and backups
- In-process background workers with PostgreSQL row locks / advisory locks

## Target HA

1. Run N API replicas behind a load balancer (sticky sessions not required; SSE reconnects OK).
2. Managed/HA PostgreSQL (streaming replica + failover).
3. Shared object storage (S3-compatible) for update packages.
4. Leader election for singleton jobs via `pg_try_advisory_lock` or an external lock service.
5. External secret manager for master encryption key.
6. Optional Redis only for ephemeral rate-limit caches — never as source of truth for approvals.

## Non-goals for v1

- Kubernetes operators
- Multi-region active-active
- Message brokers for critical approval path
