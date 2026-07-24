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

# ─── Trap SIGTERM/SIGINT ───
# When Docker stops the container, it sends SIGTERM.
# We forward it to both processes so they shut down gracefully.
cleanup() {
    echo "Shutting down..."
    kill $NGINX_PID $GO_PID 2>/dev/null
    wait $NGINX_PID $GO_PID 2>/dev/null
}

trap cleanup SIGTERM SIGINT

# ─── Exit as soon as EITHER process dies ───
# A plain `wait` (no args) blocks until ALL background jobs exit — so if the
# Go app crashes but nginx keeps running, this script (the container's PID 1)
# never exits and Docker's `restart: unless-stopped` policy never triggers.
# `wait -n` returns as soon as the first job exits, so a crash in either
# process brings down (and lets Docker restart) the whole container.
wait -n $NGINX_PID $GO_PID
EXIT_CODE=$?

echo "A process exited (code $EXIT_CODE) — shutting down remaining process..."
cleanup

exit $EXIT_CODE
