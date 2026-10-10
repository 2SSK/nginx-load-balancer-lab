# Runbook: Container Recovery

## Objective
Recover a failed NGINX/HA container back to a healthy state
and restore VIP to the primary node.

## Steps

### 1. Diagnose

```bash
# Check container status
docker compose ps

# Check logs (last 50 lines)
docker compose logs --tail=50 <container>

# Check each node, then the VIP (localhost:8443 is always server-01, not the VIP)
curl -sfk https://localhost:8443/health   # server-01
curl -sfk https://localhost:8444/health   # server-02
curl -sfk https://172.28.0.200/health     # VIP (Linux host)
```

### 2. Restart if unhealthy

```bash
docker compose up -d --force-recreate <container>
```

For a full node recovery (both nginx + keepalived):

```bash
docker compose up -d --force-recreate ubuntu-server-01
```

### 3. Wait and verify

```bash
# Wait for startup + health checks
sleep 10

# Verify the container is healthy
docker compose ps | grep ubuntu-server-01

# Check the VIP is assigned
docker exec ubuntu-server-01 ip addr show | grep 172.28.0.200
```

If the VIP does not return within 15 seconds, check keepalived. It logs to the
container's stdout, and `start.sh` prints the detected interface and peer IP at boot:

```bash
docker logs ubuntu-server-01 2>&1 | grep -iE 'keepalived|vrrp|FAULT|app-net interface|Peer IP'
docker exec ubuntu-server-01 keepalived -t -f /etc/keepalived/keepalived.conf   # validate config
docker exec ubuntu-server-01 cat /etc/keepalived/keepalived.conf                # rendered template
```

A node stuck in FAULT means its `chk_nginx` script is failing: `curl -k
https://localhost/health` from inside the container to see why. `Peer IP: <not
resolved>` means VRRP unicast has no peer; recreate the node once its peer is up.

> Don't run `keepalived -d` in a live container. It starts a *second* keepalived
> instance just to dump the config.

### 4. Full reset

If a single container won't recover:

```bash
# Tear down the entire stack.
# WARNING: --volumes deletes Prometheus, Grafana, Loki and Alertmanager data.
docker compose down --volumes

# Rebuild from scratch
docker compose up -d --build
```

## Prevention

- Run `./scripts/test-ha.sh` weekly
- Note: the `start.sh` watchdog already restarts a node after ~60s of failed health
  checks — a node that keeps flapping is a symptom, not something to keep recreating
- Keep Prometheus alert `InstanceDown` enabled
- Monitor nginx-exporters for connection spikes
