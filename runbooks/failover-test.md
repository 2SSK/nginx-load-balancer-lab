# Runbook: Failover Test

## Objective
Validate that the Active-Passive VIP failover works correctly when
one node becomes unavailable.

## Prerequisites
- Infrastructure is deployed (`docker compose up -d`)
- All containers are healthy
- `scripts/test-ha.sh` is available

## Automated Test

Run the full HA test suite:

```bash
./scripts/test-ha.sh --verbose
```

## Manual Walk-Through

### 1. Identify the MASTER

```bash
for c in ubuntu-server-01 ubuntu-server-02; do
  echo -n "$c: "
  docker exec "$c" ip addr show | grep -o "172.28.0.200" || echo "no VIP"
done
```

### 2. Cause a failure

```bash
# Kill nginx on the MASTER
docker exec <MASTER> pkill nginx

# Or toggle the Go app health
docker exec <MASTER> curl -sf -X POST http://localhost:8080/health/fail
```

### 3. Verify the VIP moved

```bash
for c in ubuntu-server-01 ubuntu-server-02; do
  echo -n "$c: "
  docker exec "$c" ip addr show | grep -o "172.28.0.200" || echo "no VIP"
done
```

### 4. Verify the IP still responds

```bash
curl -sfk https://localhost:8443/health
```

### 5. Restore

```bash
# Restart nginx or toggler health back, then wait 10+ seconds.
docker exec <MASTER> nginx
docker exec <MASTER> curl -sf -X POST http://localhost:8080/health/ok
```

## Expected timing

| Event               | Duration |
|---------------------|----------|
| NGINX kill → fail   | ~6 s     |
| Health fail → fail  | ~12 s    |
| Container stop → VIP move | ~7 s |
| Recovery → VIP return | ~5-10 s |

## Troubleshooting

**VIP stuck on a dead node**  
→ `docker exec <node> keepalived -d`  
→ Check logs: `docker logs <node> | grep -i keepalived`

**VIP not reachable after failover**  
→ Verify keepalived is running on the BACKUP  
→ Check the published ports: `docker compose ps`
