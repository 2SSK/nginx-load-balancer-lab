# Runbook: Incident Response

## Objective
Standardised incident response flow for NGINX Load Balancer Lab issues.

## Severity Levels

| Severity | Definition                               | SLA  |
|----------|------------------------------------------|------|
| SEV-1    | VIP unreachable, application down        | 15m  |
| SEV-2    | High error rate (>10%), P99 > 2s         | 30m  |
| SEV-3    | Single node down, degraded but serving   | 1h   |

## Response Flow

### 1. Detect & Triage (first 5 minutes)

```bash
# Is the VIP reachable? (localhost:8443 is server-01 only — not the VIP)
curl -sfk https://172.28.0.200/health

# Who holds it?
for c in ubuntu-server-01 ubuntu-server-02; do echo -n "$c: "; docker exec "$c" ip -4 -o addr show | grep -q 172.28.0.200 && echo MASTER || echo backup; done

# Are the containers running?
docker compose ps

# Are nginx processes alive?
docker exec ubuntu-server-01 ps aux | grep nginx
docker exec ubuntu-server-02 ps aux | grep nginx

# Check recent logs
docker compose logs --tail=30 --since=5m
```

### 2. If VIP is down (SEV-1)

```bash
# If NEITHER node holds the VIP, both are likely in FAULT (chk_nginx failing).
# Find out why the local health check fails on each node:
docker exec ubuntu-server-01 curl -sfk --max-time 2 https://localhost/health
docker exec ubuntu-server-02 curl -sfk --max-time 2 https://localhost/health

# Recreate the backup node (re-renders keepalived.conf, re-resolves the peer)
docker compose up -d --force-recreate ubuntu-server-02

# Note: `kill -HUP` on keepalived only reloads its config; it does not force a failover.

# Monitor
watch -n2 'for c in ubuntu-server-01 ubuntu-server-02; do echo -n "$c: "; docker exec "$c" ip addr show 2>/dev/null | grep -o "172.28.0.200" || echo "no VIP"; done'
```

### 3. If VIP is reachable but error rate is high (SEV-2)

```bash
# Check individual server health (port 80 only redirects — use HTTPS)
curl -sfk https://localhost:8443/health   # server-01
curl -sfk https://localhost:8444/health   # server-02

# Which backend is serving errors? Prometheus by instance:
#   sum by (instance) (rate(http_requests_total{status=~"5.."}[5m]))

# Check nginx status (served on port 80 without the HTTPS redirect)
curl -s http://localhost:8081/nginx_status   # server-01
curl -s http://localhost:8083/nginx_status   # server-02

# Perform a rolling restart (backup first, then master)
./scripts/deploy.sh restart
```

### 4. If a single node is down (SEV-3)

```bash
# Restart the affected node
docker compose up -d --force-recreate ubuntu-server-01

# Wait and verify
sleep 10
docker compose ps
```

### 5. Post-Incident

1. Collect logs: `docker compose logs --tail=200 > incident-YYYYMMDD.log`
2. Document what happened in the #incidents channel
3. Schedule a blameless post-mortem
4. Update runbooks / alert thresholds as needed

## Monitoring Resources

| Resource           | URL                                     |
|--------------------|-----------------------------------------|
| Grafana dashboard  | http://127.0.0.1:3000                   |
| Prometheus targets | http://127.0.0.1:9090/targets           |
| Prometheus alerts  | http://127.0.0.1:9090/alerts            |
| Loki (readiness)   | http://127.0.0.1:3100/ready — query logs via Grafana Explore |
| nginx status       | http://localhost:8081/nginx_status (server-02: :8083) |
