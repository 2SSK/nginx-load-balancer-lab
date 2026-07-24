#!/bin/bash

# ─── Start nginx ───
# -g daemon off keeps nginx in the foreground (required for Docker)
# Without it, nginx would fork into background and the container would exit
echo "Starting nginx..."
nginx -g "daemon off;" &
NGINX_PID=$!

# ─── Start Go app ───
echo "Starting Go app on port 8080..."
/usr/local/bin/server &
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

keepalived --dont-fork --log-console &
KEEPALIVED_PID=$!

# ─── Trap SIGTERM/SIGINT ───
# When Docker stops the container, it sends SIGTERM.
# We forward it to all three processes so they shut down gracefully.
cleanup() {
    echo "Shutting down..."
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

exit $EXIT_CODE
