# nginx Load Balancing, keepalived, VIPs, and the Go App — From First Principles

This document explains *why* this lab is built the way it is, not just what the config
files say. Read it alongside the actual files — every section points at the real
line(s) so you can cross-check.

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

nginx sits between the client and your app, accepts the connection itself, and opens a
**separate** connection to whichever backend it picks — the client never talks to the
backend directly. This is what makes swapping backends invisible to the client.

### 2.2 The upstream pool

`server/configs/nginx.conf:30-33`:

```nginx
upstream backend {
    server ubuntu-server-01:8080 max_fails=3 fail_timeout=10s;
    server ubuntu-server-02:8080 max_fails=3 fail_timeout=10s;
}
```

`upstream backend { ... }` names a pool of candidate servers. Anywhere else in the
config, `proxy_pass http://backend;` means "send this to whichever server in the pool
nginx currently thinks is healthy." With no `weight=` given, nginx defaults to
**round robin**: alternate requests between the two, roughly 50/50 (this is exactly
what the dashboard's Live Traffic panel visualizes).

`max_fails=3 fail_timeout=10s` is the failure-detection policy: if 3 requests to that
server fail within a 10s window, nginx marks it "down" and stops routing new requests
there for the next 10s, retrying it after that window elapses. This is what makes nginx
self-healing without anything external telling it a server is back.

### 2.3 What actually gets forwarded

`server/configs/nginx.conf:42-52`:

```nginx
location / {
    proxy_pass http://backend;
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
    add_header X-Upstream-Server $upstream_addr always;
}
```

Since nginx opens its *own* connection to the backend, the backend would otherwise see
nginx's IP as the client, and the original `Host` header would be whatever nginx used
internally. The `proxy_set_header` lines re-attach the real client's identity so the
backend app can still log/reason about who actually made the request.

`add_header X-Upstream-Server $upstream_addr always;` is the one line this whole demo
hinges on: `$upstream_addr` is nginx's own variable holding "which backend IP:port
actually handled this," and exposing it as a response header is how the dashboard (and
you, with `curl -I`) can see load balancing happening in real time — otherwise it's
invisible by design.

**Important asymmetry**: `/health`, `/ready`, and `/nginx_status` (lines 54-78) each
have their own `location` block that does **not** go through `location /` or the
`backend` upstream — they hit `localhost:8080` directly (this same container's Go app)
or serve nginx's own stub_status. That means these three endpoints are **not**
load-balanced and never carry `X-Upstream-Server`. This is intentional: keepalived's
health check (§3.4) and Docker's own healthcheck need to ask "is *this* node okay?", not
"is some random node in the pool okay?" — a load-balanced health check would be
answering the wrong question.

### 2.4 Timeouts: the difference between a crash and a hang

`server/configs/nginx.conf:13-21`:

```nginx
proxy_connect_timeout 2s;
proxy_send_timeout 3s;
proxy_read_timeout 3s;
```

A **crashed** backend (process exits, port closed) fails fast — the OS immediately
refuses the TCP connection, nginx sees the error instantly, and `max_fails` kicks in
quickly. A **hung** backend (process alive, TCP accepted, but never responds) is worse:
without these timeouts, nginx's defaults are 60 seconds each, so a client's request
would sit waiting up to a full minute before nginx even counts it as a failure. Real
outages are far more often "hung" than "cleanly crashed" (deadlocks, exhausted thread
pools, a downstream dependency timing out) — so this lab explicitly simulates a hang
(the `/hang/on` endpoint, see §5.5), and these short timeouts are what make nginx react
to it in ~2-3 seconds instead of a minute.

### 2.5 Retrying a failed request against another backend

`server/configs/nginx.conf:23-28`:

```nginx
proxy_next_upstream error timeout http_502 http_503 http_504;
proxy_next_upstream_tries 2;
```

If the backend nginx picked errors or times out, retry the *same client request*
against the *next* backend in the pool automatically — the client only sees a failure
if every backend in the pool fails. Capped at 2 tries because this lab's pool only has
2 servers (no point retrying more times than there are servers to try).

**Net effect of §2.4 + §2.5**: when a backend hangs, the very first request that
happens to land on it waits ~2-3s, then nginx transparently retries it on the healthy
backend and the client gets a normal response. Every request after that goes straight
to the healthy backend with zero delay, because `max_fails` has already marked the hung
one down. This was verified live, not assumed — see the git history for the timeout
tuning commit.

---

## 3. High availability with keepalived (VRRP)

### 3.1 The problem load balancing alone doesn't solve

nginx now decides which *backend* to use — but nginx itself is a single process on a
single machine. If that machine's nginx dies, clients have nothing to talk to, no
matter how healthy the backends behind it are. Running nginx on *both* machines doesn't
automatically fix this either, because clients still need one address to call, and
that address has to point at one nginx at a time.

**keepalived's job**: give both machines a shared identity — one **virtual IP**
(VIP) — that only one machine holds at any moment, and move it to the other machine
automatically within about a second if the current holder stops being healthy.

### 3.2 VRRP in plain terms

keepalived implements VRRP (Virtual Router Redundancy Protocol). The mental model:

- Every participating node is either **MASTER** or **BACKUP** at any given moment.
- The MASTER owns the VIP and periodically broadcasts "I'm still here" advertisements.
- Every BACKUP listens for those advertisements. If they stop arriving (the MASTER died,
  hung, or its network dropped), a BACKUP promotes itself to MASTER and takes the VIP.
- **Priority** breaks ties and expresses preference: the higher-priority healthy node
  should be MASTER. When a higher-priority node comes back after being down, it
  "preempts" — takes the VIP back from whichever lower-priority node was covering for
  it.

`server/configs/keepalived.conf:31-56` (this is a *template* — see §3.5):

```nginx
vrrp_instance VI_1 {
    state __KEEPALIVED_STATE__       # MASTER on server-01, BACKUP on server-02
    interface eth0
    virtual_router_id 51
    priority __KEEPALIVED_PRIORITY__  # 101 on MASTER, 100 on BACKUP
    advert_int 1                      # advertise every 1 second
    ...
    virtual_ipaddress {
        172.28.1.100/24
    }
    track_script {
        chk_nginx
    }
}
```

`virtual_router_id` is just a namespace: every node with the same ID is considered part
of the same VRRP group (relevant if you ever ran more than one VIP group on the same
network — not the case here, but the field is mandatory). `advert_int 1` = one
advertisement per second, so a dead MASTER is noticed within a couple of seconds.

### 3.3 What a "virtual IP" actually is

This is the part that feels like magic until you see the mechanism. A VIP is not a
special kind of IP address — it's an ordinary IP address that keepalived adds to (and
removes from) a network interface at runtime, on whichever machine is currently MASTER.

Concretely, on the MASTER, `ip addr show eth0` would show **two** addresses: the
container's own DHCP/static address, *and* `172.28.1.100/24`. On the BACKUP, only its
own address — the VIP simply isn't bound there. When failover happens, keepalived:

1. Removes `172.28.1.100` from the old MASTER's interface (or the old MASTER just stops
   advertising because it's dead/hung — same effect).
2. Adds `172.28.1.100` to the new MASTER's interface.
3. Sends a **gratuitous ARP** — an unsolicited "this MAC address now owns this IP"
   broadcast — so every other device on the network (switches, routers, other hosts)
   immediately updates its ARP cache to route traffic for that IP to the new MASTER,
   instead of waiting for stale ARP entries to time out.

That's the entire mechanism. No DNS change, no client-side reconfiguration, no proxy
re-pointing — the IP itself physically relocates at the network layer. This project's
`holdsVIP()` (`app/internal/handlers/cluster.go:39-52`) checks for exactly this: it
reads the container's own interface addresses and reports MASTER/BACKUP by literally
asking "is 172.28.1.100 bound to me right now?" — the same question `ip addr show`
would answer, just from inside the Go process.

### 3.4 Failing over on more than "is the process running"

`server/configs/keepalived.conf:22-28`:

```nginx
vrrp_script chk_nginx {
    script "/usr/bin/curl -sf http://localhost:80/health"
    interval 2
    fall 2
    rise 2
    user root
}
```

By itself, VRRP only detects "did advertisements stop arriving" — which really means
"did the whole keepalived process/machine die." That misses the much more common case:
keepalived is fine, but **nginx** (or the app behind it) is unhealthy. `vrrp_script` +
`track_script` closes that gap: every 2 seconds, run `curl -sf .../health` against this
node's own nginx. `fall 2` = must fail twice in a row before considered down (avoids
flapping on one blip); `rise 2` = must succeed twice in a row before considered healthy
again. If the script starts failing, this node's priority is effectively reduced and it
relinquishes MASTER even though its own keepalived process never stopped advertising.

`user root` exists because `script_security` (enabled below) makes keepalived refuse to
run scripts as root by default — it wants a dedicated unprivileged user, which doesn't
exist in this image, so the script is explicitly told to run as root instead.

```nginx
global_defs {
    enable_script_security
}
```

This one's a syntax trap worth knowing: `enable_script_security` is *only* valid nested
inside `global_defs { }`. As a bare top-level directive it's silently accepted as an
unrecognized keyword — keepalived starts, logs a "SECURITY VIOLATION" warning, and the
health script still runs, so the failure mode is subtle (it *looks* like it's working)
rather than a hard crash.

### 3.5 Unicast, and why the config is a template

Two more practical realities baked into this file:

- **Unicast, not multicast** (`unicast_src_ip` / `unicast_peer` in the actual config).
  VRRP's default transport is multicast, which routinely doesn't traverse Docker's
  bridge networks reliably. Unicast makes keepalived send its advertisements as plain
  point-to-point UDP directly at the peer's IP instead of relying on multicast group
  delivery — much simpler to reason about in a containerized network.
- **Why a template, not a static file**: both containers are built from the *same*
  image (`server/Dockerfile`) — there's no separate "MASTER image" vs "BACKUP image."
  `server/start.sh:15-40` substitutes `__KEEPALIVED_STATE__`, `__KEEPALIVED_PRIORITY__`,
  `__KEEPALIVED_SRC_IP__`, and `__KEEPALIVED_PEER_IP__` into the template at container
  **startup**, using environment variables set per-service in `docker-compose.yml`
  (`KEEPALIVED_STATE=MASTER`/`101` for server-01, `BACKUP`/`100` for server-02) and IPs
  resolved live via Docker's internal DNS (`getent hosts ubuntu-server-02`). One image,
  two roles, decided at runtime — not baked in at build time.

---

## 4. Getting the VIP onto a network you can actually reach

A VIP is only useful if something can route to it. `docker-compose.yml:108-115`:

```yaml
networks:
  lab-net:
    driver: bridge
    ipam:
      config:
        - subnet: 172.28.0.0/16
          ip_range: 172.28.0.0/24   # containers get IPs from here
```

`subnet` is the full range Docker considers to belong to this network.
`ip_range` narrows *where Docker's own IPAM auto-assigns container addresses from* to
just the `/24` — so containers always land in `172.28.0.2`-`.254`, and `172.28.1.100`
(the VIP, a different `/24` inside the same `/16`) can never collide with an
auto-assigned container address. Docker already routes the whole `/16` to the host
automatically (confirmed via `ip route show` during this project's setup), so the VIP
becomes reachable from the host with **zero custom routes** — you just need a name for
it, which is what `/etc/hosts` (`172.28.1.100 lab.local`) provides. `lab.local` is
purely cosmetic; the VIP would work identically addressed by raw IP.

---

## 5. The Go app

### 5.1 Why a custom app instead of, say, static nginx pages

Demonstrating load balancing only needs *something* to answer requests. Demonstrating
**failover** needs something that can be told to misbehave on command — go unhealthy,
hang, or crash — and something that can report its own identity and state so you can
watch the failover happen instead of inferring it after the fact. That's the whole
reason this is a real app instead of a static file.

### 5.2 Identity from environment, not code

`app/internal/config/config.go`: `Hostname`, `ServerColor`, `Port`, `Version`,
`PeerHost` are all read from environment variables set in `docker-compose.yml`
(`HOSTNAME=ubuntu-server-01`, `SERVER_COLOR=blue`, `PEER_HOST=ubuntu-server-02`, and the
mirror image on server-02). Same binary, same image, different identity per container
— exactly the same pattern as the keepalived template in §3.5, applied to the app
layer instead of the HA layer.

### 5.3 The middleware chain, and why order is load-bearing

`app/main.go:34`:

```go
handler := middleware.RequestID(middleware.Logging(middleware.Metrics(middleware.Hang(h.Mux()))))
```

Go's `net/http` middleware composes like nested function calls, so this reads
inside-out for *execution* order but outside-in for *wrapping* order — `RequestID` is
the outermost wrapper, so it runs first on the way in:

1. **RequestID** generates/attaches a request ID to the context, and rebuilds the
   request via `r.WithContext` — everything downstream needs to run *inside* this call
   to see that context, which is exactly why it's the outermost wrapper, not innermost.
2. **Logging** records the request (using the ID from step 1).
3. **Metrics** records Prometheus counters/histograms.
4. **Hang** — innermost, right around the actual routes (`h.Mux()`) — simulates an
   unresponsive server when toggled on (see §5.5). Because it's innermost, a hung
   request still gets an ID and gets logged/measured once it eventually resolves
   (client gives up, or `/hang/off` is called), rather than disappearing from
   observability entirely while hung.

### 5.4 Health vs. Ready — two different questions

`app/internal/handlers/health.go`:

- **`/health`** answers "should traffic keep routing here *right now*" — it's a
  boolean flag (`failHealth`) that `/health/fail` and `/health/ok` toggle directly, for
  manually simulating "this app considers itself unhealthy" independent of any other
  failure mode. This is also exactly what keepalived's `chk_nginx` script polls
  (§3.4) and what nginx's dedicated `/health` location bypasses the LB pool for (§2.3)
  — both need to ask this node specifically, not the load-balanced pool.
- **`/ready`** is the conventional "has this instance finished starting up and can it
  accept traffic at all" signal — kept separate from `/health` because in a more
  complex app they diverge (e.g., ready but temporarily overloaded = healthy but not
  ready for *new* work); here it's simple because there's no real startup sequencing to
  gate on, but the distinction is preserved for correctness.

### 5.5 Simulating a hang, not just a crash

`app/internal/middleware/hang.go`: toggled by `/hang/on` / `/hang/off`
(`isHangExempt` always excludes those two paths and anything under `/cluster/`, or
there'd be no way to turn it back off, or to keep monitoring it, while it's active). When
active, every other request blocks for up to an hour or until the client/proxy gives up
— it doesn't return an error, it simply never responds. This is deliberately the harder,
more realistic failure mode discussed in §2.4: it's what actually exercises nginx's
timeout tuning and keepalived's health-script `fall`/`rise` logic, rather than testing
the trivial case of a closed port.

### 5.6 Cluster status, and the trap of "self vs. peer" through a load balancer

`app/internal/handlers/cluster.go`:

- `holdsVIP()` (line 39): reads `net.InterfaceAddrs()` and checks whether
  `172.28.1.100` is bound locally — the Go-level version of `ip addr show`, described
  mechanically in §3.3.
- `/cluster/node`: this node's own status (hostname, healthy, hung, holds-VIP).
- `/cluster/status`: this node's status **plus** a live query to `PeerHost:8080/cluster/node`
  (3s timeout, so a hung peer can't block this endpoint) — this is what powers the
  dashboard's two-card cluster view.

The subtle bug this design has to route around, discovered by testing the dashboard
live: **the dashboard itself is usually loaded through the VIP**, which means *every*
fetch it makes — including its own monitoring and control calls — is itself subject to
nginx's round robin. "Self" in one poll can be "peer" in the very next poll, simply
because a different backend happened to answer. Two consequences, both handled
explicitly rather than assumed away:

1. The dashboard's UI cards are keyed by **hostname**, not by "whichever one called
   itself self this time" — otherwise the two cards would visually swap identities
   every ~1.2s.
2. Toggle actions ("take server-01 offline") use `/cluster/target/hang/on?host=X`
   (`cluster.go:167-201`) instead of a plain `/hang/off` or "peer" call — whichever
   backend happens to receive this particular click compares `host` against its own
   hostname and its known peer's hostname, and acts (or proxies to the peer)
   accordingly. That makes the action deterministic regardless of which backend nginx
   happened to route the click to — the naive version of this genuinely misfired
   against the wrong server during testing.

### 5.7 One container, three processes

`server/start.sh`: nginx, the Go app, and keepalived all run in the **same** container
(not split into three containers), because keepalived's job is to represent "is this
node, as a whole, fit to serve traffic" — nginx and the app are what that node
serves *with*, so they need to live and die together for keepalived's health check to
mean anything. The script starts all three, traps `SIGTERM`/`SIGINT` to shut all three
down gracefully, and uses `wait -n` (not a plain `wait`) so that if *any one* of the
three processes dies unexpectedly, the whole container exits — which is what lets
Docker's `restart: unless-stopped` policy actually kick in and recover the node,
instead of limping along with one of the three processes silently dead.

---

## 6. Walkthrough: a normal request

1. Client resolves `lab.local` → `172.28.1.100` (via `/etc/hosts`) and opens a TCP
   connection to it.
2. Whichever container currently holds the VIP (§3.3) accepts that connection — its
   nginx, specifically, since nginx is what's listening on port 80.
3. nginx matches `location /`, picks a backend from the `upstream backend` pool by
   round robin (§2.2), and proxies the request to it — `ubuntu-server-01:8080` or
   `ubuntu-server-02:8080`, **not necessarily the same container** that accepted the
   original connection.
4. That backend's Go app handles the request through the middleware chain (§5.3) and
   responds.
5. nginx relays the response back to the client, adding `X-Upstream-Server` so you can
   see which backend actually answered (§2.3).

Note step 3: the container that holds the VIP and the container that ends up serving
the request are **independent** — the VIP only decides which nginx accepts the TCP
connection, not which backend nginx picks afterward. This is precisely why polling
`/cluster/status` through the VIP can answer from either backend, as discussed in §5.6.

## 7. Walkthrough: server-01 hangs while it's MASTER

1. `/hang/on` is called against server-01 (directly, or via the dashboard's
   `/cluster/target/hang/on?host=ubuntu-server-01`, §5.6). Its Go app now blocks on
   every request except the exempted hang/cluster routes.
2. **nginx's view**: the next request round-robined to server-01 waits up to
   `proxy_connect_timeout`/`proxy_read_timeout` (2-3s, §2.4), then nginx retries it on
   server-02 (`proxy_next_upstream`, §2.5) — the client sees a normal response, just
   slightly slower once. After 3 such failures (`max_fails=3`), nginx marks server-01
   down for `fail_timeout=10s` and sends every request to server-02 with no delay.
3. **keepalived's view**, independently: `chk_nginx` on server-01 starts failing
   (`curl .../health` — still answered locally, since nginx itself isn't down, but the
   Go app behind `/health` is hung so the curl times out) two checks in a row (`fall 2`,
   ~4s). server-01's effective priority drops, it relinquishes MASTER, and server-02
   (BACKUP, priority 100) promotes itself to MASTER, takes `172.28.1.100`, and sends
   the gratuitous ARP (§3.3).
4. From the client's perspective, throughout all of this: zero failed requests, at most
   one slightly-delayed one, and traffic converges entirely onto server-02.
5. Calling `/hang/off` against server-01 reverses it: its `/health` starts passing
   again, `rise 2` (~4s) restores its priority, and since it's the higher-priority node
   (101 vs. 100) it **preempts** — takes the VIP back from server-02 automatically.
   nginx independently notices server-01 answering again after its `fail_timeout`
   window and resumes round-robining to it.

Notice that nginx's failover (step 2) and keepalived's failover (step 3) are
**completely independent mechanisms**, operating on different signals (HTTP
success/failure vs. VRRP health-script results), reacting on different timelines, and
solving different layers of the same problem — nginx keeps *application traffic*
flowing to a healthy backend from any node holding the VIP; keepalived keeps *the VIP
itself* on a healthy node. Both had to fail over correctly, independently, for this
lab's failover demo to show "zero downtime."

---

## 8. Glossary

| Term | Meaning here |
|---|---|
| Reverse proxy | A server that accepts client connections on behalf of backend servers, forwarding requests and relaying responses — the client only ever talks to it. |
| Upstream (nginx) | A named pool of backend servers nginx load-balances across. |
| VIP (Virtual IP) | An ordinary IP address, bound to only one host's interface at a time, that keepalived moves between hosts on failover. |
| VRRP | Virtual Router Redundancy Protocol — the MASTER/BACKUP election + advertisement protocol keepalived implements. |
| Gratuitous ARP | An unsolicited broadcast announcing "this MAC now owns this IP," sent on VIP failover so the network's ARP caches update immediately. |
| Preemption | A higher-priority VRRP node taking the VIP back once it's healthy again, rather than leaving it with whoever's currently holding it. |
| `max_fails` / `fail_timeout` | nginx's own backend health tracking: N failures within a window marks a backend down for that long. |
| `vrrp_script` / `track_script` | keepalived's mechanism for tying VRRP priority to an arbitrary health check, not just "is the keepalived process alive." |
| Hang (this app) | A deliberately unresponsive-but-not-crashed failure mode — realistic, and the one that actually exercises timeouts instead of being caught instantly by a closed TCP port. |

---

## 9. Experiments worth running yourself

These are the fastest way to convert this document from "read" to "understood":

```bash
# Watch the VIP move in real time (run in one terminal, then trigger a hang in another)
watch -n1 'docker exec ubuntu-server-01 ip addr show eth0 | grep 172.28.1.100; \
           docker exec ubuntu-server-02 ip addr show eth0 | grep 172.28.1.100'

# See which backend answers, request by request, through the LB
for i in $(seq 1 10); do curl -s -o /dev/null -D - http://lab.local/ | grep -i x-upstream; done

# Watch nginx's own failure accounting kick in live
curl -X POST http://172.28.1.100/cluster/target/hang/on?host=ubuntu-server-01
for i in $(seq 1 10); do curl -s -o /dev/null -w "%{time_total}s %{http_code}\n" http://lab.local/; done
curl -X POST http://172.28.1.100/cluster/target/hang/off?host=ubuntu-server-01

# Read keepalived's own logs for the MASTER/BACKUP transition messages
docker logs ubuntu-server-01 2>&1 | grep -i vrrp
```
