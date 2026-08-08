# NGINX Load Balancer Lab

> Active-passive high-availability lab with nginx, keepalived, Go backend, and full observability stack.

[![CI](https://github.com/your-org/nginx_load_balancer_lab/actions/workflows/ci.yml/badge.svg)](https://github.com/your-org/nginx_load_balancer_lab/actions/workflows/ci.yml)

## Preview

|                    Infrastructure dashboard                    |                 Prometheus alert email                  |
| :--------------------------------------------------------------: | :---------------------------------------------------------: |
| ![Infrastructure website preview](preview/website.gif) | ![Prometheus alert email](preview/alert_email.png) |

## Quickstart

```bash
# 1. Clone and configure
cp .env.example .env

# 2. Start everything (builds images, generates TLS certs)
./scripts/deploy.sh up

# 3. Verify the VIP is healthy
curl -sfk https://localhost:8443/health

# 4. See load balancing in action
curl -Isk https://localhost:8443/ | grep X-Upstream-Server

# 5. Open Grafana
open http://127.0.0.1:3000  # admin / <GRAFANA_ADMIN_PASSWORD>
```

## Architecture

```
┌─────────────────────────────────────────────────────────────────────┐
│  Host (docker compose)                                              │
│                                                                     │
│  ┌────────────── app-net (172.28.0.0/16) ──────────────────────┐    │
│  │                                                             │    │
│  │  ┌──────────────────┐        ┌──────────────────┐           │    │
│  │  │ ubuntu-server-01 │        │ ubuntu-server-02 │           │    │
│  │  │  nginx :443/80   │◄───VIP── nginx :443/80    │           │    │
│  │  │  Go app :8080    │172.28. │  Go app :8080    │           │    │
│  │  │  keepalived      │0.200   │  keepalived      │           │    │
│  │  │  (MASTER)        │        │  (BACKUP)        │           │    │
│  │  └────────┬─────────┘        └────────┬─────────┘           │    │
│  │           │                           │                     │    │
│  └───────────┼───────────────────────────┼─────────────────────┘    │
│              │                           │                          │
│  ┌───────────┼───── mgmt-net (172.29.0.0/24) ──┼────────────────┐   │
│  │           │                           │                      │   │
│  │  ┌────────┴────────┐    ┌─────────────┴──────────┐           │   │
│  │  │ nginx-exporter  │    │ nginx-exporter          │          │   │
│  │  │   :9113         │    │   :9113                 │          │   │
│  │  └─────────────────┘    └─────────────────────────┘          │   │
│  │                                                              │   │
│  │  ┌──────────┐  ┌───────────┐  ┌──────────┐  ┌──────────────┐ │   │
│  │  │Prometheus│  │ Grafana   │  │  Loki    │  │  Promtail    │ │   │
│  │  │  :9090   │  │  :3000    │  │  :3100   │  │  (logs → Loki│ │   │
│  │  └──────────┘  └───────────┘  └──────────┘  └──────────────┘ │   │
│  │                                                              │   │
│  │  ┌──────────────────┐  ┌────────────────────┐                │   │
│  │  │ Alertmanager     │  │ Blackbox-exporter  │                │   │
│  │  │  :9093           │  │  :9115             │                │   │
│  │  └──────────────────┘  └────────────────────┘                │   │
│  └──────────────────────────────────────────────────────────────┘   │
└─────────────────────────────────────────────────────────────────────┘
```

## Port Reference

| Port | Service              | Access    | Notes                        |
| ---- | -------------------- | --------- | ---------------------------- |
| 8443 | nginx HTTPS (node 1) | Host      | TLS-terminated LB entrypoint |
| 8444 | nginx HTTPS (node 2) | Host      | Direct to backup             |
| 8081 | nginx HTTP (node 1)  | Host      | Redirects to HTTPS           |
| 8083 | nginx HTTP (node 2)  | Host      | Redirects to HTTPS           |
| 3000 | Grafana              | 127.0.0.1 | Provisioned dashboards       |
| 9090 | Prometheus           | 127.0.0.1 | Scrapes + alerting rules     |
| 3100 | Loki                 | 127.0.0.1 | Log aggregation              |
| 9100 | node-exporter        | 127.0.0.1 | System metrics               |

## Key Files

| File                                        | Purpose                                                  |
| ------------------------------------------- | -------------------------------------------------------- |
| `docker-compose.yml`                        | 11 services, 2 networks, container hardening             |
| `server/configs/nginx.conf`                 | TLS, rate limiting, upstream keepalive, security headers |
| `server/configs/keepalived.conf`            | VRRP active-passive VIP template                         |
| `server/start.sh`                           | PID1 supervisor: nginx + Go app + keepalived             |
| `app/main.go`                               | Go HTTP server with middleware stack                     |
| `monitoring/prometheus.yml`                 | Prometheus + blackbox probe config                       |
| `monitoring/alerting/alert-rules.yml`       | 7 alert rules (critical + warning)                       |
| `monitoring/grafana/dashboards/go-app.json` | 11-panel Grafana dashboard                               |
| `scripts/deploy.sh`                         | Deployment helper                                        |
| `scripts/test-ha.sh`                        | HA failover test suite (4 scenarios)                     |
| `runbooks/`                                 | Incident response, failover, recovery docs               |

## Commands

```bash
# Start / stop / restart
./scripts/deploy.sh up
./scripts/deploy.sh down
./scripts/deploy.sh restart    # rolling: backup first, then master

# Build / test
./scripts/deploy.sh build      # rebuild images
./scripts/deploy.sh test       # run HA failover test suite
./scripts/deploy.sh logs       # tail container logs
./scripts/deploy.sh status     # container status

# Validate config
docker compose exec ubuntu-server-01 nginx -t
docker compose exec ubuntu-server-01 keepalived -t -f /etc/keepalived/keepalived.conf
```

## Learning Path

1. **Start here** — [`docs/CONCEPTS.md`](docs/CONCEPTS.md) explains HA, VIP, VRRP, and every design decision
2. **Run the experiments** — CONCEPTS §9 has guided exercises
3. **Test HA** — run `./scripts/test-ha.sh --verbose` to see failover in action
4. **Observe** — open Grafana, explore the dashboard, trigger a failover
5. **Read runbooks** — `runbooks/` for operational procedures
6. **Read the code** — `app/` is a clean Go HTTP server with documented middleware

## Development

For fast nginx config iteration, use the override to bind-mount configs:

```bash
# docker-compose.override.yml (gitignored — for local dev only)
cp docker-compose.override.example.yml docker-compose.override.yml
docker compose up -d
docker compose exec ubuntu-server-01 nginx -s reload
```

## Ports Bound to 127.0.0.1

Monitoring services (Prometheus, Grafana, Loki, node-exporter) are bound to `127.0.0.1` only — they are not reachable from other hosts. Access them via SSH tunnel, browser on the same machine, or add a reverse proxy with auth.

## Environment

Copy `.env.example` to `.env` and set:

```bash
GRAFANA_ADMIN_PASSWORD=<strong-password>
CRASH_TOKEN=<openssl-rand-hex-16>    # optional: enables /crash endpoint
```
