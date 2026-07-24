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
    wait
}

trap cleanup SIGTERM SIGINT

# ─── Wait for any process to exit ───
wait
