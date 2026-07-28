#!/bin/bash
set -e

# Port map: server → nginx port exposed on host
declare -A PORT_MAP
PORT_MAP[ubuntu-server-01]=8081
PORT_MAP[ubuntu-server-02]=8083

echo "=== Building and deploying ==="

echo "Building images..."
docker compose build

for server in "${!PORT_MAP[@]}"; do
    port="${PORT_MAP[$server]}"
    echo "Deploying to $server (port $port)..."

    docker compose up -d --force-recreate "$server"

    # Poll the health endpoint instead of a static sleep
    echo "  Waiting for $server to be healthy..."
    HEALTHY=false
    for i in $(seq 1 30); do
        if curl -sf "http://localhost:$port/health" > /dev/null 2>&1; then
            HEALTHY=true
            echo "  $server is healthy after ${i}s"
            break
        fi
        sleep 2
    done

    if [ "$HEALTHY" = false ]; then
        echo "ERROR: $server failed health check after deploy"
        exit 1
    fi
done

echo ""
echo "=== Deployment complete! ==="
for server in "${!PORT_MAP[@]}"; do
    echo "$server: http://localhost:${PORT_MAP[$server]}/"
done
