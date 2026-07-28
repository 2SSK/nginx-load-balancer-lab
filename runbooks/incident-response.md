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
# Is the VIP reachable?
curl -sfk https://localhost:8443/health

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
# Force a failover by restarting keepalived on the BACKUP
docker exec ubuntu-server-02 kill -HUP $(docker exec ubuntu-server-02 pidof keepalived)

# Or restart the whole backup container
docker compose up -d --force-recreate ubuntu-server-02

# Monitor
watch -n2 'for c in ubuntu-server-01 ubuntu-server-02; do echo -n "$c: "; docker exec "$c" ip addr show 2>/dev/null | grep -o "172.28.0.200" || echo "no VIP"; done'
```

### 3. If VIP is reachable but error rate is high (SEV-2)

```bash
# Check individual server health
curl -sf http://localhost:8081/health
curl -sf http://localhost:8082/health

# Check nginx status
curl -s http://localhost:8081/nginx_status
curl -s http://localhost:8082/nginx_status

# Perform a rolling restart
docker compose restart ubuntu-server-02
sleep 5
docker compose restart ubuntu-server-01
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
| Grafana dashboard  | http://localhost:3000                   |
| Prometheus targets | http://localhost:9090/targets           |
| Loki logs          | http://localhost:3100/ready             |
| nginx status       | http://localhost:8081/nginx_status (or :8082) |
