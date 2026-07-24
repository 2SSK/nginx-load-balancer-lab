#!/bin/bash
set -e

echo "=== Building and deploying ==="

# Step 1: Build new image (cached layers make this fast)
echo "Building images..."
docker compose build

# Step 2: Rolling restart
# Update one server at a time to minimize disruption
for server in ubuntu-server-01 ubuntu-server-02; do
    echo "Deploying to $server..."
    docker compose up -d --force-recreate "$server"
    echo "Waiting for $server to be healthy..."
    sleep 3
done

echo "=== Deployment complete! ==="
echo "Server 01: http://localhost:8081/"
echo "Server 02: http://localhost:8083/"
