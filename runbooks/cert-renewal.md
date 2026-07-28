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
- `server.crt` — self-signed certificate (10-year validity)
- `server.key` — private key (600 permissions)

### 2. Deploy

```bash
# Rebuild the server images with the new certs
docker compose up -d --build
```

### 3. Verify

```bash
# Check the certificate details
echo | openssl s_client -connect localhost:8443 -servername lab.local 2>/dev/null \
  | openssl x509 -noout -subject -dates

# Make sure HTTPS still works
curl -sfk https://localhost:8443/health
```

### 4. Update validity (optional)

By default certs are valid for 3650 days (~10 years).
Update the `-days` flag in `generate.sh` for a shorter window.

## Production alternative

```bash
# Use acme.sh or certbot for Let's Encrypt
# Or cert-manager for Kubernetes deployments
certbot certonly --webroot -w /var/www/html -d lab.example.com
```
