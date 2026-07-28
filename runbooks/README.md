# Runbooks

This directory contains operational runbooks for common procedures
and incident response scenarios in the NGINX Load Balancer Lab.

## Index

| Runbook                          | Purpose                                         |
|----------------------------------|-------------------------------------------------|
| [failover-test.md](failover-test.md) | Testing VIP failover behaviour                |
| [container-recovery.md](container-recovery.md) | Recovering a failed HA container         |
| [cert-renewal.md](cert-renewal.md) | Regenerating and deploying TLS certificates  |
| [incident-response.md](incident-response.md) | General incident response flow          |

## Principles

1. **Calm first** — pause, gather data, then act.
2. **Read the runbook** — don't skip steps.
3. **Log everything** — every command and output goes in the incident log.
4. **Blameless post-mortem** — the system failed, not the person.
