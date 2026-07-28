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

SELF_IP=$(hostname -I | awk '{print $1}')

# Resolve peer IP — the other server's container name.
if [ "$HOSTNAME" = "ubuntu-server-01" ]; then
    PEER_IP=$(getent hosts ubuntu-server-02 | awk '{print $1}')
elif [ "$HOSTNAME" = "ubuntu-server-02" ]; then
    PEER_IP=$(getent hosts ubuntu-server-01 | awk '{print $1}')
else
    PEER_IP=""
fi

echo "Starting keepalived (state=${KEEPALIVED_STATE:-BACKUP}, priority=${KEEPALIVED_PRIORITY:-100})..."
echo "  Self IP: $SELF_IP"
echo "  Peer IP: $PEER_IP"

sed -e "s/__KEEPALIVED_STATE__/${KEEPALIVED_STATE:-BACKUP}/" \
    -e "s/__KEEPALIVED_PRIORITY__/${KEEPALIVED_PRIORITY:-100}/" \
    -e "s/__KEEPALIVED_SRC_IP__/${SELF_IP}/" \
    -e "s/__KEEPALIVED_PEER_IP__/${PEER_IP}/" \
    /etc/keepalived/keepalived.conf.tmpl > /etc/keepalived/keepalived.conf

# ─── Validate keepalived config before starting ───
echo "Validating keepalived configuration..."
keepalived -t -f /etc/keepalived/keepalived.conf || {
    echo "ERROR: Invalid keepalived configuration"
    exit 1
}

keepalived --dont-fork --log-console &
KEEPALIVED_PID=$!

# ─── Trap SIGTERM/SIGINT ───
# When Docker stops the container, it sends SIGTERM.
# We forward it to all three processes so they shut down gracefully.
cleanup() {
    echo "Shutting down gracefully..."

    # Send nginx -s quit for graceful connection draining (as opposed to -s
    # stop which drops connections immediately), then fall back to SIGTERM.
    nginx -s quit 2>/dev/null || true

    kill $NGINX_PID $GO_PID $KEEPALIVED_PID 2>/dev/null
    wait $NGINX_PID $GO_PID $KEEPALIVED_PID 2>/dev/null
}

trap cleanup SIGTERM SIGINT

# ─── Exit as soon as ANY process dies ───
# A plain `wait` (no args) blocks until ALL background jobs exit — so if one
# process crashes but the others keep running, this script (the container's
# PID 1) never exits and Docker's `restart: unless-stopped` policy never
# triggers. `wait -n` returns as soon as the first job exits, so a crash in
# any one of the three brings down (and lets Docker restart) the whole
# container.
wait -n $NGINX_PID $GO_PID $KEEPALIVED_PID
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
