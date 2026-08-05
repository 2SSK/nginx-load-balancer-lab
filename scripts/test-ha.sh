#!/bin/bash
# ─── Automated HA failover test suite ───
# Tests that the Active-Passive Keepalived/Nginx HA setup works correctly
# under various failure scenarios.
#
# Usage: ./scripts/test-ha.sh [--verbose]
#
# Prerequisites:
#   - docker compose up -d has been run and all containers are healthy
#   - VIP is assigned to the MASTER node

set -euo pipefail

VERBOSE=false
if [ "${1:-}" = "--verbose" ]; then
    VERBOSE=true
fi

PASS=0
FAIL=0
C1="ubuntu-server-01"
C2="ubuntu-server-02"
VIP="172.28.0.200"
VIP_PORT="8443"  # HTTPS port

# Labels for test output
RED='\033[0;31m'
GREEN='\033[0;32m'
NC='\033[0m' # No Color

log()    { PASS=$((PASS + 1)); echo -e "  ${GREEN}✓${NC} $1"; }
fail()   { echo -e "  ${RED}✗${NC} $1"; FAIL=$((FAIL + 1)); }
header() { echo ""; echo "─── $1 ───"; }
detail() { if [ "$VERBOSE" = true ]; then echo "       $1"; fi }

# ─── Assertions ───

assert_vip_on() {
    local host=$1
    local result
    result=$(docker exec "$host" ip addr show 2>/dev/null | grep -c "$VIP" || true)
    if [ "$result" -ge 1 ]; then
        return 0
    fi
    return 1
}

assert_healthy() {
    local host=$1
    if docker exec "$host" curl -sfk "https://localhost/health" > /dev/null 2>&1; then
        return 0
    fi
    return 1
}

assert_vip_reachable() {
    # Hit the VIRTUAL IP itself, on port 443. This is the whole point of
    # the HA setup: after failover the VIP must still answer, regardless of
    # which node holds it. It must NOT be localhost:8443 — that port is
    # published only on server-01's host and stops answering whenever
    # server-01's nginx is down, even though the VIP has already moved to
    # the backup. The host can reach 172.28.0.200 because it routes into
    # app-net via the Docker bridge.
    if curl -sfk "https://${VIP}/health" > /dev/null 2>&1; then
        return 0
    fi
    return 1
}

# ─── Tests ───

header "Baseline — Verify cluster is healthy"

echo "  Checking initial state..."
if assert_vip_on "$C1"; then
    log "VIP assigned to $C1 (MASTER)"
elif assert_vip_on "$C2"; then
    log "VIP assigned to $C2 (unexpected but acceptable)"
else
    fail "VIP not assigned to any node"
fi

if assert_healthy "$C1" && assert_healthy "$C2"; then
    log "Both servers report healthy"
else
    fail "One or both servers unhealthy"
fi

if assert_vip_reachable; then
    log "VIP endpoint responds to requests"
else
    fail "VIP endpoint unreachable"
fi

header "Test 1 — Kill nginx on MASTER"

MASTER=$C1
BACKUP=$C2
if assert_vip_on "$C2"; then
    MASTER=$C2
    BACKUP=$C1
fi
detail "MASTER=$MASTER, BACKUP=$BACKUP"

echo "  Killing nginx on $MASTER..."
docker exec "$MASTER" pkill nginx 2>/dev/null || true
sleep 7  # Allow keepalived to detect failure (fall=2 × interval=2s + buffer)

if assert_vip_on "$BACKUP"; then
    log "VIP moved to $BACKUP after nginx kill"
else
    fail "VIP did not move to $BACKUP"
fi

if assert_vip_reachable; then
    log "VIP still reachable during failover"
else
    fail "VIP unreachable during failover"
fi

echo "  Restoring $MASTER..."
docker compose up -d --force-recreate "$MASTER" 2>/dev/null
sleep 10

if assert_healthy "$MASTER"; then
    log "$MASTER recovered and healthy"
else
    fail "$MASTER did not recover"
fi

header "Test 2 — Hang Go app (simulate unresponsive server)"

echo "  Hanging Go app on $MASTER..."
curl -sfk -X POST "https://localhost:${VIP_PORT}/cluster/target/hang/on?host=${MASTER}" > /dev/null 2>&1 || true
sleep 12  # Allow keepalived to detect hang via health check

if assert_vip_on "$BACKUP"; then
    log "VIP moved to $BACKUP after hang on $MASTER"
else
    fail "VIP did not move after hang"
fi

if assert_vip_reachable; then
    log "VIP still reachable during hang failover"
else
    fail "VIP unreachable during hang failover"
fi

echo "  Recovering $MASTER from hang..."
curl -sfk -X POST "https://localhost:${VIP_PORT}/cluster/target/hang/off?host=${MASTER}" > /dev/null 2>&1 || true
sleep 5

if assert_healthy "$MASTER"; then
    log "$MASTER recovered from hang"
else
    fail "$MASTER did not recover from hang"
fi

# Wait for VIP to return to the higher-priority MASTER
sleep 5

header "Test 3 — Health toggle failover"

echo "  Setting health to FAIL on $MASTER..."
docker exec "$MASTER" /usr/bin/curl -sf -X POST "http://localhost:8080/health/fail" > /dev/null 2>&1 || true

# Docker healthcheck and keepalived should both detect this
sleep 12

if assert_vip_on "$BACKUP"; then
    log "VIP moved to $BACKUP after health toggle"
else
    fail "VIP did not move after health toggle"
fi

echo "  Restoring health on $MASTER..."
docker exec "$MASTER" /usr/bin/curl -sf -X POST "http://localhost:8080/health/ok" > /dev/null 2>&1 || true
sleep 8

if assert_healthy "$MASTER"; then
    log "$MASTER health restored"
else
    fail "$MASTER health not restored"
fi

header "Test 4 — Full container crash"

echo "  Stopping $MASTER container..."
docker stop "$MASTER" > /dev/null 2>&1
sleep 7

if assert_vip_on "$BACKUP"; then
    log "VIP moved to $BACKUP after container stop"
else
    fail "VIP did not move after container stop"
fi

if assert_vip_reachable; then
    log "VIP still reachable with $MASTER down"
else
    fail "VIP unreachable with $MASTER down"
fi

echo "  Restarting $MASTER..."
docker start "$MASTER" > /dev/null 2>&1 || docker compose up -d --force-recreate "$MASTER" > /dev/null 2>&1
sleep 10

if assert_healthy "$MASTER"; then
    log "$MASTER restarted and healthy"
else
    fail "$MASTER did not restart healthily"
fi

# ─── Summary ───

header "Results"
TOTAL=$((PASS + FAIL))
echo "  Passed: $PASS/$TOTAL  Failed: $FAIL"

echo ""
if [ "$FAIL" -eq 0 ]; then
    echo -e "${GREEN}All HA tests passed (${PASS}/${TOTAL}).${NC}"
    exit 0
else
    echo -e "${RED}${FAIL} HA test(s) failed (${PASS}/${TOTAL} passed).${NC}"
    echo "  Check container logs for details:"
    echo "    docker logs $C1 --tail 50"
    echo "    docker logs $C2 --tail 50"
    echo "    docker logs keepalived --tail 50"
    exit 1
fi
