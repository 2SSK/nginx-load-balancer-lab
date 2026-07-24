# ─── STAGE 1: Build Go app ───
# This stage compiles the Go code. Build context is the project root (not
# server/), since this stage needs files from ../app.
# Must be >= the "go" version in app/go.mod, or `go mod download` refuses to run.
FROM golang:1.26-alpine AS builder

WORKDIR /app

# Copy Go module files first (better layer caching — dependencies only
# re-download when go.mod/go.sum change, not on every source edit).
COPY app/go.mod app/go.sum ./

RUN go mod download

# Copy the rest of the Go source
COPY app/ .

# CGO_ENABLED=0 disables C dependencies (smaller, statically-linked binary)
# GOOS=linux targets Linux regardless of the host building the image
RUN CGO_ENABLED=0 GOOS=linux go build -o server .

# ─── STAGE 2: Run in Ubuntu ───
# This stage runs the compiled binary — no Go toolchain ships in the final image.
FROM ubuntu:24.04

RUN apt-get update && \
    apt-get install -y nginx curl keepalived iproute2 && \
    apt-get clean && \
    rm -rf /var/lib/apt/lists/*

# Copy the compiled Go binary from the builder stage
COPY --from=builder /app/server /usr/local/bin/server

# Copy nginx configuration (added in Task 2.5)
COPY server/configs/nginx.conf /etc/nginx/nginx.conf

# Copy keepalived config as a template — both servers run the SAME image, so
# state/priority are filled in at container startup (see start.sh) from the
# KEEPALIVED_STATE/KEEPALIVED_PRIORITY env vars, not baked in at build time.
COPY server/configs/keepalived.conf /etc/keepalived/keepalived.conf.tmpl

# Copy startup script (added in Task 2.4)
COPY server/start.sh /start.sh
RUN chmod +x /start.sh

# 80 = nginx (what clients see), 8080 = Go app (internal)
EXPOSE 80 8080

CMD ["/start.sh"]
