#!/bin/bash
set -e

# ─── Validate nginx config before starting ───
echo "Validating nginx configuration..."
nginx -t || { echo "ERROR: Invalid nginx configuration"; exit 1; }

# ─── Start nginx as the nginx user ───
# nginx master still needs root to bind to ports 80/443, but it drops to the
# 'nginx' user for worker processes (via the 'user nginx;' directive).
echo "Starting nginx..."
nginx -g "daemon off;" &
NGINX_PID=$!

# ─── Start Go app as the nginx user (non-root) ───
echo "Starting Go app on port 8080..."
su -s /bin/sh nginx -c '/usr/local/bin/server' &
GO_PID=$!

# ─── Generate keepalived.conf from the template ───
# Both servers run the same image, so state/priority come from env vars
# (set per-service in docker-compose.yml) rather than being baked into the
# image at build time.
# IPs are resolved dynamically via DNS (Docker Compose service names).

# Detect the app-net interface/IP by matching against VIP_ADDRESS's /16 —
# Docker does not guarantee eth0 is app-net (interface assignment order is
# not fixed by compose file order), so picking "the first IP" or hardcoding
# "eth0" can silently bind keepalived to the wrong network (e.g. mgmt-net),
# breaking VRRP unicast and misrouting peer traffic onto the wrong bridge.
APP_PREFIX=$(echo "$VIP_ADDRESS" | cut -d. -f1-2)
KEEPALIVED_IFACE=$(ip -4 -o addr show | awk -v p="inet ${APP_PREFIX}\\." '$0 ~ p {print $2; exit}')
if [ -z "$KEEPALIVED_IFACE" ]; then
    echo "ERROR: Could not find an interface on the ${APP_PREFIX}.0.0/16 (app-net) subnet"
    exit 1
fi
SELF_IP=$(ip -4 -o addr show dev "$KEEPALIVED_IFACE" | awk '{print $4}' | cut -d/ -f1)
echo "Detected app-net interface: $KEEPALIVED_IFACE (self IP: $SELF_IP)"

# Resolve peer IP with retry loop for startup race.
# Docker DNS may not have the peer's A record yet if the peer container
# started moments ago. Retry up to 10 times with 2s intervals.
PEER_IP=""
if [ -n "$PEER_HOST" ]; then
    echo "Resolving peer host '$PEER_HOST'..."
    for i in $(seq 1 10); do
        PEER_IP=$(getent hosts "$PEER_HOST" 2>/dev/null | awk '{print $1}')
        if [ -n "$PEER_IP" ]; then
            echo "  Resolved $PEER_HOST → $PEER_IP (attempt $i)"
            break
        fi
        echo "  DNS not ready yet (attempt $i/10), waiting 2s..."
        sleep 2
    done
    if [ -z "$PEER_IP" ]; then
        echo "WARNING: Could not resolve $PEER_HOST after 10 attempts — keepalived will run without unicast peer."
    fi
fi

# Validate KEEPALIVED_STATE before substitution (avoids sed injection).
KEEPALIVED_STATE="${KEEPALIVED_STATE:-BACKUP}"
case "$KEEPALIVED_STATE" in
    MASTER|BACKUP) ;;
    *) echo "ERROR: Invalid KEEPALIVED_STATE '$KEEPALIVED_STATE' (must be MASTER or BACKUP)"; exit 1 ;;
esac

# Validate KEEPALIVED_PRIORITY is a positive integer.
KEEPALIVED_PRIORITY="${KEEPALIVED_PRIORITY:-100}"
case "$KEEPALIVED_PRIORITY" in
    ''|*[!0-9]*) echo "ERROR: KEEPALIVED_PRIORITY must be a positive integer, got '$KEEPALIVED_PRIORITY'"; exit 1 ;;
esac

echo "Starting keepalived (state=$KEEPALIVED_STATE, priority=$KEEPALIVED_PRIORITY)..."
echo "  Self IP: $SELF_IP"
echo "  Peer IP: ${PEER_IP:-<not resolved>}"

# Substitute keepalived template using awk for safer variable handling
# (avoids sed injection if env vars contain special characters).
awk -v state="$KEEPALIVED_STATE" \
    -v priority="$KEEPALIVED_PRIORITY" \
    -v src_ip="$SELF_IP" \
    -v iface="$KEEPALIVED_IFACE" \
    -v peer_ip="${PEER_IP:-127.0.0.1}" \
    '{ gsub(/__KEEPALIVED_STATE__/, state);
       gsub(/__KEEPALIVED_PRIORITY__/, priority);
       gsub(/__KEEPALIVED_IFACE__/, iface);
       gsub(/__KEEPALIVED_SRC_IP__/, src_ip);
       gsub(/__KEEPALIVED_PEER_IP__/, peer_ip);
       print }' \
    /etc/keepalived/keepalived.conf.tmpl > /etc/keepalived/keepalived.conf

# ─── Validate keepalived config before starting ───
echo "Validating keepalived configuration..."
keepalived -t -f /etc/keepalived/keepalived.conf || {
    echo "ERROR: Invalid keepalived configuration"
    exit 1
}

keepalived --dont-fork --log-console &
KEEPALIVED_PID=$!

# ─── Healthcheck watchdog ───
# Docker's healthcheck never triggers a restart on its own — it only marks
# the container "unhealthy". This watchdog monitors the health endpoint and
# forcefully exits if the app stays unhealthy too long, triggering a Docker
# restart. This ensures self-healing even when keepalived is still up (and
# thus `wait -n` alone wouldn't fire).
watchdog_health() {
    local failures=0
    local max_failures=6  # ~60s of failures at 10s intervals
    while true; do
        sleep 10
        if ! curl -sfk --max-time 2 https://localhost/health > /dev/null 2>&1; then
            failures=$((failures + 1))
            echo "HEALTHCHECK WATCHDOG: health check failed ($failures/$max_failures)"
            if [ "$failures" -ge "$max_failures" ]; then
                echo "HEALTHCHECK WATCHDOG: too many failures, exiting to force restart..."
                kill $NGINX_PID $GO_PID $KEEPALIVED_PID 2>/dev/null
                exit 1
            fi
        else
            # Reset on success
            failures=0
        fi
    done
}
watchdog_health &
WATCHDOG_PID=$!

# ─── Trap SIGTERM/SIGINT ───
# When Docker stops the container, it sends SIGTERM.
# We forward it to all three processes so they shut down gracefully.
cleanup() {
    echo "Shutting down gracefully..."

    # Send nginx -s quit for graceful connection draining (as opposed to -s
    # stop which drops connections immediately), then fall back to SIGTERM.
    nginx -s quit 2>/dev/null || true

    kill $NGINX_PID $GO_PID $KEEPALIVED_PID $WATCHDOG_PID 2>/dev/null
    wait $NGINX_PID $GO_PID $KEEPALIVED_PID $WATCHDOG_PID 2>/dev/null
}

trap cleanup SIGTERM SIGINT

# ─── Exit when keepalived or the watchdog dies ───
# NGINX_PID/GO_PID are deliberately NOT in this set. A crash in nginx or the
# Go app must NOT instantly kill the container — that would tear down
# keepalived before its own health-check script (chk_nginx, via
# https://localhost/health) gets a chance to detect the failure and demote
# this node over VRRP, which is the whole point of running keepalived (see
# the docker-compose healthcheck comment: "a nginx-only crash triggers
# keepalived failover ... the container doesn't restart unnecessarily").
# The watchdog is the slower safety net for that case: if nginx/the Go app
# stays down long enough that https://localhost/health keeps failing, it
# forces a restart after ~60s. keepalived or the watchdog dying, however,
# means the container's core supervision is broken and must restart now.
wait -n $KEEPALIVED_PID $WATCHDOG_PID
EXIT_CODE=$?

echo "A process exited (code $EXIT_CODE) — shutting down remaining processes..."
cleanup

# Force non-zero exit code so Docker always restarts: a process that
# terminates unexpectedly is always a restart event even if it happened to
# clean up with exit code 0.
if [ "$EXIT_CODE" -eq 0 ]; then
    EXIT_CODE=1
fi

exit "$EXIT_CODE"
