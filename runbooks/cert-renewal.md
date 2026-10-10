# Runbook: TLS Certificate Renewal

## Objective
Regenerate and deploy self-signed TLS certificates for NGINX.

> **NOTE**: In production, replace this with Let's Encrypt / cert-manager.
> This lab uses self-signed certificates for testing.

## Steps

### 1. Generate new certificates

```bash
cd server/certs
# Review generate.sh first, then run it
./generate.sh
```

This creates:
- `server.crt` — self-signed certificate (90-day validity by default; SAN covers
  `lab.local`, `localhost`, `172.28.0.200`)
- `server.key` — private key (600 permissions)

### 2. Deploy

```bash
# Certs are COPYed into the image at build time — rebuild, then roll one node at a
# time so the VIP stays up throughout
./scripts/deploy.sh build
./scripts/deploy.sh restart
```

### 3. Verify

```bash
# Check the certificate details
echo | openssl s_client -connect localhost:8443 -servername lab.local 2>/dev/null \
  | openssl x509 -noout -subject -dates

# Make sure HTTPS still works on both nodes and the VIP
curl -sfk https://localhost:8443/health   # server-01
curl -sfk https://localhost:8444/health   # server-02
curl -sfk https://172.28.0.200/health     # VIP (Linux host)
```

### 4. Change validity (optional)

Certs are valid for 90 days by default (matching Let's Encrypt's cadence), so expect
to run this runbook roughly quarterly. Override with the `CERT_DAYS` env var:

```bash
CERT_DAYS=30 ./server/certs/generate.sh
```

If you change `VIP_ADDRESS`, also update the `subjectAltName` in `generate.sh`.

## Production alternative

```bash
# Use acme.sh or certbot for Let's Encrypt
# Or cert-manager for Kubernetes deployments
certbot certonly --webroot -w /var/www/html -d lab.example.com
```
