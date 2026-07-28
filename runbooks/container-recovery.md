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

# Check health endpoint
curl -sfk https://localhost:8443/health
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

If the VIP does not return within 15 seconds, the container's
keepalived process may be stuck. Check:

```bash
docker exec ubuntu-server-01 keepalived -d
docker logs ubuntu-server-01 | grep -i keepalived
```

### 4. Full reset

If a single container won't recover:

```bash
# Tear down the entire stack
docker compose down --volumes

# Rebuild from scratch
docker compose up -d --build
```

## Prevention

- Run `./scripts/test-ha.sh` weekly
- Keep Prometheus alert `InstanceDown` enabled
- Monitor nginx-exporters for connection spikes
