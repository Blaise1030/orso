# Repo scripts

Install/release/sync helpers (`install.sh`, `sync-orso-integration.sh`). Shell must stay POSIX-ish + idempotent; dry-run where destructive.

## Autonomous workflow
1. Smallest change that satisfies the request; reproduce/verify with the command named above.
2. Never commit/push/PR unless asked in this session.
