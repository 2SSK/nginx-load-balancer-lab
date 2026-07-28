#!/bin/bash
# ─── Deployment helper ───
# Wraps docker compose for common deployment operations.
#
# Usage:
#   ./scripts/deploy.sh up          # Start all services
#   ./scripts/deploy.sh build       # Rebuild images
#   ./scripts/deploy.sh restart     # Rolling restart
#   ./scripts/deploy.sh down        # Tear down everything
#   ./scripts/deploy.sh status      # Show container status
#   ./scripts/deploy.sh logs        # Tail all logs
#   ./scripts/deploy.sh test        # Run HA test suite

set -euo pipefail

COMPOSE_FILE="${COMPOSE_FILE:-docker-compose.yml}"

case "${1:-help}" in
  up)
    echo "→ Starting all services..."
    echo "  Generating TLS certs (if missing)..."
    if [ ! -f server/certs/server.crt ]; then
      (cd server/certs && ./generate.sh)
    fi
    docker compose -f "$COMPOSE_FILE" up --detach --wait --remove-orphans
    echo "✔ All containers up.  VIP endpoint: https://localhost:8443/health"
    ;;

  build)
    echo "→ Building images..."
    docker compose -f "$COMPOSE_FILE" build "${2:-}"
    echo "✔ Build complete."
    ;;

  restart)
    echo "→ Rolling restart..."
    for svc in ubuntu-server-02 ubuntu-server-01; do
      echo "  Restarting $svc..."
      docker compose -f "$COMPOSE_FILE" up --detach --force-recreate --no-deps "$svc"
      sleep 5
    done
    echo "✔ Restart complete."
    ;;

  down)
    echo "→ Tearing down..."
    docker compose -f "$COMPOSE_FILE" down --remove-orphans
    echo "✔ All services stopped."
    ;;

  status)
    docker compose -f "$COMPOSE_FILE" ps
    ;;

  logs)
    shift
    docker compose -f "$COMPOSE_FILE" logs --tail=50 --follow "$@"
    ;;

  test)
    echo "→ Running HA test suite..."
    exec ./scripts/test-ha.sh "${2:---verbose}"
    ;;

   *)
    echo "Usage: $0 <command>"
    echo ""
    echo "Commands:"
    echo "  up        Start all services (generates certs if needed)"
    echo "  build     Rebuild Docker images"
    echo "  restart   Rolling restart (respects HA)"
    echo "  down      Tear down everything"
    echo "  status    Show container status"
    echo "  logs      Tail container logs"
    echo "  test      Run HA test suite"
    exit 1
    ;;
esac
