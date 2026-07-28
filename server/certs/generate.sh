#!/bin/bash
# ─── Generate self-signed certificates for lab TLS/HTTPS ───
# Usage: ./server/certs/generate.sh
#
# Produces server.crt and server.key in this directory, suitable for nginx
# TLS termination in the lab environment. These are self-signed and will
# produce browser warnings — which is fine for learning.
#
# For production, replace these with Let's Encrypt certificates (certbot)
# or your organization's CA-signed certificates.

set -e

CERT_DIR="$(cd "$(dirname "$0")" && pwd)"
DAYS_VALID=${CERT_DAYS:-90}  # 90-day validity; matches Let's Encrypt rotation cadence

echo "Generating self-signed certificates in ${CERT_DIR}..."

openssl req -x509 \
    -newkey rsa:4096 \
    -keyout "${CERT_DIR}/server.key" \
    -out "${CERT_DIR}/server.crt" \
    -days "${DAYS_VALID}" \
    -nodes \
    -subj "/C=US/ST=Lab/L=Lab/O=NGINX-LB-Lab/CN=lab.local" \
    -addext "subjectAltName=DNS:lab.local,DNS:localhost,IP:172.28.0.200"

# Restrict permissions
chmod 600 "${CERT_DIR}/server.key"
chmod 644 "${CERT_DIR}/server.crt"

echo "Done:"
echo "  Certificate: ${CERT_DIR}/server.crt"
echo "  Key:         ${CERT_DIR}/server.key"
echo ""
echo "WARNING: Self-signed certificates are for lab use only."
echo "         Browsers will show a security warning — this is expected."
