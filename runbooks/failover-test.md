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

# Or toggle the Go app health (add -H "X-Health-Token: …" if HEALTH_TOKEN is set)
docker exec <MASTER> curl -sf -X POST http://localhost:8080/health/fail

# Or hang the Go app (the most realistic failure; see docs/CONCEPTS.md §7)
curl -sfk -X POST "https://172.28.0.200/cluster/target/hang/on?host=<MASTER>"
```

### 3. Verify the VIP moved

```bash
for c in ubuntu-server-01 ubuntu-server-02; do
  echo -n "$c: "
  docker exec "$c" ip addr show | grep -o "172.28.0.200" || echo "no VIP"
done
```

### 4. Verify the VIP still responds

```bash
curl -sfk https://172.28.0.200/health
```

Use the VIP, not `localhost:8443`. That port is published from **server-01 only**, so
it stops answering when server-01's nginx is down, even though failover succeeded.

### 5. Restore

```bash
# Undo whichever failure you caused, then wait 10+ seconds for rise 2 + preemption.
docker exec <MASTER> nginx                                              # after pkill nginx
docker exec <MASTER> curl -sf -X POST http://localhost:8080/health/ok   # after health/fail
curl -sfk -X POST "https://172.28.0.200/cluster/target/hang/off?host=<MASTER>"  # after hang

# If you leave any failure in place for more than ~60s, the start.sh watchdog restarts
# the container. That's expected self-healing.
```

## Expected timing

| Event               | Duration |
|---------------------|----------|
| NGINX kill → VIP move | ~4–7 s (fall 2 × 2 s) |
| Health fail → fail  | ~12 s    |
| Container stop → VIP move | ~7 s |
| Recovery → VIP return | ~5-10 s |

## Troubleshooting

**VIP stuck on a dead node**  
→ Check logs: `docker logs <node> 2>&1 | grep -iE 'keepalived|vrrp|FAULT'`  
→ Validate config: `docker exec <node> keepalived -t -f /etc/keepalived/keepalived.conf`

**VIP not reachable after failover**  
→ Confirm the new MASTER holds it: `docker exec <node> ip -4 -o addr show | grep 172.28.0.200`  
→ On Docker Desktop (macOS/Windows) the VIP is never host-reachable; test from inside a
  container: `docker exec ubuntu-server-02 curl -sfk https://172.28.0.200/health`
