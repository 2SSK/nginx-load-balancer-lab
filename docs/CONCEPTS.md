# nginx Load Balancing, keepalived, VIPs, and the Go App — From First Principles

This document explains *why* this lab is built the way it is, not just what the config
files say. Read it alongside the actual files. Every section names the file and the
directive or function it describes, so you can cross-check. Line numbers are left out
on purpose because they go stale with every edit.

> **Source of truth:** if this document and a config file disagree, the config file
> wins and this document has a bug. The values quoted here were reconciled against the
> committed config on 2026-10-10.

---

## 1. The problem, stated precisely

One server serving one app has two failure modes:

1. **Capacity**: one machine can only handle so many requests. You want to spread load
   across several.
2. **Availability**: if that one machine dies, everything depending on it dies too. You
   want a second machine ready to take over.

Neither problem is solved by "just adding a second server," because clients still need
**one address** to talk to. If clients need to know about two servers and manually pick
one, you've pushed the problem onto every client instead of solving it. So you need
something in front of the two servers that:

- gives clients a single, stable address to call
- decides, per request, which real server actually handles it
- notices when a server stops working and stops sending it traffic
- (bonus) doesn't itself become a new single point of failure

That's the whole story. nginx solves the first three. keepalived solves the fourth.
Everything else in this repo is instrumentation to make that story *visible*.

---

## 2. Load balancing with nginx

### 2.1 Reverse proxy, in one sentence

nginx sits between the client and your app, accepts the connection itself (and
terminates TLS), and opens a **separate** connection to whichever backend it picks. The
client never talks to the backend directly, which is what makes swapping backends
invisible to the client.

### 2.2 The upstream pool

`server/configs/nginx.conf`, `upstream backend`:

```nginx
upstream backend {
    least_conn;

    server ubuntu-server-01:8080 max_fails=3 fail_timeout=10s;
    server ubuntu-server-02:8080 max_fails=3 fail_timeout=10s;

    keepalive 32;
}
```

`upstream backend { ... }` names a pool of candidate servers. Anywhere else in the
config, `proxy_pass http://backend;` means "send this to a server in the pool that nginx
currently considers healthy."

Note that nginx proxies **directly to the Go apps on :8080**, not to the other node's
nginx on :443. Going through the other nginx would add a hop, a second TLS session and a
second set of logs, and would buy nothing.

**Algorithm: `least_conn`.** Each request goes to the backend with the fewest active
connections. When both backends are idle (the normal case for this lab), connection
counts tie and nginx falls back to weighted round robin, so plain `curl` loops still
alternate roughly 50/50. The difference shows up under slow requests (`/delay/N`, a
hung backend): `least_conn` stops piling new work onto the backend that's still holding
connections open. Round robin would keep handing it every other request regardless.

| Algorithm | Directive | Picks | Use when |
|---|---|---|---|
| Round robin | *(default)* | next server in turn | requests are uniform and cheap |
| Least connections | `least_conn;` | fewest active connections | request durations vary (**this lab**) |
| IP hash | `ip_hash;` | hash of client IP | you need session stickiness |
| Weighted | `server ... weight=3;` | proportional to weight | backends have unequal capacity |

**Passive failure detection: `max_fails=3 fail_timeout=10s`.** If 3 attempts to a
server fail within a 10s window, nginx marks it unavailable for the next 10s and then
tries it again. It's *passive* because nginx learns only from real client requests
failing. nginx OSS has no active health probes; those are an nginx Plus feature. This
is what makes nginx self-healing without anything external telling it a server is back.

**`keepalive 32`** keeps up to 32 idle connections per worker open to the backends,
which saves a TCP handshake on every proxied request. It only works together with
`proxy_http_version 1.1` and `proxy_set_header Connection ""` (§2.3). HTTP/1.0 or a
forwarded `Connection: close` would tear each connection down after one request.

### 2.3 What actually gets forwarded

The proxy headers are set once at the **server** level of the `listen 443` block, so
every proxying `location` inherits them:

```nginx
proxy_http_version 1.1;
proxy_set_header Connection "";
proxy_set_header Host $host;
proxy_set_header X-Real-IP $remote_addr;
proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
proxy_set_header X-Forwarded-Proto $scheme;

add_header X-Upstream-Server $upstream_addr always;
```

nginx opens its *own* connection to the backend, so without these headers the backend
would see nginx's IP as the client and nginx's internal `Host`. The `proxy_set_header`
lines re-attach the real client's identity so the app can still log and reason about
who made the request.

`add_header X-Upstream-Server $upstream_addr always;` is the one line this whole demo
hinges on. `$upstream_addr` is nginx's variable for "which backend IP:port actually
handled this," and exposing it as a response header lets the dashboard (and you, with
`curl -I`) watch load balancing happen. Otherwise it's invisible by design.

**Important asymmetry: not every path is load-balanced.** `/health`, `/ready` and
`/metrics` each have their own `location` that does `proxy_pass http://localhost:8080/...`
straight to **this container's** Go app, bypassing the `backend` pool. `/nginx_status`
serves nginx's own `stub_status`. These responses still carry `X-Upstream-Server`, since
it's inherited from the server block, but the value is a loopback address and never the
other node. This is intentional. keepalived's health check (§3.4) and the self-healing
watchdog (§5.7) need to ask "is *this* node okay?", not "is some node in the pool okay?"
A load-balanced health check would answer the wrong question.

**Access control, per location:**

| Location | Routed to | Restriction |
|---|---|---|
| `/` | `backend` pool | global rate limit (30 r/s, burst 50; 20 conns per IP) |
| `/cpu`, `/memory`, `/crash` | `backend` pool | stricter `stress` zone (2 r/s, burst 1) |
| `/delay/` | `backend` pool | `proxy_read_timeout 35s` so `/delay/30` isn't clipped |
| `/env` | `backend` pool | `allow` app-net + mgmt-net only |
| `/health`, `/ready` | local Go app | none (`access_log off`) |
| `/metrics` | local Go app | `allow` mgmt-net (172.29.0.0/24) only, for Prometheus |
| `/nginx_status` | `stub_status` | app-net + mgmt-net, `GET` only. Also on the `:80` server |

**TLS.** The `listen 443 ssl http2` server terminates TLS (TLS 1.2/1.3, Mozilla
intermediate ciphers, session cache, a self-signed cert from `server/certs/generate.sh`).
The `listen 80` server redirects everything to HTTPS with `return 301`, except
`/nginx_status`. The nginx exporters scrape `http://<node>:80/nginx_status`, and a
redirect there would mean they never get metrics. HSTS is present but commented out,
because pinning browsers to HTTPS for a year with a self-signed cert is a footgun.

### 2.4 Timeouts: the difference between a crash and a hang

`server/configs/nginx.conf`, http level:

```nginx
proxy_connect_timeout 2s;
proxy_send_timeout 3s;
proxy_read_timeout 3s;
```

A **crashed** backend (process exits, port closed) fails fast. The OS refuses the TCP
connection immediately, nginx sees the error, and `max_fails` starts counting. A
**hung** backend (process alive, TCP accepted, never responds) is worse. With nginx's
defaults of 60s each, a client's request would wait up to a minute before nginx even
counted it as a failure. Real outages are more often "hung" than "cleanly crashed"
(deadlocks, exhausted pools, a downstream dependency timing out). So this lab simulates
a hang explicitly (`/hang/on`, §5.5), and these short timeouts make nginx react in
about 3 seconds instead of a minute.

The one exception is `location /delay/`, which overrides `proxy_read_timeout` to 35s so
a deliberate `/delay/30` demo isn't mistaken for a hang. The Go server's own
`WriteTimeout` (35s, `app/main.go`) is sized above that for the same reason.

### 2.5 Retrying a failed request against another backend

```nginx
proxy_next_upstream error timeout http_500 http_502 http_503 http_504;
proxy_next_upstream_tries 2;
```

If the backend nginx picked errors, times out or returns one of those status codes,
nginx retries the *same client request* against the *next* backend automatically. The
client only sees a failure if every backend fails. The cap is 2 tries because the pool
only has 2 servers, so there's no point retrying more times than there are servers.

`http_500` is included because this Go app is stateless and a 500 from it means "this
process is unhealthy," which is a reason to try the other one. One subtlety: nginx
**never** retries non-idempotent methods (POST, PATCH, LOCK) unless `non_idempotent` is
added to that list, and it isn't here. A `POST /crash` is delivered at most once.

**Net effect of §2.4 + §2.5:** when a backend hangs, the first request that lands on it
waits about 3s (`proxy_read_timeout`). nginx then transparently retries it on the
healthy backend and the client gets a normal, slightly slow response. Once `max_fails`
is reached, every later request goes straight to the healthy backend with no delay.
This was verified live when the timeouts were tuned (commit `b31496f`).

---

## 3. High availability with keepalived (VRRP)

### 3.1 The problem load balancing alone doesn't solve

nginx now decides which *backend* to use, but nginx itself is a single process on a
single machine. If that machine's nginx dies, clients have nothing to talk to, no
matter how healthy the backends behind it are. Running nginx on *both* machines doesn't
fix this on its own, because clients still need one address, and that address has to
point at one nginx at a time.

**keepalived's job**: give both machines a shared identity, one **virtual IP** (VIP)
that only one machine holds at any moment, and move it to the other machine
automatically within a few seconds if the current holder becomes unhealthy.

This is **active-passive** HA. Both nodes run nginx, but only the VIP holder receives
client traffic. *Active-active* (both LBs taking traffic at once) needs something in
front of them, such as DNS round robin, an anycast IP or an edge load balancer, and is
out of scope here.

### 3.2 VRRP in plain terms

keepalived implements VRRP (Virtual Router Redundancy Protocol). The mental model:

- Every participating node is either **MASTER** or **BACKUP** at any given moment.
- The MASTER owns the VIP and sends "I'm still here" advertisements every `advert_int`.
- Every BACKUP listens for those advertisements. If they stop arriving (the MASTER died,
  hung, or its network dropped) for about 3× `advert_int`, a BACKUP promotes itself to
  MASTER and takes the VIP.
- **Priority** expresses preference: the higher-priority healthy node should be MASTER.
  When a higher-priority node comes back after being down, it **preempts**, taking the
  VIP back from the lower-priority node that was covering for it.

`server/configs/keepalived.conf`, `vrrp_instance VI_1` (a *template*, see §3.5):

```nginx
vrrp_instance VI_1 {
    state __KEEPALIVED_STATE__        # MASTER on server-01, BACKUP on server-02
    interface __KEEPALIVED_IFACE__    # app-net interface, detected at startup
    virtual_router_id 51
    priority __KEEPALIVED_PRIORITY__  # 101 on MASTER, 100 on BACKUP
    advert_int 1

    unicast_src_ip __KEEPALIVED_SRC_IP__
    unicast_peer {
        __KEEPALIVED_PEER_IP__
    }

    virtual_ipaddress {
        172.28.0.200/24 dev __KEEPALIVED_IFACE__
    }

    track_script {
        chk_nginx
    }
}
```

`virtual_router_id` is a namespace: every node with the same ID belongs to the same
VRRP group. It's mandatory even though this lab only has one group. `advert_int 1`
means one advertisement per second, so a dead MASTER is noticed in about 3 seconds.

### 3.3 What a "virtual IP" actually is

This part feels like magic until you see the mechanism. A VIP is not a special kind of
IP address. It's an ordinary IP address that keepalived adds to (and removes from) a
network interface at runtime, on whichever machine is currently MASTER.

On the MASTER, `ip -4 addr show` lists **two** addresses on the app-net interface: the
container's own address and `172.28.0.200`. On the BACKUP, only its own address
appears. When failover happens, keepalived:

1. Removes `172.28.0.200` from the old MASTER's interface. If the old MASTER is dead or
   hung, it just stops advertising, with the same effect.
2. Adds `172.28.0.200` to the new MASTER's interface.
3. Sends a **gratuitous ARP**, an unsolicited "this MAC address now owns this IP"
   broadcast. Every other device on the segment updates its ARP cache immediately
   instead of waiting for stale entries to time out.

That's the entire mechanism. There's no DNS change, no client-side reconfiguration and
no proxy re-pointing. The IP itself relocates at the network layer.

The Go app observes this directly. `holdsVIP()` (`app/internal/handlers/cluster.go`)
walks `net.InterfaceAddrs()` and checks whether `VIP_ADDRESS` is bound locally, which is
the same question `ip addr show` answers, asked from inside the process. That result
feeds three things:

- the dashboard's MASTER/BACKUP badge (`/cluster/node`, `/cluster/status`)
- `/cluster/vrrp`, a minimal `{hostname, state, vip}` JSON view
- the Prometheus gauge **`keepalived_vrrp_state`** (1 = holds the VIP). The
  `VIPSplitBrain` alert fires when `sum(keepalived_vrrp_state) > 1`, meaning both nodes
  claim the VIP. node-exporter can't detect this because it runs in its own container
  and never sees the app servers' interfaces.

### 3.4 Failing over on more than "is the process running"

`server/configs/keepalived.conf`:

```nginx
global_defs {
    enable_script_security
}

vrrp_script chk_nginx {
    script "/usr/bin/curl -sfk --max-time 2 https://localhost/health"
    interval 2
    fall 2
    rise 2
    user root
}
```

By itself, VRRP only detects "did advertisements stop arriving," which really means
"did the whole keepalived process or machine die." That misses the much more common
case where keepalived is fine but **nginx** (or the app behind it) is unhealthy.
`vrrp_script` + `track_script` close that gap. Every 2 seconds the script runs
`curl https://localhost/health`, which goes through this node's own nginx (and
validates TLS termination) to this node's own Go app (§2.3).

- `fall 2`: the check must fail twice in a row (about 4s) before the node is considered
  down. This avoids flapping on a single blip.
- `rise 2`: it must succeed twice in a row before the node is considered healthy again.
- `--max-time 2`: without it, a *hung* nginx or app would make curl hang too, and the
  check meant to detect hangs would itself stall.
- No `weight` is set, so a failing script doesn't just lower priority. It puts the
  instance into the **FAULT** state, where the node releases the VIP and stops competing
  for MASTER until the script passes again.

`user root` is needed because `enable_script_security` defaults scripts to an
unprivileged `keepalived_script` user, which doesn't exist in this image. keepalived
itself already runs as root, since VRRP requires it.

The syntax trap: `enable_script_security` is *only* valid inside `global_defs { }`. As
a bare top-level directive it's treated as an unknown keyword. keepalived starts, logs a
"SECURITY VIOLATION" warning, and the script still runs, so the failure is subtle and
*looks* like it's working.

### 3.5 Unicast, and why the config is a template

- **Unicast, not multicast** (`unicast_src_ip` / `unicast_peer`). VRRP's default
  transport is multicast, which doesn't reliably cross Docker bridge networks. Unicast
  sends advertisements as plain point-to-point packets to the peer's IP.
- **Why a template, not a static file**: both containers are built from the *same*
  image (`server/Dockerfile`). There is no separate MASTER image and BACKUP image.
  At container **startup**, `server/start.sh`:
  1. **Detects the app-net interface** by finding the local address that shares
     `VIP_ADDRESS`'s first two octets (`172.28.`). It can't just assume `eth0`, because
     Docker doesn't guarantee interface order for multi-network containers. Guessing
     wrong would bind VRRP to mgmt-net and silently break failover (fixed in `bb0e23d`).
  2. **Resolves the peer** with `getent hosts $PEER_HOST`, retrying up to 10×2s because
     the peer's DNS record may not exist yet at startup.
  3. **Validates** `KEEPALIVED_STATE` (MASTER|BACKUP) and `KEEPALIVED_PRIORITY`
     (integer). Then it fills `__KEEPALIVED_STATE__`, `__KEEPALIVED_PRIORITY__`,
     `__KEEPALIVED_IFACE__`, `__KEEPALIVED_SRC_IP__` and `__KEEPALIVED_PEER_IP__` using
     `awk` rather than `sed`, so special characters in values can't inject config.
  4. Runs `keepalived -t` to validate the result before launching.

  The per-service env vars in `docker-compose.yml` are `KEEPALIVED_STATE=MASTER` /
  `KEEPALIVED_PRIORITY=101` for server-01 and `BACKUP` / `100` for server-02. The result
  is one image with two roles, decided at runtime.

---

## 4. Getting the VIP onto a network you can actually reach

`docker-compose.yml` defines two networks:

```yaml
networks:
  app-net:                      # client-facing: VIP, nginx, Go apps, VRRP
    driver: bridge
    ipam:
      config:
        - subnet: 172.28.0.0/16
          ip_range: 172.28.0.0/25   # containers get .1–.127 only
  mgmt-net:                     # monitoring: Prometheus, exporters, Grafana, Loki…
    driver: bridge
    ipam:
      config:
        - subnet: 172.29.0.0/24
```

**app-net.** `subnet` is the full range Docker considers part of this network.
`ip_range` narrows *where Docker's IPAM auto-assigns container addresses from* to
`172.28.0.0/25`. Containers always land in `.1`–`.127`, so the VIP `172.28.0.200` is
inside the subnet but can never collide with an auto-assigned address. Docker already
routes the whole `/16` to the host, so on a Linux host the VIP is reachable with **zero
custom routes**. A name is optional: add `172.28.0.200 lab.local` to `/etc/hosts` if you
want one. The TLS cert's SAN covers `lab.local`, `localhost` and `172.28.0.200`.

> On macOS/Windows (Docker Desktop) containers run inside a VM, so the bridge network,
> and with it the VIP, is **not** reachable from the host. Use the published ports
> below instead.

**mgmt-net.** Everything observability-related lives here. The two app servers are
attached to both networks, so Prometheus can scrape them over mgmt-net. The monitoring
containers never join app-net. nginx's `allow 172.29.0.0/24` rules lean on this split:
`/metrics` answers only to mgmt-net.

**Published ports are per-node, not the VIP.** `8443`/`8081` publish *server-01's*
nginx and `8444`/`8083` publish *server-02's*. Docker port publishing targets a specific
container, so `https://localhost:8443` always reaches server-01 no matter who holds the
VIP, and stops answering when server-01's nginx is down. To observe failover, address
the VIP itself (`https://172.28.0.200`), which is what `scripts/test-ha.sh` does.

---

## 5. The Go app

### 5.1 Why a custom app instead of, say, static nginx pages

Demonstrating load balancing only needs *something* to answer requests. Demonstrating
**failover** needs something that can be told to misbehave on command (go unhealthy,
hang, or crash) and that can report its own identity and state. Then you can watch the
failover happen instead of inferring it afterwards. That's why this is a real app
instead of a static file.

### 5.2 Identity from environment, not code

`app/internal/config/config.go` reads every setting from the environment, with
defaults:

| Variable | Default | Set in compose to |
|---|---|---|
| `HOSTNAME` | OS hostname | `ubuntu-server-01` / `-02` |
| `SERVER_COLOR` | `default` | `blue` / `red` |
| `PORT` | `8080` | *(default)* |
| `VERSION` | `v1.0.0` | `v1.0.0` |
| `PEER_HOST` | *(empty, disables peer view)* | the other server |
| `VIP_ADDRESS` | `172.28.0.200` | `${VIP_ADDRESS:-172.28.0.200}` (shared anchor) |
| `DNS_NAME` | `lab.local` | `${DNS_NAME:-lab.local}` (shared anchor) |

Two more are read directly by handlers: `CRASH_TOKEN` (§5.4) and `HEALTH_TOKEN`. This is
the same binary and image with a different identity per container, the same pattern as
the keepalived template in §3.5 applied to the app layer.

### 5.3 The middleware chain, and why order is load-bearing

`app/main.go`:

```go
handler := middleware.RequestID(middleware.Logging(middleware.Metrics(middleware.Hang(h.Mux()))))
```

`RequestID` is the outermost wrapper, so it runs first on the way in:

1. **RequestID** generates or attaches a request ID and rebuilds the request with
   `r.WithContext`. Everything downstream must run *inside* this call to see that
   context, which is why it's outermost.
2. **Logging** writes a structured `slog` JSON line per request, including the ID.
3. **Metrics** records `http_requests_total` and `http_request_duration_seconds`.
   Paths like `/delay/N` and `/status/N` are normalized to bounded label values, so
   label cardinality can't explode.
4. **Hang** is innermost, right around the routes (`h.Mux()`), and simulates an
   unresponsive server when toggled on (§5.5). Because it's innermost, a hung request
   still gets an ID and is still logged and measured once it resolves, instead of
   disappearing from observability while hung.

### 5.4 Health vs. Ready, and the gated endpoints

`app/internal/handlers/health.go`:

- **`/health`** answers "should traffic keep routing here *right now*?" It's a flag
  that `POST /health/fail` and `POST /health/ok` toggle, for simulating "this app
  considers itself unhealthy" independent of other failure modes. keepalived's
  `chk_nginx` (§3.4) and the start.sh watchdog (§5.7) both poll it through local nginx.
  Docker's container healthcheck polls it on `:8080` directly, bypassing nginx.
- **`/ready`** is the conventional "has this instance finished starting and can it
  accept traffic at all" signal. It's kept separate because in a real app the two
  diverge. Here it always returns 200, since there's no startup sequencing to gate on.

Two endpoints are gated, because they're footguns in any shared environment:

- `/health/fail` and `/health/ok` require `POST`. If `HEALTH_TOKEN` is set they also
  require a matching `X-Health-Token` header (constant-time compare). It's unset by
  default, and `docker-compose.yml` doesn't currently pass it to the containers.
- `/crash` requires `POST` **and** `CRASH_TOKEN`. With no token configured it returns
  403, so crashing is opt-in via `.env`.

`/cpu` and `/memory` are capped per request, limited to 4 concurrent runs (excess
requests get 429), and rate-limited separately by nginx (§2.3).

### 5.5 Simulating a hang, not just a crash

`app/internal/middleware/hang.go` is toggled by `/hang/on` and `/hang/off`. When it's
active, every request blocks for up to an hour, or until the client or proxy gives up.
It doesn't return an error. It simply never responds. `isHangExempt` always lets through
`/hang/on`, `/hang/off` and everything under `/cluster/`. Otherwise there would be no
way to turn the hang off, or to keep monitoring the node, while it's active.

`/health` and `/ready` are **not** exempt, on purpose. A hang therefore exercises
nginx's timeouts (§2.4), keepalived's `fall`/`rise` logic (§3.4), Docker's healthcheck
and the watchdog (§5.7), the same way a real hang would. That makes it the harder and
more realistic failure mode, not the trivial closed-port case.

### 5.6 Cluster status, and the trap of "self vs. peer" through a load balancer

`app/internal/handlers/cluster.go`:

- `/cluster/node`: this node's own status (hostname, color, healthy, hung, holds-VIP).
- `/cluster/status`: this node's status **plus** a live query to
  `http://$PEER_HOST:$PORT/cluster/node`, straight to the peer's Go app and not through
  nginx. It uses a 3s client timeout so a hung peer can't block this endpoint. This
  powers the dashboard's two-card cluster view.
- `/cluster/peer/hang/on|off`, `/cluster/peer/crash`: proxy the action to the peer.
- `/cluster/target/hang/on|off?host=X`: see below.
- `/cluster/vrrp`: §3.3.

There's a subtle bug this design has to route around, found by testing the dashboard
live. **The dashboard is usually loaded through nginx**, so *every* fetch it makes,
including its own monitoring and control calls, is load-balanced. "Self" in one poll can
be "peer" in the next, simply because a different backend answered. Two consequences
are handled explicitly:

1. The dashboard's cards are keyed by **hostname**, not by "whichever one called itself
   self this time." Otherwise the two cards would swap identities on every poll.
2. Toggle actions use `/cluster/target/hang/on?host=X` instead of a plain `/hang/on` or
   a "peer" call. Whichever backend receives the click compares `host` against its own
   hostname and its peer's, then acts locally or proxies to the peer. The action is
   deterministic regardless of routing. The naive version did misfire against the wrong
   server during testing. `allowedTarget()` rejects any `host` that isn't one of those
   two names, so the parameter can't be abused as an open proxy (SSRF).

### 5.7 One container, three processes

`server/start.sh` runs nginx, the Go app and keepalived in the **same** container,
deliberately mimicking a traditional VM. keepalived's job is to represent "is this node,
as a whole, fit to serve traffic," and nginx and the app are what the node serves
*with*. In Kubernetes these would be separate containers. The goal here is to learn the
infrastructure pattern, not container best practice.

Privileges: the container runs with `cap_drop: ALL` and adds back only `NET_ADMIN`,
`NET_RAW` (VRRP, VIP assignment), `NET_BIND_SERVICE`, `CHOWN`, `SETUID` and `SETGID`.
nginx workers and the Go app run as the unprivileged `nginx` user. keepalived stays
root.

The supervision logic is the subtle part:

```bash
wait -n $KEEPALIVED_PID $WATCHDOG_PID
```

The container exits only if **keepalived** or the **watchdog** dies. nginx and the Go
app are deliberately *not* in that set. If an nginx crash killed the container
instantly, keepalived would die with it before its own health check could demote the
node gracefully over VRRP, which defeats the reason for running keepalived. Instead:

1. **nginx or the app dies** → `chk_nginx` fails twice (about 4s) → this node enters
   FAULT and releases the VIP → the peer becomes MASTER. The container keeps running.
2. **The watchdog** (a loop inside start.sh) curls `https://localhost/health` every 10s.
   After **6 consecutive failures (about 60s)** it kills everything and exits, the
   container exits non-zero, and `restart: unless-stopped` brings up a fresh one. This
   is the slower self-healing layer.
3. **Docker's healthcheck** (`curl :8080/health` every 10s, 3 retries) only *marks* the
   container unhealthy. Docker never restarts a container just for being unhealthy,
   which is why the watchdog exists. It targets the Go app on `:8080` directly, so an
   nginx-only crash doesn't mark the container unhealthy.

`SIGTERM`/`SIGINT` are trapped. Shutdown runs `nginx -s quit` (graceful drain) and then
stops all processes. The Go app has its own 30s graceful `Shutdown`.

The history here: an earlier version (`a0f49a7`) used `wait -n` across all processes so
that a dead Go app would restart the container. Once keepalived arrived, that turned
into a bug, because it tore down keepalived before it could fail over. `bb0e23d` changed
it to the current design.

---

## 6. Walkthrough: a normal request

1. The client resolves `lab.local` → `172.28.0.200` (via `/etc/hosts`), or uses the IP
   directly, and opens a TCP connection to port 443.
2. Whichever container currently holds the VIP (§3.3) accepts the connection. Its nginx
   is listening on 443 and terminates TLS.
3. nginx matches `location /` and picks a backend from `upstream backend` by
   `least_conn` (§2.2), reusing a pooled keepalive connection where one is free. It
   proxies the request to `ubuntu-server-01:8080` or `ubuntu-server-02:8080`, **not
   necessarily the container that accepted the connection**.
4. That backend's Go app handles the request through the middleware chain (§5.3).
   Browsers (`Accept: text/html`) get the dashboard. Everything else gets JSON:
   `{hostname, request_id, time, server_color, message}`.
5. nginx relays the response, adding `X-Upstream-Server` and the security headers.

Note step 3: the container that holds the VIP and the container that serves the request
are **independent**. The VIP decides which nginx accepts the TCP connection, not which
backend nginx picks afterwards. That's why polling `/cluster/status` through the VIP can
be answered by either backend (§5.6).

## 7. Walkthrough: server-01 hangs while it's MASTER

1. `/hang/on` reaches server-01, either directly or via the dashboard's
   `/cluster/target/hang/on?host=ubuntu-server-01` (§5.6). Its Go app now blocks every
   request except the exempt hang/cluster routes.
2. **nginx's view** (on whichever node holds the VIP): the next request sent to
   server-01:8080 connects fine but gets no response. After `proxy_read_timeout` (3s,
   §2.4) nginx retries it on server-02 (`proxy_next_upstream`, §2.5). The client gets a
   normal response, just slower. After `max_fails=3`, nginx stops sending anything to
   server-01 for `fail_timeout=10s`.
3. **keepalived's view**, independently: on server-01, `chk_nginx` curls
   `https://localhost/health`. nginx is up, but it proxies `/health` to the hung local
   app, so curl hits `--max-time 2` and fails. After two failures in a row (`fall 2`,
   about 4s) server-01 enters FAULT and releases the VIP. server-02 (BACKUP, priority
   100) becomes MASTER, takes `172.28.0.200` and sends the gratuitous ARP (§3.3).
4. From the client's side: no failed requests, at most a few slow ones, and traffic
   converges onto server-02.
5. `/hang/off` on server-01 reverses it. `/health` passes again, `rise 2` (about 4s)
   clears FAULT, and server-01 **preempts** because it's the higher-priority node (101
   vs. 100), taking the VIP back. nginx separately notices server-01 answering again
   after `fail_timeout` and resumes sending it traffic.

> **Leave it hung for more than ~60s and the container restarts.** The start.sh watchdog
> (§5.7) counts 6 failed health checks, exits, and Docker brings up a fresh container,
> which clears the hang. That's the self-healing layer doing its job, not a bug.

nginx's failover (step 2) and keepalived's failover (step 3) are **independent
mechanisms**. They act on different signals (HTTP results vs. a health script), on
different timelines, and at different layers. nginx keeps *application traffic* flowing
to a healthy backend from whichever node holds the VIP. keepalived keeps *the VIP
itself* on a healthy node. Both have to work for the demo to show zero downtime.

---

## 8. Glossary

| Term | Meaning here |
|---|---|
| Reverse proxy | A server that accepts client connections on behalf of backends, forwarding requests and relaying responses. The client only ever talks to it. |
| TLS termination | Decrypting HTTPS at the proxy, so the proxy-to-backend hop is plain HTTP inside the private network. |
| Upstream (nginx) | A named pool of backend servers nginx load-balances across. |
| `least_conn` | nginx's least-connections algorithm. It picks the backend with the fewest active connections and falls back to round robin on ties. |
| `max_fails` / `fail_timeout` | nginx's passive backend health tracking: N failures within a window mark a backend down for that long. |
| VIP (Virtual IP) | An ordinary IP address, bound to one host's interface at a time, that keepalived moves between hosts on failover. |
| VRRP | Virtual Router Redundancy Protocol, the MASTER/BACKUP election and advertisement protocol keepalived implements. |
| FAULT (VRRP state) | The state a node enters when a tracked script fails. It releases the VIP and stops competing for MASTER. |
| Gratuitous ARP | An unsolicited broadcast announcing "this MAC now owns this IP," sent on failover so ARP caches update immediately. |
| Preemption | A higher-priority VRRP node taking the VIP back once it's healthy, instead of leaving it with the current holder. |
| `vrrp_script` / `track_script` | keepalived's way of tying VRRP state to an arbitrary health check, not just "is the keepalived process alive." |
| Split brain | Both nodes believing they're MASTER and holding the VIP at once, usually because advertisements are lost. Alerted on via `keepalived_vrrp_state`. |
| Hang (this app) | A deliberately unresponsive-but-not-crashed failure mode. It's realistic, and it exercises timeouts instead of being caught instantly by a closed TCP port. |
| Watchdog | The loop in `start.sh` that restarts the container after about 60s of failed health checks. Docker's healthcheck alone never restarts anything. |

---

## 9. Experiments worth running yourself

These are the fastest way to turn this document from "read" into "understood." They
assume a Linux host (see §4 for Docker Desktop) and use `-k` because the cert is
self-signed.

```bash
# Watch the VIP move in real time (run this in one terminal, trigger a hang in another)
watch -n1 'for c in ubuntu-server-01 ubuntu-server-02; do
  printf "%s: " $c; docker exec $c ip -4 -o addr show | grep -q 172.28.0.200 && echo MASTER || echo backup
done'

# See which backend answers, request by request, through the VIP
for i in $(seq 1 10); do curl -sk -o /dev/null -D - https://172.28.0.200/ | grep -i x-upstream; done

# Watch nginx's failure accounting kick in live (finish within ~60s, see §7)
curl -sk -X POST 'https://172.28.0.200/cluster/target/hang/on?host=ubuntu-server-01'
for i in $(seq 1 10); do curl -sk -o /dev/null -w "%{time_total}s %{http_code}\n" https://172.28.0.200/; done
curl -sk -X POST 'https://172.28.0.200/cluster/target/hang/off?host=ubuntu-server-01'

# Ask a node what it thinks its VRRP state is
curl -sk https://172.28.0.200/cluster/vrrp

# Read keepalived's MASTER/BACKUP/FAULT transitions (it logs to the container stream)
docker logs ubuntu-server-01 2>&1 | grep -iE 'vrrp|MASTER|BACKUP|FAULT'

# Run the full automated failover suite (4 scenarios)
./scripts/test-ha.sh --verbose
```
