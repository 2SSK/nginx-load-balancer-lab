# Roadmap

This file tracks how the lab was **actually** built, in commit order. It also records
where the build departed from the original plan and what is still open.

The original version of this file was a forward-looking plan written in the first
commit (`727e212`). Its status markers were never reconciled with what shipped, and its
examples (VIP `192.168.1.100`, a `lab-net` network, files such as `app/Dockerfile` and
`scripts/benchmark.sh`) described a lab that never existed. It's in git history if you
want it: `git show 727e212:ROADMAP.md`.

Conventions:

- ✅ shipped · 🟡 partial · ⬜ not started.
- Every ✅ cites the commit that delivered it, so you can verify it.
- Concepts live in [`docs/CONCEPTS.md`](docs/CONCEPTS.md). This file says *what* and
  *when*, not *why*.

---

## Build log (actual order)

### Stage 1: Demo Go server (2026-07-22 → 07-23)

| What | Commit |
|---|---|
| Go HTTP server, env-driven identity, JSON response | `727e212` |
| Request-ID middleware; `/health`, `/ready`, `/env`, `/delay/N`, `/random-error`, `/status/N` | `453df94` |
| Split into `internal/{config,middleware,handlers}`; `/headers`, `/echo`, `/cpu`, `/memory`, `/crash`, `/health/fail\|ok`; embedded HTML dashboard; graceful shutdown; structured logging | `88103c9` |
| Review fixes across the server | `c1c7bbb` |

### Stage 2: One Ubuntu "server", then two (2026-07-24)

| What | Commit |
|---|---|
| `server/Dockerfile` (Go builder → Ubuntu 24.04 + nginx), nginx reverse proxy to `localhost:8080`, `start.sh` supervising nginx + app | `5cf34dc` |
| `docker-compose.yml` with `ubuntu-server-01` / `-02` | `55390d7` |
| Rolling deployment script | `e48af5c` |

### Stage 3: Load balancing (2026-07-24)

| What | Commit |
|---|---|
| `upstream backend` across both Go apps, `max_fails=3 fail_timeout=10s`; `wait -n` so a dead process restarts the container | `a0f49a7` |

### Stage 4: HA and monitoring, together (2026-07-24)

| What | Commit |
|---|---|
| keepalived VRRP template (unicast, `chk_nginx`), env-driven MASTER/BACKUP; `/metrics` with request counter + latency histogram; Prometheus, Grafana, nginx-exporters, node-exporter | `1abde9f` |

### Stage 5: Realistic failure modes and visibility (2026-07-24 → 07-27)

| What | Commit |
|---|---|
| `/hang/on\|off` (hung, not crashed, backend); `X-Upstream-Server`; short proxy timeouts + `proxy_next_upstream` | `b31496f` |
| Control Room dashboard; `/cluster/*` endpoints; host-targeted toggles that work through the LB; VIP moved onto a host-routable subnet | `08f0463` |
| Dashboard layout, endpoint selector | `a326edf` |
| `docs/CONCEPTS.md`, first-principles write-up | `704daba` |
| Template partials; `VIP_ADDRESS` / `DNS_NAME` env vars | `1c7e14f`, `adc9eb6` |

### Stage 6: Security, TLS, alerting, CI (2026-07-28)

| What | Commit |
|---|---|
| Rate limiting (30 r/s global, 2 r/s stress), security headers, `least_conn` + upstream `keepalive 32`, `nginx -t` / `keepalived -t` before start, `CRASH_TOKEN`, SSRF guard on `?host=` | `b1be41d` |
| HTTPS (self-signed, TLS 1.2/1.3, HTTP/2), HTTP→HTTPS redirect, Slowloris timeouts; **app-net / mgmt-net split**, `cap_drop: ALL`; Loki; alert rules; expanded dashboard; CI; Go unit tests; `test-ha.sh`; runbooks | `8820b5d` |
| Alertmanager, Promtail, blackbox VIP probe, README, override file, post-mortem template | `86e30c6` |
| Gmail SMTP for Alertmanager | `5b4d33e` |
| Certs out of git (90-day, correct SAN); `HEALTH_TOKEN`; `/metrics` and `/env` ACLs; `keepalived_vrrp_state` gauge; volumes; Prometheus scrapes via nginx HTTPS | `fa39144` |

### Stage 7: Audit and "does it actually deploy" fixes (2026-08-05 → 08-08)

| What | Commit |
|---|---|
| Constant-time token compare; `stub_status` on `:80` for exporters; Prometheus retention to CLI flags; alert matcher fixes; Promtail `container_id`; `test-ha.sh` probes the real VIP; `--max-time` on health checks; CI validates against nginx 1.24 | `d5bc1fe` |
| Dev override / tooling fixes | `9ab1185` |
| Capabilities needed under `cap_drop: ALL`; root-owned certs/logs; Alertmanager entrypoint + awk templating; **app-net interface detection instead of assuming `eth0`**; **nginx/app crash no longer kills the container (keepalived fails over first)** | `bb0e23d` |
| CI: golangci-lint v2 / action v9, Prometheus target polling, gitleaks full history | `0cee5b9`, `cf47bcf` |
| License, preview media, README fixes | `1297cc4`, `c88a7a1`, `26c40b6` |

### Stage 8: Documentation drift reconciliation (2026-10-10)

| What | Status |
|---|---|
| CONCEPTS, README, ROADMAP and runbooks re-verified against committed config; stale config comments corrected | ✅ |
| `app-net` `ip_range` narrowed `/24` → `/25` so the VIP `.200` is really outside Docker's auto-assign range (the `8820b5d` renumbering had silently put it inside) | ✅ |

---

## Plan vs. reality

Where the original plan and the shipped lab differ, and why:

| Original plan | What actually happened |
|---|---|
| Build linearly: LB → HA → failure tests → TLS → security → monitoring | Monitoring landed **with** HA (`1abde9f`). Failover had to be observable to be debuggable, so metrics couldn't wait until later. |
| Failure tests via `kill -STOP`, `killall` | Replaced by app-level toggles (`/hang/on`, `/health/fail`) driven from the dashboard and `test-ha.sh`. They're repeatable, need no shell in the container, and work through the LB. |
| VIP `192.168.1.100` with `interface eth0` | VIP `172.28.1.100` (`08f0463`), then `172.28.0.200` (`8820b5d`). The interface is **detected** at startup, because Docker doesn't guarantee `eth0` (`bb0e23d`). |
| One `lab-net` network | `app-net` (clients, VRRP) + `mgmt-net` (monitoring), with nginx ACLs keyed on the split (`8820b5d`). |
| `vrrp_script` with `weight 5`; `auth_type PASS` | No weight, so a failing check moves the node to FAULT and it releases the VIP. No VRRP auth: unicast to a single known peer on a private bridge. |
| Round robin by default | `least_conn` (`b1be41d`) |
| `wait -n` on every process | Correct before keepalived existed. Afterwards it killed keepalived before it could fail over, so it now waits only on keepalived + a health watchdog (`bb0e23d`). |
| Scripts `test-load-balancer.sh`, `failure-demo.sh`, `recover-demo.sh`, `benchmark.sh` | Consolidated into `deploy.sh` + `test-ha.sh`. No benchmark script exists yet. |
| `app/Dockerfile`, `app/templates`, `app/static` | A single `server/Dockerfile`; templates are embedded under `app/internal/handlers/templates/`. |

---

## Open work

### From the original plan, not started

| Item | Notes |
|---|---|
| ⬜ Benchmarking (`wrk`/`hey`): direct app vs. nginx vs. LB vs. TLS, keepalive impact, p50/p95/p99 | The whole original Phase 12 |
| ⬜ Blue-green and canary deployment | `deploy.sh restart` covers rolling restarts only |
| ⬜ Rollback strategy | |
| ⬜ Network-partition test (`iptables` drop of VRRP between nodes) | Would exercise the `VIPSplitBrain` alert for real |
| ⬜ Disk-full test | |
| ⬜ Let's Encrypt / ACME | Needs a public name; OCSP stapling config is in place for it |
| ⬜ Geo blocking | Optional in the original plan |
| 🟡 HSTS | Present in `nginx.conf` but commented out (self-signed cert) |

### Gaps found during the 2026-10-10 reconciliation (not yet fixed)

| Item | Notes |
|---|---|
| ⬜ `HEALTH_TOKEN` isn't passed through `docker-compose.yml` | The app supports it, but setting it in `.env` has no effect today |
| ⬜ Loki data isn't on its volume | `loki-data` mounts at `/loki`, but `loki-config.yml` stores under `/tmp/loki`, so logs are lost on container recreate |
| ⬜ Loki retention probably not enforced | Retention is set under `table_manager`, which doesn't apply to the `tsdb` store in Loki 3.x. Compactor-based retention (`compactor.retention_enabled` + `limits_config.retention_period`) is the supported path. Verify before relying on "14 days". |
| ⬜ Verify the blackbox VIP probe can reach app-net | `blackbox-exporter` is on mgmt-net only and probes `https://172.28.0.200`. Docker normally isolates bridge networks from each other, so confirm `probe_success{job="vip-health"}` is 1 on a healthy stack, or `VIPUnavailable` will fire permanently. |
| ⬜ Distributed tracing | Logs and metrics only, no OpenTelemetry |
| ⬜ Docs drift guard in CI | For example, assert that the VIP literal in docs, `prometheus.yml`, `keepalived.conf` and `generate.sh` matches `VIP_ADDRESS` in compose |
