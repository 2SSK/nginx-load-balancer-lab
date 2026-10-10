# NGINX Load Balancer Lab

> Active-passive high-availability lab with nginx, keepalived, Go backend, and full observability stack.

[![CI](https://github.com/2SSK/nginx-load-balancer-lab/actions/workflows/ci.yml/badge.svg)](https://github.com/2SSK/nginx-load-balancer-lab/actions/workflows/ci.yml)

## Preview

|                Infrastructure dashboard                |               Prometheus alert email               |
| :----------------------------------------------------: | :------------------------------------------------: |
| ![Infrastructure website preview](preview/website.gif) | ![Prometheus alert email](preview/alert_email.png) |

## Quickstart

```bash
# 1. Configure (set GRAFANA_ADMIN_PASSWORD; optionally CRASH_TOKEN, SMTP_*)
cp .env.example .env

# 2. Start everything (generates TLS certs if missing, builds images, waits for health)
./scripts/deploy.sh up

# 3. Hit the VIP (Linux host — the bridge network is host-routable)
curl -sfk https://172.28.0.200/health

# 4. See load balancing in action — X-Upstream-Server alternates between backends
for i in 1 2 3 4; do curl -sk -o /dev/null -D - https://172.28.0.200/ | grep -i x-upstream; done

# 5. Open Grafana (admin / $GRAFANA_ADMIN_PASSWORD)
open http://127.0.0.1:3000
```

On Docker Desktop (macOS/Windows) the VIP isn't reachable from the host. Use
`https://localhost:8443` (server-01) and `https://localhost:8444` (server-02) instead.
Optionally add `172.28.0.200 lab.local` to `/etc/hosts`; the cert's SAN covers it.

## Architecture

```
                            client
                              │ https://172.28.0.200  (VIP, held by exactly one node)
┌─────────────────────────────┼──────────────────────────────────────────────────┐
│ app-net 172.28.0.0/16       ▼          (Docker auto-assigns only .0/25;        │
│                                         VIP .200 sits outside that range)      │
│  ┌────────────────────────────────┐     ┌────────────────────────────────┐     │
│  │ ubuntu-server-01   MASTER  101 │     │ ubuntu-server-02   BACKUP  100 │     │
│  │                                │VRRP │                                │     │
│  │ keepalived ── owns VIP ────────┼─────┼─ keepalived (standby)          │     │
│  │ nginx :443 TLS / :80 → 301     │uni- │ nginx :443 / :80               │     │
│  │   upstream backend (least_conn)│cast │   upstream backend (least_conn)│     │
│  │   ├─► server-01:8080 ◄─────────┼──┐  │   ├─► server-01:8080           │     │
│  │   └─► server-02:8080 ──────────┼──┼─►│   └─► server-02:8080           │     │
│  │ Go app :8080 (user nginx)      │  │  │ Go app :8080                   │     │
│  └──────────────┬─────────────────┘  │  └──────────────┬─────────────────┘     │
│   published: 8443→443, 8081→80       │   published: 8444→443, 8083→80         │
└─────────────────┼────────────────────┼─────────────────┼───────────────────────┘
                  │  (both nodes are on both networks)   │
┌─────────────────┼─────────────────────────────────────┼────────────────────────┐
│ mgmt-net 172.29.0.0/24                                │                        │
│  nginx-exporter-01 :9113 ──/nginx_status──┘    nginx-exporter-02 :9113 ──┘     │
│                                                                                │
│  Prometheus :9090 ──scrapes──► go-app (https :443/metrics), nginx exporters,   │
│       │                        node-exporter :9100, blackbox (VIP /health)     │
│       └──alerts──► Alertmanager :9093 ──► email (Gmail SMTP)                   │
│  Promtail ──docker logs──► Loki :3100                                          │
│  Grafana :3000 ◄── Prometheus + Loki datasources, provisioned dashboard        │
└────────────────────────────────────────────────────────────────────────────────┘
```

How it fits together:

- **keepalived (VRRP, unicast)** keeps the VIP on exactly one healthy node. Every 2s it
  runs `curl https://localhost/health` through the local nginx. Two failures move the
  node to FAULT, and the VIP moves to the peer within about 4s. When server-01 recovers
  it preempts and takes the VIP back.
- **nginx on the VIP holder** terminates TLS and load-balances across **both** Go apps
  with `least_conn`. It uses passive failure detection (`max_fails=3 fail_timeout=10s`),
  short proxy timeouts (2s/3s), and retries on the other backend
  (`proxy_next_upstream`). nginx failover and VIP failover are independent layers.
- **`/health`, `/ready` and `/metrics` are not load-balanced.** They go to the *local*
  Go app, so health checks answer "is *this* node OK?".
- **One container, three processes** (`server/start.sh`). The container exits only if
  keepalived or the health watchdog dies. An nginx or app crash triggers VIP failover
  first, and the watchdog restarts the container after about 60s of failed health
  checks.

The full reasoning is in [`docs/CONCEPTS.md`](docs/CONCEPTS.md).

## Port Reference

| Port | Service             | Bound to  | Notes                                                    |
| ---- | ------------------- | --------- | -------------------------------------------------------- |
| 443  | VIP `172.28.0.200`  | app-net   | The HA entrypoint; follows the MASTER (Linux hosts only) |
| 8443 | nginx HTTPS, node 1 | all ifs   | Always server-01, even after failover                    |
| 8444 | nginx HTTPS, node 2 | all ifs   | Always server-02                                         |
| 8081 | nginx HTTP, node 1  | all ifs   | 301 → HTTPS (except `/nginx_status`)                     |
| 8083 | nginx HTTP, node 2  | all ifs   | 301 → HTTPS (except `/nginx_status`)                     |
| 3000 | Grafana             | 127.0.0.1 | Provisioned datasources + dashboard                      |
| 9090 | Prometheus          | 127.0.0.1 | Scrapes + alerting rules                                 |
| 3100 | Loki                | 127.0.0.1 | Log aggregation                                          |
| 9100 | node-exporter       | 127.0.0.1 | System metrics                                           |

Alertmanager (9093), blackbox-exporter (9115) and the nginx exporters (9113) are
reachable only inside mgmt-net. The Go app's port 8080 is never published, so all
client traffic goes through nginx.

## Endpoints

| Path                                       | Notes                                                              |
| ------------------------------------------ | ------------------------------------------------------------------ |
| `GET /`                                    | Dashboard for browsers, JSON (`hostname`, `request_id`, …) otherwise |
| `GET /health`, `GET /ready`                | Local node only (not load-balanced)                                |
| `POST /health/fail`, `POST /health/ok`     | Toggle health; `X-Health-Token` if `HEALTH_TOKEN` is set           |
| `POST /hang/on`, `POST /hang/off`          | Simulate a hung (not crashed) app                                  |
| `POST /cluster/target/hang/{on,off}?host=` | Hang a *named* node, whichever backend receives it                 |
| `GET /cluster/node`, `/status`, `/vrrp`    | Per-node / cluster / VRRP state                                    |
| `GET /delay/{0-30}`, `/status/{200-599}`, `/random-error` | Failure-mode demos                                |
| `GET /headers`, `/echo`                    | Proxy-header debugging; `/echo` reflects the request body          |
| `GET /cpu?seconds=`, `/memory?mb=`         | Stress (capped, max 4 concurrent, 2 r/s at nginx)                  |
| `POST /crash`                              | Disabled unless `CRASH_TOKEN` is set; needs `X-Crash-Token`        |
| `GET /env`                                 | Internal networks only                                             |
| `GET /metrics`                             | mgmt-net only (Prometheus)                                         |

## Key Files

| File                                        | Purpose                                                       |
| ------------------------------------------- | ------------------------------------------------------------- |
| `docker-compose.yml`                        | 11 services, 2 networks, cap_drop ALL hardening               |
| `server/configs/nginx.conf`                 | TLS, least_conn upstream, timeouts/retries, rate limits, ACLs |
| `server/configs/keepalived.conf`            | VRRP template (unicast, `chk_nginx` track script)             |
| `server/start.sh`                           | Supervisor: nginx + Go app + keepalived + health watchdog     |
| `server/Dockerfile`                         | Multi-stage: Go 1.26 builder → Ubuntu 24.04 runtime           |
| `app/`                                      | Go HTTP server (`slog`, Prometheus metrics, middleware chain) |
| `monitoring/prometheus.yml`                 | Scrape jobs + blackbox VIP probe                              |
| `monitoring/alerting/alert-rules.yml`       | 7 alert rules (3 critical, 4 warning)                         |
| `monitoring/grafana/dashboards/go-app.json` | 11-panel Grafana dashboard                                    |
| `scripts/deploy.sh`                         | Deployment helper                                             |
| `scripts/test-ha.sh`                        | HA failover test suite (4 scenarios, probes the real VIP)     |
| `docs/CONCEPTS.md`                          | First-principles explanation of every design decision         |
| `ROADMAP.md`                                | Actual build order, deviations from plan, open work           |
| `runbooks/`                                 | Failover test, recovery, cert renewal, incident response      |

## Commands

```bash
# Start / stop / restart
./scripts/deploy.sh up
./scripts/deploy.sh down
./scripts/deploy.sh restart    # rolling: server-02 first, then server-01

# Build / test
./scripts/deploy.sh build      # rebuild images
./scripts/deploy.sh test       # run HA failover test suite
./scripts/deploy.sh logs       # tail container logs
./scripts/deploy.sh status     # container status

# Validate config
docker compose exec ubuntu-server-01 nginx -t
docker compose exec ubuntu-server-01 keepalived -t -f /etc/keepalived/keepalived.conf

# Go app
cd app && go test -race ./...
```

## Learning Path

1. **Start here**: [`docs/CONCEPTS.md`](docs/CONCEPTS.md) explains HA, VIPs, VRRP and every design decision
2. **Run the experiments**: CONCEPTS §9 has guided exercises
3. **Test HA**: run `./scripts/test-ha.sh --verbose` to see failover in action
4. **Observe**: open Grafana, explore the dashboard, trigger a failover
5. **Read the runbooks**: [`runbooks/`](runbooks/README.md) has the operational procedures
6. **Read the code**: `app/` is a small Go HTTP server with documented middleware
7. **See how it was built**: [`ROADMAP.md`](ROADMAP.md) lists the real build order, with commits

## Development

To iterate on `nginx.conf` without rebuilding, bind-mount it via the override file.
Go changes still need a rebuild, because the binary is compiled into the image.

```bash
cp docker-compose.override.example.yml docker-compose.override.yml   # gitignored
docker compose up -d
docker compose exec ubuntu-server-01 nginx -s reload                  # no auto-reload
```

## Environment

Copy `.env.example` to `.env` (gitignored) and set:

```bash
GRAFANA_ADMIN_PASSWORD=<openssl rand -base64 24>   # required
CRASH_TOKEN=<openssl rand -hex 16>                 # optional: enables POST /crash
SMTP_USERNAME=you@gmail.com                        # optional: Alertmanager email
SMTP_PASSWORD=<gmail app password>
# VIP_ADDRESS / DNS_NAME override the 172.28.0.200 / lab.local defaults. If you
# change VIP_ADDRESS, also update keepalived.conf, prometheus.yml and the cert SAN.
```

`server/certs/generate.sh` honors `CERT_DAYS` (default 90).

Monitoring ports are bound to `127.0.0.1` only, so they aren't reachable from other
hosts. Use an SSH tunnel, or put a reverse proxy with auth in front of them.
