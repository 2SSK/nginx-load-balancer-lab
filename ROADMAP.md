# 🗺️ Production-Inspired Nginx Lab — Learning Roadmap

> A hands-on infrastructure lab that builds real production-grade high availability
> From zero to production-inspired knowledge

---

> **Architecture:** Two identical Ubuntu servers, each running Nginx + Keepalived + Go app.
> A floating Virtual IP (VIP) managed by Keepalived provides a single entry point.
> If one server dies, the VIP moves to the surviving server automatically.

---

## 📁 Project Structure

```
nginx_load_balancer_lab/
├── docker-compose.yml              # Orchestrates the lab environment
├── ROADMAP.md                      # This file — your progress tracker
├── README.md                       # Project documentation
│
├── app/                            # Go application
│   ├── main.go                     # Go HTTP server (reads env vars, returns JSON)
│   ├── go.mod                      # Go module definition
│   ├── templates/
│   │   └── index.html              # HTML page (uses ${HOSTNAME})
│   ├── static/
│   │   └── style.css               # CSS styling
│   └── Dockerfile                  # Multi-stage build: compile Go binary only
│
├── server/                         # Ubuntu server template
│   ├── Dockerfile                  # Ubuntu 24.04 + nginx + keepalived + Go app
│   ├── start.sh                    # Startup script (runs nginx + keepalived + app)
│   └── configs/
│       ├── nginx.conf              # Nginx config (LB + reverse proxy)
│       └── keepalived.conf         # Keepalived config (MASTER or BACKUP)
│
├── monitoring/                     # Observability stack
│   ├── prometheus/
│   │   └── prometheus.yml
│   ├── grafana/
│   │   └── dashboards/
│   │       └── nginx.json
│   └── exporters/
│       └── nginx-exporter.yml
│
├── scripts/
│   ├── test-load-balancer.sh       # Verify load balancing works
│   ├── failure-demo.sh             # Simulate server failures
│   ├── recover-demo.sh             # Recover from failures
│   └── benchmark.sh                # Load test with hey/wrk
│
└── .github/
    └── workflows/
        └── ci.yml                  # GitHub Actions CI/CD
```

---

## 🧠 Architecture — What We're Building

### The Production-Inspired Architecture (Active-Passive)

```
┌─────────────────────────────────────────────────────────────────┐
│                    PRODUCTION-INSPIRED ARCHITECTURE             │
│                    (Active-Passive with Keepalived)             │
├─────────────────────────────────────────────────────────────────┤
│                                                                 │
│  YOUR BROWSER / CLIENT                                          │
│       │                                                         │
│       │  DNS resolves to Floating VIP (192.168.1.100)           │
│       ▼                                                         │
│  ┌─────────────────────────────────────────────────────────┐   │
│  │              FLOATING VIP (Virtual IP)                   │   │
│  │              Managed by Keepalived (VRRP)                │   │
│  └──────────────────────────┬──────────────────────────────┘   │
│                             │                                   │
│              ┌──────────────┴──────────────┐                   │
│              ▼                             ▼                   │
│  ┌───────────────────────┐   ┌───────────────────────┐        │
│  │   UBUNTU-SERVER-01    │   │   UBUNTU-SERVER-02    │        │
│  │   (MASTER LB)         │   │   (BACKUP LB)         │        │
│  ├───────────────────────┤   ├───────────────────────┤        │
│  │                       │   │                       │        │
│  │  Keepalived (MASTER)  │   │  Keepalived (BACKUP)  │        │
│  │        │              │   │        │              │        │
│  │        ▼              │   │        ▼              │        │
│  │  Nginx (Load Balancer)│   │  Nginx (Load Balancer)│        │
│  │        │              │   │        │              │        │
│  │        ├──────────┐   │   │        ├──────────┐   │        │
│  │        ▼          ▼   │   │        ▼          ▼   │        │
│  │  App1:8080  App2:8080 │   │  App1:8080  App2:8080 │        │
│  └───────────────────────┘   └───────────────────────┘        │
│                                                                 │
│  KEY POINT: Nginx proxies DIRECTLY to Go apps (port 8080)     │
│             NOT to other nginx (port 80) — no extra hops!     │
│                                                                 │
│  HOW IT WORKS:                                                  │
│  • Keepalived uses VRRP to elect active LB                    │
│  • Floating VIP moves to active LB                            │
│  • Nginx on active LB load balances between both Go apps      │
│  • If active dies, VIP moves to passive LB                    │
│  • No downtime, no manual intervention                        │
│                                                                 │
│  WHEN SERVER 1 DIES:                                           │
│  • Keepalived on Server 2 stops receiving VRRP advertisements │
│  • VIP moves to Server 2                                      │
│  • Server 2's Nginx now receives all requests                 │
│  • Since Server 1 and its Go app are unavailable,             │
│    Server 2's nginx automatically sends all traffic           │
│    to the remaining healthy backend (App2)                    │
│                                                                 │
│  NOTE: Only ONE nginx is active at a time (Active-Passive)    │
│  This is a classic HA pattern — not Active-Active.            │
│  Active-Active requires a separate edge LB or DNS routing.    │
│                                                                 │
└─────────────────────────────────────────────────────────────────┘
```

### Why Direct Proxying (Port 8080, Not Port 80)?

```
❌ WRONG — Extra hop, more latency, harder debugging:
   Client → VIP → Nginx → Other Server's Nginx → Go App

✅ CORRECT — Direct, fast, simple:
   Client → VIP → Nginx → Go App (directly on port 8080)
```

Each nginx knows about **both Go apps directly**:

```nginx
upstream backend {
    server ubuntu-server-01:8080;  # Go app directly
    server ubuntu-server-02:8080;  # Go app directly
}
```

NOT:

```nginx
upstream backend {
    server ubuntu-server-01:80;   # ❌ Other server's nginx (extra hop!)
    server ubuntu-server-02:80;   # ❌ Other server's nginx (extra hop!)
}
```

### What This Lab Teaches

This project builds a **classic on-premises HA design** still widely used in private data centers:

```
Keepalived (VRRP)
        +
      Nginx
        +
  Application Servers
```

### Active-Passive vs Active-Active

| Mode | Description | This Lab |
|------|-------------|----------|
| **Active-Passive** | One LB active, one on standby. VIP moves on failure. | ✅ Yes |
| **Active-Active** | Both LBs receive traffic simultaneously. Requires separate edge LB or DNS routing. | ❌ No (but concepts transfer) |

**This lab teaches Active-Passive** — which is the most common on-premises HA pattern.
The concepts transfer directly to cloud load balancers (AWS ALB/NLB, Azure Load Balancer, GCP Load Balancer).

**For Active-Active**, you would need:
```
        Edge LB (or DNS)
              │
      ┌───────┴───────┐
      │               │
   LB1 + App1      LB2 + App2
```

But for learning, Active-Passive is simpler and teaches all the core HA concepts.

### Important Notes

> **Multi-process container:** This lab intentionally runs multiple services (nginx + keepalived + Go)
> inside Ubuntu containers to simulate traditional VM-based servers. In modern Kubernetes deployments,
> these would typically run in separate containers. The goal is to learn infrastructure, not container best practices.

> **Production reality:** Many organizations have used this pattern for years. The concepts transfer
> even if you later use cloud load balancers (AWS ALB/NLB, Azure Load Balancer, GCP Load Balancer).

> **Scaling note:** With only two servers, when one becomes the active LB and the other's app fails,
> you're left with a single machine doing all work. For larger deployments, the architecture evolves to:
>
> ```
>         VIP
>          │
>  ┌───────┴────────┐
>  │                │
> LB1            LB2
>  │                │
>  ├────────────────┤
>  │                │
> App1  App2  App3  App4
> ```
>
> But for learning, a 2-node setup is excellent because it teaches HA, failover, health checks,
> and load balancing without unnecessary complexity.

---

## 📚 Learning Progression

The phases are designed to build knowledge progressively:

1. **Phase 1-2**: Build the basic application and server
2. **Phase 3-4**: Duplicate and synchronize
3. **Phase 5**: Add load balancing (nginx upstream)
4. **Phase 5.5**: Understand backend failure detection
5. **Phase 6**: Add high availability (keepalived + VIP)
6. **Phase 7**: Test failure scenarios
7. **Phase 8-9**: Add TLS and security
8. **Phase 10-12**: Add monitoring, deployment, and benchmarking

Each layer builds on the previous one, making concepts easier to understand.

---

## Phase 1 — Build the Infrastructure Demo Server

> **Goal**: Build a diagnostic Go application that exposes infrastructure behavior
> **Time**: ~60-90 minutes
> **Difficulty**: 🟡 Medium

| # | Task | What You'll Learn | Status |
|---|------|-------------------|--------|
| 1.1 | Project structure setup | File organization, Go modules | ✅ |
| 1.2 | Basic Go HTTP server | `net/http`, `os.Getenv()`, JSON responses | ✅ |
| 1.3 | Request ID middleware | Context, middleware pattern, request tracking | ✅ |
| 1.4 | Health & ready endpoints | `/health`, `/ready` for load balancer checks | ✅ |
| 1.5 | Environment endpoint | `/env` shows server configuration | ✅ |
| 1.6 | Demo endpoints (delay, errors) | `/delay`, `/random-error`, `/status` | ✅ |
| 1.7 | Headers & echo endpoints | `/headers`, `/echo` for proxy debugging | ✅ |
| 1.8 | Stress endpoints | `/cpu`, `/memory`, `/crash` for testing | ✅ |
| 1.9 | Health toggle endpoint | `/health/fail`, `/health/ok` for failover testing | ✅ |
| 1.10 | HTML homepage with dashboard | Visual server status, colored background | ✅ |
| 1.11 | Graceful shutdown | Signal handling, `http.Server.Shutdown()` | ✅ |
| 1.12 | Structured logging | Request logging with duration, status | ✅ |
| 1.13 | Test locally | Run Go app on your machine | ✅ |

### 🎯 Milestone Check

- [x] Go app compiles and runs
- [x] `/` returns JSON with hostname, uptime, request count, PID
- [x] `/health` returns 200 OK (or 500 when toggled)
- [x] `/ready` returns 200 OK
- [x] `/env` shows all environment variables
- [x] `/delay/5` sleeps 5 seconds before responding
- [x] `/random-error` returns 200 or 500 randomly
- [x] `/status/500` returns the specified status code
- [x] `/headers` shows all request headers
- [x] `/health/fail` makes `/health` return 500
- [x] `/health/ok` makes `/health` return 200 again
- [x] HTML homepage shows colored background and server info
- [x] Handles SIGTERM gracefully
- [x] Logs requests with method, path, duration, status

### Core Endpoints

| Endpoint | Purpose | What It Teaches |
|----------|---------|-----------------|
| `GET /` | Homepage / JSON API | Which server handled the request |
| `GET /health` | Health check | Load balancer health detection |
| `GET /ready` | Readiness check | Deployment readiness |
| `GET /metrics` | Prometheus metrics | Monitoring, Grafana dashboards |
| `GET /env` | Environment config | Configuration management |

### Demo Endpoints

| Endpoint | Purpose | What It Teaches |
|----------|---------|-----------------|
| `GET /delay/{seconds}` | Sleep N seconds | Timeouts, least_conn, graceful shutdown |
| `GET /random-error` | Random 200/500 | Retries, monitoring, error handling |
| `GET /status/{code}` | Return specific status | Nginx error handling |
| `GET /headers` | Show request headers | Reverse proxy headers |
| `POST /echo` | Echo request body | Proxy buffering |
| `GET /slow` | Sleep 30 seconds | Graceful shutdown, connection draining |
| `GET /cpu?seconds=N` | CPU stress | Grafana, node exporter |
| `GET /memory?mb=N` | Memory allocation | Monitoring, memory limits |
| `POST /crash` | Terminate process | Failover testing |
| `POST /health/fail` | Toggle health to 500 | Health check failures |
| `POST /health/ok` | Toggle health to 200 | Health check recovery |

### JSON Response Format

```json
{
  "hostname": "ubuntu-server-01",
  "version": "v1.0.0",
  "server_color": "blue",
  "request_id": "d18f...",
  "uptime": "15m21s",
  "timestamp": "2024-01-15T10:30:00Z",
  "client_ip": "172.20.0.1",
  "remote_addr": "172.20.0.1:54321",
  "pid": 17
}
```

### Key Concept — Environment Variables

```go
// main.go reads config from environment
hostname := os.Getenv("HOSTNAME")        // "ubuntu-server-01" or "ubuntu-server-02"
color := os.Getenv("SERVER_COLOR")       // "blue" or "red"
port := os.Getenv("PORT")                // "8080"
version := os.Getenv("VERSION")          // "v1.0.0"

if hostname == "" {
    hostname, _ = os.Hostname()  // Fallback to container hostname
}
```

### Key Concept — Request ID Middleware

```go
type contextKey string
const requestIDKey contextKey = "request_id"

func requestIDMiddleware(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        requestID := generateRequestID()
        ctx := context.WithValue(r.Context(), requestIDKey, requestID)
        next.ServeHTTP(w, r.WithContext(ctx))
    })
}
```

### Key Concept — Health Toggle for Failover Testing

```go
var (
    failHealth bool
    mu         sync.RWMutex
)

func toggleHealthHandler(w http.ResponseWriter, r *http.Request) {
    mu.Lock()
    defer mu.Unlock()
    
    if r.URL.Path == "/health/fail" {
        failHealth = true
        fmt.Fprintln(w, "Health set to FAIL")
    } else {
        failHealth = false
        fmt.Fprintln(w, "Health set to OK")
    }
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
    mu.RLock()
    defer mu.RUnlock()
    
    if failHealth {
        http.Error(w, "unhealthy", http.StatusInternalServerError)
        return
    }
    w.WriteHeader(http.StatusOK)
    fmt.Fprintln(w, "healthy")
}
```

### Key Concept — Graceful Shutdown

```go
// Listen for interrupt signal
quit := make(chan os.Signal, 1)
signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

<-quit
log.Println("Shutting down server...")

// Give active requests time to complete
ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
defer cancel()

if err := srv.Shutdown(ctx); err != nil {
    log.Fatalf("Server forced to shutdown: %v", err)
}
```

---

## Phase 2 — First Ubuntu Application Server

> **Goal**: Create a realistic Ubuntu server with nginx reverse proxy + Go app
> **Time**: ~45-60 minutes
> **Difficulty**: 🟡 Medium

| # | Task | What You'll Learn | Status |
|---|------|-------------------|--------|
| 2.1 | Ubuntu Dockerfile basics | `FROM ubuntu:24.04`, `apt-get`, `RUN` | ✅ |
| 2.2 | Install nginx in container | `apt-get install nginx`, package management | ✅ |
| 2.3 | Copy Go binary into container | `COPY --from=builder`, multi-stage build | ✅ |
| 2.4 | Create startup script | Running multiple processes with a startup script | ✅ |
| 2.5 | Web server nginx config | **Reverse proxy** to localhost:8080 | ✅ |
| 2.6 | Linux administration commands | `ps`, `ss`, `curl`, `nginx -t`, `cat /var/log/nginx/error.log` | ✅ |
| 2.7 | Test single Ubuntu server | Verify nginx + Go app run together | ✅ |

### 🎯 Milestone Check

- [ ] Ubuntu container builds successfully
- [ ] nginx starts and serves on port 80
- [ ] Go app runs on port 8080 inside container
- [ ] nginx proxies requests to Go app via `proxy_pass http://localhost:8080`
- [ ] Can run `ps aux`, `ss -ltnp`, `nginx -t` inside container

> **Note:** Inside Docker, we use a startup script instead of systemd.
> The container's entrypoint (`start.sh`) launches nginx and the Go app directly.
> This simulates VM-based servers while keeping the Docker workflow simple.

### Key Concept — Web Server Nginx Config (Reverse Proxy)

```nginx
# /etc/nginx/nginx.conf (Ubuntu Application Server)
# This is a REVERSE PROXY, not a load balancer (yet)

server {
    listen 80;
    server_name localhost;

    # Proxy ALL requests to the Go app on localhost:8080
    location / {
        proxy_pass http://localhost:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }

    # Health check endpoint
    location /health {
        proxy_pass http://localhost:8080/health;
        access_log off;
    }
}
```

### Key Concept — Multi-Stage Build

```dockerfile
# ─── STAGE 1: Build Go app ───
FROM golang:1.21 AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o server .

# ─── STAGE 2: Run in Ubuntu ───
FROM ubuntu:24.04
RUN apt-get update && apt-get install -y nginx
COPY --from=builder /app/server /usr/local/bin/server
COPY nginx.conf /etc/nginx/nginx.conf
CMD ["./start.sh"]
```

---

## Phase 3 — Second Application Server

> **Goal**: Duplicate Server 1 so both servers serve exactly the same application
> **Time**: ~15-20 minutes
> **Difficulty**: 🟢 Easy

| # | Task | What You'll Learn | Status |
|---|------|-------------------|--------|
| 3.1 | Configure Docker Compose for 2 servers | Service replication, networking | ✅ |
| 3.2 | Verify both servers work independently | Container networking, DNS resolution | ✅ |
| 3.3 | Test direct access to each server | `curl server1:80`, `curl server2:80` | ✅ |

### 🎯 Milestone Check

- [ ] Both servers build and run
- [ ] Each server returns its own hostname in JSON
- [ ] Servers can communicate with each other via Docker network
- [ ] `docker exec` works on both containers

### Key Concept — Docker Compose Service Replication

```yaml
services:
  ubuntu-server-01:
    build: ./server
    environment:
      - HOSTNAME=ubuntu-server-01
      - SERVER_COLOR=blue
    networks:
      - lab-net

  ubuntu-server-02:
    build: ./server
    environment:
      - HOSTNAME=ubuntu-server-02
      - SERVER_COLOR=red
    networks:
      - lab-net

networks:
  lab-net:
    driver: bridge
```

---

## Phase 4 — Synchronization

> **Goal**: Learn how to deploy the same application to multiple servers
> **Time**: ~20-30 minutes
> **Difficulty**: 🟡 Medium

| # | Task | What You'll Learn | Status |
|---|------|-------------------|--------|
| 4.1 | Manual deployment script | `docker build`, `docker compose up -d` | ⬜ |
| 4.2 | Verify both servers run same version | Version endpoints, hash comparison | ⬜ |
| 4.3 | Rolling restart (manual) | Update one server at a time | ⬜ |

### 🎯 Milestone Check

- [ ] Deployment script builds and deploys to both servers
- [ ] Both servers report same version
- [ ] Can perform rolling restart without downtime

### Key Concept — Docker Deployment Flow

```bash
#!/bin/bash
# deploy.sh — Deploy to both servers using Docker

# Step 1: Build new image
echo "Building new image..."
docker compose build

# Step 2: Rolling restart (one server at a time)
for server in ubuntu-server-01 ubuntu-server-02; do
    echo "Deploying to $server..."
    docker compose up -d --force-recreate $server
    echo "Waiting for $server to be healthy..."
    sleep 10
done

echo "Deployment complete!"
```

> **Important:** In Docker deployments, we rebuild the image and recreate containers.
> We do NOT `git pull` and restart inside running containers — that's a VM pattern.
> Containers should be immutable: build once, deploy the same image everywhere.

---

## Phase 5 — Production Nginx Load Balancing

> **Goal**: Configure nginx on both servers to load balance between both Go apps
> **Time**: ~45-60 minutes
> **Difficulty**: 🟡 Medium

| # | Task | What You'll Learn | Status |
|---|------|-------------------|--------|
| 5.1 | Configure upstream block | `upstream`, `server`, `max_fails` | ⬜ |
| 5.2 | Load balancing algorithms | `round-robin`, `least_conn`, `ip_hash` | ⬜ |
| 5.3 | Passive failure detection | `max_fails`, `fail_timeout`, `backup` | ⬜ |
| 5.4 | Keepalive connections | `keepalive`, `keepalive_timeout` | ⬜ |
| 5.5 | Timeouts and buffering | `proxy_connect_timeout`, `proxy_read_timeout` | ⬜ |
| 5.6 | Test load balancing | Verify requests distribute across servers | ⬜ |
| 5.7 | Apply same config to both servers | Identical nginx configuration | ⬜ |

### 🎯 Milestone Check

- [ ] nginx upstream block configured with both servers
- [ ] Load balancing algorithm works (round-robin by default)
- [ ] `least_conn` distributes to least busy server
- [ ] Passive failure detection marks failed backends
- [ ] Both servers have identical nginx config

### Key Concept — Nginx Load Balancer Config

```nginx
# /etc/nginx/nginx.conf (Load Balancer — same on both servers)
#
# IMPORTANT: We proxy directly to Go apps on port 8080
# NOT to other nginx on port 80 — this avoids extra hops!

upstream backend {
    least_conn;

    # Proxy DIRECTLY to Go apps (port 8080), not nginx (port 80)
    server ubuntu-server-01:8080 max_fails=3 fail_timeout=10s;
    server ubuntu-server-02:8080 max_fails=3 fail_timeout=10s;

    keepalive 32;
}

server {
    listen 80;
    server_name app.example.com;

    location / {
        proxy_pass http://backend;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;

        # Keepalive settings
        proxy_http_version 1.1;
        proxy_set_header Connection "";
    }
}
```

### Key Concept — Passive Failure Detection

> **Important:** `max_fails` and `fail_timeout` provide **passive** failure detection.
> Nginx only marks a backend as failed **after** a request fails.
>
> **Active health checks** (periodically pinging backends) are only available in Nginx Plus.
> Nginx OSS relies on passive detection from actual client requests.

```nginx
# max_fails = 3    → Mark backend down after 3 consecutive failures
# fail_timeout = 10s → Retry failed backend after 10 seconds

server ubuntu-server-01:8080 max_fails=3 fail_timeout=10s;
```

### Key Concept — Load Balancing Algorithms

```nginx
# Round Robin (default) — requests distribute evenly
upstream backend { server server1:8080; server server2:8080; }

# Least Connections — sends to server with fewest active connections
upstream backend { least_conn; server server1:8080; server server2:8080; }

# IP Hash — same client always goes to same server (session persistence)
upstream backend { ip_hash; server server1:8080; server server2:8080; }

# Weighted — server1 gets 3x more traffic
upstream backend { server server1:8080 weight=3; server server2:8080; }
```

---

## Phase 5.5 — Backend Failure Detection

> **Goal**: Understand how nginx detects and handles failed backends
> **Time**: ~20-30 minutes
> **Difficulty**: 🟡 Medium

| # | Task | What You'll Learn | Status |
|---|------|-------------------|--------|
| 5.5.1 | Test passive failure detection | Kill Go app, observe nginx behavior | ⬜ |
| 5.5.2 | Understand upstream states | `upstream` block, server states | ⬜ |
| 5.5.3 | Configure `proxy_next_upstream` | Retry on different backend | ⬜ |
| 5.5.4 | Test failover and recovery | Restart app, observe recovery | ⬜ |

### 🎯 Milestone Check

- [ ] Killing Go app causes nginx to mark it as failed
- [ ] Subsequent requests go to the healthy backend
- [ ] `proxy_next_upstream` retries on different backend
- [ ] Restarting app causes nginx to recover it

### Key Concept — `proxy_next_upstream`

```nginx
# If request fails, try next backend
proxy_next_upstream error timeout http_502 http_503;

# Don't retry if client already sent data (POST requests)
proxy_next_upstream_error off;
```

### Key Concept — How Nginx Detects Failures

```
1. Client request arrives
2. Nginx picks a backend (e.g., Server 1)
3. Request fails (timeout, connection refused, 502/503)
4. Nginx increments fail_count for that backend
5. If fail_count >= max_fails:
   → Mark backend as DOWN
   → Retry on next backend (if proxy_next_upstream configured)
6. After fail_timeout expires:
   → Mark backend as UP again (try one request)
   → If successful, backend stays UP
   → If fails again, mark as DOWN again
```

---

## Phase 6 — Active / Passive High Availability

> **Goal**: Install keepalived to provide automatic failover with a floating VIP
> **Time**: ~45-60 minutes
> **Difficulty**: 🟠 Hard

| # | Task | What You'll Learn | Status |
|---|------|-------------------|--------|
| 6.1 | Install keepalived | Package installation, VRRP protocol | ⬜ |
| 6.2 | Configure MASTER node | `state MASTER`, `priority 101` | ⬜ |
| 6.3 | Configure BACKUP node | `state BACKUP`, `priority 100` | ⬜ |
| 6.4 | Configure virtual IP | `virtual_ipaddress`, `192.168.1.100` | ⬜ |
| 6.5 | Configure health checks | `track_script`, nginx check | ⬜ |
| 6.6 | Test VIP failover | Kill MASTER, observe VIP migration | ⬜ |
| 6.7 | Test automatic recovery | Restart MASTER, observe VIP return | ⬜ |

### 🎯 Milestone Check

- [ ] Keepalived installed on both servers
- [ ] VIP (192.168.1.100) assigned to MASTER server
- [ ] Killing MASTER causes VIP to move to BACKUP
- [ ] Restarting MASTER causes VIP to return (if priority higher)
- [ ] Both servers have identical nginx config
- [ ] Clients always reach the same VIP

### Key Concept — Keepalived Configuration

```conf
# /etc/keepalived/keepalived.conf (MASTER)

vrrp_script check_nginx {
    script "/usr/bin/curl -s -o /dev/null http://localhost/health"
    interval 2
    weight 5
}

vrrp_instance VI_1 {
    state MASTER
    interface eth0
    virtual_router_id 51
    priority 101
    advert_int 1

    authentication {
        auth_type PASS
        auth_pass mypassword
    }

    virtual_ipaddress {
        192.168.1.100/24
    }

    track_script {
        check_nginx
    }
}
```

```conf
# /etc/keepalived/keepalived.conf (BACKUP)

vrrp_script check_nginx {
    script "/usr/bin/curl -s -o /dev/null http://localhost/health"
    interval 2
    weight 5
}

vrrp_instance VI_1 {
    state BACKUP
    interface eth0
    virtual_router_id 51
    priority 100
    advert_int 1

    authentication {
        auth_type PASS
        auth_pass mypassword
    }

    virtual_ipaddress {
        192.168.1.100/24
    }

    track_script {
        check_nginx
    }
}
```

### Key Concept — How VRRP Failover Works

```
Normal operation:
  VIP (192.168.1.100) → Server 1 (MASTER)
  Server 2 (BACKUP) listens for VRRP advertisements

When Server 1 dies:
  Server 2 stops receiving VRRP advertisements
  After timeout (3 x advert_int), Server 2 declares MASTER dead
  Server 2 takes over VIP
  Clients continue connecting to same IP

When Server 1 recovers:
  Server 1 sends VRRP advertisements with higher priority
  Server 2 sees higher priority, steps down to BACKUP
  VIP moves back to Server 1
```

---

## Phase 7 — Failure Testing

> **Goal**: Break things on purpose to understand how the system recovers
> **Time**: ~30-45 minutes
> **Difficulty**: 🟡 Medium

| # | Task | What You'll Learn | Status |
|---|------|-------------------|--------|
| 7.1 | Kill nginx process | `killall nginx`, observe failover | ⬜ |
| 7.2 | Kill Go app process | `killall server`, observe health check | ⬜ |
| 7.3 | Hang Go app (freeze) | `kill -STOP server`, observe timeout behavior | ⬜ |
| 7.4 | Kill entire container | `docker stop`, observe VIP migration | ⬜ |
| 7.5 | Simulate network failure | `iptables`, observe timeout behavior | ⬜ |
| 7.6 | Simulate disk full | `dd if=/dev/zero`, observe system behavior | ⬜ |
| 7.7 | Recovery testing | Restart services, verify recovery | ⬜ |

### 🎯 Milestone Check

- [ ] Killing nginx on MASTER causes VIP to move to BACKUP
- [ ] Killing Go app causes nginx health check to fail
- [ ] `kill -STOP` (freeze) causes timeout, then failover
- [ ] Stopping container causes immediate VIP migration
- [ ] System recovers gracefully after each failure
- [ ] Logs show clear failure and recovery events

> **Why `kill -STOP`?**
> Production outages often look like hangs, not crashes.
> `kill -STOP` freezes a process without killing it — the app appears alive
> but doesn't respond to requests. This tests nginx's timeout handling.

---

## Phase 8 — TLS / HTTPS

> **Goal**: Add TLS encryption with self-signed certificates and understand TLS internals
> **Time**: ~60-90 minutes
> **Difficulty**: 🟠 Hard

| # | Task | What You'll Learn | Status |
|---|------|-------------------|--------|
| 8.1 | Generate self-signed certificates | `openssl`, certificate chain, keys | ⬜ |
| 8.2 | Understand TLS handshake | Client hello, server hello, certificate verify | ⬜ |
| 8.3 | Configure nginx TLS | `ssl_certificate`, `ssl_certificate_key` | ⬜ |
| 8.4 | HTTP to HTTPS redirect | `return 301 https://$host$request_uri` | ⬜ |
| 8.5 | TLS hardening | Cipher suites, protocols, HSTS | ⬜ |
| 8.6 | HTTP/2 enablement | `listen 443 ssl http2` | ⬜ |
| 8.7 | OCSP stapling | `ssl_stapling`, `ssl_stapling_verify` | ⬜ |
| 8.8 | Let's Encrypt (optional) | `certbot`, auto-renewal (deployment automation) | ⬜ |

### 🎯 Milestone Check

- [ ] HTTPS works on port 443
- [ ] HTTP redirects to HTTPS
- [ ] Can explain the TLS handshake process
- [ ] HTTP/2 is enabled
- [ ] Certificate auto-renews (if using Let's Encrypt)

> **Why self-signed first?**
> Self-signed certificates let you understand TLS internals without external dependencies.
> Let's Encrypt is deployment automation — understanding the basics first makes it easier.

---

## Phase 9 — Security Hardening

> **Goal**: Add security features to protect the application
> **Time**: ~45-60 minutes
> **Difficulty**: 🟡 Medium

| # | Task | What You'll Learn | Status |
|---|------|-------------------|--------|
| 9.1 | Rate limiting | `limit_req_zone`, `limit_req` | ⬜ |
| 9.2 | Connection limiting | `limit_conn_zone`, `limit_conn` | ⬜ |
| 9.3 | Security headers | `X-Frame-Options`, `X-Content-Type-Options` | ⬜ |
| 9.4 | Request body size limit | `client_max_body_size` | ⬜ |
| 9.5 | Slowloris protection | `client_header_timeout`, `client_body_timeout` | ⬜ |
| 9.6 | Geo blocking (optional) | `geo` module, country blocking | ⬜ |

### 🎯 Milestone Check

- [ ] Rate limiting prevents abuse
- [ ] Security headers present in responses
- [ ] Large file uploads rejected appropriately
- [ ] Slow connections are terminated

---

## Phase 10 — Monitoring & Observability

> **Goal**: Add Prometheus, Grafana, and logging to observe system behavior
> **Time**: ~60-90 minutes
> **Difficulty**: 🟠 Hard

| # | Task | What You'll Learn | Status |
|---|------|-------------------|--------|
| 10.1 | Add `/metrics` endpoint to Go app | Application metrics, Prometheus format | ⬜ |
| 10.2 | Install nginx exporter | `nginx-prometheus-exporter`, metrics | ⬜ |
| 10.3 | Install node exporter | System metrics (CPU, memory, disk) | ⬜ |
| 10.4 | Configure Prometheus | Scrape configs, targets | ⬜ |
| 10.5 | Create Grafana dashboards | Visualize app + nginx + system metrics | ⬜ |
| 10.6 | Configure Loki for logs | Centralized log aggregation | ⬜ |
| 10.7 | Set up alerts | Alertmanager, notification channels | ⬜ |

### 🎯 Milestone Check

- [ ] Go app exposes `/metrics` endpoint
- [ ] Prometheus scrapes app, nginx, and node metrics
- [ ] Grafana dashboard shows request rate, latency, errors
- [ ] Logs are centralized and searchable
- [ ] Alerts fire when server goes down

### Key Concept — Three Types of Metrics

```
Application Metrics (Go app /metrics)
  → Request count, latency, errors, goroutines
  → Tells you HOW your app is performing

Infrastructure Metrics (node_exporter)
  → CPU, memory, disk, network
  → Tells you HOW your server is performing

Nginx Metrics (nginx-exporter)
  → Active connections, request rate, response codes
  → Tells you HOW your load balancer is performing
```

> **Why all three?**
> Application metrics show slow code.
> Infrastructure metrics show resource exhaustion.
> Nginx metrics show traffic distribution.
> You need all three to diagnose production issues.

---

## Phase 11 — Production Deployment

> **Goal**: Learn production deployment strategies
> **Time**: ~45-60 minutes
> **Difficulty**: 🟡 Medium

| # | Task | What You'll Learn | Status |
|---|------|-------------------|--------|
| 11.1 | Rolling restart | Update one server at a time | ⬜ |
| 11.2 | Blue-green deployment | Switch traffic between versions | ⬜ |
| 11.3 | Canary deployment | Route percentage of traffic to new version | ⬜ |
| 11.4 | Graceful shutdown | `SIGTERM`, drain connections | ⬜ |
| 11.5 | Rollback strategy | Quick revert to previous version | ⬜ |

### 🎯 Milestone Check

- [ ] Rolling restart completes without downtime
- [ ] Blue-green switches traffic instantly
- [ ] Canary routes 10% traffic to new version
- [ ] Graceful shutdown drains active connections

---

## Phase 12 — Benchmarking

> **Goal**: Measure performance and understand how each layer affects latency
> **Time**: ~30-45 minutes
> **Difficulty**: 🟡 Medium

| # | Task | What You'll Learn | Status |
|---|------|-------------------|--------|
| 12.1 | Install benchmark tools | `wrk`, `hey`, `ab` | ⬜ |
| 12.2 | Baseline: Direct Go app | Measure Go app performance without nginx | ⬜ |
| 12.3 | With nginx reverse proxy | Compare performance with nginx in front | ⬜ |
| 12.4 | With load balancing | Both servers, compare with single server | ⬜ |
| 12.5 | TLS overhead | Compare HTTP vs HTTPS performance | ⬜ |
| 12.6 | Keepalive testing | Connection reuse impact | ⬜ |
| 12.7 | Latency analysis | P50, P95, P99 percentiles | ⬜ |

### 🎯 Milestone Check

- [ ] Baseline throughput measured
- [ ] Nginx overhead quantified (usually < 1ms)
- [ ] Load balancing improves throughput
- [ ] TLS overhead quantified
- [ ] Keepalive reduces latency

### Key Concept — Performance Progression

```
Test 1: Direct Go app
  → Best possible performance (no proxy overhead)
  → Shows what your app can do

Test 2: Go app behind nginx
  → Adds ~0.1-1ms latency (proxy overhead)
  → Shows nginx is very efficient

Test 3: Go app behind nginx load balancer
  → Same latency, but throughput scales across servers
  → Shows load balancing improves capacity, not latency

Test 4: Go app behind nginx with TLS
  → Adds ~1-5ms for TLS handshake (first request)
  → Subsequent requests use session resumption
```

> **Why compare each layer?**
> Understanding where latency comes from helps you optimize.
> If your app is slow, the problem is usually the app, not nginx.

---

## 🏆 Final Architecture

```
                      Clients
                          │
                          │
                  Floating Virtual IP
                (Keepalived / VRRP)
                          │
        ┌─────────────────┴─────────────────┐
        │                                   │
        ▼                                   ▼
   Ubuntu Server 1                     Ubuntu Server 2
────────────────────────          ────────────────────────
Keepalived (MASTER)               Keepalived (BACKUP)

Nginx (Load Balancer)             Nginx (Load Balancer)
  │                                │
  │  upstream backend {            │  upstream backend {
  │    server server1:8080;        │    server server1:8080;
  │    server server2:8080;        │    server server2:8080;
  │  }                             │  }
  │                                │
  ├──────────────┐                 ├──────────────┐
  │              │                 │              │
  ▼              ▼                 ▼              ▼
App1:8080    App2:8080          App1:8080    App2:8080
(Go App)     (Go App)           (Go App)     (Go App)

startup.sh                     startup.sh

Logs                           Logs
```

**Key point:** Nginx proxies **directly** to Go apps (port 8080), not to other nginx (port 80).
This eliminates unnecessary hops and keeps the architecture simple.

---

## 📚 Concepts Learned

By completing this lab, you will understand:

1. **Load Balancing** — How nginx distributes traffic across servers
2. **Reverse Proxy** — How nginx forwards requests to backend apps
3. **Passive Failure Detection** — How nginx detects failed backends
4. **High Availability** — How keepalived eliminates single points of failure
5. **VRRP Protocol** — How servers elect a master and failover automatically
6. **TLS/HTTPS** — How to encrypt traffic and understand TLS handshakes
7. **Security Hardening** — Rate limiting, headers, DDoS protection
8. **Monitoring** — Three types of metrics: app, nginx, and infrastructure
9. **Deployment** — Docker-based rolling restarts
10. **Benchmarking** — Measuring latency at each layer

---

## 🚀 What's Next?

After completing this lab, you can:

- Deploy this architecture on real servers (bare metal or VMs)
- Extend to cloud providers (AWS ALB/NLB, Azure Load Balancer, GCP Load Balancer)
- Add more application servers to the upstream pool
- Implement active-active load balancing
- Containerize with Kubernetes and use Ingress controllers
